package maintenance

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

// Handler owns Track 4 endpoints: Modul 3 Breakdown, PM, Inspection, Work Orders & Spare Part (URS 4.1–4.12).
type Handler struct {
	store *database.Store
	svc   *Service
}

func NewHandler(store *database.Store) *Handler {
	var repo Repository
	if store != nil && store.DB != nil {
		repo = newPostgresRepository(store.DB)
	} else {
		repo = newMemoryRepository()
	}
	return &Handler{
		store: store,
		svc:   NewService(repo),
	}
}

// RequireWorkOrderScope checks the actual asset, including its parent areas.
func (h *Handler) RequireWorkOrderScope(recorder middleware.AuditRecorder, requireVerify bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := middleware.ActorFromContext(r.Context())
		if !ok {
			response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk terlebih dahulu.", nil)
			return
		}
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) < 4 {
			response.Fail(w, http.StatusNotFound, "WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.", nil)
			return
		}
		wo, err := h.svc.repo.GetWorkOrder(r.Context(), parts[3])
		if err != nil {
			writeError(w, err)
			return
		}
		if wo == nil {
			writeError(w, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan."))
			return
		}
		asset, err := h.svc.repo.LookupAsset(r.Context(), wo.AssetID)
		if err != nil {
			writeError(w, err)
			return
		}
		if asset == nil || !canAccessAsset(actor, asset, requireVerify) {
			if recorder != nil {
				_ = recorder.RecordAudit(r.Context(), middleware.AuditEntry{
					ActorID: actor.UserID, ActorName: actor.FullName, ActorRole: string(actor.Role),
					Action: "ACCESS_DENIED", EntityType: "WORK_ORDER", EntityID: wo.ID,
					ReferenceNo: "WORK_ORDER_SCOPE_MISMATCH", Reason: "Cakupan divisi, area, atau izin verifikasi tidak sesuai.",
					IPAddress: middleware.ClientIP(r),
				})
			}
			response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki hak untuk pekerjaan pada divisi dan area aset ini.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequirePMScheduleScope resolves the schedule before allowing changes.
func (h *Handler) RequirePMScheduleScope(recorder middleware.AuditRecorder, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := middleware.ActorFromContext(r.Context())
		if !ok {
			response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk terlebih dahulu.", nil)
			return
		}
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) != 5 {
			response.Fail(w, http.StatusNotFound, "PM_SCHEDULE_NOT_FOUND", "Jadwal PM tidak ditemukan.", nil)
			return
		}
		schedule, err := h.svc.repo.GetPMSchedule(r.Context(), parts[3])
		if err != nil {
			writeError(w, err)
			return
		}
		if schedule == nil {
			writeError(w, errNotFound("PM_SCHEDULE_NOT_FOUND", "Jadwal PM tidak ditemukan."))
			return
		}
		asset, err := h.svc.repo.LookupAsset(r.Context(), schedule.AssetID)
		if err != nil {
			writeError(w, err)
			return
		}
		if asset == nil || !canAccessAsset(actor, asset, false) {
			if recorder != nil {
				_ = recorder.RecordAudit(r.Context(), middleware.AuditEntry{
					ActorID: actor.UserID, ActorName: actor.FullName, ActorRole: string(actor.Role),
					Action: "ACCESS_DENIED", EntityType: "PM_SCHEDULE", EntityID: schedule.ID,
					ReferenceNo: "PM_SCOPE_MISMATCH", Reason: "Cakupan divisi atau area tidak sesuai.",
					IPAddress: middleware.ClientIP(r),
				})
			}
			response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki akses ke jadwal PM untuk aset ini.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func canAccessAsset(actor middleware.Actor, asset *AssetRef, requireVerify bool) bool {
	for _, scope := range actor.Scopes {
		if (requireVerify && !scope.CanVerify) || scope.DivisionCode == "" || scope.DivisionCode != asset.DivisionCode {
			continue
		}
		if strings.TrimSpace(scope.AreaCode) == "" {
			return true
		}
		for _, area := range asset.AreaCodes {
			if strings.EqualFold(strings.TrimSpace(scope.AreaCode), strings.TrimSpace(area)) {
				return true
			}
		}
	}
	return false
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	// URS 4.1: Breakdown Reporting & K3 Escalation
	mux.HandleFunc("GET /api/v1/breakdowns", h.ListBreakdowns)
	mux.HandleFunc("POST /api/v1/breakdowns", h.ReportBreakdown)
	mux.HandleFunc("GET /api/v1/breakdowns/{id}/photos", h.ListBreakdownPhotos)
	mux.HandleFunc("POST /api/v1/breakdowns/{id}/photos", h.UploadBreakdownPhoto)
	mux.HandleFunc("GET /api/v1/breakdowns/{id}/photos/{photoID}", h.ReadBreakdownPhoto)

	// URS 4.2, 4.3, 4.8–4.12: Work Order Lifecycle, State Machine, Shift Logs & Materials
	mux.HandleFunc("GET /api/v1/work-orders", h.ListWorkOrders)
	mux.HandleFunc("POST /api/v1/work-orders", h.CreateWorkOrder)
	mux.HandleFunc("GET /api/v1/work-orders/{id}", h.GetWorkOrder)
	mux.HandleFunc("PATCH /api/v1/work-orders/{id}/eta", h.UpdateWorkOrderETA)
	mux.HandleFunc("PATCH /api/v1/work-orders/{id}/execution", h.UpdateWorkOrderExecution)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/shift-logs", h.CreateShiftLog)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/materials/request", h.RequestMaterial)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/materials/reconcile", h.ReconcileMaterial)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/submit", h.SubmitWorkOrder)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/verify", h.VerifyWorkOrder)
	mux.HandleFunc("POST /api/v1/work-orders/{id}/close", h.CloseWorkOrder)

	// URS 4.8–4.9: Spare Parts Master Reference
	mux.HandleFunc("GET /api/v1/spare-parts", h.ListSpareParts)

	// URS 4.4–4.5: Preventive Maintenance Plans & Schedules
	mux.HandleFunc("GET /api/v1/pm-plans", h.ListPMPlans)
	mux.HandleFunc("POST /api/v1/pm-plans", h.CreatePMPlan)
	mux.HandleFunc("GET /api/v1/pm-schedules", h.ListPMSchedules)
	mux.HandleFunc("PATCH /api/v1/pm-schedules/{id}/reschedule", h.ReschedulePMSchedule)
	mux.HandleFunc("POST /api/v1/pm-schedules/{id}/start", h.StartPMSchedule)

	// URS 4.6–4.7: Field Inspection Templates & Readings
	mux.HandleFunc("GET /api/v1/inspections/templates", h.ListInspectionTemplates)
	mux.HandleFunc("POST /api/v1/inspections/templates", h.CreateInspectionTemplate)
	mux.HandleFunc("GET /api/v1/inspections", h.ListInspections)
	mux.HandleFunc("POST /api/v1/inspections/{wo_id}/readings", h.RecordInspectionReadings)
}

func decodeJSON(r *http.Request, dst any, allowEmpty bool) error {
	if r.Body == nil {
		if allowEmpty {
			return nil
		}
		return errValidation("Request body JSON wajib diisi.", nil)
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) && allowEmpty {
			return nil
		}
		return errValidation("Format JSON request body tidak valid.", nil)
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	var derr *DomainError
	if errors.As(err, &derr) {
		response.Fail(w, derr.HTTPStatus, derr.Code, derr.Message, derr.Fields)
		return
	}
	response.Fail(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal pada modul pemeliharaan.", nil)
}

// --- URS 4.1 Handlers ---

func (h *Handler) ListBreakdowns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := BreakdownFilter{
		Status:             strings.TrimSpace(q.Get("status")),
		Priority:           strings.TrimSpace(q.Get("priority")),
		OperatingCondition: strings.TrimSpace(q.Get("operating_condition")),
		AssetID:            strings.TrimSpace(q.Get("asset_id")),
	}
	if raw := strings.TrimSpace(q.Get("is_safety_hazard")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			filter.IsSafetyHazard = &b
		}
	}
	items, err := h.svc.ListBreakdowns(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"urs_ref": []string{"4.1"},
		"mode":    h.svc.Mode(),
		"count":   len(items),
		"items":   items,
	})
}

