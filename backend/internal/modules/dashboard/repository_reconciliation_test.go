package dashboard

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/jackc/pgx/v5/stdlib"
)

// TestDashboardReconciliationSuite executes six automated rollback-safe reconciliation
// tests (Phase 3.5 — T2-35-01) against the real, unmodified Track 2 repository functions
// and HTTP handlers.
//
// Isolation architecture (defense-in-depth):
//  1. Target safety gate refuses missing CMMS_TEST_DATABASE_URL, non-local hosts, or
//     production-like database names, and verifies expected CMMS schema on the source DB.
//  2. A dedicated disposable temporary database (cmms_test_reconcile_<pid>_<ns>) is
//     created from migrations 001–004 so zero writes ever touch shared cmms_db.
//  3. Every subtest runs inside a single PostgreSQL transaction (BEGIN ... ROLLBACK)
//     exposed as a 1-connection *sql.DB, then explicitly asserts post-ROLLBACK row
//     counts equal 0 via a separate verification connection.
//  4. Suite teardown terminates sessions on the disposable DB, runs DROP DATABASE, and
//     verifies the temporary DB no longer exists in pg_database.
func TestDashboardReconciliationSuite(t *testing.T) {
	rawDSN := strings.TrimSpace(os.Getenv("CMMS_TEST_DATABASE_URL"))
	if rawDSN == "" {
		t.Skip("CMMS_TEST_DATABASE_URL not set; skipping rollback-safe PostgreSQL reconciliation suite")
	}

	parsedDSN := validateApprovedTestDSN(t, rawDSN)
	verifySourceCMMSSchema(t, rawDSN)

	tempDBName, tempDSN := createDisposableMigratedTestDB(t, parsedDSN)
	verifyDB, err := sql.Open("pgx", tempDSN)
	if err != nil {
		t.Fatalf("open verification pool on %s: %v", tempDBName, err)
	}
	t.Cleanup(func() { _ = verifyDB.Close() })

	t.Run("Test1_BreakdownToWorkOrderFanOut", func(t *testing.T) {
		runReconciliationTxTest(t, tempDSN, verifyDB, testBreakdownToWorkOrderFanOut)
	})
	t.Run("Test2_NetWarehouseIssue_IssueMinusReturn", func(t *testing.T) {
		runReconciliationTxTest(t, tempDSN, verifyDB, testNetWarehouseIssue)
	})
	t.Run("Test3_CrossPeriodReturnAndMonthlyYearlyParity", func(t *testing.T) {
		runReconciliationTxTest(t, tempDSN, verifyDB, testCrossPeriodReturnAndMonthlyYearlyParity)
	})
	t.Run("Test4_WIBBoundaryTimestamps", func(t *testing.T) {
		runReconciliationTxTest(t, tempDSN, verifyDB, testWIBBoundaryTimestamps)
	})
	t.Run("Test5_ALCOAZeroVsNull", func(t *testing.T) {
		runReconciliationTxTest(t, tempDSN, verifyDB, testALCOAZeroVsNull)
	})
	t.Run("Test6_DivisionToDepartmentAggregationParity", func(t *testing.T) {
		runReconciliationTxTest(t, tempDSN, verifyDB, testDivisionToDepartmentParity)
	})
}

// --- Safety Gate, Disposable DB Lifecycle & Single-Transaction *sql.DB Harness ---

