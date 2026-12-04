package maintenance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/maintenance"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

type apiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
	} `json:"error"`
	Meta struct {
		TimestampWIB string `json:"timestamp_wib"`
	} `json:"meta"`
}

func setupTestMux() *http.ServeMux {
	mux := http.NewServeMux()
	maintenance.NewHandler(nil).RegisterRoutes(mux)
	return mux
}

func doJSON(t *testing.T, mux *http.ServeMux, method, path string, body any, actor *middleware.Actor) (int, apiEnvelope) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if actor != nil {
		ctx := context.WithValue(req.Context(), middleware.ActorContextKey, *actor)
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	var env apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s returned invalid JSON (%d): %v\nbody=%s", method, path, rec.Code, err, rec.Body.String())
	}
	return rec.Code, env
}

// --- URS 4.1: Breakdown Reporting & K3 Escalation ---

func TestBreakdownK3EscalationAndALCOA(t *testing.T) {
	mux := setupTestMux()

	occurred := time.Now().Add(-45 * time.Minute).UTC().Format(time.RFC3339)

	// 1. Safety hazard breakdown -> auto k3_escalated_at, report_no, ALCOA occurred_at != recorded_at
	code, env := doJSON(t, mux, http.MethodPost, "/api/v1/breakdowns", map[string]any{
		"asset_id":            "AST-PRD-001",
		"symptom":             "Kebocoran uap panas pada pipa manifold",
		"problem_category":    "SAFETY_UTILITY",
		"operating_condition": "STOPPED",
		"priority":            "EMERGENCY",
		"is_safety_hazard":    true,
		"occurred_at":         occurred,
	}, nil)
	if code != http.StatusCreated || !env.Success {
		t.Fatalf("expected 201 Created, got %d (%+v)", code, env.Error)
	}
	var bd maintenance.BreakdownReport
	if err := json.Unmarshal(env.Data, &bd); err != nil {
		t.Fatalf("unmarshal breakdown: %v", err)
	}
	if bd.ReportNo == "" {
		t.Fatalf("expected auto-generated report_no")
	}
	if bd.K3EscalatedAt == nil {
		t.Fatalf("expected k3_escalated_at to be auto-set when is_safety_hazard=true")
	}
	if bd.DowntimeStartedAt == nil {
		t.Fatalf("expected downtime_started_at to default when operating_condition=STOPPED")
	}
	if bd.RecordedAt.Sub(bd.OccurredAt) < 30*time.Minute {
		t.Fatalf("expected ALCOA separation between occurred_at (%v) and recorded_at (%v)", bd.OccurredAt, bd.RecordedAt)
	}

	// 2. Non-safety breakdown -> k3_escalated_at must remain nil
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/breakdowns", map[string]any{
		"asset_id":            "AST-PRD-002",
		"symptom":             "Sensor optik sedikit kotor",
		"operating_condition": "STILL_RUNNING",
		"priority":            "LOW",
		"is_safety_hazard":    false,
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", code)
	}
	var bd2 maintenance.BreakdownReport
	_ = json.Unmarshal(env.Data, &bd2)
	if bd2.K3EscalatedAt != nil {
		t.Fatalf("expected k3_escalated_at nil for non-hazard breakdown, got %v", bd2.K3EscalatedAt)
	}
	if bd2.ReportNo == bd.ReportNo {
		t.Fatalf("expected unique report_no per breakdown")
	}

	// 3. Invalid operating_condition & priority -> 400 VALIDATION_ERROR
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/breakdowns", map[string]any{
		"asset_id":            "AST-PRD-001",
		"symptom":             "Invalid test",
		"operating_condition": "BROKEN_ENUM",
		"priority":            "SUPER_URGENT",
	}, nil)
	if code != http.StatusBadRequest || env.Error == nil || env.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected 400 VALIDATION_ERROR, got %d (%+v)", code, env.Error)
	}

	// 4. Filter GET /api/v1/breakdowns?is_safety_hazard=true
	code, env = doJSON(t, mux, http.MethodGet, "/api/v1/breakdowns?is_safety_hazard=true", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", code)
	}
	var listResp struct {
		Count int                           `json:"count"`
		Items []maintenance.BreakdownReport `json:"items"`
	}
	_ = json.Unmarshal(env.Data, &listResp)
	if listResp.Count < 2 {
		t.Fatalf("expected at least 2 safety hazard breakdowns (1 seeded + 1 created), got %d", listResp.Count)
	}
	for _, item := range listResp.Items {
		if !item.IsSafetyHazard {
			t.Fatalf("filter is_safety_hazard=true returned non-hazard item %s", item.ReportNo)
		}
	}
}