func (h *Handler) ReportBreakdown(w http.ResponseWriter, r *http.Request) {
	var req CreateBreakdownRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.svc.CreateBreakdown(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, created)
}

// --- URS 4.2, 4.3, 4.8–4.12 Handlers ---

func (h *Handler) ListWorkOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := WorkOrderFilter{
		Status:     strings.TrimSpace(q.Get("status")),
		WOType:     strings.TrimSpace(q.Get("wo_type")),
		Priority:   strings.TrimSpace(q.Get("priority")),
		DivisionID: strings.TrimSpace(q.Get("division_id")),
		AssetID:    strings.TrimSpace(q.Get("asset_id")),
	}
	items, summary, err := h.svc.ListWorkOrders(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"module":  "module-3-maintenance-operations",
		"urs_ref": []string{"4.2", "4.10"},
		"mode":    h.svc.Mode(),
		"count":   len(items),
		"summary": summary,
		"items":   items,
	})
}

func (h *Handler) CreateWorkOrder(w http.ResponseWriter, r *http.Request) {
	var req CreateWorkOrderRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.svc.CreateWorkOrder(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, created)
}

func (h *Handler) GetWorkOrder(w http.ResponseWriter, r *http.Request) {
	detail, err := h.svc.GetWorkOrderDetail(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, detail)
}

func (h *Handler) UpdateWorkOrderETA(w http.ResponseWriter, r *http.Request) {
	var req UpdateETARequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	wo, hist, err := h.svc.UpdateWorkOrderETA(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"work_order":  wo,
		"eta_history": hist,
	})
}

