package dashboard

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

// DefaultRequestTimeout caps individual dashboard HTTP requests so slow or stalled
// analytics queries do not tie up workers indefinitely (Phase 3.5 — T2-35-03).
const DefaultRequestTimeout = 12 * time.Second

// Handler owns Track 2 endpoints: Modul 1 Dashboard & Analitik (URS 2.1–2.9) + Pelaporan (URS 5.1–5.5).
type Handler struct {
	store          *database.Store
	requestTimeout time.Duration
}

func NewHandler(store *database.Store) *Handler {
	return &Handler{
		store:          store,
		requestTimeout: DefaultRequestTimeout,
	}
}

func newHandlerWithTimeout(store *database.Store, timeout time.Duration) *Handler {
	if timeout <= 0 {
		timeout = DefaultRequestTimeout
	}
	return &Handler{
		store:          store,
		requestTimeout: timeout,
	}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/dashboard/overview", h.Overview)
	mux.HandleFunc("GET /api/v1/dashboard/kpi", h.KPI)
	mux.HandleFunc("GET /api/v1/dashboard/breakdown-downtime", h.BreakdownDowntime)
	mux.HandleFunc("GET /api/v1/dashboard/costs", h.MaintenanceCosts)
	mux.HandleFunc("GET /api/v1/dashboard/spare-parts", h.SparePartAnalysis)
}

func (h *Handler) dbAvailable() bool {
	return h.store != nil && h.store.DB != nil
}

func (h *Handler) withRequestTimeout(r *http.Request) (context.Context, context.CancelFunc) {
	timeout := h.requestTimeout
	if timeout <= 0 {
		timeout = DefaultRequestTimeout
	}
	return context.WithTimeout(r.Context(), timeout)
}

func handleQueryError(w http.ResponseWriter, r *http.Request, ctx context.Context, endpoint, clientMsg string, err error) {
	if errors.Is(r.Context().Err(), context.Canceled) {
		log.Printf("[CMMS-API] dashboard %s canceled by client: %v", endpoint, err)
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		log.Printf("[CMMS-API] dashboard %s timed out: %v", endpoint, err)
		response.Fail(
			w,
			http.StatusGatewayTimeout,
			"DASHBOARD_QUERY_TIMEOUT",
			"Permintaan dashboard melebihi batas waktu. Silakan coba lagi.",
			nil,
		)
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		log.Printf("[CMMS-API] dashboard %s canceled: %v", endpoint, err)
		return
	}
	log.Printf("[CMMS-API] dashboard %s query failed: %v", endpoint, err)
	response.Fail(w, http.StatusInternalServerError, "DASHBOARD_QUERY_FAILED", clientMsg, nil)
}

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	filter, fields := parseFilter(r)
	if fields != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter filter dashboard tidak valid.", fields)
		return
	}

	if !h.dbAvailable() {
		response.JSON(w, http.StatusOK, OverviewResponse{
			Module:             "module-1-dashboard-analytics",
			Owner:              "Rainer (Teknik Industri)",
			URSRef:             []string{"2.1", "2.2", "2.3"},
			Summary:            OverviewSummary{},
			AssetsByStatus:     []AssetStatusCount{},
			WorkOrdersByStatus: []WorkOrderStatusCount{},
			Note:               "Database belum terhubung; metrik bernilai null hingga koneksi DB aktif.",
		})
		return
	}

	ctx, cancel := h.withRequestTimeout(r)
	defer cancel()

	data, err := fetchOverview(ctx, h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, ctx, "overview", "Gagal memuat ringkasan dashboard.", err)
		return
	}
	if ctx.Err() != nil {
		handleQueryError(w, r, ctx, "overview", "Gagal memuat ringkasan dashboard.", ctx.Err())
		return
	}
	response.JSON(w, http.StatusOK, data)
}