// --- URS 4.2, 4.3, 4.10–4.12: State Machine, Optimistic Locking, ETA, Shift Logs ---

func TestWorkOrderLifecycleStateMachineAndOptimisticLocking(t *testing.T) {
	mux := setupTestMux()

	// Create a new OPEN WO
	code, env := doJSON(t, mux, http.MethodPost, "/api/v1/work-orders", map[string]any{
		"wo_type":  "BREAKDOWN",
		"asset_id": "AST-PRD-001",
		"priority": "HIGH",
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("create WO expected 201, got %d (%+v)", code, env.Error)
	}
	var wo maintenance.WorkOrder
	_ = json.Unmarshal(env.Data, &wo)
	if wo.Status != domain.WOOpen || wo.Version != 1 {
		t.Fatalf("expected OPEN v1, got %s v%d", wo.Status, wo.Version)
	}

	// INVALID TRANSITION: OPEN -> submit directly must fail with 409 CONFLICT
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/submit", map[string]any{}, nil)
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "INVALID_STATE_TRANSITION" {
		t.Fatalf("expected 409 INVALID_STATE_TRANSITION for OPEN->submit, got %d (%+v)", code, env.Error)
	}

	// INVALID TRANSITION: OPEN -> close directly must fail with 409 CONFLICT
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/close", map[string]any{}, nil)
	if code != http.StatusConflict {
		t.Fatalf("expected 409 for OPEN->close, got %d", code)
	}

	// Update ETA with reason -> records wo_eta_history & increments version to 2
	newETA := time.Now().Add(4 * time.Hour).UTC().Format(time.RFC3339)
	code, env = doJSON(t, mux, http.MethodPatch, "/api/v1/work-orders/"+wo.ID+"/eta", map[string]any{
		"new_eta": newETA,
		"reason":  "Menunggu pendinginan motor sebelum pembongkaran",
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("update ETA expected 200, got %d (%+v)", code, env.Error)
	}
	var etaResp struct {
		WorkOrder  maintenance.WorkOrder    `json:"work_order"`
		ETAHistory maintenance.WOETAHistory `json:"eta_history"`
	}
	_ = json.Unmarshal(env.Data, &etaResp)
	if etaResp.WorkOrder.Version != 2 || etaResp.ETAHistory.Reason == "" {
		t.Fatalf("expected version=2 and recorded ETA reason, got v%d reason=%q", etaResp.WorkOrder.Version, etaResp.ETAHistory.Reason)
	}

	// OPTIMISTIC LOCKING CONFLICT: sending stale version=1 must fail with 409 VERSION_CONFLICT
	code, env = doJSON(t, mux, http.MethodPatch, "/api/v1/work-orders/"+wo.ID+"/execution", map[string]any{
		"version":   1,
		"diagnosis": "Stale overwrite attempt",
	}, nil)
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "VERSION_CONFLICT" {
		t.Fatalf("expected 409 VERSION_CONFLICT for stale version 1, got %d (%+v)", code, env.Error)
	}

	// Valid execution update with current version=2 -> transitions OPEN -> IN_PROGRESS, version=3
	code, env = doJSON(t, mux, http.MethodPatch, "/api/v1/work-orders/"+wo.ID+"/execution", map[string]any{
		"version":               2,
		"diagnosis":             "Bearing aus parah pada poros utama",
		"failure_category":      "MECHANICAL_WEAR",
		"root_cause":            "Kurangnya pelumasan grease sesuai jadwal",
		"action_taken":          "Ganti bearing SKF 6205 dan grease ulang",
		"waiting_minutes":       20,
		"active_repair_minutes": 90,
		"asset_ready_at":        time.Now().UTC().Format(time.RFC3339),
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("execution update expected 200, got %d (%+v)", code, env.Error)
	}
	_ = json.Unmarshal(env.Data, &wo)
	if wo.Status != domain.WOInProgress || wo.Version != 3 || wo.ActiveRepairMinutes != 90 {
		t.Fatalf("expected IN_PROGRESS v3 active=90, got %s v%d active=%d", wo.Status, wo.Version, wo.ActiveRepairMinutes)
	}

	// ALCOA Shift Log: performed_by (field technician) separated from recorded_by (logged-in supervisor)
	actor := &middleware.Actor{
		UserID:   "22222222-2222-4222-8222-000000000003",
		Username: "spv.maintenance",
		Role:     domain.RoleSupervisor,
	}
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/shift-logs", map[string]any{
		"shift_code":     "SHIFT_2",
		"performed_by":   "22222222-2222-4222-8222-000000000001",
		"action_summary": "Penggantian bearing selesai dan uji getaran normal",
		"next_steps":     "Siap untuk verifikasi Supervisor",
	}, actor)
	if code != http.StatusCreated {
		t.Fatalf("shift log expected 201, got %d (%+v)", code, env.Error)
	}
	var shiftLog maintenance.WOShiftLog
	_ = json.Unmarshal(env.Data, &shiftLog)
	if shiftLog.PerformedBy == shiftLog.RecordedBy {
		t.Fatalf("expected ALCOA separation: performed_by (%s) != recorded_by (%s)", shiftLog.PerformedBy, shiftLog.RecordedBy)
	}

	// INVALID TRANSITION: IN_PROGRESS -> verify directly must fail with 409
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/verify", map[string]any{
		"decision": "APPROVE",
	}, actor)
	if code != http.StatusConflict {
		t.Fatalf("expected 409 for IN_PROGRESS->verify, got %d", code)
	}

	// Submit -> PENDING_VERIFICATION
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/submit", map[string]any{
		"work_result": "COMPLETED",
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("submit expected 200, got %d (%+v)", code, env.Error)
	}
	_ = json.Unmarshal(env.Data, &wo)
	if wo.Status != domain.WOPendingVerification || wo.VerificationStatus != maintenance.VerificationPending {
		t.Fatalf("expected PENDING_VERIFICATION/PENDING, got %s/%s", wo.Status, wo.VerificationStatus)
	}

	// INVALID TRANSITION: close before verification approval -> 409 WO_NOT_VERIFIED
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/close", map[string]any{}, actor)
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "WO_NOT_VERIFIED" {
		t.Fatalf("expected 409 WO_NOT_VERIFIED when closing unverified WO, got %d (%+v)", code, env.Error)
	}

	// Verify REWORK without verifier_notes -> 400 VALIDATION_ERROR
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/verify", map[string]any{
		"decision": "REWORK",
	}, actor)
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 when REWORK lacks verifier_notes, got %d", code)
	}

	// Verify REWORK with verifier_notes -> status REWORK
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/verify", map[string]any{
		"decision":       "REWORK",
		"verifier_notes": "Lampirkan nilai uji run-out poros setelah pemasangan bearing",
	}, actor)
	if code != http.StatusOK {
		t.Fatalf("verify REWORK expected 200, got %d (%+v)", code, env.Error)
	}
	_ = json.Unmarshal(env.Data, &wo)
	if wo.Status != domain.WORework || wo.VerifierNotes == "" {
		t.Fatalf("expected REWORK with verifier_notes, got %s", wo.Status)
	}

	// Resubmit from REWORK -> PENDING_VERIFICATION
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/submit", map[string]any{}, nil)
	if code != http.StatusOK {
		t.Fatalf("resubmit from REWORK expected 200, got %d (%+v)", code, env.Error)
	}

	// Verify APPROVE -> sets verified_at & verification_status=APPROVED
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/verify", map[string]any{
		"decision":       "APPROVE",
		"verifier_notes": "Hasil perbaikan sesuai standar GMP",
	}, actor)
	if code != http.StatusOK {
		t.Fatalf("verify APPROVE expected 200, got %d (%+v)", code, env.Error)
	}
	_ = json.Unmarshal(env.Data, &wo)
	if wo.VerifiedAt == nil || wo.VerificationStatus != maintenance.VerificationApproved {
		t.Fatalf("expected verified_at non-nil & verification_status=APPROVED, got %+v", wo.VerificationStatus)
	}

	// Atomic Close -> status CLOSED & closed_at set
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/close", map[string]any{}, actor)
	if code != http.StatusOK {
		t.Fatalf("close expected 200, got %d (%+v)", code, env.Error)
	}
	_ = json.Unmarshal(env.Data, &wo)
	if wo.Status != domain.WOClosed || wo.ClosedAt == nil {
		t.Fatalf("expected CLOSED with closed_at, got %s closed_at=%v", wo.Status, wo.ClosedAt)
	}

	// Terminal state guard: CLOSED -> any transition/edit must fail with 409
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/close", map[string]any{}, actor)
	if code != http.StatusConflict {
		t.Fatalf("expected 409 closing already CLOSED WO, got %d", code)
	}
	code, _ = doJSON(t, mux, http.MethodPatch, "/api/v1/work-orders/"+wo.ID+"/execution", map[string]any{
		"version":   wo.Version,
		"diagnosis": "Edit after close",
	}, actor)
	if code != http.StatusConflict {
		t.Fatalf("expected 409 editing CLOSED WO, got %d", code)
	}

	// GET /api/v1/work-orders/{id} returns full detail including eta_history & shift_logs
	code, env = doJSON(t, mux, http.MethodGet, "/api/v1/work-orders/"+wo.ID, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET detail expected 200, got %d", code)
	}
	var detail maintenance.WorkOrderDetail
	_ = json.Unmarshal(env.Data, &detail)
	if len(detail.ETAHistory) != 1 || len(detail.ShiftLogs) != 1 {
		t.Fatalf("expected 1 eta_history and 1 shift_log, got eta=%d shift=%d", len(detail.ETAHistory), len(detail.ShiftLogs))
	}
}