func parseAndValidateTestDSN(rawDSN string) (*url.URL, error) {
	u, err := url.Parse(rawDSN)
	if err != nil {
		return nil, fmt.Errorf("invalid CMMS_TEST_DATABASE_URL: %w", err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return nil, fmt.Errorf("refusing non-postgres scheme %q in CMMS_TEST_DATABASE_URL", u.Scheme)
	}

	host := strings.ToLower(u.Hostname())
	allowedHosts := map[string]bool{
		"localhost": true,
		"127.0.0.1": true,
		"::1":       true,
		"postgres":  true,
	}
	if !allowedHosts[host] {
		return nil, fmt.Errorf("refusing test execution against non-local host %q", host)
	}

	dbName := strings.ToLower(strings.TrimPrefix(u.Path, "/"))
	if dbName == "" {
		return nil, errors.New("CMMS_TEST_DATABASE_URL must specify an explicit database name")
	}
	for _, forbidden := range []string{"prod", "prd", "live", "staging", "stg"} {
		if strings.Contains(dbName, forbidden) {
			return nil, fmt.Errorf("refusing test execution against production-like database %q", dbName)
		}
	}
	if dbName != "cmms_db" && !strings.HasPrefix(dbName, "cmms_test") {
		return nil, fmt.Errorf("refusing unapproved target database %q (allowed: cmms_db or cmms_test*)", dbName)
	}
	return u, nil
}

func validateApprovedTestDSN(t *testing.T, rawDSN string) *url.URL {
	t.Helper()
	u, err := parseAndValidateTestDSN(rawDSN)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestReconciliationDSNSafetyGuard(t *testing.T) {
	cases := []struct {
		name    string
		dsn     string
		wantErr bool
	}{
		{name: "approved_local_cmms_db", dsn: "postgres://u:p@127.0.0.1:5432/cmms_db?sslmode=disable", wantErr: false},
		{name: "approved_localhost_cmms_test", dsn: "postgresql://u:p@localhost:5432/cmms_test_uat?sslmode=disable", wantErr: false},
		{name: "reject_remote_host", dsn: "postgres://u:p@db.bintangtoedjoe.internal:5432/cmms_db", wantErr: true},
		{name: "reject_prod_db", dsn: "postgres://u:p@127.0.0.1:5432/cmms_prod", wantErr: true},
		{name: "reject_staging_db", dsn: "postgres://u:p@127.0.0.1:5432/cmms_staging", wantErr: true},
		{name: "reject_unapproved_db", dsn: "postgres://u:p@127.0.0.1:5432/postgres", wantErr: true},
		{name: "reject_missing_db_name", dsn: "postgres://u:p@127.0.0.1:5432/", wantErr: true},
		{name: "reject_non_postgres_scheme", dsn: "mysql://u:p@127.0.0.1:3306/cmms_db", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseAndValidateTestDSN(tc.dsn)
			if tc.wantErr && err == nil {
				t.Fatalf("expected DSN %q to be rejected, got nil error", tc.dsn)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected DSN %q to be accepted, got error: %v", tc.dsn, err)
			}
		})
	}
}

func verifySourceCMMSSchema(t *testing.T, sourceDSN string) {
	t.Helper()
	db, err := sql.Open("pgx", sourceDSN)
	if err != nil {
		t.Fatalf("open source DB for read-only schema check: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var divCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM divisions
		WHERE code IN ('BUILDING', 'MAINTENANCE', 'SPARE_PART', 'UTILITY')
	`).Scan(&divCount); err != nil {
		t.Fatalf("source DB failed CMMS divisions schema check: %v", err)
	}
	if divCount != 4 {
		t.Fatalf("expected 4 canonical divisions in source DB, got %d", divCount)
	}

	var requiredTables int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_name IN (
			'divisions','users','assets','breakdown_reports','work_orders',
			'spare_parts','wo_material_transactions','kpi_definitions','maintenance_budgets'
		  )
	`).Scan(&requiredTables); err != nil {
		t.Fatalf("source DB failed table existence check: %v", err)
	}
	if requiredTables != 9 {
		t.Fatalf("expected 9 core CMMS tables in source DB, got %d", requiredTables)
	}
}

func dsnWithDatabase(base *url.URL, dbName string) string {
	cloned := *base
	cloned.Path = "/" + dbName
	return cloned.String()
}

func repoMigrationsDir(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("cannot resolve test file path")
	}
	// backend/internal/modules/dashboard/repository_reconciliation_test.go -> repo root
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", ".."))
	migDir := filepath.Join(repoRoot, "database", "migrations")
	if _, err := os.Stat(migDir); err != nil {
		t.Fatalf("cannot locate database/migrations directory at %s: %v", migDir, err)
	}
	return migDir
}

func createDisposableMigratedTestDB(t *testing.T, baseURL *url.URL) (string, string) {
	t.Helper()
	adminDSN := dsnWithDatabase(baseURL, "postgres")
	adminDB, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatalf("open postgres maintenance DB: %v", err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tempDBName := fmt.Sprintf("cmms_test_reconcile_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := adminDB.ExecContext(ctx, fmt.Sprintf(`CREATE DATABASE "%s"`, tempDBName)); err != nil {
		t.Fatalf("create disposable test DB %s failed: %v", tempDBName, err)
	}

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanCancel()
		_, _ = adminDB.ExecContext(cleanCtx,
			`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`,
			tempDBName,
		)
		if _, dropErr := adminDB.ExecContext(cleanCtx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s"`, tempDBName)); dropErr != nil {
			t.Errorf("failed to drop disposable test DB %s: %v", tempDBName, dropErr)
			return
		}
		var remaining int
		if chkErr := adminDB.QueryRowContext(cleanCtx, `SELECT COUNT(*) FROM pg_database WHERE datname = $1`, tempDBName).Scan(&remaining); chkErr != nil {
			t.Errorf("failed to verify disposable DB cleanup for %s: %v", tempDBName, chkErr)
		} else if remaining != 0 {
			t.Errorf("disposable test DB %s still exists after DROP DATABASE", tempDBName)
		}
	})

	tempDSN := dsnWithDatabase(baseURL, tempDBName)
	tempDB, err := sql.Open("pgx", tempDSN)
	if err != nil {
		t.Fatalf("open disposable DB %s: %v", tempDBName, err)
	}
	defer tempDB.Close()

	if _, err := tempDB.ExecContext(ctx, `CREATE EXTENSION IF NOT EXISTS pgcrypto; CREATE EXTENSION IF NOT EXISTS "uuid-ossp";`); err != nil {
		t.Fatalf("enable extensions on %s: %v", tempDBName, err)
	}

	migDir := repoMigrationsDir(t)
	migrations := []string{
		"001_core_auth_rbac_audit.sql",
		"002_assets_machine_card.sql",
		"003_maintenance_operations.sql",
		"004_kpi_analytics_reporting.sql",
	}
	for _, mig := range migrations {
		sqlBytes, readErr := os.ReadFile(filepath.Join(migDir, mig))
		if readErr != nil {
			t.Fatalf("read migration %s: %v", mig, readErr)
		}
		if _, execErr := tempDB.ExecContext(ctx, string(sqlBytes)); execErr != nil {
			t.Fatalf("apply migration %s on %s: %v", mig, tempDBName, execErr)
		}
	}

	return tempDBName, tempDSN
}

// txBoundConnector hands out a single PostgreSQL driver.Conn already inside BEGIN
// so unmodified repository functions accepting *sql.DB execute inside one rollback-safe transaction.
type txBoundConnector struct {
	conn *txBoundConn
	drv  driver.Driver
}

func (c *txBoundConnector) Connect(context.Context) (driver.Conn, error) { return c.conn, nil }
func (c *txBoundConnector) Driver() driver.Driver                        { return c.drv }

type txBoundConn struct {
	raw driver.Conn
}

