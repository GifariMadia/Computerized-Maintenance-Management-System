package assets

import (
	"database/sql"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

const maxAssetDocumentBytes = 10 << 20

type uploadedAssetDocument struct {
	ID         string    `json:"id"`
	DocType    string    `json:"doc_type"`
	Title      string    `json:"title"`
	MimeType   string    `json:"mime_type"`
	SizeBytes  int64     `json:"size_bytes"`
	UploadedAt time.Time `json:"uploaded_at"`
}

func (h *Handler) assetPreviewDatabase(w http.ResponseWriter) bool {
	if !h.registrationPreview {
		response.Fail(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Fitur aset tersedia dalam mode uji lokal.", nil)
		return false
	}
	if h.store == nil || h.store.DB == nil {
		response.Fail(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Basis data aset belum tersedia.", nil)
		return false
	}
	return true
}

func assetDocumentSuffix(contentType string) string {
	switch contentType {
	case "application/pdf":
		return ".pdf"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	}
	return ""
}

func validAssetDocumentID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil && id.Valid
}

func (h *Handler) UploadAssetDocument(w http.ResponseWriter, r *http.Request) {
	if !h.assetPreviewDatabase(w) {
		return
	}
	// Multipart requests can be sent by a form on another site without a CORS preflight.
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Scheme != "http" ||
			(parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "localhost" && parsed.Hostname() != "::1") {
			response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Unggah lampiran melalui aplikasi lokal.", nil)
			return
		}
	}
	assetID := r.PathValue("id")
	if !validAssetDocumentID(assetID) {
		response.Fail(w, http.StatusBadRequest, "INVALID_ASSET_ID", "Asset ID tidak valid.", nil)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAssetDocumentBytes+(64<<10))
	if err := r.ParseMultipartForm(maxAssetDocumentBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Fail(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Ukuran lampiran maksimal 10 MiB.", nil)
		} else {
			response.Fail(w, http.StatusBadRequest, "INVALID_DOCUMENT", "Kirim lampiran melalui formulir unggah.", nil)
		}
		return
	}
	defer r.MultipartForm.RemoveAll()

	title := strings.TrimSpace(r.FormValue("title"))
	docType := strings.TrimSpace(r.FormValue("doc_type"))
	fields := map[string]string{}
	if title == "" || utf8.RuneCountInString(title) > 200 || strings.ContainsRune(title, 0) {
		fields["title"] = "Isi judul lampiran maksimal 200 karakter."
	}
	switch docType {
	case "PHOTO", "MANUAL", "DATASHEET", "TECHNICAL_DRAWING", "CERTIFICATE", "OTHER":
	default:
		fields["doc_type"] = "Pilih jenis lampiran."
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		fields["file"] = "Pilih berkas untuk diunggah."
	} else {
		defer file.Close()
	}
	if len(fields) > 0 {
		response.Fail(w, http.StatusBadRequest, "VALIDATION_ERROR", "Periksa isian lampiran.", fields)
		return
	}
	content, err := io.ReadAll(io.LimitReader(file, maxAssetDocumentBytes+1))
	if err != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_DOCUMENT", "Lampiran tidak dapat dibaca.", nil)
		return
	}
	if len(content) > maxAssetDocumentBytes {
		response.Fail(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Ukuran lampiran maksimal 10 MiB.", nil)
		return
	}
	contentType := http.DetectContentType(content)
	if assetDocumentSuffix(contentType) == "" || (docType == "PHOTO" && !strings.HasPrefix(contentType, "image/")) {
		message := "Gunakan PDF, JPEG, PNG, atau WebP. Untuk foto gunakan format gambar."
		response.Fail(w, http.StatusUnsupportedMediaType, "INVALID_FILE_TYPE", message, map[string]string{"file": message})
		return
	}

	const insert = `
		WITH target AS (
			SELECT id AS asset_id, uuid_generate_v4() AS document_id
			FROM assets WHERE id = $1 AND status <> 'DEACTIVATED' FOR SHARE
		), metadata AS (
			INSERT INTO asset_documents (id, asset_id, doc_type, title, storage_key, mime_type, size_bytes)
			SELECT document_id, asset_id, $2, $3, 'preview:' || document_id::text, $4, $5 FROM target
			RETURNING *
		), stored AS (
			INSERT INTO asset_document_contents (document_id, content)
			SELECT id, $6 FROM metadata
		), audited AS (
			INSERT INTO audit_trails (actor_name, actor_role, action, entity_type, entity_id, reference_no, after_data)
			SELECT 'Pratinjau Modul 2', 'PREVIEW', 'CREATE', 'ASSET_DOCUMENT', id::text, asset_id::text, to_jsonb(metadata)
			FROM metadata
		)
		SELECT id::text, doc_type, title, mime_type, size_bytes, uploaded_at FROM metadata
	`
	var document uploadedAssetDocument
	err = h.store.DB.QueryRowContext(r.Context(), insert, assetID, docType, title, contentType, len(content), content).
		Scan(&document.ID, &document.DocType, &document.Title, &document.MimeType, &document.SizeBytes, &document.UploadedAt)
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(w, http.StatusNotFound, "ASSET_UNAVAILABLE", "Aset tidak ditemukan atau sudah nonaktif.", nil)
		return
	}
	if err != nil {
		log.Printf("asset document insert failed (%T)", err)
		response.Fail(w, http.StatusInternalServerError, "DOCUMENT_SAVE_FAILED", "Lampiran belum dapat disimpan.", nil)
		return
	}
	response.JSON(w, http.StatusCreated, document)
}

func (h *Handler) DownloadAssetDocument(w http.ResponseWriter, r *http.Request) {
	if !h.assetPreviewDatabase(w) {
		return
	}
	assetID, documentID := r.PathValue("id"), r.PathValue("documentId")
	if !validAssetDocumentID(assetID) || !validAssetDocumentID(documentID) {
		response.Fail(w, http.StatusBadRequest, "INVALID_DOCUMENT_ID", "Asset ID atau ID lampiran tidak valid.", nil)
		return
	}
	const query = `
		SELECT d.title, d.mime_type, b.content
		FROM asset_documents d JOIN asset_document_contents b ON b.document_id = d.id
		WHERE d.id = $1 AND d.asset_id = $2
	`
	var title, contentType string
	var content []byte
	err := h.store.DB.QueryRowContext(r.Context(), query, documentID, assetID).Scan(&title, &contentType, &content)
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(w, http.StatusNotFound, "DOCUMENT_NOT_FOUND", "Berkas lampiran belum tersedia di penyimpanan lokal.", nil)
		return
	}
	if err != nil {
		log.Printf("asset document download failed (%T)", err)
		response.Fail(w, http.StatusInternalServerError, "DOCUMENT_READ_FAILED", "Lampiran belum dapat dibaca.", nil)
		return
	}
	suffix := assetDocumentSuffix(contentType)
	if suffix == "" {
		contentType = "application/octet-stream"
	}
	if !strings.HasSuffix(strings.ToLower(title), suffix) {
		title += suffix
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": title}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	_, _ = w.Write(content)
}
