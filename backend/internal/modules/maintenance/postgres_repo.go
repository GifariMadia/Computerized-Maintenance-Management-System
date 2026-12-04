package maintenance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

// postgresRepository implements Repository against the live PostgreSQL schema
// defined in database/migrations/003_maintenance_operations.sql.
type postgresRepository struct {
	db *sql.DB
}

func newPostgresRepository(db *sql.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Mode() string {
	return "postgres"
}

func nullStrPtr(ns sql.NullString) *string {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	v := ns.String
	return &v
}

func nullTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	v := nt.Time
	return &v
}

func nullFloatPtr(nf sql.NullFloat64) *float64 {
	if !nf.Valid {
		return nil
	}
	v := nf.Float64
	return &v
}

func nullableStr(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullableStrPtr(p *string) any {
	if p == nil || strings.TrimSpace(*p) == "" {
		return nil
	}
	return *p
}

func isValidUUID(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func nullableUUID(s string) any {
	s = strings.TrimSpace(s)
	if !isValidUUID(s) {
		return nil
	}
	return s
}

func (r *postgresRepository) LookupAsset(ctx context.Context, assetIDOrCode string) (*AssetRef, error) {
	const q = `
		WITH RECURSIVE selected_asset AS (
			SELECT * FROM assets WHERE id::text = $1 OR UPPER(asset_code) = UPPER($1) LIMIT 1
		), asset_areas AS (
			SELECT p.id, p.parent_id, p.code FROM plants_areas p JOIN selected_asset a ON a.area_id = p.id
			UNION
			SELECT p.id, p.parent_id, p.code FROM plants_areas p JOIN asset_areas child ON child.parent_id = p.id
		)
		SELECT a.id::text, a.asset_code, a.name, a.asset_type, a.division_id::text,
		       COALESCE(d.code, ''), a.status,
		       COALESCE((SELECT json_agg(code) FROM asset_areas), '[]'::json)::text
		FROM selected_asset a LEFT JOIN divisions d ON d.id = a.division_id`
	var ref AssetRef
	var divCode, status, areaJSON string
	err := r.db.QueryRowContext(ctx, q, strings.TrimSpace(assetIDOrCode)).Scan(
		&ref.ID, &ref.AssetCode, &ref.Name, &ref.AssetType, &ref.DivisionID, &divCode, &status, &areaJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(areaJSON), &ref.AreaCodes); err != nil {
		return nil, err
	}
	ref.DivisionCode = domain.DivisionCode(divCode)
	ref.Status = domain.AssetStatus(status)
	return &ref, nil
}

func (r *postgresRepository) ListSpareParts(ctx context.Context) ([]SparePart, error) {
	const q = `
		SELECT id::text, part_code, description, unit, COALESCE(warehouse_loc, ''),
		       available_stock, reorder_point, unit_cost, inventory_synced_at, created_at, updated_at
		FROM spare_parts
		ORDER BY part_code ASC`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SparePart, 0)
	for rows.Next() {
		var sp SparePart
		var reorder sql.NullFloat64
		var synced sql.NullTime
		if err := rows.Scan(
			&sp.ID, &sp.PartCode, &sp.Description, &sp.Unit, &sp.WarehouseLoc,
			&sp.AvailableStock, &reorder, &sp.UnitCost, &synced, &sp.CreatedAt, &sp.UpdatedAt,
		); err != nil {
			return nil, err
		}
		sp.ReorderPoint = nullFloatPtr(reorder)
		sp.InventorySyncedAt = nullTimePtr(synced)
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (r *postgresRepository) LookupSparePart(ctx context.Context, idOrCode string) (*SparePart, error) {
	const q = `
		SELECT id::text, part_code, description, unit, COALESCE(warehouse_loc, ''),
		       available_stock, reorder_point, unit_cost, inventory_synced_at, created_at, updated_at
		FROM spare_parts
		WHERE id::text = $1 OR UPPER(part_code) = UPPER($1)
		LIMIT 1`
	var sp SparePart
	var reorder sql.NullFloat64
	var synced sql.NullTime
	err := r.db.QueryRowContext(ctx, q, strings.TrimSpace(idOrCode)).Scan(
		&sp.ID, &sp.PartCode, &sp.Description, &sp.Unit, &sp.WarehouseLoc,
		&sp.AvailableStock, &reorder, &sp.UnitCost, &synced, &sp.CreatedAt, &sp.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sp.ReorderPoint = nullFloatPtr(reorder)
	sp.InventorySyncedAt = nullTimePtr(synced)
	return &sp, nil
}

func (r *postgresRepository) NextBreakdownNo(ctx context.Context, year int) (string, error) {
	var number int64
	if err := r.db.QueryRowContext(ctx, `INSERT INTO maintenance_number_counters (kind, number_year, last_value)
		VALUES ('BD', $1, 1) ON CONFLICT (kind, number_year)
		DO UPDATE SET last_value = maintenance_number_counters.last_value + 1 RETURNING last_value`, year).Scan(&number); err != nil {
		return "", err
	}
	return fmt.Sprintf("BD-%d-%04d", year, number), nil
}

func (r *postgresRepository) ListBreakdowns(ctx context.Context, f BreakdownFilter) ([]BreakdownReport, error) {
	var where []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.Status != "" {
		where = append(where, "UPPER(b.status) = UPPER("+addArg(f.Status)+")")
	}
	if f.Priority != "" {
		where = append(where, "UPPER(b.priority) = UPPER("+addArg(f.Priority)+")")
	}
	if f.OperatingCondition != "" {
		where = append(where, "UPPER(b.operating_condition) = UPPER("+addArg(f.OperatingCondition)+")")
	}
	if f.AssetID != "" {
		p := addArg(f.AssetID)
		where = append(where, "(b.asset_id::text = "+p+" OR UPPER(COALESCE(a.asset_code,'')) = UPPER("+p+"))")
	}
	if f.IsSafetyHazard != nil {
		where = append(where, "b.is_safety_hazard = "+addArg(*f.IsSafetyHazard))
	}

	q := `
		SELECT b.id::text, b.report_no, b.asset_id::text, COALESCE(a.asset_code,''), COALESCE(a.name,''),
		       COALESCE(b.work_request_ref,''), b.symptom, COALESCE(b.problem_category,''),
		       b.operating_condition, COALESCE(b.impact_description,''), b.priority,
		       b.is_safety_hazard, b.k3_escalated_at, b.reported_by::text,
		       b.occurred_at, b.recorded_at, b.downtime_started_at, b.status,
		       linked.id::text, COALESCE(linked.wo_number, '')
		FROM breakdown_reports b
		LEFT JOIN assets a ON a.id = b.asset_id
		LEFT JOIN LATERAL (
		    SELECT id, wo_number FROM work_orders WHERE breakdown_report_id=b.id
		    ORDER BY created_at DESC, id DESC LIMIT 1
		) linked ON true`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY b.recorded_at DESC"

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]BreakdownReport, 0)
	for rows.Next() {
		var b BreakdownReport
		var opCond, prio, status string
		var k3At, dtAt sql.NullTime
		var linkedWO sql.NullString
		if err := rows.Scan(
			&b.ID, &b.ReportNo, &b.AssetID, &b.AssetCode, &b.AssetName,
			&b.WorkRequestRef, &b.Symptom, &b.ProblemCategory,
			&opCond, &b.ImpactDescription, &prio,
			&b.IsSafetyHazard, &k3At, &b.ReportedBy,
			&b.OccurredAt, &b.RecordedAt, &dtAt, &status, &linkedWO, &b.LinkedWONumber,
		); err != nil {
			return nil, err
		}
		b.OperatingCondition = OperatingCondition(opCond)
		b.Priority = domain.Priority(prio)
		b.Status = BreakdownStatus(status)
		b.K3EscalatedAt = nullTimePtr(k3At)
		b.DowntimeStartedAt = nullTimePtr(dtAt)
		b.LinkedWOID = nullStrPtr(linkedWO)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *postgresRepository) CreateBreakdown(ctx context.Context, b BreakdownReport) (BreakdownReport, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return BreakdownReport{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// Lock the asset so a concurrent deactivation cannot race this report.
	var assetStatus string
	err = tx.QueryRowContext(ctx, `SELECT status FROM assets WHERE id::text = $1 FOR UPDATE`, b.AssetID).Scan(&assetStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return BreakdownReport{}, errNotFound("ASSET_NOT_FOUND", "Aset tidak ditemukan.")
	}
	if err != nil {
		return BreakdownReport{}, err
	}
	if domain.AssetStatus(assetStatus) == domain.AssetDeactivated {
		return BreakdownReport{}, errConflict("ASSET_DEACTIVATED", "Aset nonaktif tidak dapat digunakan untuk pekerjaan baru.", nil)
	}

	const q = `
		INSERT INTO breakdown_reports (
			id, report_no, asset_id, work_request_ref, symptom, problem_category,
			operating_condition, impact_description, priority, is_safety_hazard,
			k3_escalated_at, reported_by, occurred_at, recorded_at, downtime_started_at, status
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10,
			$11, $12, $13, $14, $15, $16
		)`
	if _, err := tx.ExecContext(ctx, q,
		b.ID, b.ReportNo, b.AssetID, nullableStr(b.WorkRequestRef), b.Symptom, nullableStr(b.ProblemCategory),
		string(b.OperatingCondition), nullableStr(b.ImpactDescription), string(b.Priority), b.IsSafetyHazard,
		b.K3EscalatedAt, b.ReportedBy, b.OccurredAt, b.RecordedAt, b.DowntimeStartedAt, string(b.Status),
	); err != nil {
		return BreakdownReport{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE assets SET status = 'BREAKDOWN', version = version + 1, updated_at = $1 WHERE id::text = $2`, b.RecordedAt, b.AssetID); err != nil {
		return BreakdownReport{}, err
	}
	if err := tx.Commit(); err != nil {
		return BreakdownReport{}, err
	}
	return b, nil
}

func (r *postgresRepository) NextWONumber(ctx context.Context, year int) (string, error) {
	var number int64
	if err := r.db.QueryRowContext(ctx, `INSERT INTO maintenance_number_counters (kind, number_year, last_value)
		VALUES ('WO', $1, 1) ON CONFLICT (kind, number_year)
		DO UPDATE SET last_value = maintenance_number_counters.last_value + 1 RETURNING last_value`, year).Scan(&number); err != nil {
		return "", err
	}
	return fmt.Sprintf("WO-%d-%04d", year, number), nil
}

const woSelectColumns = `
	w.id::text, w.wo_number, w.wo_type, w.asset_id::text, COALESCE(a.asset_code,''), COALESCE(a.name,''),
	w.division_id::text, COALESCE(d.code,''),
	w.breakdown_report_id::text, w.pm_schedule_id::text, w.inspection_template_id::text,
	w.parent_finding_ref::text, COALESCE(w.external_wo_ref,''),
	w.status, w.work_result, w.priority, w.assigned_to::text, w.assigned_by::text,
	w.predicted_completion_at, COALESCE(w.diagnosis,''), COALESCE(w.failure_category,''),
	COALESCE(w.root_cause,''), COALESCE(w.action_taken,''),
	COALESCE(w.checklist_results, '[]'::jsonb), COALESCE(w.inspection_readings, '[]'::jsonb),
	w.occurred_at, w.work_started_at, w.waiting_minutes, w.active_repair_minutes,
	w.asset_ready_at, w.downtime_type, w.labor_cost, w.contractor_cost, w.other_cost,
	COALESCE(w.manual_log_ref,''), TO_CHAR(w.operational_date, 'YYYY-MM-DD'), COALESCE(w.origin_shift,''),
	w.submitted_by::text, w.submitted_at, w.verified_by::text, w.verified_at, COALESCE(w.verifier_notes,''),
	w.closed_at, w.version, w.created_by::text, w.created_at, w.updated_at`

func scanWorkOrder(scanner interface{ Scan(...any) error }) (WorkOrder, error) {
	var wo WorkOrder
	var woType, divCode, status, priority string
	var bdID, pmID, tplID, parentRef, workRes, assignedTo, assignedBy, dtType, subBy, verBy sql.NullString
	var etaAt, occAt, startAt, readyAt, subAt, verAt, closedAt sql.NullTime
	var checklistBytes, readingsBytes []byte

	err := scanner.Scan(
		&wo.ID, &wo.WONumber, &woType, &wo.AssetID, &wo.AssetCode, &wo.AssetName,
		&wo.DivisionID, &divCode,
		&bdID, &pmID, &tplID, &parentRef, &wo.ExternalWORef,
		&status, &workRes, &priority, &assignedTo, &assignedBy,
		&etaAt, &wo.Diagnosis, &wo.FailureCategory,
		&wo.RootCause, &wo.ActionTaken,
		&checklistBytes, &readingsBytes,
		&occAt, &startAt, &wo.WaitingMinutes, &wo.ActiveRepairMinutes,
		&readyAt, &dtType, &wo.LaborCost, &wo.ContractorCost, &wo.OtherCost,
		&wo.ManualLogRef, &wo.OperationalDate, &wo.OriginShift,
		&subBy, &subAt, &verBy, &verAt, &wo.VerifierNotes,
		&closedAt, &wo.Version, &wo.CreatedBy, &wo.CreatedAt, &wo.UpdatedAt,
	)
	if err != nil {
		return WorkOrder{}, err
	}

	wo.WOType = WorkOrderType(woType)
	wo.DivisionCode = domain.DivisionCode(divCode)
	wo.Status = domain.WorkOrderStatus(status)
	wo.Priority = domain.Priority(priority)
	wo.BreakdownReportID = nullStrPtr(bdID)
	wo.PMScheduleID = nullStrPtr(pmID)
	wo.InspectionTemplateID = nullStrPtr(tplID)
	wo.ParentFindingRef = nullStrPtr(parentRef)
	if workRes.Valid && workRes.String != "" {
		wr := WorkResult(workRes.String)
		wo.WorkResult = &wr
	}
	wo.AssignedTo = nullStrPtr(assignedTo)
	wo.AssignedBy = nullStrPtr(assignedBy)
	wo.PredictedCompletionAt = nullTimePtr(etaAt)
	wo.OccurredAt = nullTimePtr(occAt)
	wo.WorkStartedAt = nullTimePtr(startAt)
	wo.AssetReadyAt = nullTimePtr(readyAt)
	if dtType.Valid && dtType.String != "" {
		dt := DowntimeType(dtType.String)
		wo.DowntimeType = &dt
	}
	wo.SubmittedBy = nullStrPtr(subBy)
	wo.SubmittedAt = nullTimePtr(subAt)
	wo.VerifiedBy = nullStrPtr(verBy)
	wo.VerifiedAt = nullTimePtr(verAt)
	wo.ClosedAt = nullTimePtr(closedAt)

	wo.ChecklistResults = []ChecklistItem{}
	if len(checklistBytes) > 0 {
		_ = json.Unmarshal(checklistBytes, &wo.ChecklistResults)
	}
	wo.InspectionReadings = []EvaluatedReading{}
	if len(readingsBytes) > 0 {
		_ = json.Unmarshal(readingsBytes, &wo.InspectionReadings)
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	return wo, nil
}

func (r *postgresRepository) ListWorkOrders(ctx context.Context, f WorkOrderFilter) ([]WorkOrder, map[domain.WorkOrderStatus]int, error) {
	summary := map[domain.WorkOrderStatus]int{
		domain.WOOpen:                0,
		domain.WOInProgress:          0,
		domain.WOWaitingPart:         0,
		domain.WOPendingVerification: 0,
		domain.WORework:              0,
		domain.WOClosed:              0,
		domain.WOCancelled:           0,
	}

	// Summary counts across all WOs
	sumRows, err := r.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM work_orders GROUP BY status`)
	if err != nil {
		return nil, nil, err
	}
	for sumRows.Next() {
		var st string
		var cnt int
		if err := sumRows.Scan(&st, &cnt); err == nil {
			summary[domain.WorkOrderStatus(st)] = cnt
		}
	}
	_ = sumRows.Close()

	var where []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.Status != "" {
		where = append(where, "UPPER(w.status) = UPPER("+addArg(f.Status)+")")
	}
	if f.WOType != "" {
		where = append(where, "UPPER(w.wo_type) = UPPER("+addArg(f.WOType)+")")
	}
	if f.Priority != "" {
		where = append(where, "UPPER(w.priority) = UPPER("+addArg(f.Priority)+")")
	}
	if f.DivisionID != "" {
		p := addArg(f.DivisionID)
		where = append(where, "(w.division_id::text = "+p+" OR UPPER(COALESCE(d.code,'')) = UPPER("+p+"))")
	}
	if f.AssetID != "" {
		p := addArg(f.AssetID)
		where = append(where, "(w.asset_id::text = "+p+" OR UPPER(COALESCE(a.asset_code,'')) = UPPER("+p+"))")
	}

	q := `SELECT ` + woSelectColumns + `
		FROM work_orders w
		LEFT JOIN assets a ON a.id = w.asset_id
		LEFT JOIN divisions d ON d.id = w.division_id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY w.created_at DESC"

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	out := make([]WorkOrder, 0)
	for rows.Next() {
		wo, err := scanWorkOrder(rows)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, wo)
	}
	return out, summary, rows.Err()
}

func (r *postgresRepository) GetWorkOrder(ctx context.Context, id string) (*WorkOrder, error) {
	q := `SELECT ` + woSelectColumns + `
		FROM work_orders w
		LEFT JOIN assets a ON a.id = w.asset_id
		LEFT JOIN divisions d ON d.id = w.division_id
		WHERE w.id::text = $1`
	wo, err := scanWorkOrder(r.db.QueryRowContext(ctx, q, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &wo, nil
}

func (r *postgresRepository) GetWorkOrderDetail(ctx context.Context, id string) (*WorkOrderDetail, error) {
	wo, err := r.GetWorkOrder(ctx, id)
	if err != nil || wo == nil {
		return nil, err
	}
	detail := &WorkOrderDetail{
		WorkOrder: *wo, ETAHistory: []WOETAHistory{}, ShiftLogs: []WOShiftLog{},
		MaterialTransactions: []WOMaterialTransaction{},
	}

	if err := func() error {
		rows, err := r.db.QueryContext(ctx, `
			SELECT id::text, work_order_id::text, previous_eta, new_eta, reason, updated_by::text, updated_at
			FROM wo_eta_history WHERE work_order_id::text = $1 ORDER BY updated_at ASC`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h WOETAHistory
			var prev sql.NullTime
			if err := rows.Scan(&h.ID, &h.WorkOrderID, &prev, &h.NewETA, &h.Reason, &h.UpdatedBy, &h.UpdatedAt); err != nil {
				return err
			}
			h.PreviousETA = nullTimePtr(prev)
			detail.ETAHistory = append(detail.ETAHistory, h)
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}

	if err := func() error {
		rows, err := r.db.QueryContext(ctx, `
			SELECT id::text, work_order_id::text, TO_CHAR(operational_date, 'YYYY-MM-DD'), shift_code,
			       performed_by::text, recorded_by::text, action_summary,
			       COALESCE(blockers,''), COALESCE(waiting_parts_note,''), COALESCE(next_steps,''),
			       started_at, ended_at, recorded_at
			FROM wo_shift_logs WHERE work_order_id::text = $1 ORDER BY started_at ASC`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l WOShiftLog
			var end sql.NullTime
			if err := rows.Scan(&l.ID, &l.WorkOrderID, &l.OperationalDate, &l.ShiftCode,
				&l.PerformedBy, &l.RecordedBy, &l.ActionSummary, &l.Blockers, &l.WaitingPartsNote,
				&l.NextSteps, &l.StartedAt, &end, &l.RecordedAt); err != nil {
				return err
			}
			l.EndedAt = nullTimePtr(end)
			detail.ShiftLogs = append(detail.ShiftLogs, l)
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}

	if err := func() error {
		rows, err := r.db.QueryContext(ctx, `
			SELECT m.id::text, m.work_order_id::text, m.asset_id::text, m.spare_part_id::text,
			       COALESCE(s.part_code,''), COALESCE(s.description,''), COALESCE(s.unit,''),
			       COALESCE(m.external_tx_no,''), m.tx_type, m.quantity, m.unit_cost_snapshot,
			       COALESCE(m.warehouse_ref,''), m.component_position_id::text, m.reconciled,
			       COALESCE(m.transacted_by::text,''), m.transacted_at
			FROM wo_material_transactions m LEFT JOIN spare_parts s ON s.id = m.spare_part_id
			WHERE m.work_order_id::text = $1 ORDER BY m.transacted_at ASC`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m WOMaterialTransaction
			var txType string
			var compPos sql.NullString
			if err := rows.Scan(&m.ID, &m.WorkOrderID, &m.AssetID, &m.SparePartID,
				&m.PartCode, &m.PartDescription, &m.Unit, &m.ExternalTxNo, &txType,
				&m.Quantity, &m.UnitCostSnapshot, &m.WarehouseRef, &compPos,
				&m.Reconciled, &m.TransactedBy, &m.TransactedAt); err != nil {
				return err
			}
			m.TxType = MaterialTxType(txType)
			m.ComponentPositionID = nullStrPtr(compPos)
			m.LineCost = m.Quantity * m.UnitCostSnapshot
			if m.Reconciled {
				if m.TxType == MaterialTxIssue {
					detail.TotalMaterialCost += m.LineCost
				}
				if m.TxType == MaterialTxReturn {
					detail.TotalMaterialCost -= m.LineCost
				}
			}
			detail.MaterialTransactions = append(detail.MaterialTransactions, m)
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}
	if detail.TotalMaterialCost < 0 {
		detail.TotalMaterialCost = 0
	}
	return detail, nil
}

func (r *postgresRepository) CreateWorkOrder(ctx context.Context, wo WorkOrder) (WorkOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkOrder{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var dt any
	if wo.DowntimeType != nil {
		dt = string(*wo.DowntimeType)
	}
	var wr any
	if wo.WorkResult != nil {
		wr = string(*wo.WorkResult)
	}

	const q = `
		INSERT INTO work_orders (
			id, wo_number, wo_type, asset_id, division_id,
			breakdown_report_id, pm_schedule_id, inspection_template_id, parent_finding_ref, external_wo_ref,
			status, work_result, priority, assigned_to, assigned_by, predicted_completion_at,
			diagnosis, checklist_results, inspection_readings, occurred_at, work_started_at,
			downtime_type, manual_log_ref, operational_date, origin_shift,
			version, created_by, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15, $16,
			$17, $18::jsonb, $19::jsonb, $20, $21,
			$22, $23, $24::date, $25,
			$26, $27, $28, $29
		)`
	if _, err := tx.ExecContext(ctx, q,
		wo.ID, wo.WONumber, string(wo.WOType), wo.AssetID, wo.DivisionID,
		nullableStrPtr(wo.BreakdownReportID), nullableStrPtr(wo.PMScheduleID), nullableStrPtr(wo.InspectionTemplateID),
		nullableStrPtr(wo.ParentFindingRef), nullableStr(wo.ExternalWORef),
		string(wo.Status), wr, string(wo.Priority), nullableStrPtr(wo.AssignedTo), nullableStrPtr(wo.AssignedBy),
		wo.PredictedCompletionAt,
		nullableStr(wo.Diagnosis), string(marshalJSONB(wo.ChecklistResults, "[]")), string(marshalJSONB(wo.InspectionReadings, "[]")),
		wo.OccurredAt, wo.WorkStartedAt,
		dt, nullableStr(wo.ManualLogRef), wo.OperationalDate, nullableStr(wo.OriginShift),
		wo.Version, wo.CreatedBy, wo.CreatedAt, wo.UpdatedAt,
	); err != nil {
		return WorkOrder{}, err
	}
	if wo.BreakdownReportID != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE breakdown_reports SET status = 'IN_PROGRESS' WHERE id::text = $1 AND status = 'OPEN'`, *wo.BreakdownReportID); err != nil {
			return WorkOrder{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return WorkOrder{}, err
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	return wo, nil
}

func (r *postgresRepository) UpdateWorkOrderETA(ctx context.Context, woID string, entry WOETAHistory) (WorkOrder, WOETAHistory, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkOrder{}, WOETAHistory{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	var prevETA sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT status, predicted_completion_at FROM work_orders WHERE id::text = $1 FOR UPDATE`, woID).Scan(&status, &prevETA)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkOrder{}, WOETAHistory{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err != nil {
		return WorkOrder{}, WOETAHistory{}, err
	}
	if domain.WorkOrderStatus(status) == domain.WOClosed || domain.WorkOrderStatus(status) == domain.WOCancelled {
		return WorkOrder{}, WOETAHistory{}, errConflict("INVALID_STATE_TRANSITION", "ETA tidak dapat diubah pada Work Order yang sudah CLOSED atau CANCELLED.", nil)
	}
	entry.PreviousETA = nullTimePtr(prevETA)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO wo_eta_history (id, work_order_id, previous_eta, new_eta, reason, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		entry.ID, woID, entry.PreviousETA, entry.NewETA, entry.Reason, entry.UpdatedBy, entry.UpdatedAt,
	); err != nil {
		return WorkOrder{}, WOETAHistory{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE work_orders SET predicted_completion_at = $1, version = version + 1, updated_at = $2 WHERE id::text = $3`,
		entry.NewETA, entry.UpdatedAt, woID,
	); err != nil {
		return WorkOrder{}, WOETAHistory{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkOrder{}, WOETAHistory{}, err
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WorkOrder{}, WOETAHistory{}, err
	}
	return *wo, entry, nil
}

func (r *postgresRepository) UpdateWorkOrderExecution(ctx context.Context, woID string, expectedVersion int, updated WorkOrder) (WorkOrder, error) {
	var wr any
	if updated.WorkResult != nil {
		wr = string(*updated.WorkResult)
	}
	var dt any
	if updated.DowntimeType != nil {
		dt = string(*updated.DowntimeType)
	}

	res, err := r.db.ExecContext(ctx, `
		UPDATE work_orders
		SET status = $1, diagnosis = $2, failure_category = $3, root_cause = $4, action_taken = $5,
		    waiting_minutes = $6, active_repair_minutes = $7, asset_ready_at = $8, work_started_at = $9,
		    work_result = $10, downtime_type = $11, labor_cost = $12, contractor_cost = $13, other_cost = $14,
		    checklist_results = $15::jsonb, version = version + 1, updated_at = $16
		WHERE id::text = $17 AND version = $18`,
		string(updated.Status), nullableStr(updated.Diagnosis), nullableStr(updated.FailureCategory),
		nullableStr(updated.RootCause), nullableStr(updated.ActionTaken),
		updated.WaitingMinutes, updated.ActiveRepairMinutes, updated.AssetReadyAt, updated.WorkStartedAt,
		wr, dt, updated.LaborCost, updated.ContractorCost, updated.OtherCost,
		string(marshalJSONB(updated.ChecklistResults, "[]")), updated.UpdatedAt,
		woID, expectedVersion,
	)
	if err != nil {
		return WorkOrder{}, err
	}
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		existing, gerr := r.GetWorkOrder(ctx, woID)
		if gerr != nil {
			return WorkOrder{}, gerr
		}
		if existing == nil {
			return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
		}
		return WorkOrder{}, errConflict(
			"VERSION_CONFLICT",
			fmt.Sprintf("Konflik versi optimistic locking: versi dikirim %d, versi terkini %d.", expectedVersion, existing.Version),
			map[string]string{
				"expected_version": fmt.Sprintf("%d", expectedVersion),
				"current_version":  fmt.Sprintf("%d", existing.Version),
			},
		)
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WorkOrder{}, err
	}
	return *wo, nil
}

func (r *postgresRepository) CreateShiftLog(ctx context.Context, log WOShiftLog) (WOShiftLog, error) {
	wo, err := r.GetWorkOrder(ctx, log.WorkOrderID)
	if err != nil {
		return WOShiftLog{}, err
	}
	if wo == nil {
		return WOShiftLog{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if wo.Status == domain.WOClosed || wo.Status == domain.WOCancelled {
		return WOShiftLog{}, errConflict("INVALID_STATE_TRANSITION", "Catatan shift tidak dapat ditambahkan pada WO berstatus CLOSED/CANCELLED.", nil)
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO wo_shift_logs (
			id, work_order_id, operational_date, shift_code, performed_by, recorded_by,
			action_summary, blockers, waiting_parts_note, next_steps, started_at, ended_at, recorded_at
		) VALUES ($1, $2, $3::date, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		log.ID, log.WorkOrderID, log.OperationalDate, log.ShiftCode, log.PerformedBy, log.RecordedBy,
		log.ActionSummary, nullableStr(log.Blockers), nullableStr(log.WaitingPartsNote), nullableStr(log.NextSteps),
		log.StartedAt, log.EndedAt, log.RecordedAt,
	)
	if err != nil {
		return WOShiftLog{}, err
	}
	return log, nil
}

func (r *postgresRepository) ExternalTxExists(ctx context.Context, externalTxNo string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM wo_material_transactions WHERE external_tx_no = $1)`, strings.TrimSpace(externalTxNo)).Scan(&exists)
	return exists, err
}

func (r *postgresRepository) RecordMaterialRequest(ctx context.Context, woID string, mtx WOMaterialTransaction, transitionToWaitingPart bool) (WOMaterialTransaction, WorkOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM work_orders WHERE id::text = $1 FOR UPDATE`, woID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return WOMaterialTransaction{}, WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, err
	}
	cur := domain.WorkOrderStatus(status)
	if cur == domain.WOClosed || cur == domain.WOCancelled || cur == domain.WOPendingVerification {
		return WOMaterialTransaction{}, WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", fmt.Sprintf("Permintaan spare part tidak dapat dilakukan pada WO berstatus %s.", cur), nil)
	}
	if mtx.ExternalTxNo != "" {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM wo_material_transactions WHERE external_tx_no = $1)`, mtx.ExternalTxNo).Scan(&exists); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, err
		}
		if exists {
			return WOMaterialTransaction{}, WorkOrder{}, errConflict("DUPLICATE_EXTERNAL_TX", fmt.Sprintf("Nomor transaksi eksternal %s sudah tercatat.", mtx.ExternalTxNo), nil)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO wo_material_transactions (
			id, work_order_id, asset_id, spare_part_id, external_tx_no, tx_type,
			quantity, unit_cost_snapshot, warehouse_ref, component_position_id, reconciled, transacted_by, transacted_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, FALSE, $11, $12)`,
		mtx.ID, mtx.WorkOrderID, mtx.AssetID, mtx.SparePartID, nullableStr(mtx.ExternalTxNo), string(mtx.TxType),
		mtx.Quantity, mtx.UnitCostSnapshot, nullableStr(mtx.WarehouseRef), nullableStrPtr(mtx.ComponentPositionID),
		nullableStr(mtx.TransactedBy), mtx.TransactedAt,
	); err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, err
	}

	if transitionToWaitingPart && cur != domain.WOWaitingPart {
		if err := ValidateTransition(cur, domain.WOWaitingPart); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE work_orders SET status = 'WAITING_PART', version = version + 1, updated_at = $1 WHERE id::text = $2`, mtx.TransactedAt, woID); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, err
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, err
	}
	return mtx, *wo, nil
}

func (r *postgresRepository) RecordMaterialReconcile(ctx context.Context, woID string, mtx WOMaterialTransaction, resumeInProgress bool) (WOMaterialTransaction, WorkOrder, float64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM work_orders WHERE id::text = $1 FOR UPDATE`, woID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return WOMaterialTransaction{}, WorkOrder{}, 0, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, 0, err
	}
	cur := domain.WorkOrderStatus(status)
	if cur == domain.WOClosed || cur == domain.WOCancelled {
		return WOMaterialTransaction{}, WorkOrder{}, 0, errConflict("INVALID_STATE_TRANSITION", fmt.Sprintf("Rekonsiliasi material tidak diperbolehkan pada WO berstatus %s.", cur), nil)
	}

	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM wo_material_transactions WHERE external_tx_no = $1)`, mtx.ExternalTxNo).Scan(&exists); err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, 0, err
	}
	if exists {
		return WOMaterialTransaction{}, WorkOrder{}, 0, errConflict(
			"DUPLICATE_EXTERNAL_TX",
			fmt.Sprintf("Transaksi eksternal %s sudah pernah direkonsiliasi; duplikasi biaya dicegah (URS 4.9b).", mtx.ExternalTxNo),
			map[string]string{"external_tx_no": mtx.ExternalTxNo},
		)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO wo_material_transactions (
			id, work_order_id, asset_id, spare_part_id, external_tx_no, tx_type,
			quantity, unit_cost_snapshot, warehouse_ref, component_position_id, reconciled, transacted_by, transacted_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, TRUE, $11, $12)`,
		mtx.ID, mtx.WorkOrderID, mtx.AssetID, mtx.SparePartID, mtx.ExternalTxNo, string(mtx.TxType),
		mtx.Quantity, mtx.UnitCostSnapshot, nullableStr(mtx.WarehouseRef), nullableStrPtr(mtx.ComponentPositionID),
		nullableStr(mtx.TransactedBy), mtx.TransactedAt,
	); err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, 0, err
	}

	switch mtx.TxType {
	case MaterialTxIssue:
		if _, err := tx.ExecContext(ctx, `UPDATE spare_parts SET available_stock = GREATEST(0, available_stock - $1), updated_at = $2 WHERE id::text = $3`, mtx.Quantity, mtx.TransactedAt, mtx.SparePartID); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, 0, err
		}
	case MaterialTxReturn:
		if _, err := tx.ExecContext(ctx, `UPDATE spare_parts SET available_stock = available_stock + $1, updated_at = $2 WHERE id::text = $3`, mtx.Quantity, mtx.TransactedAt, mtx.SparePartID); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, 0, err
		}
	}

	if resumeInProgress && cur == domain.WOWaitingPart {
		if _, err := tx.ExecContext(ctx, `UPDATE work_orders SET status = 'IN_PROGRESS', version = version + 1, updated_at = $1 WHERE id::text = $2`, mtx.TransactedAt, woID); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, 0, err
		}
	}

	var totalCost float64
	if err := tx.QueryRowContext(ctx, `
		SELECT GREATEST(0, COALESCE(SUM(CASE
			WHEN tx_type = 'ISSUE' THEN quantity * unit_cost_snapshot
			WHEN tx_type = 'RETURN' THEN -quantity * unit_cost_snapshot
			ELSE 0 END), 0))
		FROM wo_material_transactions WHERE work_order_id::text = $1 AND reconciled = TRUE`, woID).Scan(&totalCost); err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, 0, err
	}

	if err := tx.Commit(); err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, 0, err
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WOMaterialTransaction{}, WorkOrder{}, 0, err
	}
	return mtx, *wo, totalCost, nil
}

