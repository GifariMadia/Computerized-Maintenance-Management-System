package dashboard

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type whereBuilder struct {
	clauses []string
	args    []any
}

func (wb *whereBuilder) add(expr string, val any) {
	wb.args = append(wb.args, val)
	wb.clauses = append(wb.clauses, fmt.Sprintf(expr, len(wb.args)))
}

func (wb *whereBuilder) sql() string {
	if len(wb.clauses) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(wb.clauses, " AND ")
}

func addAssetFilters(wb *whereBuilder, f DashboardFilter) {
	if f.Division != "" {
		wb.add("d.code = $%d", f.Division)
	}
	if f.Area != "" {
		wb.add("pa.code = $%d", f.Area)
	}
	if f.Line != "" {
		wb.add("a.line_name = $%d", f.Line)
	}
	if f.AssetCategory != "" {
		wb.add("a.category = $%d", f.AssetCategory)
	}
	addAssetScope(wb, f)
}

// Scope is applied to the asset itself, including areas nested under an
// authorized parent. A user without scopes must see no operational data.
func addAssetScope(wb *whereBuilder, f DashboardFilter) {
	if !f.EnforceScope {
		return
	}
	var clauses []string
	for _, scope := range f.Scopes {
		if strings.TrimSpace(string(scope.DivisionCode)) == "" {
			continue
		}
		wb.args = append(wb.args, string(scope.DivisionCode))
		clause := fmt.Sprintf("a.division_id IN (SELECT id FROM divisions WHERE code = $%d)", len(wb.args))
		if area := strings.TrimSpace(scope.AreaCode); area != "" {
			wb.args = append(wb.args, area)
			clause += fmt.Sprintf(` AND a.area_id IN (
				WITH RECURSIVE permitted_areas AS (
					SELECT id FROM plants_areas WHERE UPPER(code) = UPPER($%d)
					UNION SELECT child.id FROM plants_areas child JOIN permitted_areas parent ON child.parent_id = parent.id
				) SELECT id FROM permitted_areas
			)`, len(wb.args))
		}
		clauses = append(clauses, "("+clause+")")
	}
	if len(clauses) == 0 {
		wb.clauses = append(wb.clauses, "FALSE")
		return
	}
	wb.clauses = append(wb.clauses, "("+strings.Join(clauses, " OR ")+")")
}

// addWIBTimestampRange adds SARGable half-open UTC+07:00 (Asia/Jakarta, no DST) bounds
// mathematically equivalent to (col AT TIME ZONE 'Asia/Jakarta')::date >= from AND <= to.
func addWIBTimestampRange(wb *whereBuilder, col string, f DashboardFilter) {
	if f.DateFrom != "" {
		wb.add(col+" >= ($%d::date::timestamp AT TIME ZONE 'Asia/Jakarta')", f.DateFrom)
	}
	if f.DateTo != "" {
		wb.add(col+" < (($%d::date + INTERVAL '1 day')::timestamp AT TIME ZONE 'Asia/Jakarta')", f.DateTo)
	}
}

