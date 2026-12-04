package maintenance

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

type scopeAuditRecorder struct{ entries []middleware.AuditEntry }

func (r *scopeAuditRecorder) RecordAudit(_ context.Context, entry middleware.AuditEntry) error {
	r.entries = append(r.entries, entry)
	return nil
}

func TestVerificationRequiresMatchingDivisionAreaAndPermission(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	wo, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-UTL-001", WOType: "CORRECTIVE"})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := repo.LookupAsset(ctx, wo.AssetID)
	if err != nil || asset == nil {
		t.Fatal(err)
	}
	asset.AreaCodes = []string{"CHILLER", "UTILITY-PLANT", "SITE-PLG"}
	repo.assets[asset.ID] = *asset
	handler := &Handler{svc: svc}
	reached := false
	audit := &scopeAuditRecorder{}
	guarded := handler.RequireWorkOrderScope(audit, true, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached = true; w.WriteHeader(http.StatusNoContent) }))
	cases := []struct {
		name   string
		scopes []middleware.ActorScope
		want   int
	}{
		{"matching area", []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: "CHILLER", CanVerify: true}}, http.StatusNoContent},
		{"parent area", []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: "SITE-PLG", CanVerify: true}}, http.StatusNoContent},
		{"division-wide", []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, CanVerify: true}}, http.StatusNoContent},
		{"wrong area", []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: "OTHER", CanVerify: true}}, http.StatusForbidden},
		{"wrong division", []middleware.ActorScope{{DivisionCode: domain.DivisionMaintenance, AreaCode: "SITE-PLG", CanVerify: true}}, http.StatusForbidden},
		{"no verification permission", []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: "CHILLER"}}, http.StatusForbidden},
		{"no scopes", nil, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reached = false
			audit.entries = nil
			req := httptest.NewRequest(http.MethodPost, "/api/v1/work-orders/"+wo.ID+"/verify", nil)
			req = req.WithContext(middleware.WithActor(req.Context(), middleware.Actor{UserID: "test", Role: domain.RoleSupervisor, Scopes: tc.scopes}))
			rec := httptest.NewRecorder()
			guarded.ServeHTTP(rec, req)
			if rec.Code != tc.want || reached != (tc.want == http.StatusNoContent) {
				t.Fatalf("status=%d reached=%t", rec.Code, reached)
			}
			if tc.want == http.StatusForbidden && (len(audit.entries) != 1 || audit.entries[0].Action != "ACCESS_DENIED" || audit.entries[0].EntityID != wo.ID) {
				t.Fatalf("missing denial audit: %+v", audit.entries)
			}
		})
	}
}