// --- URS 4.8 & 4.9: Material Request (WAITING_PART) & Reconciliation Duplicate Guard ---

func TestMaterialRequestWaitingPartAndReconcileDuplicateGuard(t *testing.T) {
	mux := setupTestMux()

	// Create WO
	code, env := doJSON(t, mux, http.MethodPost, "/api/v1/work-orders", map[string]any{
		"wo_type":  "CORRECTIVE",
		"asset_id": "AST-PRD-002",
		"priority": "HIGH",
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("create WO failed: %d", code)
	}
	var wo maintenance.WorkOrder
	_ = json.Unmarshal(env.Data, &wo)

	// Request 3 sets of SP-SEAL-MC40 (seeded stock = 1) -> auto-transitions WO to WAITING_PART
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/materials/request", map[string]any{
		"part_code": "SP-SEAL-MC40",
		"quantity":  3,
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("material request expected 201, got %d (%+v)", code, env.Error)
	}
	var reqRes maintenance.MaterialRequestResult
	_ = json.Unmarshal(env.Data, &reqRes)
	if reqRes.StockSufficient {
		t.Fatalf("expected stock_sufficient=false for qty 3 vs stock 1")
	}
	if reqRes.WorkOrder.Status != domain.WOWaitingPart {
		t.Fatalf("expected WO status WAITING_PART, got %s", reqRes.WorkOrder.Status)
	}

	// Reconcile ISSUE with external_tx_no + resume_work_order=true -> IN_PROGRESS
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/materials/reconcile", map[string]any{
		"part_code":         "SP-SEAL-MC40",
		"tx_type":           "ISSUE",
		"quantity":          2,
		"external_tx_no":    "ERP-GI-2026-9901",
		"resume_work_order": true,
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("reconcile ISSUE expected 201, got %d (%+v)", code, env.Error)
	}
	var recRes maintenance.MaterialReconcileResult
	_ = json.Unmarshal(env.Data, &recRes)
	if recRes.WorkOrder.Status != domain.WOInProgress {
		t.Fatalf("expected WO resumed to IN_PROGRESS, got %s", recRes.WorkOrder.Status)
	}
	if recRes.TotalMaterialCost != 1300000 {
		t.Fatalf("expected total material cost 1300000 (2 * 650000), got %.2f", recRes.TotalMaterialCost)
	}

	// DUPLICATE GUARD: Re-submitting same external_tx_no MUST return 409 DUPLICATE_EXTERNAL_TX (no double cost!)
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/materials/reconcile", map[string]any{
		"part_code":      "SP-SEAL-MC40",
		"tx_type":        "ISSUE",
		"quantity":       2,
		"external_tx_no": "ERP-GI-2026-9901",
	}, nil)
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "DUPLICATE_EXTERNAL_TX" {
		t.Fatalf("expected 409 DUPLICATE_EXTERNAL_TX on duplicate reconciliation, got %d (%+v)", code, env.Error)
	}

	// Reconcile RETURN of 1 unused set -> net material cost drops to 650000
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/materials/reconcile", map[string]any{
		"part_code":      "SP-SEAL-MC40",
		"tx_type":        "RETURN",
		"quantity":       1,
		"external_tx_no": "ERP-GR-2026-9902",
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("reconcile RETURN expected 201, got %d (%+v)", code, env.Error)
	}
	_ = json.Unmarshal(env.Data, &recRes)
	if recRes.TotalMaterialCost != 650000 {
		t.Fatalf("expected net material cost 650000 after RETURN, got %.2f", recRes.TotalMaterialCost)
	}
}

