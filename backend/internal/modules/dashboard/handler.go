package dashboard

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

// Handler owns Track 2 endpoints: Modul 1 Dashboard & Analitik (URS 2.1–2.9) + Pelaporan (URS 5.1–5.5).
type Handler struct {
	store *database.Store
}

func NewHandler(store *database.Store) *Handler {
	return &Handler{store: store}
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

func handleQueryError(w http.ResponseWriter, r *http.Request, endpoint, clientMsg string, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(r.Context().Err(), context.Canceled) {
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

	data, err := fetchOverview(r.Context(), h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, "overview", "Gagal memuat ringkasan dashboard.", err)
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

	data, err := fetchKPIDefinitions(r.Context(), h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, "kpi", "Gagal memuat definisi KPI.", err)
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

	data, err := fetchBreakdownDowntime(r.Context(), h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, "breakdown-downtime", "Gagal memuat data breakdown dan downtime.", err)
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

	data, err := fetchMaintenanceCosts(r.Context(), h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, "costs", "Gagal memuat data biaya pemeliharaan.", err)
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

	data, err := fetchSpareParts(r.Context(), h.store.DB, filter)
	if err != nil {
		handleQueryError(w, r, "spare-parts", "Gagal memuat data analitik spare part.", err)
		return
	}
	response.JSON(w, http.StatusOK, data)
}