func (r *postgresRepository) SubmitWorkOrder(ctx context.Context, woID string, submittedBy string, submittedAt time.Time, workResult *WorkResult) (WorkOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkOrder{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM work_orders WHERE id::text = $1 FOR UPDATE`, woID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err != nil {
		return WorkOrder{}, err
	}
	cur := domain.WorkOrderStatus(status)
	if cur == domain.WOPendingVerification {
		return WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", "Work Order sudah berstatus PENDING_VERIFICATION.", nil)
	}
	if err := ValidateTransition(cur, domain.WOPendingVerification); err != nil {
		return WorkOrder{}, err
	}
	var wr any
	if workResult != nil {
		wr = string(*workResult)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE work_orders
		SET status = 'PENDING_VERIFICATION', submitted_by = $1, submitted_at = $2,
		    verified_by = NULL, verified_at = NULL,
		    work_result = COALESCE($3, work_result),
		    version = version + 1, updated_at = $2
		WHERE id::text = $4`,
		nullableUUID(submittedBy), submittedAt, wr, woID,
	); err != nil {
		return WorkOrder{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkOrder{}, err
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WorkOrder{}, err
	}
	return *wo, nil
}

func (r *postgresRepository) VerifyWorkOrder(ctx context.Context, woID string, approve bool, verifiedBy string, verifiedAt time.Time, notes string) (WorkOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkOrder{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	var existingVerAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT status, verified_at FROM work_orders WHERE id::text = $1 FOR UPDATE`, woID).Scan(&status, &existingVerAt)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err != nil {
		return WorkOrder{}, err
	}
	cur := domain.WorkOrderStatus(status)
	if cur != domain.WOPendingVerification {
		return WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", fmt.Sprintf("Verifikasi hanya dapat dilakukan pada WO berstatus PENDING_VERIFICATION (saat ini: %s).", cur), nil)
	}
	if approve {
		if existingVerAt.Valid {
			return WorkOrder{}, errConflict("ALREADY_VERIFIED", "Work Order ini sudah diverifikasi dan siap ditutup.", nil)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE work_orders SET verified_by = $1, verified_at = $2, verifier_notes = $3, version = version + 1, updated_at = $2
			WHERE id::text = $4`, nullableUUID(verifiedBy), verifiedAt, nullableStr(notes), woID); err != nil {
			return WorkOrder{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE work_orders SET status = 'REWORK', verified_by = $1, verified_at = NULL, verifier_notes = $2, version = version + 1, updated_at = $3
			WHERE id::text = $4`, nullableUUID(verifiedBy), notes, verifiedAt, woID); err != nil {
			return WorkOrder{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return WorkOrder{}, err
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WorkOrder{}, err
	}
	return *wo, nil
}

func (r *postgresRepository) CloseWorkOrderAtomic(ctx context.Context, woID string, closedBy string, closedAt time.Time, workResult *WorkResult) (WorkOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkOrder{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status, woNumber, assetID string
	var verAt sql.NullTime
	var pmSchedID, bdID sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT status, wo_number, asset_id::text, verified_at, pm_schedule_id::text, breakdown_report_id::text
		FROM work_orders WHERE id::text = $1 FOR UPDATE`, woID).Scan(&status, &woNumber, &assetID, &verAt, &pmSchedID, &bdID)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err != nil {
		return WorkOrder{}, err
	}
	cur := domain.WorkOrderStatus(status)
	if err := ValidateTransition(cur, domain.WOClosed); err != nil {
		return WorkOrder{}, err
	}
	if cur != domain.WOPendingVerification || !verAt.Valid {
		return WorkOrder{}, errConflict("WO_NOT_VERIFIED", "Work Order harus diverifikasi dan disetujui Supervisor terlebih dahulu sebelum ditutup (URS 4.11–4.12).", nil)
	}

	var wr any
	if workResult != nil {
		wr = string(*workResult)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE work_orders
		SET status = 'CLOSED', closed_at = $1,
		    work_result = COALESCE($2, work_result, 'COMPLETED'),
		    version = version + 1, updated_at = $1
		WHERE id::text = $3`, closedAt, wr, woID); err != nil {
		return WorkOrder{}, err
	}
	if pmSchedID.Valid && pmSchedID.String != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE pm_schedules SET status = 'COMPLETED' WHERE id::text = $1`, pmSchedID.String); err != nil {
			return WorkOrder{}, err
		}
	}
	if bdID.Valid && bdID.String != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE breakdown_reports SET status = 'RESOLVED' WHERE id::text = $1`, bdID.String); err != nil {
			return WorkOrder{}, err
		}
	}
	// Asset readiness requires a separate authorized confirmation (URS 4.12c).
	// Best-effort immutable audit log entry isolated via SAVEPOINT so a missing actor FK
	// never poisons the PostgreSQL transaction (SQLSTATE 25P02).
	if _, spErr := tx.ExecContext(ctx, `SAVEPOINT sp_close_audit`); spErr == nil {
		if _, auditErr := tx.ExecContext(ctx, `
			INSERT INTO audit_trails (actor_id, actor_name, actor_role, action, entity_type, entity_id, reference_no, reason, after_data)
			VALUES ($1, 'CMMS Operator', 'SUPERVISOR', 'CLOSE', 'work_order', $2, $3, 'Penutupan atomik WO (URS 4.12)', '{"status":"CLOSED"}'::jsonb)`,
			nullableUUID(closedBy), woID, woNumber,
		); auditErr != nil {
			_, _ = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_close_audit`)
		} else {
			_, _ = tx.ExecContext(ctx, `RELEASE SAVEPOINT sp_close_audit`)
		}
	}

	if err := tx.Commit(); err != nil {
		return WorkOrder{}, err
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WorkOrder{}, err
	}
	return *wo, nil
}