// --- URS 4.4 & 4.5: PM Plan, Reschedule, Start & Atomic Close ---

func TestPMPlanRescheduleStartAndAtomicClose(t *testing.T) {
	mux := setupTestMux()

	// Create PM Plan with initial_planned_date
	code, env := doJSON(t, mux, http.MethodPost, "/api/v1/pm-plans", map[string]any{
		"asset_id":             "AST-UTL-001",
		"plan_year":            2026,
		"title":                "PM Triwulanan Condenser Chiller",
		"schedule_basis":       "CALENDAR",
		"interval_value":       3,
		"interval_unit":        "MONTHS",
		"initial_planned_date": "2026-12-10",
		"checklist_template": []map[string]any{
			{"code": "C1", "task": "Descaling tube condenser"},
		},
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("create PM plan expected 201, got %d (%+v)", code, env.Error)
	}
	var plan maintenance.PMPlan
	_ = json.Unmarshal(env.Data, &plan)

	// Fetch schedule created for this plan
	code, env = doJSON(t, mux, http.MethodGet, "/api/v1/pm-schedules?pm_plan_id="+plan.ID, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("list PM schedules expected 200, got %d", code)
	}
	var schedList struct {
		Items []maintenance.PMSchedule `json:"items"`
	}
	_ = json.Unmarshal(env.Data, &schedList)
	if len(schedList.Items) != 1 {
		t.Fatalf("expected 1 schedule for new plan, got %d", len(schedList.Items))
	}
	sched := schedList.Items[0]

	// Reschedule without reason -> 400 VALIDATION_ERROR
	code, _ = doJSON(t, mux, http.MethodPatch, "/api/v1/pm-schedules/"+sched.ID+"/reschedule", map[string]any{
		"planned_date": "2026-12-15",
	}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 when rescheduling without reason, got %d", code)
	}

	// Reschedule with reason -> preserves original_planned_date, sets status RESCHEDULED
	code, env = doJSON(t, mux, http.MethodPatch, "/api/v1/pm-schedules/"+sched.ID+"/reschedule", map[string]any{
		"planned_date": "2026-12-15",
		"reason":       "Overlap shutdown boiler plant",
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("reschedule expected 200, got %d (%+v)", code, env.Error)
	}
	var rescheduled maintenance.PMSchedule
	_ = json.Unmarshal(env.Data, &rescheduled)
	if rescheduled.Status != maintenance.PMRescheduled ||
		rescheduled.OriginalPlannedDate != "2026-12-10" ||
		rescheduled.PlannedDate != "2026-12-15" {
		t.Fatalf("unexpected rescheduled state: %+v", rescheduled)
	}

	// Start PM schedule -> creates linked PREVENTIVE WO (IN_PROGRESS) with checklist copied from plan
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/pm-schedules/"+sched.ID+"/start", map[string]any{
		"priority": "MEDIUM",
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("start PM expected 201, got %d (%+v)", code, env.Error)
	}
	var startRes maintenance.StartPMResult
	_ = json.Unmarshal(env.Data, &startRes)
	if startRes.Schedule.Status != maintenance.PMInProgress ||
		startRes.WorkOrder.WOType != maintenance.WOTypePreventive ||
		startRes.WorkOrder.PMScheduleID == nil ||
		len(startRes.WorkOrder.ChecklistResults) != 1 {
		t.Fatalf("unexpected start PM result: %+v", startRes)
	}

	// Starting the same IN_PROGRESS schedule again -> 409 CONFLICT
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/pm-schedules/"+sched.ID+"/start", map[string]any{}, nil)
	if code != http.StatusConflict {
		t.Fatalf("expected 409 starting already IN_PROGRESS PM schedule, got %d", code)
	}

	// Submit -> Verify APPROVE -> Atomic Close -> linked PM schedule transitions to COMPLETED
	woID := startRes.WorkOrder.ID
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+woID+"/submit", map[string]any{}, nil)
	if code != http.StatusOK {
		t.Fatalf("submit PM WO expected 200, got %d", code)
	}
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+woID+"/verify", map[string]any{"decision": "APPROVE"}, nil)
	if code != http.StatusOK {
		t.Fatalf("verify PM WO expected 200, got %d", code)
	}
	code, _ = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders/"+woID+"/close", map[string]any{}, nil)
	if code != http.StatusOK {
		t.Fatalf("close PM WO expected 200, got %d", code)
	}

	code, env = doJSON(t, mux, http.MethodGet, "/api/v1/pm-schedules?pm_plan_id="+plan.ID, nil, nil)
	_ = json.Unmarshal(env.Data, &schedList)
	if schedList.Items[0].Status != maintenance.PMCompleted {
		t.Fatalf("expected linked PM schedule to become COMPLETED on atomic WO close, got %s", schedList.Items[0].Status)
	}
}