func TestWorkOrderAccessRequiresAssetScopeEvenWithoutVerification(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	wo, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-UTL-001", WOType: "CORRECTIVE"})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := repo.LookupAsset(ctx, wo.AssetID)
	if err != nil || asset == nil {
		t.Fatal(err)
	}
	asset.AreaCodes = []string{"CHILLER", "SITE-PLG"}
	repo.assets[asset.ID] = *asset
	handler := &Handler{svc: svc}
	guarded := handler.RequireWorkOrderScope(nil, false, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, tc := range []struct {
		name  string
		actor *middleware.Actor
		want  int
	}{
		{"anonymous", nil, http.StatusUnauthorized},
		{"matching technician", &middleware.Actor{UserID: "tech", Scopes: []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: "CHILLER"}}}, http.StatusNoContent},
		{"other area", &middleware.Actor{UserID: "tech", Scopes: []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: "OTHER"}}}, http.StatusForbidden},
		{"other division", &middleware.Actor{UserID: "tech", Scopes: []middleware.ActorScope{{DivisionCode: domain.DivisionMaintenance, AreaCode: "SITE-PLG"}}}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/work-orders/"+wo.ID, nil)
			if tc.actor != nil {
				req = req.WithContext(middleware.WithActor(req.Context(), *tc.actor))
			}
			rec := httptest.NewRecorder()
			guarded.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestListsAndNewWorkRespectAssetScope(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	for _, code := range []string{"AST-PRD-001", "AST-UTL-001"} {
		asset, err := repo.LookupAsset(ctx, code)
		if err != nil || asset == nil {
			t.Fatal(err)
		}
		if asset.DivisionCode == domain.DivisionUtility {
			asset.AreaCodes = []string{"CHILLER", "SITE-PLG"}
		} else {
			asset.AreaCodes = []string{"PROD-SOLID", "SITE-PLG"}
		}
		repo.assets[asset.ID] = *asset
	}
	for _, code := range []string{"AST-PRD-001", "AST-UTL-001"} {
		if _, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: code, WOType: "CORRECTIVE"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateBreakdown(ctx, CreateBreakdownRequest{AssetID: code, Symptom: "test", OperatingCondition: "STOPPED", Priority: "HIGH"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreatePMPlan(ctx, CreatePMPlanRequest{AssetID: code, PlanYear: 2026, Title: "test", ScheduleBasis: "CALENDAR", IntervalValue: 1, IntervalUnit: "MONTHS", InitialPlannedDate: "2026-12-10"}); err != nil {
			t.Fatal(err)
		}
	}
	scoped := middleware.WithActor(ctx, middleware.Actor{UserID: "tech", Role: domain.RoleTechnician, Scopes: []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: "CHILLER"}}})
	ref, _ := repo.LookupAsset(ctx, "AST-UTL-001")
	wo, summary, err := svc.ListWorkOrders(scoped, WorkOrderFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range wo {
		if item.AssetID != ref.ID {
			t.Fatalf("unauthorized WO visible: %+v", item)
		}
	}
	total := 0
	for _, count := range summary {
		total += count
	}
	if total != len(wo) {
		t.Fatalf("summary leaks data: %d vs %d", total, len(wo))
	}
	reports, err := svc.ListBreakdowns(scoped, BreakdownFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range reports {
		if item.AssetID != ref.ID {
			t.Fatalf("unauthorized breakdown visible: %+v", item)
		}
	}
	plans, err := svc.ListPMPlans(scoped, PMPlanFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range plans {
		if item.AssetID != ref.ID {
			t.Fatalf("unauthorized PM visible: %+v", item)
		}
	}
	schedules, err := svc.ListPMSchedules(scoped, PMScheduleFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range schedules {
		if item.AssetID != ref.ID {
			t.Fatalf("unauthorized schedule visible: %+v", item)
		}
	}
	if _, err = svc.CreateWorkOrder(scoped, CreateWorkOrderRequest{AssetID: "AST-PRD-001", WOType: "CORRECTIVE"}); err == nil {
		t.Fatal("created work outside scope")
	}
	if _, err = svc.CreateBreakdown(scoped, CreateBreakdownRequest{AssetID: "AST-PRD-001", Symptom: "test", OperatingCondition: "STOPPED", Priority: "HIGH"}); err == nil {
		t.Fatal("created breakdown outside scope")
	}
	if _, err = svc.CreatePMPlan(scoped, CreatePMPlanRequest{AssetID: "AST-PRD-001", PlanYear: 2026, Title: "test", ScheduleBasis: "CALENDAR", IntervalValue: 1, IntervalUnit: "MONTHS"}); err == nil {
		t.Fatal("created plan outside scope")
	}
}

func TestPMScheduleChangesRequireAssetScope(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	asset, err := repo.LookupAsset(ctx, "AST-UTL-001")
	if err != nil || asset == nil {
		t.Fatal(err)
	}
	asset.AreaCodes = []string{"CHILLER", "SITE-PLG"}
	repo.assets[asset.ID] = *asset
	plan, err := svc.CreatePMPlan(ctx, CreatePMPlanRequest{AssetID: asset.ID, PlanYear: 2026, Title: "test", ScheduleBasis: "CALENDAR", IntervalValue: 1, IntervalUnit: "MONTHS", InitialPlannedDate: "2026-12-10"})
	if err != nil {
		t.Fatal(err)
	}
	schedules, err := svc.ListPMSchedules(ctx, PMScheduleFilter{PMPlanID: plan.ID})
	if err != nil || len(schedules) != 1 {
		t.Fatal(err)
	}
	handler := &Handler{svc: svc}
	guarded := handler.RequirePMScheduleScope(nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, tc := range []struct {
		area string
		want int
	}{{"CHILLER", http.StatusNoContent}, {"OTHER", http.StatusForbidden}} {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/pm-schedules/"+schedules[0].ID+"/reschedule", nil)
		req = req.WithContext(middleware.WithActor(req.Context(), middleware.Actor{UserID: "test", Scopes: []middleware.ActorScope{{DivisionCode: domain.DivisionUtility, AreaCode: tc.area}}}))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("area %s: %d", tc.area, rec.Code)
		}
	}
}

func TestInspectionCannotUseTemplateOfAnotherAsset(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	ref, err := repo.LookupAsset(ctx, "AST-UTL-001")
	if err != nil || ref == nil {
		t.Fatal(err)
	}
	tpl, err := svc.CreateInspectionTemplate(ctx, CreateInspectionTemplateRequest{AssetID: &ref.ID, AssetType: ref.AssetType, InspectionType: "test", Frequency: "DAILY", Parameters: []InspectionParameterSpec{{ParamName: "Suhu", Unit: "C"}}})
	if err != nil {
		t.Fatal(err)
	}
	wo, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-PRD-001", WOType: "INSPECTION"})
	if err != nil {
		t.Fatal(err)
	}
	value := 42.0
	_, err = svc.RecordInspectionReadings(ctx, wo.ID, RecordReadingsRequest{TemplateID: tpl.ID, Readings: []ReadingInput{{ParamName: "Suhu", Unit: "C", Value: &value}}})
	var domainErr *DomainError
	if !errors.As(err, &domainErr) || domainErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected template mismatch, got %v", err)
	}
	saved, err := repo.GetWorkOrder(ctx, wo.ID)
	if err != nil || len(saved.InspectionReadings) != 0 {
		t.Fatalf("readings were changed: %+v %v", saved, err)
	}
}

func TestWorkOrderReferencesMustBelongToSameAsset(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	report, err := svc.CreateBreakdown(ctx, CreateBreakdownRequest{AssetID: "AST-UTL-001", Symptom: "test", OperatingCondition: "STOPPED", Priority: "HIGH"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-PRD-001", WOType: "BREAKDOWN", BreakdownReportID: &report.ID})
	var domainErr *DomainError
	if !errors.As(err, &domainErr) || domainErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("cross-asset breakdown accepted: %v", err)
	}
	wo, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-UTL-001", WOType: "BREAKDOWN", BreakdownReportID: &report.ID})
	if err != nil || wo.AssetID != report.AssetID {
		t.Fatalf("same-asset breakdown rejected: %v", err)
	}
	_, err = svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-UTL-001", WOType: "CORRECTIVE", BreakdownReportID: &report.ID})
	if !errors.As(err, &domainErr) || domainErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("wrong type accepted: %v", err)
	}
	plan, err := svc.CreatePMPlan(ctx, CreatePMPlanRequest{AssetID: "AST-UTL-001", PlanYear: 2026, Title: "test", ScheduleBasis: "CALENDAR", IntervalValue: 1, IntervalUnit: "MONTHS", InitialPlannedDate: "2026-12-10"})
	if err != nil {
		t.Fatal(err)
	}
	schedules, err := svc.ListPMSchedules(ctx, PMScheduleFilter{PMPlanID: plan.ID})
	if err != nil || len(schedules) != 1 {
		t.Fatal(err)
	}
	_, err = svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-PRD-001", WOType: "PREVENTIVE", PMScheduleID: &schedules[0].ID})
	if !errors.As(err, &domainErr) || domainErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("cross-asset PM accepted: %v", err)
	}
	otherDivision := "not-the-assets-division"
	_, err = svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-UTL-001", WOType: "CORRECTIVE", DivisionID: otherDivision})
	if !errors.As(err, &domainErr) || domainErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("wrong division accepted: %v", err)
	}
}

func TestClosingWorkOrderDoesNotAutomaticallyReactivateAsset(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	asset, err := repo.LookupAsset(ctx, "AST-PRD-001")
	if err != nil || asset == nil || asset.Status != domain.AssetBreakdown {
		t.Fatal("expected breakdown test asset", err)
	}
	wo, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: asset.ID, WOType: "CORRECTIVE"})
	if err != nil {
		t.Fatal(err)
	}
	wo, err = svc.UpdateWorkOrderExecution(ctx, wo.ID, UpdateExecutionRequest{Version: wo.Version})
	if err != nil {
		t.Fatal(err)
	}
	wo, err = svc.SubmitWorkOrder(ctx, wo.ID, SubmitWorkOrderRequest{})
	if err != nil {
		t.Fatal(err)
	}
	wo, err = svc.VerifyWorkOrder(ctx, wo.ID, VerifyWorkOrderRequest{Decision: "APPROVE"})
	if err != nil {
		t.Fatal(err)
	}
	wo, err = svc.CloseWorkOrder(ctx, wo.ID, CloseWorkOrderRequest{})
	if err != nil {
		t.Fatal(err)
	}
	asset, err = repo.LookupAsset(ctx, asset.ID)
	if err != nil || asset.Status != domain.AssetBreakdown {
		t.Fatalf("asset status unexpectedly changed: %+v, %v", asset, err)
	}
}

func TestBreakdownUpdatesAssetStatusWithoutInventingDowntime(t *testing.T) {
	for _, condition := range []string{"STOPPED", "LIMITED_OPERATION", "STILL_RUNNING"} {
		t.Run(condition, func(t *testing.T) {
			repo := newMemoryRepository()
			svc := NewService(repo)
			ctx := context.Background()
			report, err := svc.CreateBreakdown(ctx, CreateBreakdownRequest{AssetID: "AST-UTL-001", Symptom: "test", OperatingCondition: condition, Priority: "MEDIUM"})
			if err != nil {
				t.Fatal(err)
			}
			asset, err := repo.LookupAsset(ctx, report.AssetID)
			if err != nil || asset.Status != domain.AssetBreakdown {
				t.Fatalf("status: %+v %v", asset, err)
			}
			if (report.DowntimeStartedAt != nil) != (condition == "STOPPED") {
				t.Fatalf("unexpected downtime for %s", condition)
			}
		})
	}
}