func (r *postgresRepository) ListPMPlans(ctx context.Context, f PMPlanFilter) ([]PMPlan, error) {
	var where []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.AssetID != "" {
		p := addArg(f.AssetID)
		where = append(where, "(p.asset_id::text = "+p+" OR UPPER(COALESCE(a.asset_code,'')) = UPPER("+p+"))")
	}
	if f.PlanYear > 0 {
		where = append(where, "p.plan_year = "+addArg(f.PlanYear))
	}
	if f.ScheduleBasis != "" {
		where = append(where, "UPPER(p.schedule_basis) = UPPER("+addArg(f.ScheduleBasis)+")")
	}
	if f.IsActive != nil {
		where = append(where, "p.is_active = "+addArg(*f.IsActive))
	}
	q := `
		SELECT p.id::text, p.asset_id::text, COALESCE(a.asset_code,''), COALESCE(a.name,''),
		       p.plan_year, p.title, p.schedule_basis, p.interval_value, p.interval_unit,
		       COALESCE(p.work_instruction,''), COALESCE(p.safety_requirements,''),
		       COALESCE(p.checklist_template,'[]'::jsonb), COALESCE(p.standard_materials,'[]'::jsonb),
		       p.is_active, COALESCE(p.created_by::text,''), p.created_at, p.updated_at
		FROM pm_plans p
		LEFT JOIN assets a ON a.id = p.asset_id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY p.created_at DESC"

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PMPlan, 0)
	for rows.Next() {
		var p PMPlan
		var basis, unit string
		var chkBytes, matBytes []byte
		if err := rows.Scan(
			&p.ID, &p.AssetID, &p.AssetCode, &p.AssetName,
			&p.PlanYear, &p.Title, &basis, &p.IntervalValue, &unit,
			&p.WorkInstruction, &p.SafetyRequirements, &chkBytes, &matBytes,
			&p.IsActive, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		p.ScheduleBasis = PMScheduleBasis(basis)
		p.IntervalUnit = PMIntervalUnit(unit)
		p.ChecklistTemplate = []ChecklistItem{}
		_ = json.Unmarshal(chkBytes, &p.ChecklistTemplate)
		p.StandardMaterials = []StandardMaterial{}
		_ = json.Unmarshal(matBytes, &p.StandardMaterials)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *postgresRepository) CreatePMPlan(ctx context.Context, plan PMPlan, initialSchedule *PMSchedule) (PMPlan, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return PMPlan{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO pm_plans (
			id, asset_id, plan_year, title, schedule_basis, interval_value, interval_unit,
			work_instruction, safety_requirements, checklist_template, standard_materials,
			is_active, created_by, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12, $13, $14, $15)`,
		plan.ID, plan.AssetID, plan.PlanYear, plan.Title, string(plan.ScheduleBasis), plan.IntervalValue, string(plan.IntervalUnit),
		nullableStr(plan.WorkInstruction), nullableStr(plan.SafetyRequirements),
		string(marshalJSONB(plan.ChecklistTemplate, "[]")), string(marshalJSONB(plan.StandardMaterials, "[]")),
		plan.IsActive, nullableStr(plan.CreatedBy), plan.CreatedAt, plan.UpdatedAt,
	); err != nil {
		return PMPlan{}, err
	}
	if initialSchedule != nil {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO pm_schedules (id, pm_plan_id, asset_id, original_planned_date, planned_date, target_op_hours, status, created_at)
			VALUES ($1, $2, $3, $4::date, $5::date, $6, $7, $8)`,
			initialSchedule.ID, initialSchedule.PMPlanID, initialSchedule.AssetID,
			initialSchedule.OriginalPlannedDate, initialSchedule.PlannedDate,
			initialSchedule.TargetOpHours, string(initialSchedule.Status), initialSchedule.CreatedAt,
		); err != nil {
			return PMPlan{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return PMPlan{}, err
	}
	return plan, nil
}

func (r *postgresRepository) ListPMSchedules(ctx context.Context, f PMScheduleFilter) ([]PMSchedule, error) {
	var where []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.Status != "" {
		where = append(where, "UPPER(s.status) = UPPER("+addArg(f.Status)+")")
	}
	if f.AssetID != "" {
		p := addArg(f.AssetID)
		where = append(where, "(s.asset_id::text = "+p+" OR UPPER(COALESCE(a.asset_code,'')) = UPPER("+p+"))")
	}
	if f.PMPlanID != "" {
		where = append(where, "s.pm_plan_id::text = "+addArg(f.PMPlanID))
	}
	q := `
		SELECT s.id::text, s.pm_plan_id::text, COALESCE(p.title,''), s.asset_id::text,
		       COALESCE(a.asset_code,''), COALESCE(a.name,''),
		       TO_CHAR(s.original_planned_date, 'YYYY-MM-DD'), TO_CHAR(s.planned_date, 'YYYY-MM-DD'),
		       s.target_op_hours, COALESCE(s.reschedule_reason,''), s.rescheduled_by::text, s.rescheduled_at,
		       s.status, w.id::text, COALESCE(w.wo_number,''), s.created_at,
		       COALESCE((SELECT jsonb_agg(jsonb_build_object(
		         'id', h.id::text, 'old_planned_date', TO_CHAR(h.old_planned_date, 'YYYY-MM-DD'),
		         'new_planned_date', TO_CHAR(h.new_planned_date, 'YYYY-MM-DD'), 'reason', h.reason,
		         'rescheduled_by', h.rescheduled_by::text, 'rescheduled_at', h.rescheduled_at
		       ) ORDER BY h.rescheduled_at, h.id) FROM pm_reschedule_history h WHERE h.pm_schedule_id = s.id), '[]'::jsonb)
		FROM pm_schedules s
		LEFT JOIN pm_plans p ON p.id = s.pm_plan_id
		LEFT JOIN assets a ON a.id = s.asset_id
		LEFT JOIN LATERAL (SELECT id, wo_number FROM work_orders WHERE pm_schedule_id = s.id ORDER BY created_at DESC LIMIT 1) w ON TRUE`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY s.planned_date ASC"

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PMSchedule, 0)
	for rows.Next() {
		var s PMSchedule
		var targetOp sql.NullFloat64
		var reschBy, woID sql.NullString
		var reschAt sql.NullTime
		var status string
		var history []byte
		if err := rows.Scan(
			&s.ID, &s.PMPlanID, &s.PMPlanTitle, &s.AssetID,
			&s.AssetCode, &s.AssetName, &s.OriginalPlannedDate, &s.PlannedDate,
			&targetOp, &s.RescheduleReason, &reschBy, &reschAt,
			&status, &woID, &s.WONumber, &s.CreatedAt, &history,
		); err != nil {
			return nil, err
		}
		s.TargetOpHours = nullFloatPtr(targetOp)
		s.RescheduledBy = nullStrPtr(reschBy)
		s.RescheduledAt = nullTimePtr(reschAt)
		s.Status = PMScheduleStatus(status)
		s.WorkOrderID = nullStrPtr(woID)
		if err := json.Unmarshal(history, &s.RescheduleHistory); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *postgresRepository) GetPMSchedule(ctx context.Context, id string) (*PMSchedule, error) {
	items, err := r.ListPMSchedules(ctx, PMScheduleFilter{})
	if err != nil {
		return nil, err
	}
	for _, s := range items {
		if s.ID == id {
			cp := s
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *postgresRepository) ReschedulePMSchedule(ctx context.Context, id string, newPlannedDate, reason, rescheduledBy string, rescheduledAt time.Time) (PMSchedule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return PMSchedule{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status, oldPlannedDate string
	err = tx.QueryRowContext(ctx, `SELECT status, TO_CHAR(planned_date, 'YYYY-MM-DD') FROM pm_schedules WHERE id::text = $1 FOR UPDATE`, id).Scan(&status, &oldPlannedDate)
	if errors.Is(err, sql.ErrNoRows) {
		return PMSchedule{}, errNotFound("PM_SCHEDULE_NOT_FOUND", "Jadwal PM tidak ditemukan.")
	}
	if err != nil {
		return PMSchedule{}, err
	}
	cur := PMScheduleStatus(status)
	if cur == PMCompleted || cur == PMInProgress || cur == PMSkipped {
		return PMSchedule{}, errConflict("INVALID_PM_STATE", fmt.Sprintf("Jadwal PM berstatus %s tidak dapat dijadwalkan ulang.", cur), nil)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO pm_reschedule_history
		(id, pm_schedule_id, old_planned_date, new_planned_date, reason, rescheduled_by, rescheduled_at)
		VALUES ($1, $2, $3::date, $4::date, $5, $6, $7)`,
		newUUID(), id, oldPlannedDate, newPlannedDate, reason, nullableUUID(rescheduledBy), rescheduledAt); err != nil {
		return PMSchedule{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE pm_schedules
		SET planned_date = $1::date, reschedule_reason = $2, rescheduled_by = $3, rescheduled_at = $4, status = 'RESCHEDULED'
		WHERE id::text = $5`, newPlannedDate, reason, nullableUUID(rescheduledBy), rescheduledAt, id); err != nil {
		return PMSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return PMSchedule{}, err
	}
	sched, err := r.GetPMSchedule(ctx, id)
	if err != nil {
		return PMSchedule{}, err
	}
	return *sched, nil
}

func (r *postgresRepository) StartPMSchedule(ctx context.Context, scheduleID string, wo WorkOrder) (PMSchedule, WorkOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status, pmPlanID, assetID string
	err = tx.QueryRowContext(ctx, `SELECT status, pm_plan_id::text, asset_id::text FROM pm_schedules WHERE id::text = $1 FOR UPDATE`, scheduleID).Scan(&status, &pmPlanID, &assetID)
	if errors.Is(err, sql.ErrNoRows) {
		return PMSchedule{}, WorkOrder{}, errNotFound("PM_SCHEDULE_NOT_FOUND", "Jadwal PM tidak ditemukan.")
	}
	if err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}
	cur := PMScheduleStatus(status)
	if cur == PMCompleted || cur == PMInProgress || cur == PMSkipped {
		return PMSchedule{}, WorkOrder{}, errConflict("INVALID_PM_STATE", fmt.Sprintf("Jadwal PM berstatus %s tidak dapat dimulai lagi.", cur), nil)
	}

	var chkBytes []byte
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(checklist_template, '[]'::jsonb) FROM pm_plans WHERE id::text = $1`, pmPlanID).Scan(&chkBytes); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return PMSchedule{}, WorkOrder{}, err
	}
	if len(wo.ChecklistResults) == 0 && len(chkBytes) > 0 {
		_ = json.Unmarshal(chkBytes, &wo.ChecklistResults)
	}

	var dt any
	if wo.DowntimeType != nil {
		dt = string(*wo.DowntimeType)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO work_orders (
			id, wo_number, wo_type, asset_id, division_id, pm_schedule_id,
			status, priority, assigned_to, assigned_by, checklist_results, inspection_readings,
			work_started_at, downtime_type, operational_date, version, created_by, created_at, updated_at
		) VALUES (
			$1, $2, 'PREVENTIVE', $3, $4, $5,
			$6, $7, $8, $9, $10::jsonb, '[]'::jsonb,
			$11, $12, $13::date, 1, $14, $15, $16
		)`,
		wo.ID, wo.WONumber, assetID, wo.DivisionID, scheduleID,
		string(wo.Status), string(wo.Priority), nullableStrPtr(wo.AssignedTo), nullableStrPtr(wo.AssignedBy),
		string(marshalJSONB(wo.ChecklistResults, "[]")),
		wo.WorkStartedAt, dt, wo.OperationalDate, wo.CreatedBy, wo.CreatedAt, wo.UpdatedAt,
	); err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE pm_schedules SET status = 'IN_PROGRESS' WHERE id::text = $1`, scheduleID); err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE assets SET status = 'UNDER_MAINTENANCE', updated_at = $1 WHERE id::text = $2`, wo.UpdatedAt, assetID); err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}

	if err := tx.Commit(); err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}
	sched, err := r.GetPMSchedule(ctx, scheduleID)
	if err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}
	createdWO, err := r.GetWorkOrder(ctx, wo.ID)
	if err != nil {
		return PMSchedule{}, WorkOrder{}, err
	}
	return *sched, *createdWO, nil
}

func (r *postgresRepository) ListInspectionTemplates(ctx context.Context, f InspectionTemplateFilter) ([]InspectionTemplate, error) {
	var where []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.AssetID != "" {
		where = append(where, "asset_id::text = "+addArg(f.AssetID))
	}
	if f.AssetType != "" {
		where = append(where, "UPPER(COALESCE(asset_type,'')) = UPPER("+addArg(f.AssetType)+")")
	}
	if f.Frequency != "" {
		where = append(where, "UPPER(frequency) = UPPER("+addArg(f.Frequency)+")")
	}
	q := `
		SELECT id::text, asset_id::text, COALESCE(asset_type,''), inspection_type, frequency,
		       COALESCE(parameters, '[]'::jsonb), is_active, COALESCE(created_by::text,''), created_at
		FROM inspection_templates`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY created_at DESC"

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]InspectionTemplate, 0)
	for rows.Next() {
		var t InspectionTemplate
		var assetID sql.NullString
		var freq string
		var paramsBytes []byte
		if err := rows.Scan(&t.ID, &assetID, &t.AssetType, &t.InspectionType, &freq, &paramsBytes, &t.IsActive, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.AssetID = nullStrPtr(assetID)
		t.Frequency = InspectionFrequency(freq)
		t.Parameters = []InspectionParameterSpec{}
		_ = json.Unmarshal(paramsBytes, &t.Parameters)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *postgresRepository) GetInspectionTemplate(ctx context.Context, id string) (*InspectionTemplate, error) {
	const q = `
		SELECT id::text, asset_id::text, COALESCE(asset_type,''), inspection_type, frequency,
		       COALESCE(parameters, '[]'::jsonb), is_active, COALESCE(created_by::text,''), created_at
		FROM inspection_templates WHERE id::text = $1`
	var t InspectionTemplate
	var assetID sql.NullString
	var freq string
	var paramsBytes []byte
	err := r.db.QueryRowContext(ctx, q, id).Scan(&t.ID, &assetID, &t.AssetType, &t.InspectionType, &freq, &paramsBytes, &t.IsActive, &t.CreatedBy, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.AssetID = nullStrPtr(assetID)
	t.Frequency = InspectionFrequency(freq)
	t.Parameters = []InspectionParameterSpec{}
	_ = json.Unmarshal(paramsBytes, &t.Parameters)
	return &t, nil
}

func (r *postgresRepository) CreateInspectionTemplate(ctx context.Context, tpl InspectionTemplate) (InspectionTemplate, error) {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO inspection_templates (id, asset_id, asset_type, inspection_type, frequency, parameters, is_active, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8, $9)`,
		tpl.ID, nullableStrPtr(tpl.AssetID), nullableStr(tpl.AssetType), tpl.InspectionType, string(tpl.Frequency),
		string(marshalJSONB(tpl.Parameters, "[]")), tpl.IsActive, nullableStr(tpl.CreatedBy), tpl.CreatedAt,
	)
	if err != nil {
		return InspectionTemplate{}, err
	}
	return tpl, nil
}

