package maintenance

import (
	"context"
	"strings"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

// Service encapsulates Modul 3 business rules (URS 4.1–4.12) independent of HTTP transport.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Mode() string {
	return s.repo.Mode()
}

func resolveActorID(ctx context.Context, explicit, fallback string) string {
	if actor, ok := middleware.ActorFromContext(ctx); ok && strings.TrimSpace(actor.UserID) != "" {
		return strings.TrimSpace(actor.UserID)
	}
	if strings.TrimSpace(explicit) != "" {
		return strings.TrimSpace(explicit)
	}
	return fallback
}

func parseFlexibleTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.In(WIBLocation()), nil
		}
		if t, err := time.ParseInLocation(layout, raw, WIBLocation()); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errValidation("Format waktu tidak valid; gunakan format ISO-8601 / RFC3339.", nil)
}

func parseDateYYYYMMDD(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return "", errValidation("Format tanggal harus YYYY-MM-DD.", nil)
	}
	return raw, nil
}

// requireMaintenanceAsset resolves the registered asset before creating new work.
func (s *Service) requireMaintenanceAsset(ctx context.Context, assetID string) (*AssetRef, error) {
	ref, err := s.repo.LookupAsset(ctx, assetID)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, errNotFound("ASSET_NOT_FOUND", "Aset tidak ditemukan pada daftar aset.")
	}
	if actor, ok := middleware.ActorFromContext(ctx); ok && !canAccessAsset(actor, ref, false) {
		recorder := middleware.AuditRecorderFromContext(ctx)
		if recorder == nil {
			recorder = middleware.DefaultAuditRecorder()
		}
		if recorder != nil {
			_ = recorder.RecordAudit(ctx, middleware.AuditEntry{
				ActorID: actor.UserID, ActorName: actor.FullName, ActorRole: string(actor.Role),
				Action: "ACCESS_DENIED", EntityType: "ASSET", EntityID: ref.ID,
				ReferenceNo: "ASSET_SCOPE_MISMATCH", Reason: "Aset berada di luar cakupan divisi atau area pengguna.",
			})
		}
		return nil, &DomainError{HTTPStatus: 403, Code: "FORBIDDEN", Message: "Aset berada di luar cakupan divisi atau area Anda."}
	}
	if ref.Status == domain.AssetDeactivated {
		return nil, errConflict("ASSET_DEACTIVATED", "Aset nonaktif tidak dapat digunakan untuk pekerjaan baru.", map[string]string{"asset_id": "Pilih aset yang belum dinonaktifkan."})
	}
	return ref, nil
}

// filterByAssetScope prevents list responses from exposing other areas.
// Cache each asset lookup because many records can reference the same asset.
func filterByAssetScope[T any](ctx context.Context, repo Repository, items []T, assetID func(T) string) ([]T, error) {
	actor, authenticated := middleware.ActorFromContext(ctx)
	if !authenticated {
		return items, nil
	}
	allowed := make(map[string]bool)
	checked := make(map[string]bool)
	visible := make([]T, 0, len(items))
	for _, item := range items {
		id := assetID(item)
		if !checked[id] {
			asset, err := repo.LookupAsset(ctx, id)
			if err != nil {
				return nil, err
			}
			allowed[id] = asset != nil && canAccessAsset(actor, asset, false)
			checked[id] = true
		}
		if allowed[id] {
			visible = append(visible, item)
		}
	}
	return visible, nil
}

// --- URS 4.1: Breakdown Reporting & K3 Escalation ---

func (s *Service) ListBreakdowns(ctx context.Context, f BreakdownFilter) ([]BreakdownReport, error) {
	items, err := s.repo.ListBreakdowns(ctx, f)
	if err != nil {
		return nil, err
	}
	return filterByAssetScope(ctx, s.repo, items, func(item BreakdownReport) string { return item.AssetID })
}

func (s *Service) CreateBreakdown(ctx context.Context, req CreateBreakdownRequest) (BreakdownReport, error) {
	fields := make(map[string]string)
	assetID := strings.TrimSpace(req.AssetID)
	if assetID == "" {
		fields["asset_id"] = "Asset wajib dipilih."
	}
	symptom := strings.TrimSpace(req.Symptom)
	if symptom == "" {
		fields["symptom"] = "Gejala kerusakan (symptom) wajib diisi."
	}
	opCond := OperatingCondition(strings.ToUpper(strings.TrimSpace(req.OperatingCondition)))
	if !isValidOperatingCondition(opCond) {
		fields["operating_condition"] = "Harus salah satu dari: STOPPED, LIMITED_OPERATION, STILL_RUNNING."
	}
	priority := domain.Priority(strings.ToUpper(strings.TrimSpace(req.Priority)))
	if !isValidPriority(priority) {
		fields["priority"] = "Harus salah satu dari: EMERGENCY, HIGH, MEDIUM, LOW."
	}
	if len(fields) > 0 {
		return BreakdownReport{}, errValidation("Data pelaporan breakdown tidak valid (URS 4.1).", fields)
	}

	recordedAt := nowWIBTime()
	occurredAt := recordedAt
	if strings.TrimSpace(req.OccurredAt) != "" {
		parsed, err := parseFlexibleTime(req.OccurredAt)
		if err != nil {
			return BreakdownReport{}, errValidation("Format occurred_at tidak valid.", map[string]string{"occurred_at": "Gunakan format RFC3339."})
		}
		occurredAt = parsed
	}

	var downtimeStarted *time.Time
	if strings.TrimSpace(req.DowntimeStartedAt) != "" {
		parsed, err := parseFlexibleTime(req.DowntimeStartedAt)
		if err != nil {
			return BreakdownReport{}, errValidation("Format downtime_started_at tidak valid.", map[string]string{"downtime_started_at": "Gunakan format RFC3339."})
		}
		downtimeStarted = &parsed
	} else if opCond == OperatingStopped {
		dt := occurredAt
		downtimeStarted = &dt
	}

	ref, err := s.requireMaintenanceAsset(ctx, assetID)
	if err != nil {
		return BreakdownReport{}, err
	}
	assetID, assetCode, assetName := ref.ID, ref.AssetCode, ref.Name

	reportNo, err := s.repo.NextBreakdownNo(ctx, recordedAt.Year())
	if err != nil {
		return BreakdownReport{}, err
	}

	// Safety hazards always receive the emergency priority in the maintenance flow.
	var k3EscalatedAt *time.Time
	if req.IsSafetyHazard {
		priority = domain.PriorityEmergency
		t := recordedAt
		k3EscalatedAt = &t
	}

	bd := BreakdownReport{
		ID:                 newUUID(),
		ReportNo:           reportNo,
		AssetID:            assetID,
		AssetCode:          assetCode,
		AssetName:          assetName,
		WorkRequestRef:     strings.TrimSpace(req.WorkRequestRef),
		Symptom:            symptom,
		ProblemCategory:    strings.TrimSpace(req.ProblemCategory),
		OperatingCondition: opCond,
		ImpactDescription:  strings.TrimSpace(req.ImpactDescription),
		Priority:           priority,
		IsSafetyHazard:     req.IsSafetyHazard,
		K3EscalatedAt:      k3EscalatedAt,
		ReportedBy:         resolveActorID(ctx, req.ReportedBy, pilotUserTech1),
		OccurredAt:         occurredAt,
		RecordedAt:         recordedAt,
		DowntimeStartedAt:  downtimeStarted,
		Status:             BreakdownOpen,
	}
	return s.repo.CreateBreakdown(ctx, bd)
}

