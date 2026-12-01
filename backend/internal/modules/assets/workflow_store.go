package assets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

type workflowActor struct {
	ID, Name, Role string
	Preview        bool
}

type workflowAsset struct {
	ID           string          `json:"id"`
	Version      int             `json:"version"`
	Code         string          `json:"asset_code"`
	DivisionID   string          `json:"division_id"`
	AreaID       *string         `json:"area_id"`
	Status       string          `json:"status"`
	Criticality  string          `json:"criticality"`
	DivisionCode string          `json:"-"`
	Raw          json.RawMessage `json:"-"`
}

type workflowResult struct {
	ID            string     `json:"id"`
	Version       int        `json:"version"`
	Status        string     `json:"status"`
	RequestID     string     `json:"request_id,omitempty"`
	RequestStatus string     `json:"request_status,omitempty"`
	AppliedAt     *time.Time `json:"applied_at,omitempty"`
}

type workflowProblem struct {
	Status        int
	Code, Message string
	Fields        map[string]string
}

func (e *workflowProblem) Error() string { return e.Code }

func workflowFailure(status int, code, message string) error {
	return &workflowProblem{Status: status, Code: code, Message: message}
}

func workflowFieldError(field, message string) error {
	return &workflowProblem{
		Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "Periksa data yang dimasukkan.",
		Fields: map[string]string{field: message},
	}
}

func workflowID(id string) bool {
	var value pgtype.UUID
	return len(id) == 36 && id[8] == '-' && id[13] == '-' && id[18] == '-' && id[23] == '-' && value.Scan(id) == nil
}

func workflowDecode(w http.ResponseWriter, r *http.Request, target any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return workflowFailure(http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Kirim data dalam format JSON.")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return workflowFailure(http.StatusBadRequest, "INVALID_JSON", "Data permintaan tidak valid.")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return workflowFailure(http.StatusBadRequest, "INVALID_JSON", "Data permintaan tidak valid.")
	}
	return nil
}

func workflowResponseError(w http.ResponseWriter, err error) {
	var problem *workflowProblem
	if errors.As(err, &problem) {
		response.Fail(w, problem.Status, problem.Code, problem.Message, problem.Fields)
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "assets_asset_code_key", "assets_qr_code_value_key", "assets_serial_number_key":
			writeRegistrationError(w, err)
			return
		}
	}
	log.Printf("asset workflow failed (%T)", err)
	response.Fail(w, http.StatusInternalServerError, "ASSET_WORKFLOW_FAILED", "Permintaan aset belum bisa diproses.", nil)
}

func workflowForbidden() error {
	return workflowFailure(http.StatusForbidden, "FORBIDDEN", "Akses di luar kewenangan peran atau cakupan aset Anda.")
}

type workflowAction func(context.Context, *sql.Tx, workflowAsset, workflowActor) (int, any, error)

