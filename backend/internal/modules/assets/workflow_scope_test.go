package assets

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestSupervisorWorkflowScope(t *testing.T) {
	dsn := os.Getenv("CMMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CMMS_TEST_DATABASE_URL is required for the PostgreSQL scope test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	var userID, managerID, maintenanceID, utilityID string
	err = tx.QueryRowContext(ctx, `
		WITH identity AS (SELECT uuid_generate_v4() AS id)
		INSERT INTO users (id, employee_id, username, full_name, email, password_hash, role)
		SELECT id, id::text, id::text, 'Supervisor uji', id::text || '@example.invalid', 'disabled-test', 'SUPERVISOR'
		FROM identity RETURNING id
	`).Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRowContext(ctx, `
		WITH identity AS (SELECT uuid_generate_v4() AS id)
		INSERT INTO users (id, employee_id, username, full_name, email, password_hash, role)
		SELECT id, id::text, id::text, 'Manajer uji', id::text || '@example.invalid', 'disabled-test', 'MANAGER'
		FROM identity RETURNING id
	`).Scan(&managerID)
	if err != nil {
		t.Fatal(err)
	}
	for code, target := range map[string]*string{"MAINTENANCE": &maintenanceID, "UTILITY": &utilityID} {
		if err := tx.QueryRowContext(ctx, "SELECT id FROM divisions WHERE code = $1", code).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO user_scopes (user_id, division_id, can_approve)
		VALUES ($1, NULL, TRUE), ($1, $2, FALSE)
	`, userID, utilityID)
	if err != nil {
		t.Fatal(err)
	}

	actor := workflowActor{ID: userID, Role: "SUPERVISOR"}
	if err := requireWorkflowScope(ctx, tx, actor, utilityID, nil, false); err != nil {
		t.Fatalf("supervisor should access their assigned division: %v", err)
	}
	for _, check := range []struct {
		name     string
		division string
		approval bool
	}{
		{"other division despite unrestricted scope", maintenanceID, false},
		{"approval without approval permission", utilityID, true},
	} {
		t.Run(check.name, func(t *testing.T) {
			var problem *workflowProblem
			err := requireWorkflowScope(ctx, tx, actor, check.division, nil, check.approval)
			if !errors.As(err, &problem) || problem.Status != http.StatusForbidden {
				t.Fatalf("expected forbidden, got %v", err)
			}
		})
	}
	if _, err := tx.ExecContext(ctx, "UPDATE user_scopes SET can_approve = TRUE WHERE user_id = $1 AND division_id = $2", userID, utilityID); err != nil {
		t.Fatal(err)
	}
	if err := requireWorkflowScope(ctx, tx, actor, utilityID, nil, true); err != nil {
		t.Fatalf("supervisor with approval permission should approve within their division: %v", err)
	}
	manager := workflowActor{ID: managerID, Role: "MANAGER"}
	for _, division := range []string{maintenanceID, utilityID} {
		if err := requireWorkflowScope(ctx, tx, manager, division, nil, true); err != nil {
			t.Fatalf("manager should be able to act across divisions: %v", err)
		}
	}
}
