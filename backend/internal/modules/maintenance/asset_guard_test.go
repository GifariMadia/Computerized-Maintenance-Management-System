package maintenance

import (
	"context"
	"errors"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

func TestNewMaintenanceWorkRequiresRegisteredNonDeactivatedAsset(t *testing.T) {
	for _, tc := range []struct{ name, assetID, code string }{
		{"unknown", "UNKNOWN-ASSET", "ASSET_NOT_FOUND"},
		{"deactivated", "AST-UTL-001", "ASSET_DEACTIVATED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemoryRepository()
			if tc.name == "deactivated" {
				ref, err := repo.LookupAsset(context.Background(), tc.assetID)
				if err != nil || ref == nil {
					t.Fatal("missing test asset", err)
				}
				ref.Status = domain.AssetDeactivated
				repo.assets[ref.ID] = *ref
			}
			svc := NewService(repo)
			ctx := context.Background()
			tests := []struct {
				name string
				run  func() error
			}{
				{"breakdown", func() error {
					_, err := svc.CreateBreakdown(ctx, CreateBreakdownRequest{AssetID: tc.assetID, Symptom: "test", OperatingCondition: "STOPPED", Priority: "HIGH"})
					return err
				}},
				{"work order", func() error {
					_, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: tc.assetID, WOType: "INSPECTION"})
					return err
				}},
				{"PM plan", func() error {
					_, err := svc.CreatePMPlan(ctx, CreatePMPlanRequest{AssetID: tc.assetID, PlanYear: 2026, Title: "test", ScheduleBasis: "CALENDAR", IntervalValue: 1, IntervalUnit: "MONTHS"})
					return err
				}},
			}
			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					err := test.run()
					var d *DomainError
					if !errors.As(err, &d) || d.Code != tc.code {
						t.Fatalf("got %v, want %s", err, tc.code)
					}
				})
			}
		})
	}
}

func TestStartPMRechecksAssetStatus(t *testing.T) {
	repo := newMemoryRepository()
	svc := NewService(repo)
	ctx := context.Background()
	plan, err := svc.CreatePMPlan(ctx, CreatePMPlanRequest{AssetID: "AST-UTL-001", PlanYear: 2026, Title: "test", ScheduleBasis: "CALENDAR", IntervalValue: 1, IntervalUnit: "MONTHS", InitialPlannedDate: "2026-12-10"})
	if err != nil {
		t.Fatal(err)
	}
	schedules, err := svc.ListPMSchedules(ctx, PMScheduleFilter{PMPlanID: plan.ID})
	if err != nil || len(schedules) != 1 {
		t.Fatalf("schedules: %v, %v", schedules, err)
	}
	ref, err := repo.LookupAsset(ctx, "AST-UTL-001")
	if err != nil || ref == nil {
		t.Fatal(err)
	}
	ref.Status = domain.AssetDeactivated
	repo.assets[ref.ID] = *ref
	_, err = svc.StartPMSchedule(ctx, schedules[0].ID, StartPMRequest{})
	var d *DomainError
	if !errors.As(err, &d) || d.Code != "ASSET_DEACTIVATED" {
		t.Fatalf("got %v", err)
	}
	sched, err := repo.GetPMSchedule(ctx, schedules[0].ID)
	if err != nil || sched.Status != PMScheduled {
		t.Fatalf("schedule changed: %v, %v", sched, err)
	}
}

type failingAssetLookup struct {
	Repository
	err error
}

func (r failingAssetLookup) LookupAsset(context.Context, string) (*AssetRef, error) {
	return nil, r.err
}
func TestAssetLookupFailureIsNotIgnored(t *testing.T) {
	failure := errors.New("database unavailable")
	svc := NewService(failingAssetLookup{Repository: newMemoryRepository(), err: failure})
	_, err := svc.CreateWorkOrder(context.Background(), CreateWorkOrderRequest{AssetID: "AST-UTL-001", WOType: "CORRECTIVE"})
	if !errors.Is(err, failure) {
		t.Fatalf("got %v; expected lookup failure", err)
	}
}

func TestSafetyHazardGetsEmergencyPriority(t *testing.T) {
	svc := NewService(newMemoryRepository())
	report, err := svc.CreateBreakdown(context.Background(), CreateBreakdownRequest{AssetID: "AST-UTL-001", Symptom: "test", OperatingCondition: "STOPPED", Priority: "LOW", IsSafetyHazard: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Priority != domain.PriorityEmergency || report.K3EscalatedAt == nil {
		t.Fatalf("unexpected safety report: %+v", report)
	}
}

func TestInsufficientPartsCannotBypassWaitingStatus(t *testing.T) {
	svc := NewService(newMemoryRepository())
	ctx := context.Background()
	wo, err := svc.CreateWorkOrder(ctx, CreateWorkOrderRequest{AssetID: "AST-UTL-001", WOType: "CORRECTIVE"})
	if err != nil {
		t.Fatal(err)
	}
	skipWaiting := false
	result, err := svc.RequestMaterial(ctx, wo.ID, MaterialRequestInput{PartCode: "SP-SEAL-MC40", Quantity: 3, MarkWaitingPart: &skipWaiting})
	if err != nil {
		t.Fatal(err)
	}
	if result.StockSufficient || result.WorkOrder.Status != domain.WOWaitingPart {
		t.Fatalf("unexpected result: %+v", result)
	}
}