func fetchOverview(ctx context.Context, db *sql.DB, f DashboardFilter) (OverviewResponse, error) {
	resp := OverviewResponse{
		Module:             "module-1-dashboard-analytics",
		Owner:              "Rainer (Teknik Industri)",
		URSRef:             []string{"2.1", "2.2", "2.3"},
		AssetsByStatus:     []AssetStatusCount{},
		WorkOrdersByStatus: []WorkOrderStatusCount{},
	}

	hasAssetAttrFilter := f.Area != "" || f.Line != "" || f.AssetCategory != "" || f.EnforceScope

	// 1. Assets grouped by status (prune unused joins when optional filters are empty)
	assetWB := &whereBuilder{}
	addAssetFilters(assetWB, f)
	assetJoins := ""
	if f.Division != "" {
		assetJoins += "\n\t\tJOIN divisions d ON d.id = a.division_id"
	}
	if f.Area != "" {
		assetJoins += "\n\t\tJOIN plants_areas pa ON pa.id = a.area_id"
	}
	assetQuery := `
		SELECT a.status, COUNT(a.id)
		FROM assets a` + assetJoins +
		assetWB.sql() + `
		GROUP BY a.status
		ORDER BY a.status`

	rows, err := db.QueryContext(ctx, assetQuery, assetWB.args...)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	totalAssets := 0
	for rows.Next() {
		var status string
		var cnt int
		if err := rows.Scan(&status, &cnt); err != nil {
			return resp, err
		}
		c := cnt
		totalAssets += cnt
		resp.AssetsByStatus = append(resp.AssetsByStatus, AssetStatusCount{
			Status: status,
			Count:  &c,
		})
	}
	if err := rows.Err(); err != nil {
		return resp, err
	}
	resp.Summary.TotalAssets = &totalAssets
	// Spare-part catalog entries share the asset register UI but are not asset
	// master rows. Report their count separately to avoid double-counting.
	if f.EnforceScope && (f.Division == "" || f.Division == "SPARE_PART") && f.Area == "" && f.Line == "" && f.AssetCategory == "" && f.WOType == "" && f.WOStatus == "" && f.Shift == "" {
		for _, scope := range f.Scopes {
			if scope.DivisionCode == "SPARE_PART" && strings.TrimSpace(scope.AreaCode) == "" {
				var count int
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM spare_parts").Scan(&count); err != nil {
					return resp, err
				}
				resp.Summary.SparePartReferenceCount = &count
				break
			}
		}
	}

	// 2. Open breakdowns (OPEN / IN_PROGRESS) with SARGable WIB timestamp range & pruned joins
	brWB := &whereBuilder{}
	brWB.clauses = append(brWB.clauses, "br.status IN ('OPEN', 'IN_PROGRESS')")
	addAssetFilters(brWB, f)
	addWIBTimestampRange(brWB, "br.occurred_at", f)
	if f.WOType != "" || f.WOStatus != "" || f.Shift != "" {
		conditions := []string{"wo.breakdown_report_id = br.id"}
		if f.WOType != "" {
			brWB.args = append(brWB.args, f.WOType)
			conditions = append(conditions, fmt.Sprintf("wo.wo_type = $%d", len(brWB.args)))
		}
		if f.WOStatus != "" {
			brWB.args = append(brWB.args, f.WOStatus)
			conditions = append(conditions, fmt.Sprintf("wo.status = $%d", len(brWB.args)))
		}
		if f.Shift != "" {
			brWB.args = append(brWB.args, f.Shift)
			conditions = append(conditions, fmt.Sprintf("wo.origin_shift = $%d", len(brWB.args)))
		}
		brWB.clauses = append(brWB.clauses, "EXISTS (SELECT 1 FROM work_orders wo WHERE "+strings.Join(conditions, " AND ")+")")
	}

	brJoins := ""
	if f.Division != "" || hasAssetAttrFilter {
		brJoins += "\n\t\tJOIN assets a ON a.id = br.asset_id"
	}
	if f.Division != "" {
		brJoins += "\n\t\tJOIN divisions d ON d.id = a.division_id"
	}
	if f.Area != "" {
		brJoins += "\n\t\tJOIN plants_areas pa ON pa.id = a.area_id"
	}
	brQuery := `
		SELECT COUNT(br.id)
		FROM breakdown_reports br` + brJoins + brWB.sql()

	var openBreakdowns int
	if err := db.QueryRowContext(ctx, brQuery, brWB.args...).Scan(&openBreakdowns); err != nil {
		return resp, err
	}
	resp.Summary.OpenBreakdowns = &openBreakdowns

	// 3. Work orders grouped by status (prune assets/divisions/areas joins when not filtered;
	// work_orders.division_id & asset_id are NOT NULL FKs so pruning preserves exact counts)
	woWB := &whereBuilder{}
	addAssetFilters(woWB, f)
	if f.DateFrom != "" {
		woWB.add("wo.operational_date >= $%d::date", f.DateFrom)
	}
	if f.DateTo != "" {
		woWB.add("wo.operational_date <= $%d::date", f.DateTo)
	}
	if f.WOType != "" {
		woWB.add("wo.wo_type = $%d", f.WOType)
	}
	if f.WOStatus != "" {
		woWB.add("wo.status = $%d", f.WOStatus)
	}
	if f.Shift != "" {
		woWB.add("wo.origin_shift = $%d", f.Shift)
	}

	woJoins := ""
	if hasAssetAttrFilter {
		woJoins += "\n\t\tJOIN assets a ON a.id = wo.asset_id"
	}
	if f.Division != "" {
		woJoins += "\n\t\tJOIN divisions d ON d.id = wo.division_id"
	}
	if f.Area != "" {
		woJoins += "\n\t\tJOIN plants_areas pa ON pa.id = a.area_id"
	}
	woQuery := `
		SELECT wo.status, COUNT(wo.id)
		FROM work_orders wo` + woJoins +
		woWB.sql() + `
		GROUP BY wo.status
		ORDER BY wo.status`

	woRows, err := db.QueryContext(ctx, woQuery, woWB.args...)
	if err != nil {
		return resp, err
	}
	defer woRows.Close()

	for woRows.Next() {
		var status string
		var cnt int
		if err := woRows.Scan(&status, &cnt); err != nil {
			return resp, err
		}
		c := cnt
		resp.WorkOrdersByStatus = append(resp.WorkOrdersByStatus, WorkOrderStatusCount{
			Status: status,
			Count:  &c,
		})
	}
	if err := woRows.Err(); err != nil {
		return resp, err
	}

	// OverdueWorkOrders and PMCompliancePct remain nil until Track 4 overdue rule
	// and Engineering Manager PM compliance formula are approved.
	return resp, nil
}