func (h *Handler) UpdateWorkOrderExecution(w http.ResponseWriter, r *http.Request) {
	var req UpdateExecutionRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	wo, err := h.svc.UpdateWorkOrderExecution(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, wo)
}

func (h *Handler) CreateShiftLog(w http.ResponseWriter, r *http.Request) {
	var req CreateShiftLogRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	log, err := h.svc.CreateShiftLog(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, log)
}

func (h *Handler) ListSpareParts(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListSpareParts(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"urs_ref": []string{"4.8", "4.9"},
		"mode":    h.svc.Mode(),
		"count":   len(items),
		"items":   items,
	})
}

func (h *Handler) RequestMaterial(w http.ResponseWriter, r *http.Request) {
	var req MaterialRequestInput
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.svc.RequestMaterial(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, res)
}

func (h *Handler) ReconcileMaterial(w http.ResponseWriter, r *http.Request) {
	var req MaterialReconcileInput
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.svc.ReconcileMaterial(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, res)
}

func (h *Handler) SubmitWorkOrder(w http.ResponseWriter, r *http.Request) {
	var req SubmitWorkOrderRequest
	if err := decodeJSON(r, &req, true); err != nil {
		writeError(w, err)
		return
	}
	wo, err := h.svc.SubmitWorkOrder(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, wo)
}

func (h *Handler) VerifyWorkOrder(w http.ResponseWriter, r *http.Request) {
	var req VerifyWorkOrderRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	wo, err := h.svc.VerifyWorkOrder(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, wo)
}

func (h *Handler) CloseWorkOrder(w http.ResponseWriter, r *http.Request) {
	var req CloseWorkOrderRequest
	if err := decodeJSON(r, &req, true); err != nil {
		writeError(w, err)
		return
	}
	wo, err := h.svc.CloseWorkOrder(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, wo)
}

// --- URS 4.4 & 4.5 Handlers ---

func (h *Handler) ListPMPlans(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := PMPlanFilter{
		AssetID:       strings.TrimSpace(q.Get("asset_id")),
		ScheduleBasis: strings.TrimSpace(q.Get("schedule_basis")),
	}
	if y, err := strconv.Atoi(strings.TrimSpace(q.Get("plan_year"))); err == nil {
		filter.PlanYear = y
	}
	if raw := strings.TrimSpace(q.Get("is_active")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			filter.IsActive = &b
		}
	}
	items, err := h.svc.ListPMPlans(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"urs_ref": []string{"4.4"},
		"mode":    h.svc.Mode(),
		"count":   len(items),
		"items":   items,
	})
}

func (h *Handler) CreatePMPlan(w http.ResponseWriter, r *http.Request) {
	var req CreatePMPlanRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.svc.CreatePMPlan(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, created)
}

func (h *Handler) ListPMSchedules(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := PMScheduleFilter{
		Status:   strings.TrimSpace(q.Get("status")),
		AssetID:  strings.TrimSpace(q.Get("asset_id")),
		PMPlanID: strings.TrimSpace(q.Get("pm_plan_id")),
	}
	items, err := h.svc.ListPMSchedules(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"urs_ref": []string{"4.4", "4.5"},
		"mode":    h.svc.Mode(),
		"count":   len(items),
		"items":   items,
	})
}

func (h *Handler) ReschedulePMSchedule(w http.ResponseWriter, r *http.Request) {
	var req ReschedulePMRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	updated, err := h.svc.ReschedulePMSchedule(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, updated)
}

func (h *Handler) StartPMSchedule(w http.ResponseWriter, r *http.Request) {
	var req StartPMRequest
	if err := decodeJSON(r, &req, true); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.svc.StartPMSchedule(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, res)
}

// --- URS 4.6 & 4.7 Handlers ---

func (h *Handler) ListInspectionTemplates(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := InspectionTemplateFilter{
		AssetID:   strings.TrimSpace(q.Get("asset_id")),
		AssetType: strings.TrimSpace(q.Get("asset_type")),
		Frequency: strings.TrimSpace(q.Get("frequency")),
	}
	items, err := h.svc.ListInspectionTemplates(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"urs_ref": []string{"4.6"},
		"mode":    h.svc.Mode(),
		"count":   len(items),
		"items":   items,
	})
}

func (h *Handler) CreateInspectionTemplate(w http.ResponseWriter, r *http.Request) {
	var req CreateInspectionTemplateRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.svc.CreateInspectionTemplate(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, created)
}

func (h *Handler) ListInspections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.svc.ListInspections(r.Context(), strings.TrimSpace(q.Get("status")), strings.TrimSpace(q.Get("asset_id")))
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"urs_ref": []string{"4.6", "4.7"},
		"mode":    h.svc.Mode(),
		"count":   len(items),
		"items":   items,
	})
}

func (h *Handler) RecordInspectionReadings(w http.ResponseWriter, r *http.Request) {
	var req RecordReadingsRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.svc.RecordInspectionReadings(r.Context(), r.PathValue("wo_id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, res)
}
