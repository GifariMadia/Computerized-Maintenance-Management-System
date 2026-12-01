package assets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"
)

type workflowTextLimit struct {
	max      int
	optional bool
}

var workflowEditText = map[string]workflowTextLimit{
	"asset_code":        {64, false},
	"qr_code_value":     {128, true},
	"name":              {200, false},
	"asset_type":        {64, false},
	"category":          {100, false},
	"division_code":     {32, false},
	"area_id":           {36, true},
	"location_detail":   {200, true},
	"line_name":         {100, true},
	"manufacturer":      {150, true},
	"model":             {150, true},
	"serial_number":     {120, true},
	"installation_date": {10, true},
	"criticality":       {20, false},
	"status":            {24, false},
}

func workflowText(raw json.RawMessage, field string, limit workflowTextLimit) (string, error) {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", workflowFieldError(field, "Masukkan teks yang valid.")
	}
	return normalizeWorkflowText(value, field, limit)
}

func normalizeWorkflowText(value, field string, limit workflowTextLimit) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" && !limit.optional {
		return "", workflowFieldError(field, "Wajib diisi.")
	}
	if utf8.RuneCountInString(value) > limit.max || strings.ContainsRune(value, 0) {
		return "", workflowFieldError(field, "Teks terlalu panjang atau mengandung karakter yang tidak valid.")
	}
	return value, nil
}

func (h *Handler) UpdateAsset(w http.ResponseWriter, r *http.Request) {
	h.editWorkflowAsset(w, r, false)
}

func (h *Handler) RequestAssetChange(w http.ResponseWriter, r *http.Request) {
	h.editWorkflowAsset(w, r, true)
}

func (h *Handler) editWorkflowAsset(w http.ResponseWriter, r *http.Request, approvalOnly bool) {
	var body map[string]json.RawMessage
	if err := workflowDecode(w, r, &body); err != nil {
		workflowResponseError(w, err)
		return
	}
	var version int
	if err := json.Unmarshal(body["version"], &version); err != nil || version < 1 {
		workflowResponseError(w, workflowFieldError("version", "Versi aset wajib diisi."))
		return
	}
	reason, err := workflowText(body["reason"], "reason", workflowTextLimit{2000, false})
	if err != nil {
		workflowResponseError(w, err)
		return
	}
	delete(body, "version")
	delete(body, "reason")
	h.withAssetWorkflow(w, r, "write", func(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor) (int, any, error) {
		if err := workflowCheckVersion(asset, version); err != nil {
			return 0, nil, err
		}
		fields, critical, err := assetWorkflowFields(ctx, tx, asset, actor, body)
		if err != nil {
			return 0, nil, err
		}
		if len(fields) == 0 {
			return 0, nil, workflowFailure(http.StatusBadRequest, "NO_ASSET_CHANGES", "Tidak ada data aset yang berubah.")
		}
		requiresApproval := critical || actor.Role == "TECHNICIAN"
		if approvalOnly && !requiresApproval {
			return 0, nil, workflowFailure(http.StatusBadRequest, "NOT_CRITICAL_CHANGE", "Permintaan persetujuan memerlukan perubahan data kritis.")
		}
		if err := checkWorkflowUniqueFields(ctx, tx, asset.ID, fields); err != nil {
			return 0, nil, err
		}
		if !requiresApproval {
			result, err := applyWorkflowAsset(ctx, tx, asset, actor, fields, reason, false)
			return http.StatusOK, result, err
		}
		proposal := workflowProposal{BaseVersion: asset.Version, Fields: fields}
		request, err := createWorkflowRequest(ctx, tx, asset, actor, proposal, "CRITICAL_CHANGE", "PENDING", nil, reason)
		return http.StatusAccepted, request.result(asset), err
	})
}