func (r *postgresRepository) ListInspections(ctx context.Context, status, assetID string) ([]InspectionSummary, error) {
	wos, _, err := r.ListWorkOrders(ctx, WorkOrderFilter{
		WOType:  string(WOTypeInspection),
		Status:  status,
		AssetID: assetID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]InspectionSummary, 0, len(wos))
	for _, wo := range wos {
		overall := SeverityNormal
		for _, rd := range wo.InspectionReadings {
			if rd.Status == SeverityCritical {
				overall = SeverityCritical
				break
			}
			if rd.Status == SeverityWarning {
				overall = SeverityWarning
			}
		}
		inspType := ""
		if wo.InspectionTemplateID != nil {
			if tpl, err := r.GetInspectionTemplate(ctx, *wo.InspectionTemplateID); err == nil && tpl != nil {
				inspType = tpl.InspectionType
			}
		}
		out = append(out, InspectionSummary{
			WorkOrderID:          wo.ID,
			WONumber:             wo.WONumber,
			AssetID:              wo.AssetID,
			AssetCode:            wo.AssetCode,
			AssetName:            wo.AssetName,
			InspectionTemplateID: wo.InspectionTemplateID,
			InspectionType:       inspType,
			Status:               wo.Status,
			OverallStatus:        overall,
			OverallStatusLabel:   SeverityLabel(overall),
			HasCriticalFindings:  overall == SeverityCritical,
			Readings:             wo.InspectionReadings,
			UpdatedAt:            wo.UpdatedAt,
		})
	}
	return out, nil
}