// --- URS 4.6 & 4.7: Inspection Templates & Automatic Threshold Classification ---

func TestInspectionThresholdClassification(t *testing.T) {
	mux := setupTestMux()

	// Create inspection template with both band-style (vibration) and two-sided envelope (voltage) parameters
	code, env := doJSON(t, mux, http.MethodPost, "/api/v1/inspections/templates", map[string]any{
		"asset_type":      "PRODUCTION_MACHINE",
		"inspection_type": "Inspeksi Motor & Panel Fette",
		"frequency":       "WEEKLY",
		"parameters": []map[string]any{
			{
				"param_name":   "Vibrasi",
				"unit":         "mm/s",
				"normal_min":   0.0,
				"normal_max":   2.8,
				"warning_min":  2.8,
				"warning_max":  7.1,
				"critical_min": 7.1,
			},
			{
				"param_name":   "Tegangan",
				"unit":         "V",
				"normal_min":   370.0,
				"normal_max":   390.0,
				"warning_min":  360.0,
				"warning_max":  400.0,
				"critical_min": 350.0,
				"critical_max": 410.0,
			},
			{
				"param_name":   "Suhu",
				"unit":         "°C",
				"normal_min":   20.0,
				"normal_max":   65.0,
				"warning_min":  65.0,
				"warning_max":  80.0,
				"critical_min": 80.0,
			},
		},
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("create inspection template expected 201, got %d (%+v)", code, env.Error)
	}
	var tpl maintenance.InspectionTemplate
	_ = json.Unmarshal(env.Data, &tpl)

	// Create INSPECTION WO linked to template
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders", map[string]any{
		"wo_type":                "INSPECTION",
		"asset_id":               "AST-PRD-001",
		"inspection_template_id": tpl.ID,
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("create inspection WO expected 201, got %d", code)
	}
	var wo maintenance.WorkOrder
	_ = json.Unmarshal(env.Data, &wo)

	validValue, validVoltage := 0.5, 382.0
	for _, tc := range []struct {
		name, paramName, unit, templateID, field string
		value                                    *float64
	}{
		{name: "unknown parameter", paramName: "Vibarasi", unit: "mm/s", field: "readings", value: &validValue},
		{name: "wrong unit", paramName: "Vibrasi", unit: "cm/s", field: "readings", value: &validValue},
		{name: "missing value", paramName: "Vibrasi", unit: "mm/s", field: "readings"},
		{name: "different template", paramName: "Vibrasi", unit: "mm/s", templateID: "another-template", field: "template_id", value: &validValue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "/api/v1/inspections/" + wo.ID + "/readings"
			status, result := doJSON(t, mux, http.MethodPost, path, maintenance.RecordReadingsRequest{
				TemplateID: tc.templateID,
				Readings: []maintenance.ReadingInput{
					{ParamName: "Tegangan", Value: &validVoltage},
					{ParamName: tc.paramName, Unit: tc.unit, Value: tc.value},
				},
			}, nil)
			if status != http.StatusBadRequest || result.Error == nil || result.Error.Fields[tc.field] == "" {
				t.Fatalf("expected validation error for %s, got HTTP %d: %+v", tc.field, status, result.Error)
			}
		})
	}

	// Submit readings spanning NORMAL, WARNING (PERINGATAN), and CRITICAL (KRITIS)
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/inspections/"+wo.ID+"/readings", map[string]any{
		"readings": []map[string]any{
			{"param_name": "Vibrasi", "value": 8.4, "notes": "Getaran berat di bearing belakang"}, // CRITICAL / KRITIS
			{"param_name": "Tegangan", "value": 365.0, "notes": "Sedikit drop"},                   // WARNING / PERINGATAN
			{"param_name": "Suhu", "value": 52.0, "notes": "Normal"},                              // NORMAL / NORMAL
		},
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("record readings expected 200, got %d (%+v)", code, env.Error)
	}
	var res maintenance.RecordReadingsResult
	_ = json.Unmarshal(env.Data, &res)

	if res.OverallStatus != maintenance.SeverityCritical || res.OverallStatusLabel != "KRITIS" || !res.HasCriticalFindings {
		t.Fatalf("expected overall CRITICAL/KRITIS, got %s/%s critical=%v", res.OverallStatus, res.OverallStatusLabel, res.HasCriticalFindings)
	}
	if res.Counts.Normal != 1 || res.Counts.Warning != 1 || res.Counts.Critical != 1 {
		t.Fatalf("expected counts {1,1,1}, got %+v", res.Counts)
	}
	if res.Readings[0].Status != maintenance.SeverityCritical || res.Readings[0].StatusLabel != "KRITIS" || !res.Readings[0].RequiresFollowUp {
		t.Fatalf("expected Vibrasi=CRITICAL/KRITIS, got %+v", res.Readings[0])
	}
	if res.Readings[1].Status != maintenance.SeverityWarning || res.Readings[1].StatusLabel != "PERINGATAN" || !res.Readings[1].RequiresFollowUp {
		t.Fatalf("expected Tegangan=WARNING/PERINGATAN, got %+v", res.Readings[1])
	}
	if res.Readings[2].Status != maintenance.SeverityNormal || res.Readings[2].StatusLabel != "NORMAL" || res.Readings[2].RequiresFollowUp {
		t.Fatalf("expected Suhu=NORMAL/NORMAL, got %+v", res.Readings[2])
	}
}