func assetWorkflowFields(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor, input map[string]json.RawMessage) (map[string]json.RawMessage, bool, error) {
	var before map[string]any
	if err := json.Unmarshal(asset.Raw, &before); err != nil {
		return nil, false, err
	}
	fields := make(map[string]json.RawMessage)
	critical := false
	targetDivision, targetArea := asset.DivisionID, asset.AreaID
	for key, raw := range input {
		var value any
		target := key
		if limit, ok := workflowEditText[key]; ok {
			text, err := workflowText(raw, key, limit)
			if err != nil {
				return nil, false, err
			}
			value = text
			if text == "" && limit.optional {
				value = nil
			}
			switch key {
			case "division_code":
				target = "division_id"
				if text != asset.DivisionCode {
					err := tx.QueryRowContext(ctx, "SELECT id FROM divisions WHERE code = $1 AND is_active", text).Scan(&targetDivision)
					if errors.Is(err, sql.ErrNoRows) {
						return nil, false, workflowFieldError(key, "Pilih divisi yang aktif.")
					}
					if err != nil {
						return nil, false, err
					}
				}
				value = targetDivision
			case "area_id":
				targetArea = nil
				if text != "" {
					area := strings.ToLower(text)
					if !workflowID(area) {
						return nil, false, workflowFieldError(key, "Pilih area yang valid.")
					}
					if asset.AreaID == nil || *asset.AreaID != area {
						var active bool
						err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM plants_areas WHERE id = $1 AND is_active)", area).Scan(&active)
						if err != nil {
							return nil, false, err
						}
						if !active {
							return nil, false, workflowFieldError(key, "Pilih area yang aktif.")
						}
					}
					targetArea, value = &area, area
				}
			case "installation_date":
				if text != "" && !workflowDate(text) {
					return nil, false, workflowFieldError(key, "Gunakan format tanggal YYYY-MM-DD.")
				}
			case "criticality":
				switch text {
				case "CRITICAL", "HIGH", "MEDIUM", "LOW":
				default:
					return nil, false, workflowFieldError(key, "Pilih tingkat kekritisan yang valid.")
				}
			case "status":
				switch text {
				case "ACTIVE", "BREAKDOWN", "UNDER_MAINTENANCE", "STANDBY":
				default:
					return nil, false, workflowFieldError(key, "Pilih status operasional yang valid. Gunakan alur penonaktifan untuk status nonaktif.")
				}
			}
		} else {
			switch key {
			case "manufacture_year":
				var year int
				if err := json.Unmarshal(raw, &year); err != nil || year < 0 || year > 9999 {
					return nil, false, workflowFieldError(key, "Masukkan tahun dalam angka.")
				}
				if year > 0 {
					value = float64(year)
				}
			case "operating_hours":
				var hours *float64
				if err := json.Unmarshal(raw, &hours); err != nil || hours == nil || *hours < 0 || *hours > 9999999999.99 || math.Abs(*hours-math.Round(*hours*100)/100) > 0.0000001 {
					return nil, false, workflowFieldError(key, "Masukkan jam operasi nonnegatif dengan maksimal dua desimal.")
				}
				value = *hours
			case "is_gxp_relevant":
				var relevant *bool
				if err := json.Unmarshal(raw, &relevant); err != nil || relevant == nil {
					return nil, false, workflowFieldError(key, "Gunakan nilai ya atau tidak.")
				}
				value = *relevant
			case "technical_specs":
				var specs map[string]any
				if err := json.Unmarshal(raw, &specs); err != nil || specs == nil {
					return nil, false, workflowFieldError(key, "Spesifikasi teknis harus berupa objek JSON.")
				}
				value = specs
			default:
				return nil, false, workflowFieldError(key, "Kolom ini tidak dapat diubah.")
			}
		}
		if reflect.DeepEqual(before[target], value) {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, false, err
		}
		fields[target] = encoded
		switch target {
		case "division_id", "area_id", "location_detail", "criticality", "status":
			critical = true
		}
	}
	if fields["division_id"] != nil || fields["area_id"] != nil {
		if err := requireWorkflowScope(ctx, tx, actor, targetDivision, targetArea, false); err != nil {
			return nil, false, err
		}
	}
	return fields, critical, nil
}

func checkWorkflowUniqueFields(ctx context.Context, tx *sql.Tx, assetID string, fields map[string]json.RawMessage) error {
	type uniqueField struct{ key, code, message string }
	for _, field := range []uniqueField{
		{"asset_code", "ASSET_CODE_CONFLICT", "Kode aset sudah terdaftar. Gunakan kode lain."},
		{"qr_code_value", "QR_CODE_CONFLICT", "Nilai QR sudah terdaftar. Gunakan nilai lain."},
		{"serial_number", "SERIAL_NUMBER_CONFLICT", "Nomor seri sudah terdaftar pada aset lain."},
	} {
		raw, exists := fields[field.key]
		if !exists || string(raw) == "null" {
			continue
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		var conflict bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM assets WHERE id <> $1 AND "+field.key+" = $2)", assetID, value).Scan(&conflict)
		if err != nil {
			return err
		}
		if conflict {
			return &workflowProblem{Status: http.StatusConflict, Code: field.code, Message: field.message, Fields: map[string]string{field.key: field.message}}
		}
	}
	return nil
}

func workflowDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() > 0
}