func (c *txBoundConn) Prepare(q string) (driver.Stmt, error) { return c.raw.Prepare(q) }
func (c *txBoundConn) Close() error                          { return nil } // Lifecycle managed explicitly by runReconciliationTxTest
func (c *txBoundConn) Begin() (driver.Tx, error) {
	return nil, errors.New("nested Begin not supported in txBoundConn")
}
func (c *txBoundConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.raw.(driver.QueryerContext).QueryContext(ctx, query, args)
}
func (c *txBoundConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.raw.(driver.ExecerContext).ExecContext(ctx, query, args)
}
func (c *txBoundConn) Ping(ctx context.Context) error {
	if p, ok := c.raw.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func runReconciliationTxTest(
	t *testing.T,
	tempDSN string,
	verifyDB *sql.DB,
	fn func(t *testing.T, ctx context.Context, txDB *sql.DB, fx *fixtureBuilder),
) {
	t.Helper()
	drv := stdlib.GetDefaultDriver()
	rawConn, err := drv.Open(tempDSN)
	if err != nil {
		t.Fatalf("open raw pgx driver conn: %v", err)
	}

	tx, err := rawConn.Begin()
	if err != nil {
		_ = rawConn.Close()
		t.Fatalf("begin PostgreSQL transaction: %v", err)
	}

	txDB := sql.OpenDB(&txBoundConnector{
		conn: &txBoundConn{raw: rawConn},
		drv:  drv,
	})
	txDB.SetMaxOpenConns(1)
	txDB.SetMaxIdleConns(1)

	ctx := context.Background()
	fx := newFixtureBuilder(t, ctx, txDB)

	rolledBack := false
	rollbackNow := func() {
		if rolledBack {
			return
		}
		rolledBack = true
		_ = txDB.Close()
		if rbErr := tx.Rollback(); rbErr != nil {
			t.Errorf("transaction ROLLBACK failed: %v", rbErr)
		}
		_ = rawConn.Close()
	}
	defer rollbackNow()

	fn(t, ctx, txDB, fx)

	// Explicitly roll back and PROVE zero rows persisted using an independent connection.
	rollbackNow()
	assertZeroOperationalRowsAfterRollback(t, verifyDB)
}

func assertZeroOperationalRowsAfterRollback(t *testing.T, verifyDB *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var divs, kpis, users, assets, brs, wos, parts, txs, budgets int
	err := verifyDB.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM divisions),
			(SELECT COUNT(*) FROM kpi_definitions),
			(SELECT COUNT(*) FROM users),
			(SELECT COUNT(*) FROM assets),
			(SELECT COUNT(*) FROM breakdown_reports),
			(SELECT COUNT(*) FROM work_orders),
			(SELECT COUNT(*) FROM spare_parts),
			(SELECT COUNT(*) FROM wo_material_transactions),
			(SELECT COUNT(*) FROM maintenance_budgets)
	`).Scan(&divs, &kpis, &users, &assets, &brs, &wos, &parts, &txs, &budgets)
	if err != nil {
		t.Fatalf("post-rollback verification query failed: %v", err)
	}
	if divs != 4 || kpis != 3 {
		t.Fatalf("seeded master rows mutated after rollback: divisions=%d (want 4), kpi_definitions=%d (want 3)", divs, kpis)
	}
	if users != 0 || assets != 0 || brs != 0 || wos != 0 || parts != 0 || txs != 0 || budgets != 0 {
		t.Fatalf("ROLLBACK LEAK DETECTED: users=%d assets=%d br=%d wo=%d parts=%d tx=%d budgets=%d",
			users, assets, brs, wos, parts, txs, budgets)
	}
}

// --- Deterministic Fixture Builder & Exact Decimal Helpers ---

type fixtureBuilder struct {
	t         *testing.T
	ctx       context.Context
	db        *sql.DB
	prefix    string
	actorID   string
	divisions map[string]string
	seq       int
}

func newFixtureBuilder(t *testing.T, ctx context.Context, db *sql.DB) *fixtureBuilder {
	t.Helper()
	fb := &fixtureBuilder{
		t:         t,
		ctx:       ctx,
		db:        db,
		prefix:    fmt.Sprintf("FX%d", time.Now().UnixNano()%1_000_000),
		divisions: make(map[string]string, 4),
	}

	rows, err := db.QueryContext(ctx, `SELECT code, id::text FROM divisions`)
	if err != nil {
		t.Fatalf("load canonical divisions: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code, id string
		if err := rows.Scan(&code, &id); err != nil {
			t.Fatalf("scan division: %v", err)
		}
		fb.divisions[code] = id
	}
	for _, code := range []string{"BUILDING", "MAINTENANCE", "SPARE_PART", "UTILITY"} {
		if fb.divisions[code] == "" {
			t.Fatalf("missing canonical division %s", code)
		}
	}

	emp := fb.prefix + "-USR"
	err = db.QueryRowContext(ctx, `
		INSERT INTO users (employee_id, username, full_name, email, password_hash, role, is_active)
		VALUES ($1, $2, 'Reconciliation Fixture Actor', $3, '$2a$10$fixturehashonly0000000000000000000000000000000000000', 'MANAGER', true)
		RETURNING id::text
	`, emp, strings.ToLower(emp), strings.ToLower(emp)+"@local.invalid").Scan(&fb.actorID)
	if err != nil {
		t.Fatalf("insert fixture actor: %v", err)
	}
	return fb
}

func (fb *fixtureBuilder) nextCode(tag string) string {
	fb.seq++
	return fmt.Sprintf("%s-%s-%03d", fb.prefix, tag, fb.seq)
}

func (fb *fixtureBuilder) insertAsset(divCode, status, name string) (id string, code string) {
	fb.t.Helper()
	code = fb.nextCode("AST")
	err := fb.db.QueryRowContext(fb.ctx, `
		INSERT INTO assets (
			asset_code, qr_code_value, name, asset_type, category, division_id,
			criticality, status, operating_hours, is_gxp_relevant, technical_specs, created_by
		)
		VALUES ($1, $2, $3, 'PRODUCTION', 'PACKAGING', $4::uuid, 'HIGH', $5, 1000, true, '{}'::jsonb, $6::uuid)
		RETURNING id::text
	`, code, "QR-"+code, name, fb.divisions[divCode], status, fb.actorID).Scan(&id)
	if err != nil {
		fb.t.Fatalf("insert asset %s: %v", code, err)
	}
	return id, code
}

func (fb *fixtureBuilder) insertBreakdown(assetID, status, occurredAt string, downtimeStart *string) string {
	fb.t.Helper()
	repNo := fb.nextCode("BR")
	var id string
	err := fb.db.QueryRowContext(fb.ctx, `
		INSERT INTO breakdown_reports (
			report_no, asset_id, symptom, operating_condition, priority, is_safety_hazard,
			reported_by, occurred_at, downtime_started_at, recorded_at, status
		)
		VALUES ($1, $2::uuid, 'Reconciliation test symptom', 'STOPPED', 'HIGH', false,
		        $3::uuid, $4::timestamptz, $5::timestamptz, $4::timestamptz, $6)
		RETURNING id::text
	`, repNo, assetID, fb.actorID, occurredAt, downtimeStart, status).Scan(&id)
	if err != nil {
		fb.t.Fatalf("insert breakdown %s: %v", repNo, err)
	}
	return id
}

func (fb *fixtureBuilder) insertWorkOrder(
	divCode, assetID, woType, status, opDate string,
	breakdownID *string,
	assetReadyAt *string,
	shift *string,
) string {
	fb.t.Helper()
	woNo := fb.nextCode("WO")
	var id string
	err := fb.db.QueryRowContext(fb.ctx, `
		INSERT INTO work_orders (
			wo_number, wo_type, asset_id, division_id, breakdown_report_id,
			status, priority, operational_date, asset_ready_at, origin_shift, created_by
		)
		VALUES ($1, $2, $3::uuid, $4::uuid, $5::uuid, $6, 'HIGH', $7::date, $8::timestamptz, $9, $10::uuid)
		RETURNING id::text
	`, woNo, woType, assetID, fb.divisions[divCode], breakdownID, status, opDate, assetReadyAt, shift, fb.actorID).Scan(&id)
	if err != nil {
		fb.t.Fatalf("insert work order %s: %v", woNo, err)
	}
	return id
}

func (fb *fixtureBuilder) insertSparePart(codeSuffix, desc, unit, stock string, rop *string) (id, partCode string) {
	fb.t.Helper()
	partCode = fb.prefix + "-" + codeSuffix
	err := fb.db.QueryRowContext(fb.ctx, `
		INSERT INTO spare_parts (part_code, description, unit, available_stock, reorder_point, unit_cost)
		VALUES ($1, $2, $3, $4::numeric, $5::numeric, 10000)
		RETURNING id::text
	`, partCode, desc, unit, stock, rop).Scan(&id)
	if err != nil {
		fb.t.Fatalf("insert spare part %s: %v", partCode, err)
	}
	return id, partCode
}

func (fb *fixtureBuilder) insertMaterialTx(woID, assetID, partID, txType, qty string, reconciled bool, transactedAt string) {
	fb.t.Helper()
	extNo := fb.nextCode("TX")
	_, err := fb.db.ExecContext(fb.ctx, `
		INSERT INTO wo_material_transactions (
			work_order_id, asset_id, spare_part_id, external_tx_no, tx_type,
			quantity, unit_cost_snapshot, reconciled, transacted_by, transacted_at
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6::numeric, 10000, $7, $8::uuid, $9::timestamptz)
	`, woID, assetID, partID, extNo, txType, qty, reconciled, fb.actorID, transactedAt)
	if err != nil {
		fb.t.Fatalf("insert material tx %s: %v", extNo, err)
	}
}

func (fb *fixtureBuilder) insertBudget(divCode string, year, month int, amount, currency string) {
	fb.t.Helper()
	_, err := fb.db.ExecContext(fb.ctx, `
		INSERT INTO maintenance_budgets (fiscal_year, fiscal_month, division_id, category, budget_amount, currency, created_by)
		VALUES ($1, $2, $3::uuid, 'GENERAL', $4::numeric, $5, $6::uuid)
	`, year, month, fb.divisions[divCode], amount, currency, fb.actorID)
	if err != nil {
		fb.t.Fatalf("insert maintenance budget %s %d-%02d: %v", divCode, year, month, err)
	}
}

func mustRat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(strings.TrimSpace(s))
	if !ok {
		t.Fatalf("cannot parse exact decimal %q", s)
	}
	return r
}

func ratFromFloat(f float64) *big.Rat {
	// Format to 6 decimal places to compare exact decimal values cleanly without binary float drift.
	r, _ := new(big.Rat).SetString(fmt.Sprintf("%.6f", f))
	return r
}

func assertExactDecimal(t *testing.T, label string, got *float64, wantDecimal string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: expected exact decimal %s, got nil", label, wantDecimal)
	}
	gotRat := ratFromFloat(*got)
	wantRat := mustRat(t, wantDecimal)
	if gotRat.Cmp(wantRat) != 0 {
		t.Errorf("%s: decimal mismatch: got %s (raw=%v), want %s", label, gotRat.FloatString(3), *got, wantRat.FloatString(3))
	}
}

// --- TEST 1: Breakdown to Work Order 1:N Fan-Out ---

func testBreakdownToWorkOrderFanOut(t *testing.T, ctx context.Context, txDB *sql.DB, fx *fixtureBuilder) {
	a1ID, a1Code := fx.insertAsset("MAINTENANCE", "ACTIVE", "Blister Packer A1")
	a2ID, a2Code := fx.insertAsset("UTILITY", "ACTIVE", "Chiller Unit U1")

	s1 := "SHIFT_1"
	s2 := "SHIFT_2"

	// BR-1 on Asset 1: downtime starts 08:00 WIB, linked to 3 WOs (ready 08:30, 09:00, 09:15 -> MAX = 09:15 => 75 min)
	dt1 := "2026-08-10T08:00:00+07:00"
	br1 := fx.insertBreakdown(a1ID, "RESOLVED", "2026-08-10T08:00:00+07:00", &dt1)
	r1a := "2026-08-10T08:30:00+07:00"
	r1b := "2026-08-10T09:00:00+07:00"
	r1c := "2026-08-10T09:15:00+07:00"
	fx.insertWorkOrder("MAINTENANCE", a1ID, "BREAKDOWN", "CLOSED", "2026-08-10", &br1, &r1a, &s1)
	fx.insertWorkOrder("MAINTENANCE", a1ID, "BREAKDOWN", "CLOSED", "2026-08-10", &br1, &r1b, &s1)
	fx.insertWorkOrder("MAINTENANCE", a1ID, "BREAKDOWN", "CLOSED", "2026-08-10", &br1, &r1c, &s1)

	// BR-2 on Asset 1 (same SHIFT_1): 10:00 -> 10:45 => 45 min (group total: 2 incidents, 120 min)
	dt2 := "2026-08-10T10:00:00+07:00"
	br2 := fx.insertBreakdown(a1ID, "RESOLVED", "2026-08-10T10:00:00+07:00", &dt2)
	r2 := "2026-08-10T10:45:00+07:00"
	fx.insertWorkOrder("MAINTENANCE", a1ID, "BREAKDOWN", "CLOSED", "2026-08-10", &br2, &r2, &s1)

	// BR-3 on Asset 1 (SHIFT_2): 14:00 -> 14:30 => 30 min (distinct asset:shift group)
	dt3 := "2026-08-10T14:00:00+07:00"
	br3 := fx.insertBreakdown(a1ID, "RESOLVED", "2026-08-10T14:00:00+07:00", &dt3)
	r3 := "2026-08-10T14:30:00+07:00"
	fx.insertWorkOrder("MAINTENANCE", a1ID, "BREAKDOWN", "CLOSED", "2026-08-10", &br3, &r3, &s2)

	// BR-4 on Asset 2 (SHIFT_1): 11:00 -> 11:20 => 20 min
	dt4 := "2026-08-10T11:00:00+07:00"
	br4 := fx.insertBreakdown(a2ID, "OPEN", "2026-08-10T11:00:00+07:00", &dt4)
	r4 := "2026-08-10T11:20:00+07:00"
	fx.insertWorkOrder("UTILITY", a2ID, "BREAKDOWN", "OPEN", "2026-08-10", &br4, &r4, &s1)

	resp, err := fetchBreakdownDowntime(ctx, txDB, DashboardFilter{})
	if err != nil {
		t.Fatalf("fetchBreakdownDowntime failed: %v", err)
	}

	if len(resp.Items) != 3 {
		t.Fatalf("expected 3 unique (asset, shift) groups, got %d: %+v", len(resp.Items), resp.Items)
	}

	seenIDs := make(map[string]bool)
	totalIncidents := 0
	byKey := make(map[string]BreakdownDowntimeItem)
	for _, it := range resp.Items {
		if seenIDs[it.ID] {
			t.Errorf("duplicate composite group ID %q", it.ID)
		}
		seenIDs[it.ID] = true
		if it.IncidentCount == nil {
			t.Fatalf("nil incident_count for %+v", it)
		}
		totalIncidents += *it.IncidentCount
		shift := "UNASSIGNED"
		if it.Shift != nil {
			shift = *it.Shift
		}
		byKey[*it.AssetCode+":"+shift] = it
	}

	// Prove total incidents equals exact distinct breakdown_reports count (4), NOT work_orders count (6).
	var exactDistinct int
	if err := txDB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT id) FROM breakdown_reports`).Scan(&exactDistinct); err != nil {
		t.Fatalf("count distinct breakdowns: %v", err)
	}
	if totalIncidents != exactDistinct || totalIncidents != 4 {
		t.Errorf("1:N fan-out inflation: got totalIncidents=%d, exactDistinct=%d (want 4)", totalIncidents, exactDistinct)
	}

	g1 := byKey[a1Code+":SHIFT_1"]
	if g1.IncidentCount == nil || *g1.IncidentCount != 2 {
		t.Errorf("Asset1 SHIFT_1 incident_count=%v, want 2 (3 WOs on BR-1 must not inflate)", g1.IncidentCount)
	}
	assertExactDecimal(t, "Asset1 SHIFT_1 downtime_minutes", g1.DowntimeMinutes, "120.000")

	g2 := byKey[a1Code+":SHIFT_2"]
	if g2.IncidentCount == nil || *g2.IncidentCount != 1 {
		t.Errorf("Asset1 SHIFT_2 incident_count=%v, want 1", g2.IncidentCount)
	}
	assertExactDecimal(t, "Asset1 SHIFT_2 downtime_minutes", g2.DowntimeMinutes, "30.000")

	g3 := byKey[a2Code+":SHIFT_1"]
	if g3.IncidentCount == nil || *g3.IncidentCount != 1 {
		t.Errorf("Asset2 SHIFT_1 incident_count=%v, want 1", g3.IncidentCount)
	}
	assertExactDecimal(t, "Asset2 SHIFT_1 downtime_minutes", g3.DowntimeMinutes, "20.000")
}

