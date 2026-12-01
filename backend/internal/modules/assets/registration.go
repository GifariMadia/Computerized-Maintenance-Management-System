package assets

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

type registrationInput struct {
	AssetCode        string                     `json:"asset_code"`
	QRCodeValue      string                     `json:"qr_code_value"`
	Name             string                     `json:"name"`
	AssetType        string                     `json:"asset_type"`
	Category         string                     `json:"category"`
	SerialNumber     string                     `json:"serial_number"`
	Division         string                     `json:"division_code"`
	Criticality      string                     `json:"criticality"`
	AreaID           string                     `json:"area_id"`
	LocationDetail   string                     `json:"location_detail"`
	LineName         string                     `json:"line_name"`
	Manufacturer     string                     `json:"manufacturer"`
	Model            string                     `json:"model"`
	ManufactureYear  *int                       `json:"manufacture_year"`
	InstallationDate string                     `json:"installation_date"`
	OperatingHours   float64                    `json:"operating_hours"`
	IsGXPRelevant    bool                       `json:"is_gxp_relevant"`
	Status           string                     `json:"status"`
	TechnicalSpecs   map[string]json.RawMessage `json:"technical_specs"`
}

func (input *registrationInput) validate() map[string]string {
	fields := make(map[string]string)
	textFields := []struct {
		key      string
		value    *string
		maxSize  int
		optional bool
	}{
		{"asset_code", &input.AssetCode, 64, false},
		{"qr_code_value", &input.QRCodeValue, 128, true},
		{"name", &input.Name, 200, false},
		{"asset_type", &input.AssetType, 64, false},
		{"category", &input.Category, 100, false},
		{"division_code", &input.Division, 32, false},
		{"serial_number", &input.SerialNumber, 120, true},
		{"area_id", &input.AreaID, 36, true},
		{"location_detail", &input.LocationDetail, 200, true},
		{"line_name", &input.LineName, 100, true},
		{"manufacturer", &input.Manufacturer, 150, true},
		{"model", &input.Model, 150, true},
	}
	for _, field := range textFields {
		*field.value = strings.TrimSpace(*field.value)
		switch {
		case *field.value == "" && !field.optional:
			fields[field.key] = "Wajib diisi."
		case utf8.RuneCountInString(*field.value) > field.maxSize:
			fields[field.key] = "Melebihi batas panjang kolom."
		case strings.ContainsRune(*field.value, 0):
			fields[field.key] = "Mengandung karakter yang tidak valid."
		}
	}
	input.Criticality = strings.TrimSpace(input.Criticality)
	switch input.Criticality {
	case "CRITICAL", "HIGH", "MEDIUM", "LOW":
	default:
		fields["criticality"] = "Pilih tingkat kekritisan yang valid."
	}
	if input.AreaID != "" {
		var id pgtype.UUID
		if err := id.Scan(input.AreaID); err != nil {
			fields["area_id"] = "Pilih area yang valid."
		}
	}
	input.InstallationDate = strings.TrimSpace(input.InstallationDate)
	if input.InstallationDate != "" {
		date, err := time.Parse(time.DateOnly, input.InstallationDate)
		if err != nil || date.Year() < 1 {
			fields["installation_date"] = "Isi tanggal instalasi yang valid."
		}
	}
	if input.ManufactureYear != nil && (*input.ManufactureYear < 1 || *input.ManufactureYear > 9999) {
		fields["manufacture_year"] = "Isi tahun pembuatan antara 1 dan 9999."
	}
	if input.OperatingHours < 0 || input.OperatingHours > 9999999999.99 {
		fields["operating_hours"] = "Isi jam operasi antara 0 dan 9999999999,99."
	}
	input.Status = strings.TrimSpace(input.Status)
	switch input.Status {
	case "":
		input.Status = "ACTIVE"
	case "ACTIVE", "STANDBY", "BREAKDOWN", "UNDER_MAINTENANCE":
	default:
		fields["status"] = "Pilih status awal yang valid."
	}
	if input.TechnicalSpecs == nil {
		input.TechnicalSpecs = map[string]json.RawMessage{}
	}
	return fields
}