func TestWorkOrderListFiltersAndConcurrencySafety(t *testing.T) {
	mux := setupTestMux()

	// Filter by division_id=UTILITY and wo_type=INSPECTION
	code, env := doJSON(t, mux, http.MethodGet, "/api/v1/work-orders?division_id=UTILITY&wo_type=INSPECTION", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("list WOs expected 200, got %d", code)
	}
	var listResp struct {
		Count int                     `json:"count"`
		Items []maintenance.WorkOrder `json:"items"`
	}
	_ = json.Unmarshal(env.Data, &listResp)
	if listResp.Count != 1 || listResp.Items[0].WOType != maintenance.WOTypeInspection {
		t.Fatalf("expected 1 UTILITY INSPECTION WO, got count=%d", listResp.Count)
	}

	// Concurrent creation & listing to verify thread-safety of memoryRepository
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _ := doJSON(t, mux, http.MethodPost, "/api/v1/work-orders", map[string]any{
				"wo_type":  "CORRECTIVE",
				"asset_id": "AST-PRD-001",
			}, nil)
			if c != http.StatusCreated {
				t.Errorf("concurrent create expected 201, got %d", c)
			}
			c2, _ := doJSON(t, mux, http.MethodGet, "/api/v1/work-orders", nil, nil)
			if c2 != http.StatusOK {
				t.Errorf("concurrent list expected 200, got %d", c2)
			}
		}()
	}
	wg.Wait()
}