// --- TEST 2: Net Warehouse Issue (ISSUE - RETURN) ---

func testNetWarehouseIssue(t *testing.T, ctx context.Context, txDB *sql.DB, fx *fixtureBuilder) {
	assetID, _ := fx.insertAsset("MAINTENANCE", "ACTIVE", "Tablet Press M1")
	woID := fx.insertWorkOrder("MAINTENANCE", assetID, "CORRECTIVE", "CLOSED", "2026-03-10", nil, nil, nil)

	rop := "5.000"
	p1ID, p1Code := fx.insertSparePart("SP01", "Bearing 6205", "PCS", "25.000", &rop)
	p2ID, p2Code := fx.insertSparePart("SP02", "V-Belt A42", "PCS", "12.000", nil)

	// SP01: ISSUE(10.250, rec=true) + ISSUE(5.500, rec=false) - RETURN(2.125, rec=true) - RETURN(1.375, rec=false) = 12.250
	// Plus REQUEST(99.000, rec=true) and REQUEST(50.000, rec=false) which must contribute 0.
	fx.insertMaterialTx(woID, assetID, p1ID, "ISSUE", "10.250", true, "2026-03-10T09:00:00+07:00")
	fx.insertMaterialTx(woID, assetID, p1ID, "ISSUE", "5.500", false, "2026-03-10T10:00:00+07:00")
	fx.insertMaterialTx(woID, assetID, p1ID, "RETURN", "2.125", true, "2026-03-10T11:00:00+07:00")
	fx.insertMaterialTx(woID, assetID, p1ID, "RETURN", "1.375", false, "2026-03-10T12:00:00+07:00")
	fx.insertMaterialTx(woID, assetID, p1ID, "REQUEST", "99.000", true, "2026-03-10T08:00:00+07:00")
	fx.insertMaterialTx(woID, assetID, p1ID, "REQUEST", "50.000", false, "2026-03-10T08:30:00+07:00")

	// SP02: RETURN-only (3.500, rec=false) => -3.500
	fx.insertMaterialTx(woID, assetID, p2ID, "RETURN", "3.500", false, "2026-03-10T13:00:00+07:00")

	resp, err := fetchSpareParts(ctx, txDB, DashboardFilter{})
	if err != nil {
		t.Fatalf("fetchSpareParts failed: %v", err)
	}

	// Reconcile directly against PostgreSQL exact NUMERIC arithmetic
	var sqlTotalText string
	if err := txDB.QueryRowContext(ctx, `
		SELECT SUM(CASE WHEN tx_type='ISSUE' THEN quantity WHEN tx_type='RETURN' THEN -quantity ELSE 0 END)::text
		FROM wo_material_transactions
		WHERE tx_type IN ('ISSUE', 'RETURN')
	`).Scan(&sqlTotalText); err != nil {
		t.Fatalf("direct SQL net issue check failed: %v", err)
	}
	if mustRat(t, sqlTotalText).Cmp(mustRat(t, "8.750")) != 0 {
		t.Fatalf("SQL ground truth unexpected: got %s, want 8.750", sqlTotalText)
	}

	if resp.Summary == nil || resp.Summary.DateBasis != "transacted_at" {
		t.Fatalf("unexpected summary metadata: %+v", resp.Summary)
	}
	assertExactDecimal(t, "TotalNetWarehouseIssue", resp.Summary.TotalNetWarehouseIssue, sqlTotalText)

	byCode := make(map[string]SparePartAnalysisItem)
	for _, it := range resp.Items {
		byCode[it.PartCode] = it
	}
	assertExactDecimal(t, "SP01 net_warehouse_issue_qty", byCode[p1Code].NetWarehouseIssueQty, "12.250")
	assertExactDecimal(t, "SP02 net_warehouse_issue_qty", byCode[p2Code].NetWarehouseIssueQty, "-3.500")

	// Verify unapproved analytics fields remain strictly nil
	for _, code := range []string{p1Code, p2Code} {
		it := byCode[code]
		if it.TheoreticalQty != nil || it.MovementCategory != nil || it.StockoutRisk != nil {
			t.Errorf("part %s must keep unapproved fields nil: %+v", code, it)
		}
	}
}

