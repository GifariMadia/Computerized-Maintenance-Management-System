package maintenance

import (
	"database/sql"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

const maxBreakdownPhotoBytes = 5 << 20

type breakdownPhoto struct {
	ID          string    `json:"id"`
	Phase       string    `json:"phase"`
	WorkOrderID *string   `json:"work_order_id,omitempty"`
	MimeType    string    `json:"mime_type"`
	SizeBytes   int       `json:"size_bytes"`
	UploadedBy  string    `json:"uploaded_by"`
	UploadedAt  time.Time `json:"uploaded_at"`
}

// Resolve through the scoped list so photo access follows the asset's division and area.
func (h *Handler) photoReport(w http.ResponseWriter, r *http.Request) (*BreakdownReport, bool) {
	if _, ok := middleware.ActorFromContext(r.Context()); !ok {
		response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk terlebih dahulu.", nil)
		return nil, false
	}
	items, err := h.svc.ListBreakdowns(r.Context(), BreakdownFilter{})
	if err != nil {
		writeError(w, err)
		return nil, false
	}
	for _, item := range items {
		if item.ID == r.PathValue("id") {
			return &item, true
		}
	}
	response.Fail(w, http.StatusNotFound, "BREAKDOWN_NOT_FOUND", "Laporan tidak ditemukan atau tidak dapat diakses.", nil)
	return nil, false
}

func (h *Handler) photoDatabase(w http.ResponseWriter) bool {
	if h.store == nil || h.store.DB == nil {
		response.Fail(w, http.StatusServiceUnavailable, "PHOTO_STORAGE_UNAVAILABLE", "Penyimpanan foto belum tersedia.", nil)
		return false
	}
	return true
}

func (h *Handler) ListBreakdownPhotos(w http.ResponseWriter, r *http.Request) {
	report, ok := h.photoReport(w, r)
	if !ok || !h.photoDatabase(w) {
		return
	}
	rows, err := h.store.DB.QueryContext(r.Context(), `SELECT id::text, phase, work_order_id::text, mime_type, size_bytes, uploaded_by::text, uploaded_at FROM breakdown_photos WHERE breakdown_id=$1 ORDER BY uploaded_at, id`, report.ID)
	if err != nil {
		log.Printf("breakdown photo list failed (%T)", err)
		writeError(w, err)
		return
	}
	defer rows.Close()
	items := make([]breakdownPhoto, 0)
	for rows.Next() {
		var p breakdownPhoto
		var woID sql.NullString
		if err = rows.Scan(&p.ID, &p.Phase, &woID, &p.MimeType, &p.SizeBytes, &p.UploadedBy, &p.UploadedAt); err != nil {
			writeError(w, err)
			return
		}
		if woID.Valid {
			p.WorkOrderID = &woID.String
		}
		items = append(items, p)
	}
	if err = rows.Err(); err != nil {
		writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) UploadBreakdownPhoto(w http.ResponseWriter, r *http.Request) {
	report, ok := h.photoReport(w, r)
	if !ok || !h.photoDatabase(w) {
		return
	}
	// Browsers cannot send this custom header cross-origin without a CORS preflight.
	if r.Header.Get("Origin") != "" && strings.TrimSpace(r.Header.Get("Idempotency-Key")) == "" {
		response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Unggah foto melalui aplikasi CMMS.", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBreakdownPhotoBytes+(64<<10))
	if err := r.ParseMultipartForm(maxBreakdownPhotoBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Fail(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Ukuran foto maksimal 5 MiB.", nil)
		} else {
			response.Fail(w, http.StatusBadRequest, "INVALID_PHOTO", "Foto tidak dapat dibaca.", nil)
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	phase := strings.ToUpper(strings.TrimSpace(r.FormValue("phase")))
	woID := strings.TrimSpace(r.FormValue("work_order_id"))
	if (phase != "BEFORE" && phase != "AFTER") || (phase == "BEFORE" && woID != "") || (phase == "AFTER" && woID == "") {
		response.Fail(w, http.StatusBadRequest, "INVALID_PHOTO_PHASE", "Pilih foto sebelum atau sesudah pada pekerjaan yang sesuai.", nil)
		return
	}
	if phase == "AFTER" {
		wo, err := h.svc.repo.GetWorkOrder(r.Context(), woID)
		if err != nil {
			writeError(w, err)
			return
		}
		if wo == nil || wo.BreakdownReportID == nil || *wo.BreakdownReportID != report.ID {
			response.Fail(w, http.StatusBadRequest, "INVALID_WORK_ORDER", "Work Order tidak terhubung dengan laporan ini.", nil)
			return
		}
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_PHOTO", "Pilih foto terlebih dahulu.", nil)
		return
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxBreakdownPhotoBytes+1))
	if err != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_PHOTO", "Foto tidak dapat dibaca.", nil)
		return
	}
	if len(content) > maxBreakdownPhotoBytes {
		response.Fail(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Ukuran foto maksimal 5 MiB.", nil)
		return
	}
	mimeType := http.DetectContentType(content)
	if mimeType != "image/jpeg" && mimeType != "image/png" && mimeType != "image/webp" {
		response.Fail(w, http.StatusUnsupportedMediaType, "INVALID_PHOTO_TYPE", "Gunakan foto JPEG, PNG, atau WebP.", nil)
		return
	}
	actor, _ := middleware.ActorFromContext(r.Context())
	var p breakdownPhoto
	var storedWO sql.NullString
	err = h.store.DB.QueryRowContext(r.Context(), `INSERT INTO breakdown_photos (breakdown_id, work_order_id, phase, mime_type, size_bytes, content, uploaded_by)
		SELECT b.id, NULLIF($2::text,'')::uuid, $3::text, $4, $5, $6, $7::uuid FROM breakdown_reports b
		WHERE b.id::text=$1 AND (($3::text='BEFORE' AND b.status NOT IN ('RESOLVED','CANCELLED')) OR
		($3::text='AFTER' AND EXISTS (SELECT 1 FROM work_orders w WHERE w.id::text=$2::text AND w.breakdown_report_id=b.id AND w.status NOT IN ('CLOSED','CANCELLED'))))
		RETURNING id::text, phase, work_order_id::text, mime_type, size_bytes, uploaded_by::text, uploaded_at`,
		report.ID, woID, phase, mimeType, len(content), content, actor.UserID).Scan(&p.ID, &p.Phase, &storedWO, &p.MimeType, &p.SizeBytes, &p.UploadedBy, &p.UploadedAt)
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(w, http.StatusConflict, "PHOTO_NOT_ALLOWED", "Foto tidak dapat ditambahkan pada laporan atau pekerjaan yang sudah selesai.", nil)
		return
	}
	if err != nil {
		log.Printf("breakdown photo save failed (%T)", err)
		writeError(w, err)
		return
	}
	if storedWO.Valid {
		p.WorkOrderID = &storedWO.String
	}
	response.JSON(w, http.StatusCreated, p)
}

func (h *Handler) ReadBreakdownPhoto(w http.ResponseWriter, r *http.Request) {
	report, ok := h.photoReport(w, r)
	if !ok || !h.photoDatabase(w) {
		return
	}
	var content []byte
	var mimeType string
	err := h.store.DB.QueryRowContext(r.Context(), `SELECT mime_type,content FROM breakdown_photos WHERE breakdown_id=$1 AND id::text=$2`, report.ID, r.PathValue("photoID")).Scan(&mimeType, &content)
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(w, http.StatusNotFound, "PHOTO_NOT_FOUND", "Foto tidak ditemukan.", nil)
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	_, _ = w.Write(content)
}
