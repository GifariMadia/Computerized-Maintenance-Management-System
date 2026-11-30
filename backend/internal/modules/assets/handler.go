package assets

import (
	"net/http"
	"strings"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

// Handler owns Track 3 endpoints: Modul 2 Data Aset, Spesifikasi Mesin & Kartu Mesin (URS 3.1–3.6).
type Handler struct {
	store               *database.Store
	registrationPreview bool
}

func NewHandler(store *database.Store, registrationPreview bool) *Handler {
	return &Handler{store: store, registrationPreview: registrationPreview}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/assets", h.ListAssets)
	mux.HandleFunc("POST /api/v1/assets", h.CreateAsset)
	mux.HandleFunc("PATCH /api/v1/assets/{id}", h.UpdateAsset)
	mux.HandleFunc("POST /api/v1/assets/{id}/documents", h.UploadAssetDocument)
	mux.HandleFunc("POST /api/v1/assets/{id}/change-requests", h.RequestAssetChange)
	mux.HandleFunc("POST /api/v1/assets/{id}/change-requests/{requestId}/review", h.ReviewAssetChange)
	mux.HandleFunc("POST /api/v1/assets/{id}/deactivate", h.RequestDeactivation)

	// "qr" is a reserved path segment. ServeMux cannot register /qr/{qr}
	// alongside /{id}/machine-card on the same mux.
	qr := http.NewServeMux()
	qr.HandleFunc("GET /api/v1/assets/qr/{qr}", h.QueryAssetByQR)

	read := http.NewServeMux()
	read.HandleFunc("GET /api/v1/assets/references", h.AssetReferences)
	read.HandleFunc("GET /api/v1/assets/{id}", h.GetAssetDetail)
	read.HandleFunc("GET /api/v1/assets/{id}/machine-card", h.GetMachineCard)
	read.HandleFunc("GET /api/v1/assets/{id}/documents/{documentId}", h.DownloadAssetDocument)
	read.HandleFunc("GET /api/v1/assets/{id}/change-requests", h.ListAssetChangeRequests)
	mux.HandleFunc("GET /api/v1/assets/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.EscapedPath(), "/api/v1/assets/qr/") {
			qr.ServeHTTP(w, r)
			return
		}
		read.ServeHTTP(w, r)
	})
}

func (h *Handler) ListAssets(w http.ResponseWriter, r *http.Request) {
	if h.registrationPreview {
		h.QueryAssets(w, r)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"module":  "module-2-assets-machine-card",
		"owner":   "Lovi (Teknik Elektro)",
		"urs_ref": []string{"3.1"},
		"items":   []any{},
		"note":    "Stub endpoint ready for Track 3 (Lovi) PostgreSQL implementation.",
	})
}

func (h *Handler) GetAssetDetail(w http.ResponseWriter, r *http.Request) {
	if h.registrationPreview {
		h.QueryAssetDetail(w, r)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"asset_id": r.PathValue("id"),
		"urs_ref":  []string{"3.3"},
		"note":     "Detail & Spesifikasi Mesin stub (Track 3 - Lovi).",
	})
}

func (h *Handler) GetMachineCard(w http.ResponseWriter, r *http.Request) {
	if h.registrationPreview {
		h.QueryMachineCard(w, r)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"asset_id":   r.PathValue("id"),
		"urs_ref":    []string{"3.4"},
		"history":    []any{},
		"components": []any{},
		"note":       "Kartu Mesin stub (Track 3 - Lovi).",
	})
}