// --- TEST 3: Cross-Period Return & Monthly-to-Yearly Parity ---

func testCrossPeriodReturnAndMonthlyYearlyParity(t *testing.T, ctx context.Context, txDB *sql.DB, fx *fixtureBuilder) {
	assetID, _ := fx.insertAsset("MAINTENANCE", "ACTIVE", "Granulator G1")
	woNov25 := fx.insertWorkOrder("MAINTENANCE", assetID, "PREVENTIVE", "CLOSED", "2025-11-20", nil, nil, nil)
	woDec25 := fx.insertWorkOrder("MAINTENANCE", assetID, "CORRECTIVE", "CLOSED", "2025-12-28", nil, nil, nil)
	woJan26 := fx.insertWorkOrder("MAINTENANCE", assetID, "BREAKDOWN", "CLOSED", "2026-01-25", nil, nil, nil)

	pID, _ := fx.insertSparePart("XPER", "Mechanical Seal", "SET", "50.000", nil)

	// 2025-11: ISSUE 20.500 -> month 2025-11 = 20.500
	fx.insertMaterialTx(woNov25, assetID, pID, "ISSUE", "20.500", true, "2025-11-20T10:00:00+07:00")
	// 2025-12: ISSUE 10.250 + cross-period RETURN 4.125 referencing Nov WO -> month 2025-12 = 6.125
	fx.insertMaterialTx(woDec25, assetID, pID, "ISSUE", "10.250", true, "2025-12-28T15:00:00+07:00")
	fx.insertMaterialTx(woNov25, assetID, pID, "RETURN", "4.125", false, "2025-12-03T09:00:00+07:00")
	// 2026-01: ISSUE 15.000 + cross-period RETURN 2.500 referencing Dec 2025 WO -> month 2026-01 = 12.500
	fx.insertMaterialTx(woJan26, assetID, pID, "ISSUE", "15.000", true, "2026-01-25T11:00:00+07:00")
	fx.insertMaterialTx(woDec25, assetID, pID, "RETURN", "2.500", true, "2026-01-04T08:00:00+07:00")
	// 2026-02: cross-period RETURN 3.750 referencing Jan 2026 WO + REQUEST 40.000 -> month 2026-02 = -3.750
	fx.insertMaterialTx(woJan26, assetID, pID, "RETURN", "3.750", false, "2026-02-06T14:00:00+07:00")
	fx.insertMaterialTx(woJan26, assetID, pID, "REQUEST", "40.000", true, "2026-02-06T14:05:00+07:00")

	resp, err := fetchSpareParts(ctx, txDB, DashboardFilter{})
	if err != nil {
		t.Fatalf("fetchSpareParts failed: %v", err)
	}

	wantMonths := []struct {
		period string
		net    string
	}{
		{"2026-02", "-3.750"},
		{"2026-01", "12.500"},
		{"2025-12", "6.125"},
		{"2025-11", "20.500"},
	}
	if len(resp.MonthlyTrends) != len(wantMonths) {
		t.Fatalf("expected %d monthly buckets, got %d: %+v", len(wantMonths), len(resp.MonthlyTrends), resp.MonthlyTrends)
	}

	monthlySumByYear := map[string]*big.Rat{
		"2026": new(big.Rat),
		"2025": new(big.Rat),
	}
	monthlyGrandTotal := new(big.Rat)
	for i, w := range wantMonths {
		got := resp.MonthlyTrends[i]
		if got.PeriodLabel != w.period {
			t.Errorf("monthly[%d] period=%q, want %q", i, got.PeriodLabel, w.period)
		}
		assertExactDecimal(t, "monthly "+w.period, got.NetWarehouseIssue, w.net)
		r := ratFromFloat(*got.NetWarehouseIssue)
		monthlySumByYear[w.period[:4]].Add(monthlySumByYear[w.period[:4]], r)
		monthlyGrandTotal.Add(monthlyGrandTotal, r)
	}

	wantYears := []struct {
		year string
		net  string
	}{
		{"2026", "8.750"},
		{"2025", "26.625"},
	}
	if len(resp.YearlyTrends) != len(wantYears) {
		t.Fatalf("expected %d yearly buckets, got %d: %+v", len(wantYears), len(resp.YearlyTrends), resp.YearlyTrends)
	}
	yearlyGrandTotal := new(big.Rat)
	for i, wy := range wantYears {
		got := resp.YearlyTrends[i]
		if got.PeriodLabel != wy.year {
			t.Errorf("yearly[%d] period=%q, want %q", i, got.PeriodLabel, wy.year)
		}
		assertExactDecimal(t, "yearly "+wy.year, got.NetWarehouseIssue, wy.net)
		gotRat := ratFromFloat(*got.NetWarehouseIssue)
		if gotRat.Cmp(monthlySumByYear[wy.year]) != 0 {
			t.Errorf("year %s parity mismatch: yearly=%s != sum(monthly)=%s",
				wy.year, gotRat.FloatString(3), monthlySumByYear[wy.year].FloatString(3))
		}
		yearlyGrandTotal.Add(yearlyGrandTotal, gotRat)
	}

	assertExactDecimal(t, "Summary.TotalNetWarehouseIssue", resp.Summary.TotalNetWarehouseIssue, "35.375")
	if monthlyGrandTotal.Cmp(yearlyGrandTotal) != 0 || monthlyGrandTotal.Cmp(ratFromFloat(*resp.Summary.TotalNetWarehouseIssue)) != 0 {
		t.Errorf("grand total parity failure: monthly=%s yearly=%s summary=%v",
			monthlyGrandTotal.FloatString(3), yearlyGrandTotal.FloatString(3), *resp.Summary.TotalNetWarehouseIssue)
	}
}