func TestStateMachineMatrixAndThresholdEdgeCases(t *testing.T) {
	// Verify key valid and invalid transitions directly on CanTransition
	validPairs := [][2]domain.WorkOrderStatus{
		{domain.WOOpen, domain.WOInProgress},
		{domain.WOOpen, domain.WOWaitingPart},
		{domain.WOInProgress, domain.WOWaitingPart},
		{domain.WOInProgress, domain.WOPendingVerification},
		{domain.WOWaitingPart, domain.WOInProgress},
		{domain.WOPendingVerification, domain.WORework},
		{domain.WOPendingVerification, domain.WOClosed},
		{domain.WORework, domain.WOInProgress},
		{domain.WORework, domain.WOPendingVerification},
	}
	for _, p := range validPairs {
		if !maintenance.CanTransition(p[0], p[1]) {
			t.Errorf("expected transition %s -> %s to be valid", p[0], p[1])
		}
	}

	invalidPairs := [][2]domain.WorkOrderStatus{
		{domain.WOOpen, domain.WOPendingVerification},
		{domain.WOOpen, domain.WOClosed},
		{domain.WOOpen, domain.WORework},
		{domain.WOInProgress, domain.WOClosed},
		{domain.WOWaitingPart, domain.WOPendingVerification},
		{domain.WOWaitingPart, domain.WOClosed},
		{domain.WOClosed, domain.WOInProgress},
		{domain.WOClosed, domain.WORework},
		{domain.WOCancelled, domain.WOOpen},
	}
	for _, p := range invalidPairs {
		if maintenance.CanTransition(p[0], p[1]) {
			t.Errorf("expected transition %s -> %s to be INVALID", p[0], p[1])
		}
	}

	// Table-driven threshold evaluation edge cases
	f := func(v float64) *float64 { return &v }
	envelopeSpec := maintenance.InspectionParameterSpec{
		ParamName:   "Suhu Ruang",
		Unit:        "°C",
		NormalMin:   f(18),
		NormalMax:   f(25),
		WarningMin:  f(15),
		WarningMax:  f(28),
		CriticalMin: f(12),
		CriticalMax: f(30),
	}
	cases := []struct {
		val  float64
		want maintenance.ReadingSeverity
	}{
		{11.5, maintenance.SeverityCritical},
		{12.0, maintenance.SeverityCritical},
		{14.0, maintenance.SeverityCritical}, // below warning_min
		{15.0, maintenance.SeverityWarning},
		{17.9, maintenance.SeverityWarning},
		{18.0, maintenance.SeverityNormal},
		{22.0, maintenance.SeverityNormal},
		{25.0, maintenance.SeverityNormal},
		{26.5, maintenance.SeverityWarning},
		{28.0, maintenance.SeverityWarning},
		{29.0, maintenance.SeverityCritical}, // above warning_max
		{30.0, maintenance.SeverityCritical},
		{35.0, maintenance.SeverityCritical},
	}
	for _, tc := range cases {
		if got := maintenance.EvaluateReading(tc.val, envelopeSpec); got != tc.want {
			t.Errorf("EvaluateReading(%.1f) = %s, want %s", tc.val, got, tc.want)
		}
	}

	// Verify GET /api/v1/spare-parts responds with seeded parts
	mux := setupTestMux()
	code, env := doJSON(t, mux, http.MethodGet, "/api/v1/spare-parts", nil, nil)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("GET /api/v1/spare-parts expected 200, got %d", code)
	}
	var spResp struct {
		Count int                     `json:"count"`
		Items []maintenance.SparePart `json:"items"`
	}
	_ = json.Unmarshal(env.Data, &spResp)
	if spResp.Count < 4 {
		t.Fatalf("expected at least 4 seeded spare parts, got %d", spResp.Count)
	}
}