func fetchKPIDefinitions(ctx context.Context, db *sql.DB, f DashboardFilter) (KPIResponse, error) {
	resp := KPIResponse{
		URSRef:  []string{"2.4", "2.7"},
		Metrics: []KPIMetricItem{},
	}

	// Confirmed contract decision: definition_approved = (approved_by IS NOT NULL).
	// KPI values remain nil with DATA_UNAVAILABLE until Engineering Manager approves formulas.
	// Filter active definitions by effective_from/effective_to at reference date (to filter or WIB today).
	refExpr := "(NOW() AT TIME ZONE 'Asia/Jakarta')::date"
	var args []any
	if f.DateTo != "" {
		refExpr = "$1::date"
		args = append(args, f.DateTo)
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT ON (k.kpi_code)
			k.kpi_code,
			k.name,
			k.unit,
			k.target_value,
			k.warning_threshold,
			k.critical_threshold,
			k.version,
			to_char(k.effective_from, 'YYYY-MM-DD'),
			(k.approved_by IS NOT NULL) AS definition_approved,
			COALESCE(NULLIF(u.full_name, ''), k.approved_by::text) AS approved_by_label
		FROM kpi_definitions k
		LEFT JOIN users u ON u.id = k.approved_by
		WHERE k.effective_from <= %s
		  AND (k.effective_to IS NULL OR k.effective_to >= %s)
		ORDER BY k.kpi_code, k.effective_from DESC, k.version DESC`, refExpr, refExpr)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			code       string
			name       string
			unit       string
			target     float64
			warn       sql.NullFloat64
			crit       sql.NullFloat64
			version    int
			effFrom    string
			approved   bool
			approvedBy sql.NullString
		)
		if err := rows.Scan(
			&code, &name, &unit, &target, &warn, &crit, &version, &effFrom, &approved, &approvedBy,
		); err != nil {
			return resp, err
		}

		item := KPIMetricItem{
			Code:               code,
			Name:               strPtr(name),
			Value:              nil,
			Unit:               strPtr(unit),
			Status:             "DATA_UNAVAILABLE",
			TargetValue:        &target,
			Version:            &version,
			EffectiveFrom:      strPtr(effFrom),
			DefinitionApproved: approved,
		}
		if warn.Valid {
			v := warn.Float64
			item.WarningThreshold = &v
		}
		if crit.Valid {
			v := crit.Float64
			item.CriticalThreshold = &v
		}
		if approved && approvedBy.Valid {
			v := approvedBy.String
			item.ApprovedBy = &v
		}
		resp.Metrics = append(resp.Metrics, item)
	}
	return resp, rows.Err()
}

func fetchBreakdownDowntime(ctx context.Context, db *sql.DB, f DashboardFilter) (BreakdownDowntimeResponse, error) {
	resp := BreakdownDowntimeResponse{
		URSRef: []string{"2.4"},
		Items:  []BreakdownDowntimeItem{},
	}

	// Pre-aggregate work_orders per breakdown_report_id (1:1) to prevent 1:N JOIN fan-out
	// because work_orders.breakdown_report_id has no UNIQUE constraint in migration 003.
	// Note: br.status = 'CANCELLED' exclusion is intentionally deferred pending Track 4 / EM confirmation.
	wb := &whereBuilder{}
	woClauses := []string{"wo.breakdown_report_id IS NOT NULL"}
	hasWOFilter := false
	if f.WOType != "" {
		wb.args = append(wb.args, f.WOType)
		woClauses = append(woClauses, fmt.Sprintf("wo.wo_type = $%d", len(wb.args)))
		hasWOFilter = true
	}
	if f.WOStatus != "" {
		wb.args = append(wb.args, f.WOStatus)
		woClauses = append(woClauses, fmt.Sprintf("wo.status = $%d", len(wb.args)))
		hasWOFilter = true
	}
	if f.Shift != "" {
		wb.args = append(wb.args, f.Shift)
		woClauses = append(woClauses, fmt.Sprintf("wo.origin_shift = $%d", len(wb.args)))
		hasWOFilter = true
	}

	addAssetFilters(wb, f)
	// Incidents are counted by occurrence time. Downtime is measured only for
	// the portion of each interval inside the selected WIB period, including
	// intervals that began before the period.
	var occurrence, overlap []string
	clippedStart, clippedEnd := "br.downtime_started_at", "wo_agg.asset_ready_at"
	if f.DateFrom != "" {
		wb.args = append(wb.args, f.DateFrom)
		lower := fmt.Sprintf("($%d::date::timestamp AT TIME ZONE 'Asia/Jakarta')", len(wb.args))
		occurrence = append(occurrence, "br.occurred_at >= "+lower)
		overlap = append(overlap, "(wo_agg.asset_ready_at IS NULL OR wo_agg.asset_ready_at > "+lower+")")
		clippedStart = "GREATEST(br.downtime_started_at, " + lower + ")"
	}
	if f.DateTo != "" {
		wb.args = append(wb.args, f.DateTo)
		upper := fmt.Sprintf("(($%d::date + INTERVAL '1 day')::timestamp AT TIME ZONE 'Asia/Jakarta')", len(wb.args))
		occurrence = append(occurrence, "br.occurred_at < "+upper)
		overlap = append(overlap, "br.downtime_started_at < "+upper)
		clippedEnd = "LEAST(wo_agg.asset_ready_at, " + upper + ")"
	}
	incidentCount := "COUNT(DISTINCT br.id)"
	if len(occurrence) > 0 {
		incidentPredicate := strings.Join(occurrence, " AND ")
		incidentCount += " FILTER (WHERE " + incidentPredicate + ")"
		wb.clauses = append(wb.clauses, "(("+incidentPredicate+") OR (br.downtime_started_at IS NOT NULL AND "+strings.Join(overlap, " AND ")+"))")
	}

	woJoinType := "LEFT JOIN"
	if hasWOFilter {
		woJoinType = "JOIN"
	}

	areaJoin := ""
	if f.Area != "" {
		areaJoin = "\n\t\tJOIN plants_areas pa ON pa.id = a.area_id"
	}

	// Union the intervals for each asset and shift before measuring their duration.
	// Keep downtime unknown if any incident in the group has missing or reversed timestamps.
	query := `
		WITH grouped_downtime AS (
		SELECT
			a.id::text || ':' || COALESCE(wo_agg.origin_shift, 'UNASSIGNED') AS id,
			a.name,
			a.asset_code,
			d.code AS division_code,
			wo_agg.origin_shift,
			` + incidentCount + ` AS incident_count,
			CASE
				WHEN BOOL_AND(
					br.downtime_started_at IS NOT NULL
					AND wo_agg.asset_ready_at IS NOT NULL
					AND wo_agg.asset_ready_at >= br.downtime_started_at
				)
				THEN COALESCE(range_agg(CASE
					WHEN wo_agg.asset_ready_at >= br.downtime_started_at AND ` + clippedEnd + ` >= ` + clippedStart + `
					THEN tstzrange(` + clippedStart + `, ` + clippedEnd + `, '[)')
				END), '{}'::tstzmultirange)
			END AS downtime_ranges
		FROM breakdown_reports br
		JOIN assets a ON a.id = br.asset_id
		JOIN divisions d ON d.id = a.division_id` + areaJoin + `
		` + woJoinType + ` (
			SELECT
				wo.breakdown_report_id,
				CASE WHEN BOOL_AND(wo.asset_ready_at IS NOT NULL) THEN MAX(wo.asset_ready_at) ELSE NULL END AS asset_ready_at,
				CASE WHEN COUNT(DISTINCT wo.origin_shift) = 1 THEN MIN(wo.origin_shift) ELSE NULL END AS origin_shift
			FROM work_orders wo
			WHERE ` + strings.Join(woClauses, " AND ") + `
			GROUP BY wo.breakdown_report_id
		) wo_agg ON wo_agg.breakdown_report_id = br.id` +
		wb.sql() + `
		GROUP BY a.id, a.name, a.asset_code, d.code, wo_agg.origin_shift
		)
		SELECT id, name, asset_code, division_code, origin_shift, incident_count,
			CASE WHEN downtime_ranges IS NOT NULL THEN COALESCE((
				SELECT SUM(EXTRACT(EPOCH FROM (upper(span) - lower(span))) / 60.0)
				FROM unnest(downtime_ranges) AS spans(span)
			), 0) END AS downtime_minutes
		FROM grouped_downtime
		ORDER BY incident_count DESC, asset_code ASC, origin_shift ASC NULLS LAST`

	rows, err := db.QueryContext(ctx, query, wb.args...)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id        string
			label     string
			assetCode string
			division  string
			shift     sql.NullString
			incidents int
			downtime  sql.NullFloat64
		)
		if err := rows.Scan(&id, &label, &assetCode, &division, &shift, &incidents, &downtime); err != nil {
			return resp, err
		}
		inc := incidents
		item := BreakdownDowntimeItem{
			ID:            id,
			Label:         label,
			AssetCode:     strPtr(assetCode),
			Division:      strPtr(division),
			IncidentCount: &inc,
		}
		if shift.Valid {
			v := shift.String
			item.Shift = &v
		}
		if downtime.Valid {
			v := downtime.Float64
			item.DowntimeMinutes = &v
		}
		resp.Items = append(resp.Items, item)
	}
	return resp, rows.Err()
}

func fetchMaintenanceCosts(ctx context.Context, db *sql.DB, f DashboardFilter) (MaintenanceCostResponse, error) {
	resp := MaintenanceCostResponse{
		URSRef:  []string{"2.5", "2.9"},
		Summary: &MaintenanceCostSummary{},
		Items:   []MaintenanceCostItem{},
	}

	wb := &whereBuilder{}
	// A division-level budget cannot be safely presented for a restricted area
	// or other filter dimensions that the budget source does not carry.
	if f.Area != "" || f.Line != "" || f.AssetCategory != "" || f.WOType != "" || f.WOStatus != "" || f.Shift != "" {
		wb.clauses = append(wb.clauses, "FALSE")
	}
	if f.EnforceScope {
		var divisions []string
		for _, scope := range f.Scopes {
			if scope.DivisionCode != "" && strings.TrimSpace(scope.AreaCode) == "" {
				wb.args = append(wb.args, string(scope.DivisionCode))
				divisions = append(divisions, fmt.Sprintf("d.code = $%d", len(wb.args)))
			}
		}
		if len(divisions) == 0 {
			wb.clauses = append(wb.clauses, "FALSE")
		} else {
			wb.clauses = append(wb.clauses, "("+strings.Join(divisions, " OR ")+")")
		}
	}
	if f.Division != "" {
		wb.add("d.code = $%d", f.Division)
	}
	if f.DateFrom != "" {
		wb.add("make_date(mb.fiscal_year::int, mb.fiscal_month::int, 1) >= date_trunc('month', $%d::date)::date", f.DateFrom)
	}
	if f.DateTo != "" {
		wb.add("make_date(mb.fiscal_year::int, mb.fiscal_month::int, 1) <= date_trunc('month', $%d::date)::date", f.DateTo)
	}

	// Planned/unplanned/breakdown actual cost split remains nil until EM/Track 4 confirm cost semantics.
	query := `
		SELECT
			to_char(make_date(mb.fiscal_year::int, mb.fiscal_month::int, 1), 'YYYY-MM') AS period_label,
			d.code AS division,
			SUM(mb.budget_amount) AS budget_amount,
			MIN(mb.currency) AS currency
		FROM maintenance_budgets mb
		JOIN divisions d ON d.id = mb.division_id` +
		wb.sql() + `
		GROUP BY mb.fiscal_year, mb.fiscal_month, d.code
		ORDER BY mb.fiscal_year DESC, mb.fiscal_month DESC, d.code ASC`

	rows, err := db.QueryContext(ctx, query, wb.args...)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	var totalBudget float64
	var hasBudget bool
	var currency *string

	for rows.Next() {
		var (
			period string
			div    string
			budget float64
			curr   sql.NullString
		)
		if err := rows.Scan(&period, &div, &budget, &curr); err != nil {
			return resp, err
		}
		b := budget
		totalBudget += budget
		hasBudget = true
		if currency == nil && curr.Valid {
			v := curr.String
			currency = &v
		}
		resp.Items = append(resp.Items, MaintenanceCostItem{
			PeriodLabel:  period,
			Division:     strPtr(div),
			BudgetAmount: &b,
		})
	}
	if err := rows.Err(); err != nil {
		return resp, err
	}

	if hasBudget {
		resp.Summary.BudgetAmount = &totalBudget
		resp.Summary.Currency = currency
	}
	return resp, nil
}

func fetchSpareParts(ctx context.Context, db *sql.DB, f DashboardFilter) (SparePartAnalysisResponse, error) {
	resp := SparePartAnalysisResponse{
		URSRef: []string{"2.6"},
		Summary: &SparePartUsageSummary{
			DateBasis: "transacted_at",
		},
		MonthlyTrends: []SparePartTrendItem{},
		YearlyTrends:  []SparePartTrendItem{},
		Items:         []SparePartAnalysisItem{},
	}

	// Confirmed rule: Net Warehouse Issue = Total ISSUE Quantity - Total RETURN Quantity (schema 003 guarantees quantity > 0).
	// Both ISSUE and RETURN count regardless of reconciled (TRUE/FALSE); date basis is transacted_at (WIB).
	// Cross-period RETURN stays in its actual transaction period. Do not infer actual consumption or room stock.
	// spare_parts has no division_id column; division/date filters apply to usage transactions only.
	// Optimization: work_orders & divisions joins are pruned when Division == "" because
	// wo_material_transactions.work_order_id and work_orders.division_id are NOT NULL FKs.
	txWB := &whereBuilder{}
	txWB.clauses = append(txWB.clauses, "mt.tx_type IN ('ISSUE', 'RETURN')")
	txJoins := ""
	needsAsset := f.EnforceScope || f.Area != "" || f.Line != "" || f.AssetCategory != ""
	needsWO := needsAsset || f.Division != "" || f.WOType != "" || f.WOStatus != "" || f.Shift != ""
	if needsWO {
		txJoins += "\n\t\t\tJOIN work_orders wo ON wo.id = mt.work_order_id"
	}
	if needsAsset {
		txJoins += "\n\t\t\tJOIN assets a ON a.id = wo.asset_id"
	}
	if f.Division != "" {
		txJoins += "\n\t\t\tJOIN divisions d ON d.id = wo.division_id"
	}
	if f.Area != "" {
		txJoins += "\n\t\t\tJOIN plants_areas pa ON pa.id = a.area_id"
	}
	addAssetFilters(txWB, f)
	if f.WOType != "" {
		txWB.add("wo.wo_type = $%d", f.WOType)
	}
	if f.WOStatus != "" {
		txWB.add("wo.status = $%d", f.WOStatus)
	}
	if f.Shift != "" {
		txWB.add("wo.origin_shift = $%d", f.Shift)
	}
	addWIBTimestampRange(txWB, "mt.transacted_at", f)
	// The inventory master has no area ownership. Until an approved mapping
	// exists, only a division-wide Spare Part scope may see its stock snapshot.
	canViewInventory := !f.EnforceScope
	for _, scope := range f.Scopes {
		if scope.DivisionCode == "SPARE_PART" && strings.TrimSpace(scope.AreaCode) == "" {
			canViewInventory = true
		}
	}
	// The inventory snapshot cannot be allocated to a filtered period, asset,
	// division, or work order with the available data model.
	if f.DateFrom != "" || f.DateTo != "" || f.Division != "" || f.Area != "" || f.Line != "" || f.AssetCategory != "" || f.WOType != "" || f.WOStatus != "" || f.Shift != "" {
		canViewInventory = false
	}
	stockExpr, reorderExpr, syncedExpr := "NULL::numeric", "NULL::numeric", "NULL::timestamptz"
	itemJoin := "JOIN"
	if canViewInventory {
		stockExpr = "CASE WHEN sp.inventory_synced_at IS NOT NULL THEN sp.available_stock END"
		reorderExpr = "CASE WHEN sp.inventory_synced_at IS NOT NULL THEN sp.reorder_point END"
		syncedExpr = "sp.inventory_synced_at"
		itemJoin = "LEFT JOIN"
	}

	// 1. Per-item breakdown (TheoreticalQty, MovementCategory, and StockoutRisk remain nil until rules are confirmed).
	query := `
		SELECT
			sp.part_code,
			sp.description,
			sp.unit,
			` + stockExpr + ` AS available_stock,
			` + reorderExpr + ` AS reorder_point,
			` + syncedExpr + ` AS inventory_synced_at,
			tx.net_warehouse_issue_qty
		FROM spare_parts sp
		` + itemJoin + ` (
			SELECT
				mt.spare_part_id,
				SUM(
					CASE
						WHEN mt.tx_type = 'ISSUE' THEN mt.quantity
						WHEN mt.tx_type = 'RETURN' THEN -mt.quantity
						ELSE 0
					END
				) AS net_warehouse_issue_qty
			FROM wo_material_transactions mt` + txJoins +
		txWB.sql() + `
			GROUP BY mt.spare_part_id
		) tx ON tx.spare_part_id = sp.id
		ORDER BY sp.part_code ASC`

	rows, err := db.QueryContext(ctx, query, txWB.args...)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			code     string
			name     string
			unit     string
			stock    sql.NullFloat64
			reorder  sql.NullFloat64
			synced   sql.NullTime
			netIssue sql.NullFloat64
		)
		if err := rows.Scan(&code, &name, &unit, &stock, &reorder, &synced, &netIssue); err != nil {
			return resp, err
		}
		item := SparePartAnalysisItem{
			PartCode: code,
			PartName: name,
			Unit:     strPtr(unit),
		}
		if stock.Valid {
			v := stock.Float64
			item.CurrentStock = &v
		}
		if synced.Valid {
			v := synced.Time
			item.InventorySyncedAt = &v
		}
		if reorder.Valid {
			v := reorder.Float64
			item.ReorderPoint = &v
		}
		if netIssue.Valid {
			v := netIssue.Float64
			item.NetWarehouseIssueQty = &v
		}
		resp.Items = append(resp.Items, item)
	}
	if err := rows.Err(); err != nil {
		return resp, err
	}

	// 2. Monthly trends (grouped by native date_trunc timestamp bucket, formatted once per month to YYYY-MM)
	// and derived yearly trends (YYYY) + total Net Warehouse Issue.
	trendQuery := `
		SELECT
			to_char(month_bucket, 'YYYY-MM') AS period_label,
			net_warehouse_issue,
			unit
		FROM (
			SELECT
				date_trunc('month', mt.transacted_at AT TIME ZONE 'Asia/Jakarta') AS month_bucket,
				UPPER(TRIM(part_for_unit.unit)) AS unit,
				SUM(
					CASE
						WHEN mt.tx_type = 'ISSUE' THEN mt.quantity
						WHEN mt.tx_type = 'RETURN' THEN -mt.quantity
						ELSE 0
					END
				) AS net_warehouse_issue
			FROM wo_material_transactions mt
			JOIN spare_parts part_for_unit ON part_for_unit.id = mt.spare_part_id` + txJoins +
		txWB.sql() + `
			GROUP BY month_bucket, UPPER(TRIM(part_for_unit.unit))
		) monthly
		ORDER BY month_bucket DESC, unit ASC`

	trendRows, err := db.QueryContext(ctx, trendQuery, txWB.args...)
	if err != nil {
		return resp, err
	}
	defer trendRows.Close()

	var totalNetIssue float64
	units := map[string]bool{}
	yearlyOrder := []string{}
	yearlySums := map[string]float64{}
	yearlyUnits := map[string]string{}
	yearlyLabels := map[string]string{}

	for trendRows.Next() {
		var period string
		var netVal float64
		var unit string
		if err := trendRows.Scan(&period, &netVal, &unit); err != nil {
			return resp, err
		}
		v := netVal
		units[unit] = true
		totalNetIssue += netVal
		monthly := SparePartTrendItem{PeriodLabel: period}
		if unit != "" {
			monthly.NetWarehouseIssue = &v
			monthly.Unit = strPtr(unit)
		}
		resp.MonthlyTrends = append(resp.MonthlyTrends, monthly)
		if len(period) >= 4 {
			yr := period[:4]
			key := yr + "\x00" + unit
			if _, exists := yearlySums[key]; !exists {
				yearlyOrder = append(yearlyOrder, key)
				yearlyLabels[key] = yr
				yearlyUnits[key] = unit
			}
			yearlySums[key] += netVal
		}
	}
	if err := trendRows.Err(); err != nil {
		return resp, err
	}

	for _, key := range yearlyOrder {
		v := yearlySums[key]
		yearly := SparePartTrendItem{PeriodLabel: yearlyLabels[key]}
		if yearlyUnits[key] != "" {
			yearly.NetWarehouseIssue = &v
			yearly.Unit = strPtr(yearlyUnits[key])
		}
		resp.YearlyTrends = append(resp.YearlyTrends, yearly)
	}
	if len(units) == 1 && !units[""] {
		resp.Summary.TotalNetWarehouseIssue = &totalNetIssue
		for unit := range units {
			resp.Summary.Unit = strPtr(unit)
		}
	} else if len(units) > 0 {
		resp.Summary.QuantityNote = "Total tidak dijumlahkan karena satuan berbeda atau belum tersedia."
	}

	return resp, nil
}