func (h *Handler) KPI(w http.ResponseWriter, r *http.Request) {
	filter, fields := parseFilter(r)
	if fields != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter filter dashboard tidak valid.", fields)
		return
	}

	if !h.dbAvailable() {
		response.JSON(w, http.StatusOK, KPIResponse{
			URSRef: []string{"2.4", "2.7"},
			Metrics: []KPIMetricItem{
				{Code: "MTTR", Unit: strPtr("hours"), Status: "DATA_UNAVAILABLE", DefinitionApproved: false},
				{Code: "MTBF", Unit: strPtr("hours"), Status: "DATA_UNAVAILABLE", DefinitionApproved: false},
				{Code: "PM_COMPLIANCE", Unit: strPtr("%"), Status: "DATA_UNAVAILABLE", DefinitionApproved: false},
			},
		})
		return
	}

	ctx, cancel := h.withRequestTimeout(r)
	defer cancel()

	data, err := fetchKPIDefinitions(ctx, h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, ctx, "kpi", "Gagal memuat definisi KPI.", err)
		return
	}
	if ctx.Err() != nil {
		handleQueryError(w, r, ctx, "kpi", "Gagal memuat definisi KPI.", ctx.Err())
		return
	}
	response.JSON(w, http.StatusOK, data)
}

func (h *Handler) BreakdownDowntime(w http.ResponseWriter, r *http.Request) {
	filter, fields := parseFilter(r)
	if fields != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter filter dashboard tidak valid.", fields)
		return
	}

	if !h.dbAvailable() {
		response.JSON(w, http.StatusOK, BreakdownDowntimeResponse{
			URSRef: []string{"2.4"},
			Items:  []BreakdownDowntimeItem{},
		})
		return
	}

	ctx, cancel := h.withRequestTimeout(r)
	defer cancel()

	data, err := fetchBreakdownDowntime(ctx, h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, ctx, "breakdown-downtime", "Gagal memuat data breakdown dan downtime.", err)
		return
	}
	if ctx.Err() != nil {
		handleQueryError(w, r, ctx, "breakdown-downtime", "Gagal memuat data breakdown dan downtime.", ctx.Err())
		return
	}
	response.JSON(w, http.StatusOK, data)
}

func (h *Handler) MaintenanceCosts(w http.ResponseWriter, r *http.Request) {
	filter, fields := parseFilter(r)
	if fields != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter filter dashboard tidak valid.", fields)
		return
	}

	if !h.dbAvailable() {
		response.JSON(w, http.StatusOK, MaintenanceCostResponse{
			URSRef:  []string{"2.5", "2.9"},
			Summary: &MaintenanceCostSummary{},
			Items:   []MaintenanceCostItem{},
		})
		return
	}

	ctx, cancel := h.withRequestTimeout(r)
	defer cancel()

	data, err := fetchMaintenanceCosts(ctx, h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, ctx, "costs", "Gagal memuat data biaya pemeliharaan.", err)
		return
	}
	if ctx.Err() != nil {
		handleQueryError(w, r, ctx, "costs", "Gagal memuat data biaya pemeliharaan.", ctx.Err())
		return
	}
	response.JSON(w, http.StatusOK, data)
}

func (h *Handler) SparePartAnalysis(w http.ResponseWriter, r *http.Request) {
	filter, fields := parseFilter(r)
	if fields != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter filter dashboard tidak valid.", fields)
		return
	}

	if !h.dbAvailable() {
		response.JSON(w, http.StatusOK, SparePartAnalysisResponse{
			URSRef: []string{"2.6"},
			Summary: &SparePartUsageSummary{
				DateBasis: "transacted_at",
			},
			MonthlyTrends: []SparePartTrendItem{},
			YearlyTrends:  []SparePartTrendItem{},
			Items:         []SparePartAnalysisItem{},
		})
		return
	}

	ctx, cancel := h.withRequestTimeout(r)
	defer cancel()

	data, err := fetchSpareParts(ctx, h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, ctx, "spare-parts", "Gagal memuat data analitik spare part.", err)
		return
	}
	if ctx.Err() != nil {
		handleQueryError(w, r, ctx, "spare-parts", "Gagal memuat data analitik spare part.", ctx.Err())
		return
	}
	response.JSON(w, http.StatusOK, data)
}