// --- URS 4.2, 4.3, 4.8–4.12: Work Orders ---

func (s *Service) ListWorkOrders(ctx context.Context, f WorkOrderFilter) ([]WorkOrder, map[domain.WorkOrderStatus]int, error) {
	items, summary, err := s.repo.ListWorkOrders(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	if _, authenticated := middleware.ActorFromContext(ctx); !authenticated {
		return items, summary, nil
	}
	items, err = filterByAssetScope(ctx, s.repo, items, func(item WorkOrder) string { return item.AssetID })
	if err != nil {
		return nil, nil, err
	}
	all := items
	if f != (WorkOrderFilter{}) {
		all, _, err = s.repo.ListWorkOrders(ctx, WorkOrderFilter{})
		if err != nil {
			return nil, nil, err
		}
		all, err = filterByAssetScope(ctx, s.repo, all, func(item WorkOrder) string { return item.AssetID })
		if err != nil {
			return nil, nil, err
		}
	}
	summary = make(map[domain.WorkOrderStatus]int)
	for _, wo := range all {
		summary[wo.Status]++
	}
	return items, summary, nil
}

func (s *Service) GetWorkOrderDetail(ctx context.Context, id string) (*WorkOrderDetail, error) {
	detail, err := s.repo.GetWorkOrderDetail(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	return detail, nil
}

func (s *Service) CreateWorkOrder(ctx context.Context, req CreateWorkOrderRequest) (WorkOrder, error) {
	fields := make(map[string]string)
	woType := WorkOrderType(strings.ToUpper(strings.TrimSpace(req.WOType)))
	if !isValidWOType(woType) {
		fields["wo_type"] = "Harus salah satu dari: BREAKDOWN, PREVENTIVE, INSPECTION, CORRECTIVE."
	}
	assetID := strings.TrimSpace(req.AssetID)
	if assetID == "" {
		fields["asset_id"] = "Asset wajib diisi."
	}
	priority := domain.PriorityMedium
	if strings.TrimSpace(req.Priority) != "" {
		priority = domain.Priority(strings.ToUpper(strings.TrimSpace(req.Priority)))
		if !isValidPriority(priority) {
			fields["priority"] = "Harus salah satu dari: EMERGENCY, HIGH, MEDIUM, LOW."
		}
	}
	var downtimeType *DowntimeType
	if strings.TrimSpace(req.DowntimeType) != "" {
		dt := DowntimeType(strings.ToUpper(strings.TrimSpace(req.DowntimeType)))
		if !isValidDowntimeType(dt) {
			fields["downtime_type"] = "Harus PLANNED atau UNPLANNED."
		} else {
			downtimeType = &dt
		}
	} else {
		if woType == WOTypePreventive || woType == WOTypeInspection {
			dt := DowntimePlanned
			downtimeType = &dt
		} else {
			dt := DowntimeUnplanned
			downtimeType = &dt
		}
	}

	var etaAt *time.Time
	if strings.TrimSpace(req.PredictedCompletionAt) != "" {
		t, err := parseFlexibleTime(req.PredictedCompletionAt)
		if err != nil {
			fields["predicted_completion_at"] = "Format waktu tidak valid (RFC3339)."
		} else {
			etaAt = &t
		}
	}
	var occAt *time.Time
	if strings.TrimSpace(req.OccurredAt) != "" {
		t, err := parseFlexibleTime(req.OccurredAt)
		if err != nil {
			fields["occurred_at"] = "Format waktu tidak valid (RFC3339)."
		} else {
			occAt = &t
		}
	}
	if len(fields) > 0 {
		return WorkOrder{}, errValidation("Data pembuatan Work Order tidak valid (URS 4.2).", fields)
	}

	ref, err := s.requireMaintenanceAsset(ctx, assetID)
	if err != nil {
		return WorkOrder{}, err
	}
	assetID, assetCode, assetName := ref.ID, ref.AssetCode, ref.Name
	divisionID := strings.TrimSpace(req.DivisionID)
	divisionCode := ref.DivisionCode
	if divisionID != "" && !strings.EqualFold(divisionID, ref.DivisionID) {
		return WorkOrder{}, errValidation("Divisi Work Order harus sesuai dengan aset.", map[string]string{"division_id": "Pilih divisi aset yang sama."})
	}
	divisionID = ref.DivisionID

	if req.BreakdownReportID != nil && strings.TrimSpace(*req.BreakdownReportID) != "" {
		if woType != WOTypeBreakdown {
			return WorkOrder{}, errValidation("Laporan breakdown hanya dapat ditautkan ke WO breakdown.", map[string]string{"breakdown_report_id": "Jenis WO harus BREAKDOWN."})
		}
		reports, err := s.repo.ListBreakdowns(ctx, BreakdownFilter{AssetID: assetID})
		if err != nil {
			return WorkOrder{}, err
		}
		found := false
		for _, report := range reports {
			if report.ID == *req.BreakdownReportID {
				found = true
				break
			}
		}
		if !found {
			return WorkOrder{}, errValidation("Laporan breakdown tidak sesuai dengan aset.", map[string]string{"breakdown_report_id": "Pilih laporan untuk aset yang sama."})
		}
	}
	if req.PMScheduleID != nil && strings.TrimSpace(*req.PMScheduleID) != "" {
		if woType != WOTypePreventive {
			return WorkOrder{}, errValidation("Jadwal PM hanya dapat ditautkan ke WO preventif.", map[string]string{"pm_schedule_id": "Jenis WO harus PREVENTIVE."})
		}
		schedule, err := s.repo.GetPMSchedule(ctx, *req.PMScheduleID)
		if err != nil {
			return WorkOrder{}, err
		}
		if schedule == nil || schedule.AssetID != assetID {
			return WorkOrder{}, errValidation("Jadwal PM tidak sesuai dengan aset.", map[string]string{"pm_schedule_id": "Pilih jadwal untuk aset yang sama."})
		}
	}
	if req.InspectionTemplateID != nil && strings.TrimSpace(*req.InspectionTemplateID) != "" {
		if woType != WOTypeInspection {
			return WorkOrder{}, errValidation("Template inspeksi hanya dapat ditautkan ke WO inspeksi.", map[string]string{"inspection_template_id": "Jenis WO harus INSPECTION."})
		}
		template, err := s.repo.GetInspectionTemplate(ctx, *req.InspectionTemplateID)
		if err != nil {
			return WorkOrder{}, err
		}
		if template == nil || (template.AssetID != nil && *template.AssetID != "" && *template.AssetID != assetID) || (template.AssetType != "" && !strings.EqualFold(template.AssetType, ref.AssetType)) {
			return WorkOrder{}, errValidation("Template inspeksi tidak sesuai dengan aset.", map[string]string{"inspection_template_id": "Pilih template untuk aset atau jenis aset yang sama."})
		}
	}

	now := nowWIBTime()
	woNumber, err := s.repo.NextWONumber(ctx, now.Year())
	if err != nil {
		return WorkOrder{}, err
	}

	creator := resolveActorID(ctx, req.CreatedBy, pilotUserSpv)
	var assignedBy *string
	if req.AssignedTo != nil && strings.TrimSpace(*req.AssignedTo) != "" {
		assignedBy = ptrStr(creator)
	}

	wo := WorkOrder{
		ID:                    newUUID(),
		WONumber:              woNumber,
		WOType:                woType,
		AssetID:               assetID,
		AssetCode:             assetCode,
		AssetName:             assetName,
		DivisionID:            divisionID,
		DivisionCode:          divisionCode,
		BreakdownReportID:     req.BreakdownReportID,
		PMScheduleID:          req.PMScheduleID,
		InspectionTemplateID:  req.InspectionTemplateID,
		ParentFindingRef:      req.ParentFindingRef,
		ExternalWORef:         strings.TrimSpace(req.ExternalWORef),
		Status:                domain.WOOpen,
		VerificationStatus:    VerificationNotSubmitted,
		Priority:              priority,
		AssignedTo:            req.AssignedTo,
		AssignedBy:            assignedBy,
		PredictedCompletionAt: etaAt,
		Diagnosis:             strings.TrimSpace(req.Diagnosis),
		ChecklistResults:      []ChecklistItem{},
		InspectionReadings:    []EvaluatedReading{},
		OccurredAt:            occAt,
		DowntimeType:          downtimeType,
		ManualLogRef:          strings.TrimSpace(req.ManualLogRef),
		OperationalDate:       now.Format("2006-01-02"),
		OriginShift:           strings.TrimSpace(req.OriginShift),
		Version:               1,
		CreatedBy:             creator,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	return s.repo.CreateWorkOrder(ctx, wo)
}

func (s *Service) UpdateWorkOrderETA(ctx context.Context, woID string, req UpdateETARequest) (WorkOrder, WOETAHistory, error) {
	fields := make(map[string]string)
	etaRaw := strings.TrimSpace(req.NewETA)
	if etaRaw == "" {
		etaRaw = strings.TrimSpace(req.PredictedCompletionAt)
	}
	if etaRaw == "" {
		fields["new_eta"] = "Prediksi waktu selesai baru (new_eta) wajib diisi."
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		fields["reason"] = "Alasan perubahan ETA wajib diisi (URS 4.2c)."
	}
	if len(fields) > 0 {
		return WorkOrder{}, WOETAHistory{}, errValidation("Data pembaruan ETA tidak valid.", fields)
	}

	newETA, err := parseFlexibleTime(etaRaw)
	if err != nil {
		return WorkOrder{}, WOETAHistory{}, errValidation("Format new_eta tidak valid.", map[string]string{"new_eta": "Gunakan format RFC3339."})
	}

	entry := WOETAHistory{
		ID:          newUUID(),
		WorkOrderID: woID,
		NewETA:      newETA,
		Reason:      reason,
		UpdatedBy:   resolveActorID(ctx, req.UpdatedBy, pilotUserSpv),
		UpdatedAt:   nowWIBTime(),
	}
	return s.repo.UpdateWorkOrderETA(ctx, woID, entry)
}

func (s *Service) UpdateWorkOrderExecution(ctx context.Context, woID string, req UpdateExecutionRequest) (WorkOrder, error) {
	if req.Version <= 0 {
		return WorkOrder{}, errValidation("Field version wajib diisi (> 0) untuk optimistic locking.", map[string]string{"version": "Wajib berupa integer > 0."})
	}

	existing, err := s.repo.GetWorkOrder(ctx, woID)
	if err != nil {
		return WorkOrder{}, err
	}
	if existing == nil {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}

	if existing.Status == domain.WOClosed || existing.Status == domain.WOCancelled || existing.Status == domain.WOPendingVerification {
		return WorkOrder{}, errConflict(
			"INVALID_STATE_TRANSITION",
			"Eksekusi tidak dapat diperbarui pada Work Order berstatus "+string(existing.Status)+".",
			map[string]string{"current_status": string(existing.Status)},
		)
	}

	fields := make(map[string]string)
	updated := *existing
	now := nowWIBTime()

	if strings.TrimSpace(req.Status) != "" {
		target := domain.WorkOrderStatus(strings.ToUpper(strings.TrimSpace(req.Status)))
		if !isValidWOStatus(target) {
			fields["status"] = "Status Work Order tidak valid."
		} else if target == domain.WOClosed || target == domain.WOPendingVerification {
			return WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", "Gunakan endpoint /submit atau /close untuk transisi ke "+string(target)+".", nil)
		} else {
			if err := ValidateTransition(existing.Status, target); err != nil {
				return WorkOrder{}, err
			}
			updated.Status = target
		}
	} else if existing.Status == domain.WOOpen || existing.Status == domain.WORework {
		updated.Status = domain.WOInProgress
	}

	if updated.Status == domain.WOInProgress && updated.WorkStartedAt == nil {
		updated.WorkStartedAt = ptrTime(now)
	}

	if req.WaitingMinutes != nil {
		if *req.WaitingMinutes < 0 {
			fields["waiting_minutes"] = "Tidak boleh negatif."
		} else {
			updated.WaitingMinutes = *req.WaitingMinutes
		}
	}
	if req.ActiveRepairMinutes != nil {
		if *req.ActiveRepairMinutes < 0 {
			fields["active_repair_minutes"] = "Tidak boleh negatif."
		} else {
			updated.ActiveRepairMinutes = *req.ActiveRepairMinutes
		}
	}
	if req.LaborCost != nil {
		if *req.LaborCost < 0 {
			fields["labor_cost"] = "Tidak boleh negatif."
		} else {
			updated.LaborCost = *req.LaborCost
		}
	}
	if req.ContractorCost != nil {
		if *req.ContractorCost < 0 {
			fields["contractor_cost"] = "Tidak boleh negatif."
		} else {
			updated.ContractorCost = *req.ContractorCost
		}
	}
	if req.OtherCost != nil {
		if *req.OtherCost < 0 {
			fields["other_cost"] = "Tidak boleh negatif."
		} else {
			updated.OtherCost = *req.OtherCost
		}
	}
	if req.WorkResult != nil && strings.TrimSpace(*req.WorkResult) != "" {
		wr := WorkResult(strings.ToUpper(strings.TrimSpace(*req.WorkResult)))
		if !isValidWorkResult(wr) {
			fields["work_result"] = "Harus COMPLETED, PARTIALLY_COMPLETED, atau NEEDS_FOLLOW_UP."
		} else {
			updated.WorkResult = &wr
		}
	}
	if req.DowntimeType != nil && strings.TrimSpace(*req.DowntimeType) != "" {
		dt := DowntimeType(strings.ToUpper(strings.TrimSpace(*req.DowntimeType)))
		if !isValidDowntimeType(dt) {
			fields["downtime_type"] = "Harus PLANNED atau UNPLANNED."
		} else {
			updated.DowntimeType = &dt
		}
	}
	if req.AssetReadyAt != nil && strings.TrimSpace(*req.AssetReadyAt) != "" {
		t, err := parseFlexibleTime(*req.AssetReadyAt)
		if err != nil {
			fields["asset_ready_at"] = "Format waktu tidak valid (RFC3339)."
		} else {
			updated.AssetReadyAt = &t
		}
	}
	if len(fields) > 0 {
		return WorkOrder{}, errValidation("Data eksekusi Work Order tidak valid (URS 4.3).", fields)
	}

	if req.Diagnosis != nil {
		updated.Diagnosis = strings.TrimSpace(*req.Diagnosis)
	}
	if req.FailureCategory != nil {
		updated.FailureCategory = strings.TrimSpace(*req.FailureCategory)
	}
	if req.RootCause != nil {
		updated.RootCause = strings.TrimSpace(*req.RootCause)
	}
	if req.ActionTaken != nil {
		updated.ActionTaken = strings.TrimSpace(*req.ActionTaken)
	}
	if req.ChecklistResults != nil {
		updated.ChecklistResults = req.ChecklistResults
	}
	updated.UpdatedAt = now

	return s.repo.UpdateWorkOrderExecution(ctx, woID, req.Version, updated)
}

func (s *Service) CreateShiftLog(ctx context.Context, woID string, req CreateShiftLogRequest) (WOShiftLog, error) {
	fields := make(map[string]string)
	shiftCode := strings.TrimSpace(req.ShiftCode)
	if shiftCode == "" {
		fields["shift_code"] = "Kode shift wajib diisi (misal: SHIFT_1, SHIFT_2, SHIFT_3)."
	}
	performedBy := strings.TrimSpace(req.PerformedBy)
	if performedBy == "" {
		fields["performed_by"] = "Pelaksana pekerjaan (performed_by) wajib diisi (ALCOA 1.1)."
	}
	actionSummary := strings.TrimSpace(req.ActionSummary)
	if actionSummary == "" {
		fields["action_summary"] = "Ringkasan pekerjaan shift wajib diisi."
	}

	now := nowWIBTime()
	opDate := now.Format("2006-01-02")
	if strings.TrimSpace(req.OperationalDate) != "" {
		d, err := parseDateYYYYMMDD(req.OperationalDate)
		if err != nil {
			fields["operational_date"] = "Format harus YYYY-MM-DD."
		} else {
			opDate = d
		}
	}

	startedAt := now
	if strings.TrimSpace(req.StartedAt) != "" {
		t, err := parseFlexibleTime(req.StartedAt)
		if err != nil {
			fields["started_at"] = "Format waktu mulai tidak valid (RFC3339)."
		} else {
			startedAt = t
		}
	}
	var endedAt *time.Time
	if strings.TrimSpace(req.EndedAt) != "" {
		t, err := parseFlexibleTime(req.EndedAt)
		if err != nil {
			fields["ended_at"] = "Format waktu selesai tidak valid (RFC3339)."
		} else if t.Before(startedAt) {
			fields["ended_at"] = "Waktu selesai tidak boleh lebih awal dari waktu mulai."
		} else {
			endedAt = &t
		}
	}

	if len(fields) > 0 {
		return WOShiftLog{}, errValidation("Data catatan serah-terima shift tidak valid (URS 4.10c).", fields)
	}

	// ALCOA 1.1: Preserve distinct recorded_by (the authenticated/inputting user) vs performed_by (field technician).
	recordedBy := resolveActorID(ctx, req.RecordedBy, pilotUserSpv)

	log := WOShiftLog{
		ID:               newUUID(),
		WorkOrderID:      woID,
		OperationalDate:  opDate,
		ShiftCode:        shiftCode,
		PerformedBy:      performedBy,
		RecordedBy:       recordedBy,
		ActionSummary:    actionSummary,
		Blockers:         strings.TrimSpace(req.Blockers),
		WaitingPartsNote: strings.TrimSpace(req.WaitingPartsNote),
		NextSteps:        strings.TrimSpace(req.NextSteps),
		StartedAt:        startedAt,
		EndedAt:          endedAt,
		RecordedAt:       now,
	}
	return s.repo.CreateShiftLog(ctx, log)
}

// --- URS 4.8 & 4.9: Spare Parts & Material Reconciliation ---

func (s *Service) ListSpareParts(ctx context.Context) ([]SparePart, error) {
	return s.repo.ListSpareParts(ctx)
}

func (s *Service) RequestMaterial(ctx context.Context, woID string, req MaterialRequestInput) (MaterialRequestResult, error) {
	fields := make(map[string]string)
	partKey := strings.TrimSpace(req.SparePartID)
	if partKey == "" {
		partKey = strings.TrimSpace(req.PartCode)
	}
	if partKey == "" {
		fields["spare_part_id"] = "spare_part_id atau part_code wajib diisi."
	}
	if req.Quantity <= 0 {
		fields["quantity"] = "Kuantitas permintaan harus > 0."
	}
	if len(fields) > 0 {
		return MaterialRequestResult{}, errValidation("Data permintaan spare part tidak valid (URS 4.8).", fields)
	}

	wo, err := s.repo.GetWorkOrder(ctx, woID)
	if err != nil {
		return MaterialRequestResult{}, err
	}
	if wo == nil {
		return MaterialRequestResult{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}

	part, err := s.repo.LookupSparePart(ctx, partKey)
	if err != nil {
		return MaterialRequestResult{}, err
	}
	if part == nil {
		return MaterialRequestResult{}, errNotFound("SPARE_PART_NOT_FOUND", "Spare part tidak ditemukan pada master persediaan.")
	}

	stockSufficient := part.AvailableStock >= req.Quantity
	transitionWaiting := !stockSufficient || (req.MarkWaitingPart != nil && *req.MarkWaitingPart)

	now := nowWIBTime()
	warehouseRef := strings.TrimSpace(req.WarehouseRef)
	if warehouseRef == "" {
		warehouseRef = part.WarehouseLoc
	}
	tx := WOMaterialTransaction{
		ID:                  newUUID(),
		WorkOrderID:         wo.ID,
		AssetID:             wo.AssetID,
		SparePartID:         part.ID,
		PartCode:            part.PartCode,
		PartDescription:     part.Description,
		Unit:                part.Unit,
		ExternalTxNo:        strings.TrimSpace(req.ExternalTxNo),
		TxType:              MaterialTxRequest,
		Quantity:            req.Quantity,
		UnitCostSnapshot:    part.UnitCost,
		LineCost:            req.Quantity * part.UnitCost,
		WarehouseRef:        warehouseRef,
		ComponentPositionID: req.ComponentPositionID,
		Reconciled:          false,
		TransactedBy:        resolveActorID(ctx, req.TransactedBy, pilotUserTech1),
		TransactedAt:        now,
	}

	savedTx, updatedWO, err := s.repo.RecordMaterialRequest(ctx, wo.ID, tx, transitionWaiting)
	if err != nil {
		return MaterialRequestResult{}, err
	}

	return MaterialRequestResult{
		Transaction:     savedTx,
		WorkOrder:       updatedWO,
		StockSufficient: stockSufficient,
		AvailableStock:  part.AvailableStock,
	}, nil
}

func (s *Service) ReconcileMaterial(ctx context.Context, woID string, req MaterialReconcileInput) (MaterialReconcileResult, error) {
	fields := make(map[string]string)
	partKey := strings.TrimSpace(req.SparePartID)
	if partKey == "" {
		partKey = strings.TrimSpace(req.PartCode)
	}
	if partKey == "" {
		fields["spare_part_id"] = "spare_part_id atau part_code wajib diisi."
	}
	txType := MaterialTxType(strings.ToUpper(strings.TrimSpace(req.TxType)))
	if txType != MaterialTxIssue && txType != MaterialTxReturn {
		fields["tx_type"] = "Rekonsiliasi hanya menerima tx_type ISSUE atau RETURN."
	}
	if req.Quantity <= 0 {
		fields["quantity"] = "Kuantitas harus > 0."
	}
	extNo := strings.TrimSpace(req.ExternalTxNo)
	if extNo == "" {
		fields["external_tx_no"] = "Nomor transaksi eksternal (external_tx_no) wajib diisi untuk mencegah duplikasi biaya (URS 4.9b)."
	}
	if req.UnitCostSnapshot != nil && *req.UnitCostSnapshot < 0 {
		fields["unit_cost_snapshot"] = "Biaya satuan tidak boleh negatif."
	}
	if len(fields) > 0 {
		return MaterialReconcileResult{}, errValidation("Data rekonsiliasi material tidak valid (URS 4.9).", fields)
	}

	wo, err := s.repo.GetWorkOrder(ctx, woID)
	if err != nil {
		return MaterialReconcileResult{}, err
	}
	if wo == nil {
		return MaterialReconcileResult{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}

	part, err := s.repo.LookupSparePart(ctx, partKey)
	if err != nil {
		return MaterialReconcileResult{}, err
	}
	if part == nil {
		return MaterialReconcileResult{}, errNotFound("SPARE_PART_NOT_FOUND", "Spare part tidak ditemukan pada master persediaan.")
	}

	unitCost := part.UnitCost
	if req.UnitCostSnapshot != nil {
		unitCost = *req.UnitCostSnapshot
	}
	warehouseRef := strings.TrimSpace(req.WarehouseRef)
	if warehouseRef == "" {
		warehouseRef = part.WarehouseLoc
	}
	resumeWO := req.ResumeWorkOrder != nil && *req.ResumeWorkOrder

	tx := WOMaterialTransaction{
		ID:                  newUUID(),
		WorkOrderID:         wo.ID,
		AssetID:             wo.AssetID,
		SparePartID:         part.ID,
		PartCode:            part.PartCode,
		PartDescription:     part.Description,
		Unit:                part.Unit,
		ExternalTxNo:        extNo,
		TxType:              txType,
		Quantity:            req.Quantity,
		UnitCostSnapshot:    unitCost,
		LineCost:            req.Quantity * unitCost,
		WarehouseRef:        warehouseRef,
		ComponentPositionID: req.ComponentPositionID,
		Reconciled:          true,
		TransactedBy:        resolveActorID(ctx, req.TransactedBy, pilotUserTech1),
		TransactedAt:        nowWIBTime(),
	}

	savedTx, updatedWO, totalCost, err := s.repo.RecordMaterialReconcile(ctx, wo.ID, tx, resumeWO)
	if err != nil {
		return MaterialReconcileResult{}, err
	}

	return MaterialReconcileResult{
		Transaction:       savedTx,
		WorkOrder:         updatedWO,
		TotalMaterialCost: totalCost,
	}, nil
}

// --- URS 4.11 & 4.12: Submit, Verify/Rework, Atomic Close ---

func (s *Service) SubmitWorkOrder(ctx context.Context, woID string, req SubmitWorkOrderRequest) (WorkOrder, error) {
	var wr *WorkResult
	if strings.TrimSpace(req.WorkResult) != "" {
		v := WorkResult(strings.ToUpper(strings.TrimSpace(req.WorkResult)))
		if !isValidWorkResult(v) {
			return WorkOrder{}, errValidation("work_result tidak valid.", map[string]string{"work_result": "Harus COMPLETED, PARTIALLY_COMPLETED, atau NEEDS_FOLLOW_UP."})
		}
		wr = &v
	}
	submittedBy := resolveActorID(ctx, req.SubmittedBy, pilotUserTech1)
	return s.repo.SubmitWorkOrder(ctx, woID, submittedBy, nowWIBTime(), wr)
}

func (s *Service) VerifyWorkOrder(ctx context.Context, woID string, req VerifyWorkOrderRequest) (WorkOrder, error) {
	var approve bool
	dec := strings.ToUpper(strings.TrimSpace(req.Decision))
	switch dec {
	case "APPROVE", "APPROVED":
		approve = true
	case "REWORK", "REJECT", "REJECTED":
		approve = false
	case "":
		if req.Approved == nil {
			return WorkOrder{}, errValidation("Keputusan verifikasi wajib diisi (decision: APPROVE atau REWORK).", map[string]string{"decision": "Gunakan APPROVE atau REWORK."})
		}
		approve = *req.Approved
	default:
		return WorkOrder{}, errValidation("Keputusan verifikasi tidak valid.", map[string]string{"decision": "Gunakan APPROVE atau REWORK."})
	}

	notes := strings.TrimSpace(req.VerifierNotes)
	if !approve && notes == "" {
		return WorkOrder{}, errValidation("Catatan verifikator (verifier_notes) wajib diisi saat mengembalikan WO ke REWORK (URS 4.11).", map[string]string{"verifier_notes": "Wajib diisi untuk keputusan REWORK."})
	}

	verifiedBy := resolveActorID(ctx, req.VerifiedBy, pilotUserSpv)
	return s.repo.VerifyWorkOrder(ctx, woID, approve, verifiedBy, nowWIBTime(), notes)
}

func (s *Service) CloseWorkOrder(ctx context.Context, woID string, req CloseWorkOrderRequest) (WorkOrder, error) {
	var wr *WorkResult
	if strings.TrimSpace(req.WorkResult) != "" {
		v := WorkResult(strings.ToUpper(strings.TrimSpace(req.WorkResult)))
		if !isValidWorkResult(v) {
			return WorkOrder{}, errValidation("work_result tidak valid.", map[string]string{"work_result": "Harus COMPLETED, PARTIALLY_COMPLETED, atau NEEDS_FOLLOW_UP."})
		}
		wr = &v
	}
	closedBy := resolveActorID(ctx, req.ClosedBy, pilotUserSpv)
	return s.repo.CloseWorkOrderAtomic(ctx, woID, closedBy, nowWIBTime(), wr)
}

// --- URS 4.4 & 4.5: Preventive Maintenance ---

func (s *Service) ListPMPlans(ctx context.Context, f PMPlanFilter) ([]PMPlan, error) {
	items, err := s.repo.ListPMPlans(ctx, f)
	if err != nil {
		return nil, err
	}
	return filterByAssetScope(ctx, s.repo, items, func(item PMPlan) string { return item.AssetID })
}

func (s *Service) CreatePMPlan(ctx context.Context, req CreatePMPlanRequest) (PMPlan, error) {
	fields := make(map[string]string)
	assetID := strings.TrimSpace(req.AssetID)
	if assetID == "" {
		fields["asset_id"] = "Asset wajib dipilih."
	}
	if req.PlanYear < 2020 || req.PlanYear > 2100 {
		fields["plan_year"] = "Tahun rencana PM harus antara 2020 dan 2100."
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		fields["title"] = "Judul rencana PM wajib diisi."
	}
	basis := PMScheduleBasis(strings.ToUpper(strings.TrimSpace(req.ScheduleBasis)))
	if !isValidPMBasis(basis) {
		fields["schedule_basis"] = "Harus CALENDAR atau OPERATING_HOURS."
	}
	if req.IntervalValue <= 0 {
		fields["interval_value"] = "Nilai interval harus > 0."
	}
	unit := PMIntervalUnit(strings.ToUpper(strings.TrimSpace(req.IntervalUnit)))
	if !isValidPMUnit(unit) {
		fields["interval_unit"] = "Harus DAYS, WEEKS, MONTHS, atau HOURS."
	}

	var initDate string
	if strings.TrimSpace(req.InitialPlannedDate) != "" {
		d, err := parseDateYYYYMMDD(req.InitialPlannedDate)
		if err != nil {
			fields["initial_planned_date"] = "Format harus YYYY-MM-DD."
		} else {
			initDate = d
		}
	}
	if len(fields) > 0 {
		return PMPlan{}, errValidation("Data rencana Preventive Maintenance tidak valid (URS 4.4).", fields)
	}

	ref, err := s.requireMaintenanceAsset(ctx, assetID)
	if err != nil {
		return PMPlan{}, err
	}
	assetID, assetCode, assetName := ref.ID, ref.AssetCode, ref.Name

	now := nowWIBTime()
	plan := PMPlan{
		ID:                 newUUID(),
		AssetID:            assetID,
		AssetCode:          assetCode,
		AssetName:          assetName,
		PlanYear:           req.PlanYear,
		Title:              title,
		ScheduleBasis:      basis,
		IntervalValue:      req.IntervalValue,
		IntervalUnit:       unit,
		WorkInstruction:    strings.TrimSpace(req.WorkInstruction),
		SafetyRequirements: strings.TrimSpace(req.SafetyRequirements),
		ChecklistTemplate:  req.ChecklistTemplate,
		StandardMaterials:  req.StandardMaterials,
		IsActive:           true,
		CreatedBy:          resolveActorID(ctx, req.CreatedBy, pilotUserSpv),
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	var initSched *PMSchedule
	if initDate != "" {
		initSched = &PMSchedule{
			ID:                  newUUID(),
			PMPlanID:            plan.ID,
			PMPlanTitle:         plan.Title,
			AssetID:             plan.AssetID,
			AssetCode:           plan.AssetCode,
			AssetName:           plan.AssetName,
			OriginalPlannedDate: initDate,
			PlannedDate:         initDate,
			Status:              PMScheduled,
			CreatedAt:           now,
		}
	}
	return s.repo.CreatePMPlan(ctx, plan, initSched)
}

func (s *Service) ListPMSchedules(ctx context.Context, f PMScheduleFilter) ([]PMSchedule, error) {
	items, err := s.repo.ListPMSchedules(ctx, f)
	if err != nil {
		return nil, err
	}
	return filterByAssetScope(ctx, s.repo, items, func(item PMSchedule) string { return item.AssetID })
}

func (s *Service) ReschedulePMSchedule(ctx context.Context, scheduleID string, req ReschedulePMRequest) (PMSchedule, error) {
	fields := make(map[string]string)
	rawDate := strings.TrimSpace(req.PlannedDate)
	if rawDate == "" {
		rawDate = strings.TrimSpace(req.NewPlannedDate)
	}
	var parsedDate string
	if rawDate == "" {
		fields["planned_date"] = "Tanggal jadwal baru (planned_date) wajib diisi."
	} else {
		d, err := parseDateYYYYMMDD(rawDate)
		if err != nil {
			fields["planned_date"] = "Format tanggal harus YYYY-MM-DD."
		} else {
			parsedDate = d
		}
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		fields["reason"] = "Alasan penjadwalan ulang (reason) wajib diisi (URS 4.4)."
	}
	if len(fields) > 0 {
		return PMSchedule{}, errValidation("Data penjadwalan ulang PM tidak valid.", fields)
	}
	by := resolveActorID(ctx, req.RescheduledBy, pilotUserSpv)
	return s.repo.ReschedulePMSchedule(ctx, scheduleID, parsedDate, reason, by, nowWIBTime())
}

func (s *Service) StartPMSchedule(ctx context.Context, scheduleID string, req StartPMRequest) (StartPMResult, error) {
	sched, err := s.repo.GetPMSchedule(ctx, scheduleID)
	if err != nil {
		return StartPMResult{}, err
	}
	if sched == nil {
		return StartPMResult{}, errNotFound("PM_SCHEDULE_NOT_FOUND", "Jadwal PM tidak ditemukan.")
	}

	priority := domain.PriorityMedium
	if strings.TrimSpace(req.Priority) != "" {
		p := domain.Priority(strings.ToUpper(strings.TrimSpace(req.Priority)))
		if !isValidPriority(p) {
			return StartPMResult{}, errValidation("Prioritas tidak valid.", map[string]string{"priority": "Gunakan EMERGENCY, HIGH, MEDIUM, atau LOW."})
		}
		priority = p
	}

	ref, err := s.requireMaintenanceAsset(ctx, sched.AssetID)
	if err != nil {
		return StartPMResult{}, err
	}
	divisionID, divisionCode := ref.DivisionID, ref.DivisionCode

	now := nowWIBTime()
	woNumber, err := s.repo.NextWONumber(ctx, now.Year())
	if err != nil {
		return StartPMResult{}, err
	}
	startedBy := resolveActorID(ctx, req.StartedBy, pilotUserSpv)
	planned := DowntimePlanned
	schedRef := sched.ID

	wo := WorkOrder{
		ID:                 newUUID(),
		WONumber:           woNumber,
		WOType:             WOTypePreventive,
		AssetID:            sched.AssetID,
		AssetCode:          sched.AssetCode,
		AssetName:          sched.AssetName,
		DivisionID:         divisionID,
		DivisionCode:       divisionCode,
		PMScheduleID:       &schedRef,
		Status:             domain.WOInProgress,
		VerificationStatus: VerificationNotSubmitted,
		Priority:           priority,
		AssignedTo:         req.AssignedTo,
		AssignedBy:         ptrStr(startedBy),
		ChecklistResults:   []ChecklistItem{},
		InspectionReadings: []EvaluatedReading{},
		WorkStartedAt:      ptrTime(now),
		DowntimeType:       &planned,
		OperationalDate:    now.Format("2006-01-02"),
		Version:            1,
		CreatedBy:          startedBy,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	updatedSched, createdWO, err := s.repo.StartPMSchedule(ctx, scheduleID, wo)
	if err != nil {
		return StartPMResult{}, err
	}
	return StartPMResult{
		Schedule:  updatedSched,
		WorkOrder: createdWO,
	}, nil
}

// --- URS 4.6 & 4.7: Field Inspections ---

func (s *Service) ListInspectionTemplates(ctx context.Context, f InspectionTemplateFilter) ([]InspectionTemplate, error) {
	items, err := s.repo.ListInspectionTemplates(ctx, f)
	if err != nil {
		return nil, err
	}
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return items, nil
	}
	visible := make([]InspectionTemplate, 0, len(items))
	for _, item := range items {
		if item.AssetID == nil || *item.AssetID == "" {
			if len(actor.Scopes) > 0 {
				visible = append(visible, item)
			}
			continue
		}
		asset, err := s.repo.LookupAsset(ctx, *item.AssetID)
		if err != nil {
			return nil, err
		}
		if asset != nil && canAccessAsset(actor, asset, false) {
			visible = append(visible, item)
		}
	}
	return visible, nil
}

func (s *Service) CreateInspectionTemplate(ctx context.Context, req CreateInspectionTemplateRequest) (InspectionTemplate, error) {
	fields := make(map[string]string)
	inspType := strings.TrimSpace(req.InspectionType)
	if inspType == "" {
		fields["inspection_type"] = "Jenis inspeksi wajib diisi."
	}
	freq := InspectionFrequency(strings.ToUpper(strings.TrimSpace(req.Frequency)))
	if !isValidInspectionFrequency(freq) {
		fields["frequency"] = "Harus DAILY, WEEKLY, MONTHLY, QUARTERLY, atau CUSTOM."
	}
	if len(req.Parameters) == 0 {
		fields["parameters"] = "Minimal satu parameter inspeksi harus didefinisikan (URS 4.6)."
	} else {
		for _, p := range req.Parameters {
			if strings.TrimSpace(p.ParamName) == "" {
				fields["parameters"] = "Setiap parameter inspeksi wajib memiliki param_name."
				break
			}
		}
	}
	if len(fields) > 0 {
		return InspectionTemplate{}, errValidation("Data template inspeksi tidak valid.", fields)
	}

	assetID := req.AssetID
	if assetID != nil && strings.TrimSpace(*assetID) != "" {
		ref, err := s.requireMaintenanceAsset(ctx, *assetID)
		if err != nil {
			return InspectionTemplate{}, err
		}
		assetID = &ref.ID
	}
	tpl := InspectionTemplate{
		ID:             newUUID(),
		AssetID:        assetID,
		AssetType:      strings.TrimSpace(req.AssetType),
		InspectionType: inspType,
		Frequency:      freq,
		Parameters:     req.Parameters,
		IsActive:       true,
		CreatedBy:      resolveActorID(ctx, req.CreatedBy, pilotUserInsp),
		CreatedAt:      nowWIBTime(),
	}
	return s.repo.CreateInspectionTemplate(ctx, tpl)
}

func (s *Service) ListInspections(ctx context.Context, status, assetID string) ([]InspectionSummary, error) {
	items, err := s.repo.ListInspections(ctx, status, assetID)
	if err != nil {
		return nil, err
	}
	return filterByAssetScope(ctx, s.repo, items, func(item InspectionSummary) string { return item.AssetID })
}

func (s *Service) RecordInspectionReadings(ctx context.Context, woID string, req RecordReadingsRequest) (RecordReadingsResult, error) {
	if len(req.Readings) == 0 {
		return RecordReadingsResult{}, errValidation("Minimal satu hasil pengukuran (readings) wajib dikirim.", map[string]string{"readings": "Tidak boleh kosong."})
	}
	for _, r := range req.Readings {
		if strings.TrimSpace(r.ParamName) == "" {
			return RecordReadingsResult{}, errValidation("Setiap pembacaan wajib mencantumkan param_name.", map[string]string{"readings": "param_name tidak boleh kosong."})
		}
	}

	wo, err := s.repo.GetWorkOrder(ctx, woID)
	if err != nil {
		return RecordReadingsResult{}, err
	}
	if wo == nil {
		return RecordReadingsResult{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order inspeksi tidak ditemukan.")
	}
	if wo.WOType != WOTypeInspection {
		return RecordReadingsResult{}, errValidation("Hasil inspeksi hanya dapat dicatat pada Work Order inspeksi.", map[string]string{"work_order_id": "Gunakan Work Order berjenis INSPECTION."})
	}

	templateID := strings.TrimSpace(req.TemplateID)
	if wo.InspectionTemplateID != nil {
		if templateID != "" && templateID != *wo.InspectionTemplateID {
			return RecordReadingsResult{}, errValidation("Template tidak sesuai dengan Work Order.", map[string]string{"template_id": "Gunakan template yang ditautkan ke Work Order."})
		}
		templateID = *wo.InspectionTemplateID
	}
	if templateID == "" {
		return RecordReadingsResult{}, errValidation("Pilih template inspeksi sebelum menyimpan pembacaan.", map[string]string{"template_id": "Template inspeksi wajib dipilih."})
	}
	tpl, err := s.repo.GetInspectionTemplate(ctx, templateID)
	if err != nil {
		return RecordReadingsResult{}, err
	}
	if tpl == nil {
		return RecordReadingsResult{}, errNotFound("INSPECTION_TEMPLATE_NOT_FOUND", "Template inspeksi tidak ditemukan.")
	}
	if tpl.AssetID != nil && *tpl.AssetID != "" && *tpl.AssetID != wo.AssetID {
		return RecordReadingsResult{}, errValidation("Template inspeksi tidak sesuai dengan aset Work Order.", map[string]string{"template_id": "Pilih template untuk aset ini."})
	}
	if tpl.AssetType != "" {
		asset, err := s.repo.LookupAsset(ctx, wo.AssetID)
		if err != nil {
			return RecordReadingsResult{}, err
		}
		if asset == nil || !strings.EqualFold(tpl.AssetType, asset.AssetType) {
			return RecordReadingsResult{}, errValidation("Template inspeksi tidak sesuai dengan jenis aset.", map[string]string{"template_id": "Pilih template untuk jenis aset ini."})
		}
	}

	now := nowWIBTime()
	evaluated, counts, overall, err := EvaluateReadingsBatch(req.Readings, tpl.Parameters, now)
	if err != nil {
		return RecordReadingsResult{}, err
	}

	if _, err := s.repo.SaveInspectionReadings(ctx, wo.ID, templateID, evaluated, now); err != nil {
		return RecordReadingsResult{}, err
	}

	return RecordReadingsResult{
		WorkOrderID:         wo.ID,
		TemplateID:          templateID,
		OverallStatus:       overall,
		OverallStatusLabel:  SeverityLabel(overall),
		Counts:              counts,
		HasCriticalFindings: counts.Critical > 0,
		Readings:            evaluated,
	}, nil
}