func (h *Handler) withAssetWorkflow(w http.ResponseWriter, r *http.Request, action string, perform workflowAction) {
	actor, err := h.workflowActor(r, action)
	if err != nil {
		workflowResponseError(w, err)
		return
	}
	if h.store == nil || h.store.DB == nil {
		workflowResponseError(w, workflowFailure(http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Basis data aset belum tersedia."))
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	if !workflowID(id) {
		workflowResponseError(w, workflowFailure(http.StatusNotFound, "ASSET_NOT_FOUND", "Aset tidak ditemukan."))
		return
	}
	ctx := r.Context()
	var options *sql.TxOptions
	if action == "read" {
		options = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	}
	tx, err := h.store.DB.BeginTx(ctx, options)
	if err != nil {
		workflowResponseError(w, err)
		return
	}
	defer tx.Rollback()

	query := "SELECT to_jsonb(a), d.code FROM assets a JOIN divisions d ON d.id = a.division_id WHERE a.id = $1"
	if action != "read" {
		query += " FOR UPDATE OF a"
	}
	var asset workflowAsset
	err = tx.QueryRowContext(ctx, query, id).Scan(&asset.Raw, &asset.DivisionCode)
	if errors.Is(err, sql.ErrNoRows) {
		err = workflowFailure(http.StatusNotFound, "ASSET_NOT_FOUND", "Aset tidak ditemukan.")
	}
	if err == nil {
		err = json.Unmarshal(asset.Raw, &asset)
	}
	if err == nil && !actor.Preview {
		err = requireWorkflowScope(ctx, tx, actor, asset.DivisionID, asset.AreaID, action == "review")
	}
	if err == nil && actor.Preview && action != "read" {
		// Preview actors are disabled accounts dedicated to test provenance.
		err = ensurePreviewWorkflowActor(ctx, tx, &actor)
	}
	if err != nil {
		workflowResponseError(w, err)
		return
	}
	status, data, err := perform(ctx, tx, asset, actor)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		workflowResponseError(w, err)
		return
	}
	response.JSON(w, status, data)
}

func (h *Handler) workflowActor(r *http.Request, action string) (workflowActor, error) {
	if actor, ok := middleware.ActorFromContext(r.Context()); ok && workflowID(actor.UserID) {
		role := string(actor.Role)
		if action == "review" && (!actor.CanApprove || role != "MANAGER" && role != "SUPERVISOR") {
			return workflowActor{}, workflowForbidden()
		}
		if action == "write" && role != "TECHNICIAN" && role != "SUPERVISOR" && role != "MANAGER" && role != "ADMINISTRATOR" {
			return workflowActor{}, workflowForbidden()
		}
		return workflowActor{ID: actor.UserID, Name: actor.FullName, Role: role}, nil
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if h.registrationPreview && net.ParseIP(host).IsLoopback() {
		if action == "review" {
			return workflowActor{Name: "Uji Lokal · Manajer", Role: "MANAGER", Preview: true}, nil
		}
		return workflowActor{Name: "Uji Lokal · Teknisi", Role: "TECHNICIAN", Preview: true}, nil
	}
	return workflowActor{}, workflowFailure(http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk mengakses fungsi ini.")
}

func requireWorkflowScope(ctx context.Context, tx *sql.Tx, actor workflowActor, division string, area *string, approval bool) error {
	if actor.Preview {
		return nil
	}
	var allowed bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users u
			WHERE u.id = $1 AND u.is_active AND u.role = $2
				AND (u.role = 'MANAGER' OR EXISTS (
					SELECT 1 FROM user_scopes s
					WHERE s.user_id = u.id
						AND (s.division_id = $3 OR (s.division_id IS NULL AND u.role <> 'SUPERVISOR'))
						AND (s.area_id IS NULL OR s.area_id = $4)
						AND (NOT $5 OR s.can_approve)
				))
		)`, actor.ID, actor.Role, division, area, approval).Scan(&allowed)
	if err == nil && !allowed {
		return workflowForbidden()
	}
	return err
}

func ensurePreviewWorkflowActor(ctx context.Context, tx *sql.Tx, actor *workflowActor) error {
	username := "cmms_asset_preview_" + strings.ToLower(actor.Role)
	// The authentication integration cannot sign in these inactive demo accounts.
	_, err := tx.ExecContext(ctx, `
		INSERT INTO users (employee_id, username, full_name, email, password_hash, role, is_active)
		VALUES ($1::text,$1,$2,$1 || '@example.invalid','module2-preview-disabled',$3,FALSE)
		ON CONFLICT (username) DO NOTHING`, username, actor.Name, actor.Role)
	if err != nil {
		return err
	}
	return tx.QueryRowContext(ctx, `
		SELECT id FROM users WHERE username = $1 AND employee_id = $1
			AND password_hash = 'module2-preview-disabled' AND role = $2 AND NOT is_active`,
		username, actor.Role).Scan(&actor.ID)
}

func workflowAudit(ctx context.Context, tx *sql.Tx, actor workflowActor, action, entity, entityID, assetCode, reason string, before, after json.RawMessage) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO audit_trails (actor_id, actor_name, actor_role, action, entity_type, entity_id, reference_no, reason, before_data, after_data)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10::jsonb)`,
		actor.ID, actor.Name, actor.Role, action, entity, entityID, assetCode, reason, before, after)
	return err
}

func applyWorkflowAsset(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor, fields map[string]json.RawMessage, reason string, deactivate bool) (workflowResult, error) {
	patch, err := json.Marshal(fields)
	if err != nil {
		return workflowResult{}, err
	}
	var after json.RawMessage
	var result workflowResult
	err = tx.QueryRowContext(ctx, `
		WITH target AS (
			SELECT jsonb_populate_record(a, $2::jsonb) AS data FROM assets a WHERE a.id = $1
		)
		UPDATE assets a SET
			asset_code = (target.data).asset_code,
			qr_code_value = (target.data).qr_code_value,
			name = (target.data).name,
			asset_type = (target.data).asset_type,
			category = (target.data).category,
			division_id = (target.data).division_id,
			area_id = (target.data).area_id,
			location_detail = (target.data).location_detail,
			line_name = (target.data).line_name,
			manufacturer = (target.data).manufacturer,
			model = (target.data).model,
			serial_number = (target.data).serial_number,
			manufacture_year = (target.data).manufacture_year,
			installation_date = (target.data).installation_date,
			criticality = (target.data).criticality,
			status = (target.data).status,
			operating_hours = (target.data).operating_hours,
			is_gxp_relevant = (target.data).is_gxp_relevant,
			technical_specs = (target.data).technical_specs,
			deactivated_at = CASE WHEN $5 THEN NOW() ELSE a.deactivated_at END,
			deactivation_note = CASE WHEN $5 THEN $6 ELSE a.deactivation_note END,
			version = a.version + 1, updated_by = $4, updated_at = NOW()
		FROM target
		WHERE a.id = $1 AND a.version = $3
		RETURNING a.id, a.version, a.status, to_jsonb(a)`,
		asset.ID, patch, asset.Version, actor.ID, deactivate, reason,
	).Scan(&result.ID, &result.Version, &result.Status, &after)
	if errors.Is(err, sql.ErrNoRows) {
		return result, workflowStale()
	}
	if err != nil {
		return result, err
	}
	action := "UPDATE"
	if deactivate {
		action = "DEACTIVATE"
	}
	return result, workflowAudit(ctx, tx, actor, action, "ASSET", asset.ID, asset.Code, reason, asset.Raw, after)
}

func workflowStale() error {
	return workflowFailure(http.StatusConflict, "ASSET_VERSION_CONFLICT", "Data aset sudah berubah. Muat ulang halaman sebelum mencoba lagi.")
}

func workflowCheckVersion(asset workflowAsset, version int) error {
	if version < 1 {
		return workflowFieldError("version", "Versi aset wajib diisi.")
	}
	if version != asset.Version {
		return workflowStale()
	}
	if asset.Status == "DEACTIVATED" {
		return workflowFailure(http.StatusConflict, "ASSET_DEACTIVATED", "Aset sudah nonaktif.")
	}
	return nil
}
