package maintenance_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/assets"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/dashboard"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/maintenance"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Uses only connection-local temporary tables and requires the caller to verify
// the exact isolated database name and data directory before running the test.
func TestPostgresBreakdownToMachineCard(t *testing.T) {
	dsn, expected := os.Getenv("CMMS_MODULE3_TEST_DATABASE_URL"), os.Getenv("CMMS_MODULE3_TEST_TARGET")
	if dsn == "" || expected == "" {
		t.Skip("isolated PostgreSQL test target not configured")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	var actual string
	if err = db.QueryRow(`SELECT current_database() || '|' || current_setting('data_directory')`).Scan(&actual); err != nil {
		t.Fatal(err)
	}
	if actual != expected || !strings.HasSuffix(strings.SplitN(actual, "|", 2)[0], "_test") {
		t.Fatal("database test target mismatch")
	}
	tables := []string{"divisions", "plants_areas", "users", "user_scopes", "assets", "asset_documents", "breakdown_reports", "work_orders", "breakdown_photos", "maintenance_number_counters", "revoked_sessions", "pm_plans", "pm_schedules", "inspection_templates", "spare_parts", "wo_material_transactions", "asset_component_positions", "wo_eta_history", "wo_shift_logs", "audit_trails"}
	for _, name := range tables {
		if _, err = db.Exec("CREATE TEMP TABLE " + name + " (LIKE public." + name + " INCLUDING ALL)"); err != nil {
			t.Fatalf("temp table %s: %v", name, err)
		}
	}
	for _, sqlText := range []string{
		`CREATE TEMP SEQUENCE cmms_test_audit_seq`,
		`CREATE TEMP TABLE pm_reschedule_history (id uuid PRIMARY KEY, pm_schedule_id uuid NOT NULL REFERENCES pm_schedules(id), old_planned_date date NOT NULL, new_planned_date date NOT NULL, reason text NOT NULL CHECK (length(trim(reason)) > 0), rescheduled_by uuid NOT NULL REFERENCES users(id), rescheduled_at timestamptz NOT NULL)`,
		`ALTER TABLE audit_trails ALTER COLUMN id SET DEFAULT nextval('cmms_test_audit_seq')`,
		`INSERT INTO divisions(id,code,name) VALUES ('00000000-0000-4000-8000-000000000001','MAINTENANCE','Maintenance QA')`,
		`INSERT INTO plants_areas(id,code,name) VALUES ('00000000-0000-4000-8000-000000000002','QA-AREA','Area QA')`,
		`INSERT INTO plants_areas(id,code,name) VALUES ('00000000-0000-4000-8000-000000000007','QA-OTHER','Area QA Lain')`,
		`INSERT INTO users(id,employee_id,username,full_name,email,password_hash,role) VALUES ('00000000-0000-4000-8000-000000000003','QA-USER','qa-user','Petugas QA','qa@example.invalid','not-a-login','SUPERVISOR')`,
		`INSERT INTO user_scopes(user_id,division_id,area_id,can_verify) VALUES ('00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000002',true)`,
		`INSERT INTO assets(id,asset_code,name,asset_type,category,division_id,area_id,criticality,status) VALUES ('00000000-0000-4000-8000-000000000004','QA-MACHINE','Mesin QA','PRODUCTION_MACHINE','Mesin','00000000-0000-4000-8000-000000000001','00000000-0000-4000-8000-000000000002','MEDIUM','ACTIVE')`,
	} {
		if _, err = db.Exec(sqlText); err != nil {
			t.Fatal(err)
		}
	}
	store := &database.Store{DB: db}
	qaSecret := "test-only-session-key-at-least-32-bytes"
	tokens := middleware.NewTokenManagerWithStore(qaSecret, store)
	token, tokenID, expires, err := tokens.Sign(middleware.Actor{UserID: "qa-user", Role: domain.RoleTechnician}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tokens.Verify(token); err != nil {
		t.Fatal(err)
	}
	if err = tokens.RevokeContext(context.Background(), tokenID, expires); err != nil {
		t.Fatal(err)
	}
	newInstance := middleware.NewTokenManagerWithStore(qaSecret, store)
	if _, err = newInstance.Verify(token); !errors.Is(err, middleware.ErrRevokedToken) {
		t.Fatalf("revoked session after restart: %v", err)
	}
	currentToken, _, _, err := tokens.Sign(middleware.Actor{UserID: "00000000-0000-4000-8000-000000000003", Role: domain.RoleSupervisor}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	inspectActor := middleware.Authenticate(tokens)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, _ := middleware.ActorFromContext(r.Context())
		_ = json.NewEncoder(w).Encode(actor.Scopes)
	}))
	checkScope := func(expected string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/scope", nil)
		req.Header.Set("Authorization", "Bearer "+currentToken)
		rec := httptest.NewRecorder()
		inspectActor.ServeHTTP(rec, req)
		if rec.Code != status || (expected != "" && !strings.Contains(rec.Body.String(), expected)) {
			t.Fatalf("current scope: %d %s", rec.Code, rec.Body.String())
		}
	}
	checkScope("QA-AREA", http.StatusOK)
	if _, err = db.Exec(`UPDATE user_scopes SET area_id='00000000-0000-4000-8000-000000000007', can_verify=false`); err != nil {
		t.Fatal(err)
	}
	checkScope("QA-OTHER", http.StatusOK)
	if _, err = db.Exec(`UPDATE plants_areas SET is_active=false WHERE code='QA-OTHER'`); err != nil {
		t.Fatal(err)
	}
	checkScope("[]", http.StatusOK)
	if _, err = db.Exec(`UPDATE plants_areas SET is_active=true WHERE code='QA-OTHER'`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE users SET is_active=false WHERE username='qa-user'`); err != nil {
		t.Fatal(err)
	}
	checkScope("", http.StatusUnauthorized)
	if _, err = db.Exec(`UPDATE users SET is_active=true WHERE username='qa-user'`); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	maintenance.NewHandler(store).RegisterRoutes(mux)
	actor := &middleware.Actor{UserID: "00000000-0000-4000-8000-000000000003", Role: domain.RoleSupervisor, Divisions: []domain.DivisionCode{domain.DivisionMaintenance}, Scopes: []middleware.ActorScope{{DivisionCode: domain.DivisionMaintenance, AreaCode: "QA-AREA", CanVerify: true}}}
	for _, statement := range []string{
		`INSERT INTO pm_plans(id,asset_id,plan_year,title,schedule_basis,interval_value,interval_unit) VALUES ('00000000-0000-4000-8000-000000000005','00000000-0000-4000-8000-000000000004',2027,'PM QA','CALENDAR',1,'MONTHS')`,
		`INSERT INTO pm_schedules(id,pm_plan_id,asset_id,original_planned_date,planned_date) VALUES ('00000000-0000-4000-8000-000000000006','00000000-0000-4000-8000-000000000005','00000000-0000-4000-8000-000000000004','2027-01-01','2027-01-01')`,
		`CREATE FUNCTION pg_temp.cmms_qa_fail_pm() RETURNS trigger AS $$ BEGIN IF NEW.planned_date = '2027-03-01' THEN RAISE EXCEPTION 'simulated PM save failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER cmms_qa_fail_pm BEFORE UPDATE ON pg_temp.pm_schedules FOR EACH ROW EXECUTE FUNCTION pg_temp.cmms_qa_fail_pm()`,
	} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	pmPath := "/api/v1/pm-schedules/00000000-0000-4000-8000-000000000006/reschedule"
	for _, change := range []struct{ date, reason string }{{"2027-01-10", "Kegiatan QA"}, {"2027-02-01", "Jadwal QA berubah"}} {
		code, env := doJSON(t, mux, http.MethodPatch, pmPath, map[string]any{"planned_date": change.date, "reason": change.reason, "rescheduled_by": "00000000-0000-4000-8000-000000000099"}, actor)
		if code != http.StatusOK {
			t.Fatalf("reschedule: %d %+v", code, env.Error)
		}
	}
	code, _ := doJSON(t, mux, http.MethodPatch, pmPath, map[string]any{"planned_date": "2027-03-01", "reason": "Simulasi gagal"}, actor)
	if code != http.StatusInternalServerError {
		t.Fatalf("failed PM save: %d", code)
	}
	code, pmEnv := doJSON(t, mux, http.MethodGet, "/api/v1/pm-schedules", nil, actor)
	var pmList struct {
		Items []maintenance.PMSchedule `json:"items"`
	}
	if err = json.Unmarshal(pmEnv.Data, &pmList); err != nil || code != http.StatusOK || len(pmList.Items) != 1 {
		t.Fatalf("PM list: %d %v %s", code, err, pmEnv.Data)
	}
	history := pmList.Items[0].RescheduleHistory
	if len(history) != 2 || history[0].OldPlannedDate != "2027-01-01" || history[0].NewPlannedDate != "2027-01-10" || history[1].OldPlannedDate != "2027-01-10" || history[1].NewPlannedDate != "2027-02-01" || history[1].RescheduledBy != actor.UserID || pmList.Items[0].PlannedDate != "2027-02-01" {
		t.Fatalf("PM history or rollback: %+v", pmList.Items[0])
	}
	code, env := doJSON(t, mux, http.MethodPost, "/api/v1/breakdowns", map[string]any{"asset_id": "QA-MACHINE", "symptom": "Gangguan QA", "operating_condition": "STOPPED", "priority": "HIGH"}, actor)
	if code != http.StatusCreated {
		t.Fatalf("create breakdown: %d %+v", code, env.Error)
	}
	var bd maintenance.BreakdownReport
	if err = json.Unmarshal(env.Data, &bd); err != nil {
		t.Fatal(err)
	}
	code, env = doJSON(t, mux, http.MethodPost, "/api/v1/work-orders", map[string]any{"asset_id": bd.AssetID, "wo_type": "BREAKDOWN", "breakdown_report_id": bd.ID, "priority": "HIGH"}, actor)
	if code != http.StatusCreated {
		t.Fatalf("create WO: %d %+v", code, env.Error)
	}
	var wo maintenance.WorkOrder
	if err = json.Unmarshal(env.Data, &wo); err != nil {
		t.Fatal(err)
	}
	// Simulate a warehouse issue and return using only the temporary QA tables.
	if _, err = db.Exec(`INSERT INTO spare_parts(id,part_code,description,unit,available_stock,unit_cost) VALUES ('00000000-0000-4000-8000-000000000008','QA-MATERIAL','Material QA','EA',5,10000)`); err != nil {
		t.Fatal(err)
	}
	materialPath := "/api/v1/work-orders/" + wo.ID + "/materials/reconcile"
	for _, tx := range []struct {
		kind, external string
		quantity       int
	}{{"ISSUE", "QA-ISSUE-1", 2}, {"RETURN", "QA-RETURN-1", 1}} {
		code, env = doJSON(t, mux, http.MethodPost, materialPath, map[string]any{"part_code": "QA-MATERIAL", "tx_type": tx.kind, "quantity": tx.quantity, "external_tx_no": tx.external}, actor)
		if code != http.StatusCreated {
			t.Fatalf("material %s: %d %+v", tx.kind, code, env.Error)
		}
	}
	code, _ = doJSON(t, mux, http.MethodPost, materialPath, map[string]any{"part_code": "QA-MATERIAL", "tx_type": "ISSUE", "quantity": 2, "external_tx_no": "QA-ISSUE-1"}, actor)
	if code != http.StatusConflict {
		t.Fatalf("duplicate material transaction: %d", code)
	}
	materialRequest := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/spare-parts", nil)
	materialRequest = materialRequest.WithContext(middleware.WithActor(context.Background(), *actor))
	materialResponse := httptest.NewRecorder()
	dashboard.NewHandler(store).SparePartAnalysis(materialResponse, materialRequest)
	var materialDashboard struct {
		Success bool `json:"success"`
		Data    struct {
			Summary struct {
				Total *float64 `json:"total_net_warehouse_issue"`
				Unit  *string  `json:"unit"`
			} `json:"summary"`
			Items []struct {
				Code  string   `json:"part_code"`
				Net   *float64 `json:"net_warehouse_issue_qty"`
				Stock *float64 `json:"current_stock"`
			} `json:"items"`
		} `json:"data"`
	}
	if err = json.Unmarshal(materialResponse.Body.Bytes(), &materialDashboard); err != nil {
		t.Fatal(err)
	}
	if materialResponse.Code != http.StatusOK || !materialDashboard.Success || len(materialDashboard.Data.Items) != 1 || materialDashboard.Data.Items[0].Code != "QA-MATERIAL" || materialDashboard.Data.Items[0].Net == nil || *materialDashboard.Data.Items[0].Net != 1 || materialDashboard.Data.Items[0].Stock != nil || materialDashboard.Data.Summary.Total == nil || *materialDashboard.Data.Summary.Total != 1 || materialDashboard.Data.Summary.Unit == nil || *materialDashboard.Data.Summary.Unit != "EA" {
		t.Fatalf("material dashboard mismatch %d: %s", materialResponse.Code, materialResponse.Body.String())
	}
	code, listEnv := doJSON(t, mux, http.MethodGet, "/api/v1/breakdowns", nil, actor)
	var list struct {
		Items []maintenance.BreakdownReport `json:"items"`
	}
	if err = json.Unmarshal(listEnv.Data, &list); err != nil || code != http.StatusOK || len(list.Items) != 1 || list.Items[0].LinkedWOID == nil || *list.Items[0].LinkedWOID != wo.ID || list.Items[0].LinkedWONumber != wo.WONumber {
		t.Fatalf("breakdown link after reload: status=%d error=%v payload=%s", code, err, listEnv.Data)
	}
	photoData, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/aL0AAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	photoPath := "/api/v1/breakdowns/" + bd.ID + "/photos"
	sendPhoto := func(phase, workOrderID string, content []byte, acting *middleware.Actor) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("phase", phase); err != nil {
			t.Fatal(err)
		}
		if workOrderID != "" {
			if err := writer.WriteField("work_order_id", workOrderID); err != nil {
				t.Fatal(err)
			}
		}
		part, err := writer.CreateFormFile("file", "qa.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err = writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, photoPath, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		if acting != nil {
			req = req.WithContext(middleware.WithActor(req.Context(), *acting))
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := sendPhoto("BEFORE", "", photoData, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous photo: %d", rec.Code)
	}
	if rec := sendPhoto("BEFORE", "", []byte("not a photo"), actor); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("invalid photo: %d", rec.Code)
	}
	if rec := sendPhoto("BEFORE", "", make([]byte, (5<<20)+1), actor); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("large photo: %d", rec.Code)
	}
	if rec := sendPhoto("AFTER", "00000000-0000-4000-8000-000000000099", photoData, actor); rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong WO photo: %d", rec.Code)
	}
	for _, item := range []struct{ phase, woID string }{{"BEFORE", ""}, {"AFTER", wo.ID}} {
		if rec := sendPhoto(item.phase, item.woID, photoData, actor); rec.Code != http.StatusCreated {
			t.Fatalf("photo %s: %d %s", item.phase, rec.Code, rec.Body.String())
		}
	}
	code, photoEnv := doJSON(t, mux, http.MethodGet, photoPath, nil, actor)
	var photoList struct {
		Items []struct{ ID, Phase string } `json:"items"`
	}
	if err = json.Unmarshal(photoEnv.Data, &photoList); err != nil || code != http.StatusOK || len(photoList.Items) != 2 {
		t.Fatalf("photo list: %d %v %s", code, err, photoEnv.Data)
	}
	reqPhoto := httptest.NewRequest(http.MethodGet, photoPath+"/"+photoList.Items[0].ID, nil)
	reqPhoto = reqPhoto.WithContext(middleware.WithActor(reqPhoto.Context(), *actor))
	recPhoto := httptest.NewRecorder()
	mux.ServeHTTP(recPhoto, reqPhoto)
	if recPhoto.Code != http.StatusOK || !bytes.Equal(recPhoto.Body.Bytes(), photoData) {
		t.Fatalf("photo read: %d", recPhoto.Code)
	}
	deniedActor := *actor
	deniedActor.Scopes = []middleware.ActorScope{{DivisionCode: domain.DivisionMaintenance, AreaCode: "OTHER-AREA"}}
	if rec := sendPhoto("BEFORE", "", photoData, &deniedActor); rec.Code != http.StatusNotFound {
		t.Fatalf("out-of-scope photo: %d", rec.Code)
	}
	code, _ = doJSON(t, mux, http.MethodGet, photoPath, nil, &deniedActor)
	if code != http.StatusNotFound {
		t.Fatalf("out-of-scope photo list: %d", code)
	}
	// Force a storage failure on the temporary table and verify no upload is reported as successful.
	if _, err = db.Exec(`CREATE FUNCTION pg_temp.cmms_qa_fail_photo() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'simulated photo save failure'; END $$ LANGUAGE plpgsql`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TRIGGER cmms_qa_fail_photo BEFORE INSERT ON pg_temp.breakdown_photos FOR EACH ROW EXECUTE FUNCTION pg_temp.cmms_qa_fail_photo()`); err != nil {
		t.Fatal(err)
	}
	if rec := sendPhoto("BEFORE", "", photoData, actor); rec.Code != http.StatusInternalServerError {
		t.Fatalf("failed photo save: %d", rec.Code)
	}
	if _, err = db.Exec(`DROP TRIGGER cmms_qa_fail_photo ON pg_temp.breakdown_photos`); err != nil {
		t.Fatal(err)
	}
	var photoCount int
	if err = db.QueryRow(`SELECT count(*) FROM pg_temp.breakdown_photos`).Scan(&photoCount); err != nil || photoCount != 2 {
		t.Fatalf("photo save failure changed data: %d %v", photoCount, err)
	}
	path := "/api/v1/work-orders/" + wo.ID
	// A failed child query must be reported, rather than displayed as empty history.
	if _, err = db.Exec(`ALTER TABLE pg_temp.wo_eta_history RENAME COLUMN reason TO qa_hidden_reason`); err != nil {
		t.Fatal(err)
	}
	code, _ = doJSON(t, mux, http.MethodGet, path, nil, actor)
	if code != http.StatusInternalServerError {
		t.Fatalf("failed history query returned %d", code)
	}
	if _, err = db.Exec(`ALTER TABLE pg_temp.wo_eta_history RENAME COLUMN qa_hidden_reason TO reason`); err != nil {
		t.Fatal(err)
	}
	code, env = doJSON(t, mux, http.MethodGet, path, nil, actor)
	if code != http.StatusOK {
		t.Fatalf("detail after repair: %d %+v", code, env.Error)
	}
	code, env = doJSON(t, mux, http.MethodPatch, path+"/execution", map[string]any{"version": wo.Version, "diagnosis": "Diagnosis QA", "action_taken": "Perbaikan QA"}, actor)
	if code != http.StatusOK {
		t.Fatalf("execution: %d %+v", code, env.Error)
	}
	for _, step := range []struct {
		path string
		body map[string]any
	}{{"/submit", map[string]any{"work_result": "COMPLETED"}}, {"/verify", map[string]any{"decision": "APPROVE"}}} {
		code, env = doJSON(t, mux, http.MethodPost, path+step.path, step.body, actor)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %+v", step.path, code, env.Error)
		}
	}

	// Exercise the real PostgreSQL lookup and middleware on the same temporary data.
	guard := maintenance.NewHandler(store).RequireWorkOrderScope(nil, false, mux)
	wrongArea := *actor
	wrongArea.Scopes = []middleware.ActorScope{{DivisionCode: domain.DivisionMaintenance, AreaCode: "OTHER-AREA", CanVerify: true}}
	for _, check := range []struct {
		actor *middleware.Actor
		want  int
	}{{actor, http.StatusOK}, {&wrongArea, http.StatusForbidden}} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req = req.WithContext(middleware.WithActor(req.Context(), *check.actor))
		rec := httptest.NewRecorder()
		guard.ServeHTTP(rec, req)
		if rec.Code != check.want {
			t.Fatalf("scoped WO read: got %d, want %d", rec.Code, check.want)
		}
	}

	// A temporary trigger forces a write failure without modifying permanent data.
	_, err = db.Exec(`CREATE FUNCTION pg_temp.cmms_qa_fail_close() RETURNS trigger AS $$
		BEGIN IF NEW.status = 'CLOSED' AND NEW.work_result = 'PARTIALLY_COMPLETED' THEN
		RAISE EXCEPTION 'simulated close failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TRIGGER cmms_qa_fail_close BEFORE UPDATE ON pg_temp.work_orders FOR EACH ROW EXECUTE FUNCTION pg_temp.cmms_qa_fail_close()`)
	if err != nil {
		t.Fatal(err)
	}
	code, _ = doJSON(t, mux, http.MethodPost, path+"/close", map[string]any{"work_result": "PARTIALLY_COMPLETED"}, actor)
	if code != http.StatusInternalServerError {
		t.Fatalf("expected failed close, got %d", code)
	}
	var failedStatus string
	if err = db.QueryRow(`SELECT status FROM work_orders WHERE id=$1`, wo.ID).Scan(&failedStatus); err != nil || failedStatus != "PENDING_VERIFICATION" {
		t.Fatalf("failed close changed status: %s %v", failedStatus, err)
	}
	code, env = doJSON(t, mux, http.MethodPost, path+"/close", map[string]any{}, actor)
	if code != http.StatusOK {
		t.Fatalf("retry close: %d %+v", code, env.Error)
	}
	code, _ = doJSON(t, mux, http.MethodPost, path+"/close", map[string]any{}, actor)
	if code != http.StatusConflict {
		t.Fatalf("duplicate close: got %d", code)
	}
	if rec := sendPhoto("AFTER", wo.ID, photoData, actor); rec.Code != http.StatusConflict {
		t.Fatalf("closed WO photo: %d", rec.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/assets/"+bd.AssetID+"/machine-card", nil)
	request.SetPathValue("id", bd.AssetID)
	request = request.WithContext(middleware.WithActor(context.Background(), *actor))
	rec := httptest.NewRecorder()
	assets.NewHandler(store, true).QueryMachineCard(rec, request)
	var card struct {
		Success bool `json:"success"`
		Data    struct {
			History []struct {
				ID       string `json:"id"`
				WONumber string `json:"wo_number"`
			} `json:"history"`
		} `json:"data"`
	}
	if err = json.Unmarshal(rec.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || !card.Success || len(card.Data.History) != 1 || card.Data.History[0].ID != wo.ID || card.Data.History[0].WONumber != wo.WONumber {
		t.Fatalf("machine card %d: %s", rec.Code, rec.Body.String())
	}
	var status string
	var version int
	if err = db.QueryRow(`SELECT status,version FROM assets WHERE id=$1`, bd.AssetID).Scan(&status, &version); err != nil {
		t.Fatal(err)
	}
	if status != "BREAKDOWN" || version != 2 {
		t.Fatalf("unexpected asset state after close: %s version %d", status, version)
	}

	// Module 1 must read the same closed work and asset from the shared tables.
	dashboardRequest := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview?division=MAINTENANCE", nil)
	dashboardRequest = dashboardRequest.WithContext(middleware.WithActor(context.Background(), *actor))
	dashboardResponse := httptest.NewRecorder()
	dashboard.NewHandler(store).Overview(dashboardResponse, dashboardRequest)
	var overview struct {
		Success bool `json:"success"`
		Data    struct {
			Summary struct {
				TotalAssets    *int `json:"total_assets"`
				OpenBreakdowns *int `json:"open_breakdowns"`
			} `json:"summary"`
			WorkOrders []struct {
				Status string `json:"status"`
				Count  *int   `json:"count"`
			} `json:"work_orders_by_status"`
		} `json:"data"`
	}
	if err = json.Unmarshal(dashboardResponse.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	closed := 0
	for _, item := range overview.Data.WorkOrders {
		if item.Status == "CLOSED" && item.Count != nil {
			closed = *item.Count
		}
	}
	if dashboardResponse.Code != http.StatusOK || !overview.Success || overview.Data.Summary.TotalAssets == nil || *overview.Data.Summary.TotalAssets != 1 || overview.Data.Summary.OpenBreakdowns == nil || *overview.Data.Summary.OpenBreakdowns != 0 || closed != 1 {
		t.Fatalf("dashboard mismatch %d: %s", dashboardResponse.Code, dashboardResponse.Body.String())
	}
}
