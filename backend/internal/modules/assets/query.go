package assets

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

const assetQueryFields = `
	a.id, a.asset_code, a.qr_code_value, a.name, a.asset_type, a.category,
	d.code AS division_code, d.name AS division_name,
	a.area_id, p.name AS area_name, a.location_detail, a.line_name,
	a.manufacturer, a.model, a.serial_number, a.manufacture_year, a.installation_date,
	a.criticality, a.status, a.operating_hours, a.is_gxp_relevant, a.version,
	a.deactivated_at, a.deactivation_note, a.created_at, a.updated_at
`

const assetQueryDetailFields = assetQueryFields + `,
	a.technical_specs,
	COALESCE((
		SELECT jsonb_agg(to_jsonb(document) ORDER BY document.uploaded_at DESC, document.id)
		FROM (
			SELECT id, doc_type, title, mime_type, size_bytes, uploaded_at
			FROM asset_documents
			WHERE asset_id = a.id
		) AS document
	), '[]'::jsonb) AS documents
`

const assetQueryTables = `
	FROM assets a
	JOIN divisions d ON d.id = a.division_id
	LEFT JOIN plants_areas p ON p.id = a.area_id
`

const assetListSQL = `
	WITH matching_assets AS (
		SELECT ` + assetQueryFields + assetQueryTables + `
		WHERE (
			$1 = '' OR strpos(lower(a.asset_code), lower($1)) > 0
			OR strpos(lower(a.name), lower($1)) > 0 OR a.id::text = lower($1)
		)
		AND ($2 = '' OR d.code = $2)
		AND ($3 = '' OR a.area_id = NULLIF($3, '')::uuid)
		AND ($4 = '' OR lower(a.asset_type) = lower($4))
		AND ($5 = '' OR lower(a.category) = lower($5))
		AND ($6 = '' OR a.criticality = $6)
		AND ($7 = '' OR a.status = $7)
		AND (
			$8 = '' OR strpos(lower(COALESCE(p.name, '')), lower($8)) > 0
			OR strpos(lower(COALESCE(a.location_detail, '')), lower($8)) > 0
			OR strpos(lower(COALESCE(a.line_name, '')), lower($8)) > 0
		)
		AND ($9::text[] IS NULL OR d.code = ANY($9))
	), paged_assets AS (
		SELECT *
		FROM matching_assets
		ORDER BY asset_code, id
		LIMIT $11::integer OFFSET $12::bigint
	)
	SELECT jsonb_build_object(
		'items', COALESCE((SELECT jsonb_agg(to_jsonb(paged_assets) ORDER BY asset_code, id) FROM paged_assets), '[]'::jsonb),
		'page', $10::integer,
		'page_size', $11::integer,
		'total', (SELECT count(*) FROM matching_assets)
	)
`

type assetQueryPage struct {
	page int
	size int
}

func readAssetQueryPage(params url.Values) (assetQueryPage, map[string]string) {
	page := assetQueryPage{page: 1, size: 20}
	fields := make(map[string]string)
	for _, item := range []struct {
		key    string
		max    int
		target *int
	}{
		{"page", 1_000_000, &page.page},
		{"page_size", 100, &page.size},
	} {
		if raw := params.Get(item.key); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 || value > item.max {
				fields[item.key] = "Nilai halaman harus berupa angka dalam rentang yang diizinkan."
			} else {
				*item.target = value
			}
		}
	}
	return page, fields
}

func assetQueryValidUUID(value string) bool {
	var id pgtype.UUID
	if id.Scan(value) != nil || !id.Valid {
		return false
	}
	return len(value) == 32 || strings.EqualFold(value, id.String())
}

func assetQueryDivisionScope(r *http.Request) []string {
	// Unauthenticated access exists only for the loopback preview. If Track 1
	// supplies an actor, an empty division scope grants access to no records.
	actor, authorized := middleware.ActorFromContext(r.Context())
	if !authorized {
		return nil
	}
	if actor.Role == "MANAGER" {
		return nil
	}
	codes := make([]string, 0, len(actor.Divisions))
	for _, code := range actor.Divisions {
		codes = append(codes, string(code))
	}
	return codes
}