// --- TEST 4: Asia/Jakarta WIB Boundary Timestamps ---

func testWIBBoundaryTimestamps(t *testing.T, ctx context.Context, txDB *sql.DB, fx *fixtureBuilder) {
	assetID, _ := fx.insertAsset("UTILITY", "ACTIVE", "Boiler B1")
	woID := fx.insertWorkOrder("UTILITY", assetID, "CORRECTIVE", "CLOSED", "2026-08-15", nil, nil, nil)
	pID, _ := fx.insertSparePart("WIB", "Pressure Gauge", "PCS", "100.000", nil)

	// Deterministic timestamps spanning WIB boundary around 2026-08-15 (UTC+07:00):
	// Notice 2026-08-15 00:00:00+07 == 2026-08-14 17:00:00Z (previous UTC date!)
	fixtures := []struct {
		ts  string
		qty string
	}{
		{"2026-08-14T23:59:59+07:00", "100.000"}, // 1s before WIB start -> belongs to 2026-08-14
		{"2026-08-15T00:00:00+07:00", "10.000"},  // exact WIB start (inclusive) -> belongs to 2026-08-15
		{"2026-08-15T12:30:00+07:00", "20.000"},  // midday WIB -> belongs to 2026-08-15
		{"2026-08-15T23:59:59+07:00", "30.000"},  // 1s before next WIB day (inclusive) -> belongs to 2026-08-15
		{"2026-08-16T00:00:00+07:00", "200.000"}, // exact next-day exclusive boundary -> belongs to 2026-08-16
	}
	for _, f := range fixtures {
		fx.insertMaterialTx(woID, assetID, pID, "ISSUE", f.qty, true, f.ts)
		fx.insertBreakdown(assetID, "OPEN", f.ts, nil)
	}

	slices := []struct {
		name      string
		from      string
		to        string
		wantNet   string
		wantOpenB int
	}{
		{"day_before_2026-08-14", "2026-08-14", "2026-08-14", "100.000", 1},
		{"target_day_2026-08-15", "2026-08-15", "2026-08-15", "60.000", 3},
		{"day_after_2026-08-16", "2026-08-16", "2026-08-16", "200.000", 1},
		{"full_3_day_span", "2026-08-14", "2026-08-16", "360.000", 5},
	}

	adjacentNetSum := new(big.Rat)
	adjacentOpenSum := 0

	for _, sc := range slices {
		t.Run(sc.name, func(t *testing.T) {
			f := DashboardFilter{DateFrom: sc.from, DateTo: sc.to}
			spResp, err := fetchSpareParts(ctx, txDB, f)
			if err != nil {
				t.Fatalf("fetchSpareParts(%s..%s) failed: %v", sc.from, sc.to, err)
			}
			assertExactDecimal(t, sc.name+" net_warehouse_issue", spResp.Summary.TotalNetWarehouseIssue, sc.wantNet)

			ovResp, err := fetchOverview(ctx, txDB, f)
			if err != nil {
				t.Fatalf("fetchOverview(%s..%s) failed: %v", sc.from, sc.to, err)
			}
			if ovResp.Summary.OpenBreakdowns == nil || *ovResp.Summary.OpenBreakdowns != sc.wantOpenB {
				t.Errorf("%s open_breakdowns=%v, want %d", sc.name, ovResp.Summary.OpenBreakdowns, sc.wantOpenB)
			}

			if sc.from == sc.to {
				adjacentNetSum.Add(adjacentNetSum, ratFromFloat(*spResp.Summary.TotalNetWarehouseIssue))
				adjacentOpenSum += *ovResp.Summary.OpenBreakdowns
			}
		})
	}

	if adjacentNetSum.Cmp(mustRat(t, "360.000")) != 0 {
		t.Errorf("adjacent single-day WIB slices sum=%s, want 360.000 (boundary duplication or drop detected)", adjacentNetSum.FloatString(3))
	}
	if adjacentOpenSum != 5 {
		t.Errorf("adjacent single-day WIB breakdown sum=%d, want 5", adjacentOpenSum)
	}
}