func (h *Handler) CreateAsset(w http.ResponseWriter, r *http.Request) {
	if !h.registrationPreview {
		response.Fail(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Pendaftaran aset saat ini tersedia dalam mode uji lokal.", nil)
		return
	}
	if actor, ok := middleware.ActorFromContext(r.Context()); ok && actor.Role == domain.RoleTechnician {
		response.Fail(w, http.StatusNotImplemented, "REGISTRATION_APPROVAL_UNAVAILABLE", "Pengajuan pendaftaran untuk persetujuan belum tersedia.", nil)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		response.Fail(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Kirim data formulir dalam format JSON.", nil)
		return
	}

	var input registrationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_JSON", "Data formulir tidak valid.", nil)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		response.Fail(w, http.StatusBadRequest, "INVALID_JSON", "Data formulir tidak valid.", nil)
		return
	}
	if fields := input.validate(); len(fields) > 0 {
		response.Fail(w, http.StatusBadRequest, "VALIDATION_ERROR", "Periksa kembali isian pendaftaran.", fields)
		return
	}
	if h.store == nil || h.store.DB == nil {
		response.Fail(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Basis data aset belum tersedia.", nil)
		return
	}

	// The INSERT and local preview audit are one statement.
	const insertAsset = `
		WITH division AS (
			SELECT id FROM divisions WHERE code = $6 AND is_active
		), area AS (
			SELECT id FROM plants_areas WHERE id = NULLIF($9, '')::uuid AND is_active
		), created AS (
			INSERT INTO assets (asset_code, qr_code_value, name, asset_type, category, division_id, criticality,
				serial_number, area_id, location_detail, line_name, manufacturer, model,
				manufacture_year, installation_date, operating_hours, status, technical_specs, is_gxp_relevant)
			SELECT $1, NULLIF($2, ''), $3, $4, $5, division.id, $7, NULLIF($8, ''), area.id,
				NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''), NULLIF($13, ''),
				$14, NULLIF($15, '')::date, $16, $17, $18::jsonb, $19
			FROM division LEFT JOIN area ON true
			WHERE $9 = '' OR area.id IS NOT NULL
			RETURNING *
		), audited AS (
			INSERT INTO audit_trails (actor_name, actor_role, action, entity_type, entity_id, reference_no, after_data)
			SELECT 'Pratinjau Modul 2', 'PREVIEW', 'CREATE', 'ASSET', id::text, asset_code, to_jsonb(created)
			FROM created
		)
		SELECT created.id::text, created.asset_code,
			EXISTS (SELECT 1 FROM division), $9 = '' OR EXISTS (SELECT 1 FROM area)
		FROM (SELECT 1) AS result LEFT JOIN created ON true
	`
	var id, assetCode sql.NullString
	var divisionFound, areaFound bool
	err = h.store.DB.QueryRowContext(r.Context(), insertAsset,
		input.AssetCode, input.QRCodeValue, input.Name, input.AssetType, input.Category,
		input.Division, input.Criticality, input.SerialNumber, input.AreaID, input.LocationDetail,
		input.LineName, input.Manufacturer, input.Model, input.ManufactureYear, input.InstallationDate,
		input.OperatingHours, input.Status, input.TechnicalSpecs, input.IsGXPRelevant,
	).Scan(&id, &assetCode, &divisionFound, &areaFound)
	if err != nil {
		writeRegistrationError(w, err)
		return
	}
	if !id.Valid {
		fields := map[string]string{}
		if !divisionFound {
			fields["division_code"] = "Pilih divisi yang aktif."
		}
		if !areaFound {
			fields["area_id"] = "Pilih area yang aktif."
		}
		response.Fail(w, http.StatusBadRequest, "VALIDATION_ERROR", "Periksa divisi dan area aset.", fields)
		return
	}
	response.JSON(w, http.StatusCreated, map[string]string{"id": id.String, "asset_code": assetCode.String})
}

func writeRegistrationError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(w, http.StatusBadRequest, "VALIDATION_ERROR", "Divisi tidak tersedia.", map[string]string{
			"division_code": "Pilih divisi yang aktif.",
		})
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "assets_asset_code_key":
			const message = "Kode aset sudah terdaftar. Gunakan kode lain."
			response.Fail(w, http.StatusConflict, "ASSET_CODE_CONFLICT", message, map[string]string{"asset_code": message})
			return
		case "assets_qr_code_value_key":
			const message = "Nilai QR sudah terdaftar. Gunakan nilai lain."
			response.Fail(w, http.StatusConflict, "QR_CODE_CONFLICT", message, map[string]string{"qr_code_value": message})
			return
		case "assets_serial_number_key":
			const message = "Nomor seri sudah terdaftar pada aset lain."
			response.Fail(w, http.StatusConflict, "SERIAL_NUMBER_CONFLICT", message, map[string]string{"serial_number": message})
			return
		}
	}
	log.Printf("asset registration insert failed (%T)", err)
	response.Fail(w, http.StatusInternalServerError, "ASSET_REGISTRATION_FAILED", "Aset belum bisa disimpan. Coba lagi.", nil)
}