func (h *Handler) assetQueryAvailable(w http.ResponseWriter) bool {
	if !h.registrationPreview {
		response.Fail(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Data aset tersedia dalam mode uji lokal.", nil)
		return false
	}
	if h.store == nil || h.store.DB == nil {
		response.Fail(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Basis data aset belum tersedia.", nil)
		return false
	}
	return true
}

func writeAssetQueryJSON(w http.ResponseWriter, data []byte, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		response.Fail(w, http.StatusNotFound, "ASSET_NOT_FOUND", "Aset tidak ditemukan.", nil)
	case err != nil:
		log.Printf("module 2 asset read failed: %v", err)
		response.Fail(w, http.StatusInternalServerError, "ASSET_READ_FAILED", "Data aset belum bisa dimuat. Coba lagi.", nil)
	default:
		response.JSON(w, http.StatusOK, json.RawMessage(data))
	}
}

func (h *Handler) QueryAssets(w http.ResponseWriter, r *http.Request) {
	if !h.assetQueryAvailable(w) {
		return
	}
	params := r.URL.Query()
	page, fields := readAssetQueryPage(params)
	filters := make([]any, 0, 12)
	for _, filter := range []struct {
		key   string
		limit int
	}{
		{"q", 200}, {"division_code", 32}, {"area_id", 36}, {"asset_type", 64},
		{"category", 100}, {"criticality", 20}, {"status", 24}, {"location", 200},
	} {
		value := strings.TrimSpace(params.Get(filter.key))
		if utf8.RuneCountInString(value) > filter.limit || strings.ContainsRune(value, 0) {
			fields[filter.key] = "Nilai filter tidak valid."
		}
		switch filter.key {
		case "area_id":
			if value != "" && !assetQueryValidUUID(value) {
				fields[filter.key] = "Pilih area yang valid."
			}
		case "division_code", "criticality", "status":
			value = strings.ToUpper(value)
		}
		filters = append(filters, value)
	}
	if len(fields) > 0 {
		response.Fail(w, http.StatusBadRequest, "VALIDATION_ERROR", "Periksa kembali filter aset.", fields)
		return
	}
	filters = append(filters, assetQueryDivisionScope(r), page.page, page.size, int64(page.page-1)*int64(page.size))

	var data []byte
	err := h.store.DB.QueryRowContext(r.Context(), assetListSQL, filters...).Scan(&data)
	writeAssetQueryJSON(w, data, err)
}

func (h *Handler) QueryAssetDetail(w http.ResponseWriter, r *http.Request) {
	if !h.assetQueryAvailable(w) {
		return
	}
	id := r.PathValue("id")
	if !assetQueryValidUUID(id) {
		response.Fail(w, http.StatusBadRequest, "INVALID_ASSET_ID", "Asset ID tidak valid.", nil)
		return
	}
	const query = `
		SELECT to_jsonb(asset)
		FROM (
			SELECT ` + assetQueryDetailFields + assetQueryTables + `
			WHERE a.id = $1::uuid AND ($2::text[] IS NULL OR d.code = ANY($2))
		) AS asset
	`
	var data []byte
	err := h.store.DB.QueryRowContext(r.Context(), query, id, assetQueryDivisionScope(r)).Scan(&data)
	writeAssetQueryJSON(w, data, err)
}

func (h *Handler) QueryAssetByQR(w http.ResponseWriter, r *http.Request) {
	if !h.assetQueryAvailable(w) {
		return
	}
	qr := strings.TrimSpace(r.PathValue("qr"))
	if qr == "" || utf8.RuneCountInString(qr) > 128 || strings.ContainsRune(qr, 0) {
		response.Fail(w, http.StatusBadRequest, "INVALID_QR_CODE", "Nilai QR atau barcode tidak valid.", nil)
		return
	}
	const query = `
		SELECT to_jsonb(asset)
		FROM (
			SELECT ` + assetQueryDetailFields + assetQueryTables + `
			WHERE a.qr_code_value = $1 AND ($2::text[] IS NULL OR d.code = ANY($2))
		) AS asset
	`
	var data []byte
	err := h.store.DB.QueryRowContext(r.Context(), query, qr, assetQueryDivisionScope(r)).Scan(&data)
	writeAssetQueryJSON(w, data, err)
}
