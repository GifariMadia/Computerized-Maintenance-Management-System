package assets

import (
	"net/http"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

type assetAreaReference struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Site     string `json:"site"`
	ParentID string `json:"parent_id,omitempty"`
}

func (h *Handler) AssetReferences(w http.ResponseWriter, r *http.Request) {
	if !h.assetPreviewDatabase(w) {
		return
	}
	rows, err := h.store.DB.QueryContext(r.Context(), `
		SELECT id::text, code, name, site, COALESCE(parent_id::text, '')
		FROM plants_areas WHERE is_active ORDER BY site, name, code
	`)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, "REFERENCE_READ_FAILED", "Daftar area belum dapat dimuat.", nil)
		return
	}
	defer rows.Close()
	areas := make([]assetAreaReference, 0)
	for rows.Next() {
		var area assetAreaReference
		if err := rows.Scan(&area.ID, &area.Code, &area.Name, &area.Site, &area.ParentID); err != nil {
			response.Fail(w, http.StatusInternalServerError, "REFERENCE_READ_FAILED", "Daftar area belum dapat dimuat.", nil)
			return
		}
		areas = append(areas, area)
	}
	if err := rows.Err(); err != nil {
		response.Fail(w, http.StatusInternalServerError, "REFERENCE_READ_FAILED", "Daftar area belum dapat dimuat.", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"areas": areas})
}