func (r *postgresRepository) SaveInspectionReadings(ctx context.Context, woID string, templateID string, readings []EvaluatedReading, updatedAt time.Time) (WorkOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkOrder{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM work_orders WHERE id::text = $1 FOR UPDATE`, woID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order inspeksi tidak ditemukan.")
	}
	if err != nil {
		return WorkOrder{}, err
	}
	cur := domain.WorkOrderStatus(status)
	if cur == domain.WOClosed || cur == domain.WOCancelled {
		return WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", "Hasil pembacaan inspeksi tidak dapat dicatat pada WO berstatus CLOSED/CANCELLED.", nil)
	}
	nextStatus := cur
	if cur == domain.WOOpen {
		nextStatus = domain.WOInProgress
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE work_orders
		SET inspection_template_id = COALESCE($1, inspection_template_id),
		    inspection_readings = $2::jsonb,
		    status = $3,
		    work_started_at = COALESCE(work_started_at, $4),
		    version = version + 1,
		    updated_at = $4
		WHERE id::text = $5`,
		nullableUUID(templateID), string(marshalJSONB(readings, "[]")), string(nextStatus), updatedAt, woID,
	); err != nil {
		return WorkOrder{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkOrder{}, err
	}
	wo, err := r.GetWorkOrder(ctx, woID)
	if err != nil {
		return WorkOrder{}, err
	}
	return *wo, nil
}