// --- TEST 5: ALCOA+ Zero vs NULL ---

func testALCOAZeroVsNull(t *testing.T, ctx context.Context, txDB *sql.DB, fx *fixtureBuilder) {
	assetID, _ := fx.insertAsset("BUILDING", "ACTIVE", "AHU Building 1")
	// Breakdown with downtime_started_at present, linked WO with asset_ready_at = NULL -> downtime_minutes must be JSON null
	dt := "2026-04-10T09:00:00+07:00"
	brID := fx.insertBreakdown(assetID, "RESOLVED", "2026-04-10T09:00:00+07:00", &dt)
	s1 := "SHIFT_1"
	fx.insertWorkOrder("BUILDING", assetID, "BREAKDOWN", "CLOSED", "2026-04-10", &brID, nil, &s1)

	// Explicit 0.00 IDR budget -> budget_amount must be numeric 0 (NOT null), while actual cost split stays null
	fx.insertBudget("BUILDING", 2026, 4, "0.00", "IDR")

	mux := http.NewServeMux()
	NewHandler(&database.Store{DB: txDB}).RegisterRoutes(mux)

	getJSON := func(path string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode JSON for %s: %v (body=%s)", path, err, rec.Body.String())
		}
		return rec.Code, out
	}

	// 1. Overview: total_assets=1 (positive), open_breakdowns=0 (actual zero), overdue/pm_compliance=null
	code, ovBody := getJSON("/api/v1/dashboard/overview")
	if code != http.StatusOK {
		t.Fatalf("overview expected 200, got %d", code)
	}
	ovSummary := ovBody["data"].(map[string]any)["summary"].(map[string]any)
	if ovSummary["total_assets"] != float64(1) {
		t.Errorf("expected total_assets=1, got %v", ovSummary["total_assets"])
	}
	if ovSummary["open_breakdowns"] != float64(0) {
		t.Errorf("expected open_breakdowns=0 (confirmed numeric zero), got %#v", ovSummary["open_breakdowns"])
	}
	if ovSummary["overdue_work_orders"] != nil || ovSummary["pm_compliance_pct"] != nil {
		t.Errorf("unapproved overview metrics must serialize as JSON null, got %+v", ovSummary)
	}

	// 2. KPI: seeded unapproved definitions stay value=null & status=DATA_UNAVAILABLE
	code, kpiBody := getJSON("/api/v1/dashboard/kpi")
	if code != http.StatusOK {
		t.Fatalf("kpi expected 200, got %d", code)
	}
	metrics := kpiBody["data"].(map[string]any)["metrics"].([]any)
	if len(metrics) != 3 {
		t.Fatalf("expected 3 seeded KPIs, got %d", len(metrics))
	}
	for _, raw := range metrics {
		m := raw.(map[string]any)
		if m["value"] != nil || m["status"] != "DATA_UNAVAILABLE" || m["definition_approved"] != false {
			t.Errorf("unapproved KPI violated ALCOA+: %+v", m)
		}
	}

	// 3. Breakdown: missing asset_ready_at => incident_count=1, downtime_minutes=null (NEVER 0)
	code, bdBody := getJSON("/api/v1/dashboard/breakdown-downtime")
	if code != http.StatusOK {
		t.Fatalf("breakdown expected 200, got %d", code)
	}
	bdItems := bdBody["data"].(map[string]any)["items"].([]any)
	if len(bdItems) != 1 {
		t.Fatalf("expected 1 breakdown item, got %d", len(bdItems))
	}
	bd0 := bdItems[0].(map[string]any)
	if bd0["incident_count"] != float64(1) {
		t.Errorf("expected incident_count=1, got %v", bd0["incident_count"])
	}
	if val, exists := bd0["downtime_minutes"]; !exists || val != nil {
		t.Errorf("missing downtime timestamp must serialize as JSON null, got exists=%v val=%#v", exists, val)
	}

	// 4. Costs: explicit 0.00 budget => budget_amount=0 (numeric zero), planned/unplanned/breakdown=null
	code, costBody := getJSON("/api/v1/dashboard/costs?division=BUILDING")
	if code != http.StatusOK {
		t.Fatalf("costs expected 200, got %d", code)
	}
	costSummary := costBody["data"].(map[string]any)["summary"].(map[string]any)
	if costSummary["budget_amount"] != float64(0) {
		t.Errorf("explicit 0.00 budget must serialize as numeric 0, got %#v", costSummary["budget_amount"])
	}
	for _, k := range []string{"planned_cost", "unplanned_cost", "breakdown_cost"} {
		if val, exists := costSummary[k]; !exists || val != nil {
			t.Errorf("unapproved cost %s must serialize as JSON null, got %#v", k, val)
		}
	}

	// 5. API error must never return HTTP 200 empty payload
	errDB, _ := newStubDB(t, stubResult{err: errors.New("pq: simulated outage")})
	errMux := http.NewServeMux()
	NewHandler(&database.Store{DB: errDB}).RegisterRoutes(errMux)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil)
	rec := httptest.NewRecorder()
	errMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("API error must return HTTP 500 (never 200 empty), got %d", rec.Code)
	}
	var errOut map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &errOut); err != nil {
		t.Fatalf("decode error JSON: %v", err)
	}
	if ok, _ := errOut["success"].(bool); ok {
		t.Errorf("API error response must have success=false, got %+v", errOut)
	}
}

// --- TEST 6: Division-to-Department Aggregation Parity ---

func testDivisionToDepartmentParity(t *testing.T, ctx context.Context, txDB *sql.DB, fx *fixtureBuilder) {
	canonicalDivisions := []string{"BUILDING", "MAINTENANCE", "SPARE_PART", "UTILITY"}
	spec := map[string]struct {
		assets     int
		wos        int
		openBrs    int
		budget     string
		netIssueTx string
	}{
		"BUILDING":    {assets: 2, wos: 3, openBrs: 1, budget: "100000.00", netIssueTx: "4.500"},
		"MAINTENANCE": {assets: 4, wos: 5, openBrs: 2, budget: "250000.00", netIssueTx: "12.250"},
		"SPARE_PART":  {assets: 1, wos: 2, openBrs: 0, budget: "50000.00", netIssueTx: "1.000"},
		"UTILITY":     {assets: 3, wos: 4, openBrs: 1, budget: "150000.00", netIssueTx: "6.750"},
	}

	pID, _ := fx.insertSparePart("PAR", "Filter Cartridge", "PCS", "200.000", nil)

	for _, div := range canonicalDivisions {
		cfg := spec[div]
		var firstAsset, firstWO string
		for i := 0; i < cfg.assets; i++ {
			aid, _ := fx.insertAsset(div, "ACTIVE", fmt.Sprintf("%s Asset %d", div, i+1))
			if i == 0 {
				firstAsset = aid
			}
		}
		for i := 0; i < cfg.wos; i++ {
			wid := fx.insertWorkOrder(div, firstAsset, "PREVENTIVE", "CLOSED", "2026-06-15", nil, nil, nil)
			if i == 0 {
				firstWO = wid
			}
		}
		for i := 0; i < cfg.openBrs; i++ {
			fx.insertBreakdown(firstAsset, "OPEN", "2026-06-15T10:00:00+07:00", nil)
		}
		fx.insertBudget(div, 2026, 6, cfg.budget, "IDR")
		fx.insertMaterialTx(firstWO, firstAsset, pID, "ISSUE", cfg.netIssueTx, true, "2026-06-15T11:00:00+07:00")
	}

	// Sum per-division results across the 4 canonical divisions
	sumAssets := 0
	sumOpenBrs := 0
	sumWOs := 0
	sumBudget := new(big.Rat)
	sumNetIssue := new(big.Rat)

	for _, div := range canonicalDivisions {
		f := DashboardFilter{Division: div}
		ov, err := fetchOverview(ctx, txDB, f)
		if err != nil {
			t.Fatalf("fetchOverview(%s) failed: %v", div, err)
		}
		if ov.Summary.TotalAssets == nil || *ov.Summary.TotalAssets != spec[div].assets {
			t.Errorf("%s assets=%v, want %d", div, ov.Summary.TotalAssets, spec[div].assets)
		}
		if ov.Summary.OpenBreakdowns == nil || *ov.Summary.OpenBreakdowns != spec[div].openBrs {
			t.Errorf("%s open_breakdowns=%v, want %d", div, ov.Summary.OpenBreakdowns, spec[div].openBrs)
		}
		divWO := 0
		for _, ws := range ov.WorkOrdersByStatus {
			if ws.Count != nil {
				divWO += *ws.Count
			}
		}
		if divWO != spec[div].wos {
			t.Errorf("%s work_orders=%d, want %d", div, divWO, spec[div].wos)
		}
		sumAssets += *ov.Summary.TotalAssets
		sumOpenBrs += *ov.Summary.OpenBreakdowns
		sumWOs += divWO

		cost, err := fetchMaintenanceCosts(ctx, txDB, f)
		if err != nil {
			t.Fatalf("fetchMaintenanceCosts(%s) failed: %v", div, err)
		}
		assertExactDecimal(t, div+" budget_amount", cost.Summary.BudgetAmount, spec[div].budget)
		sumBudget.Add(sumBudget, ratFromFloat(*cost.Summary.BudgetAmount))

		sp, err := fetchSpareParts(ctx, txDB, f)
		if err != nil {
			t.Fatalf("fetchSpareParts(%s) failed: %v", div, err)
		}
		assertExactDecimal(t, div+" net_warehouse_issue", sp.Summary.TotalNetWarehouseIssue, spec[div].netIssueTx)
		sumNetIssue.Add(sumNetIssue, ratFromFloat(*sp.Summary.TotalNetWarehouseIssue))
	}

	// Compare against Department-Wide (Division == "")
	deptOv, err := fetchOverview(ctx, txDB, DashboardFilter{})
	if err != nil {
		t.Fatalf("fetchOverview(dept) failed: %v", err)
	}
	deptWOs := 0
	for _, ws := range deptOv.WorkOrdersByStatus {
		if ws.Count != nil {
			deptWOs += *ws.Count
		}
	}
	if *deptOv.Summary.TotalAssets != sumAssets || sumAssets != 10 {
		t.Errorf("asset parity mismatch: dept=%d sumDivs=%d (want 10)", *deptOv.Summary.TotalAssets, sumAssets)
	}
	if *deptOv.Summary.OpenBreakdowns != sumOpenBrs || sumOpenBrs != 4 {
		t.Errorf("open_breakdowns parity mismatch: dept=%d sumDivs=%d (want 4)", *deptOv.Summary.OpenBreakdowns, sumOpenBrs)
	}
	if deptWOs != sumWOs || sumWOs != 14 {
		t.Errorf("work_orders parity mismatch: dept=%d sumDivs=%d (want 14)", deptWOs, sumWOs)
	}

	deptCost, err := fetchMaintenanceCosts(ctx, txDB, DashboardFilter{})
	if err != nil {
		t.Fatalf("fetchMaintenanceCosts(dept) failed: %v", err)
	}
	assertExactDecimal(t, "dept budget_amount", deptCost.Summary.BudgetAmount, sumBudget.FloatString(2))
	assertExactDecimal(t, "dept budget_amount expected", deptCost.Summary.BudgetAmount, "550000.00")

	deptSP, err := fetchSpareParts(ctx, txDB, DashboardFilter{})
	if err != nil {
		t.Fatalf("fetchSpareParts(dept) failed: %v", err)
	}
	assertExactDecimal(t, "dept total_net_warehouse_issue", deptSP.Summary.TotalNetWarehouseIssue, sumNetIssue.FloatString(3))
	assertExactDecimal(t, "dept total_net_warehouse_issue expected", deptSP.Summary.TotalNetWarehouseIssue, "24.500")

	// Confirm zero new divisions were inserted
	var divCount int
	if err := txDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM divisions`).Scan(&divCount); err != nil {
		t.Fatalf("count divisions: %v", err)
	}
	if divCount != 4 {
		t.Errorf("divisions count mutated: got %d, want 4", divCount)
	}
}
