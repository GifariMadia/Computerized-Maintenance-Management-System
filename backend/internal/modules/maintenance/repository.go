package maintenance

import (
	"context"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

// Repository abstracts persistence for Modul 3 (dual PostgreSQL + thread-safe in-memory pilot fallback).
type Repository interface {
	Mode() string

	// Reference helpers
	LookupAsset(ctx context.Context, assetIDOrCode string) (*AssetRef, error)
	ListSpareParts(ctx context.Context) ([]SparePart, error)
	LookupSparePart(ctx context.Context, idOrCode string) (*SparePart, error)

	// URS 4.1 Breakdowns
	ListBreakdowns(ctx context.Context, f BreakdownFilter) ([]BreakdownReport, error)
	CreateBreakdown(ctx context.Context, b BreakdownReport) (BreakdownReport, error)
	NextBreakdownNo(ctx context.Context, year int) (string, error)

	// URS 4.2, 4.3, 4.8–4.12 Work Orders
	ListWorkOrders(ctx context.Context, f WorkOrderFilter) ([]WorkOrder, map[domain.WorkOrderStatus]int, error)
	GetWorkOrder(ctx context.Context, id string) (*WorkOrder, error)
	GetWorkOrderDetail(ctx context.Context, id string) (*WorkOrderDetail, error)
	CreateWorkOrder(ctx context.Context, wo WorkOrder) (WorkOrder, error)
	NextWONumber(ctx context.Context, year int) (string, error)
	UpdateWorkOrderETA(ctx context.Context, woID string, entry WOETAHistory) (WorkOrder, WOETAHistory, error)
	UpdateWorkOrderExecution(ctx context.Context, woID string, expectedVersion int, updated WorkOrder) (WorkOrder, error)
	CreateShiftLog(ctx context.Context, log WOShiftLog) (WOShiftLog, error)

	// URS 4.8 & 4.9 Materials
	ExternalTxExists(ctx context.Context, externalTxNo string) (bool, error)
	RecordMaterialRequest(ctx context.Context, woID string, tx WOMaterialTransaction, transitionToWaitingPart bool) (WOMaterialTransaction, WorkOrder, error)
	RecordMaterialReconcile(ctx context.Context, woID string, tx WOMaterialTransaction, resumeInProgress bool) (WOMaterialTransaction, WorkOrder, float64, error)

	// URS 4.11 & 4.12 Submit, Verify, Atomic Close
	SubmitWorkOrder(ctx context.Context, woID string, submittedBy string, submittedAt time.Time, workResult *WorkResult) (WorkOrder, error)
	VerifyWorkOrder(ctx context.Context, woID string, approve bool, verifiedBy string, verifiedAt time.Time, notes string) (WorkOrder, error)
	CloseWorkOrderAtomic(ctx context.Context, woID string, closedBy string, closedAt time.Time, workResult *WorkResult) (WorkOrder, error)

	// URS 4.4 & 4.5 Preventive Maintenance
	ListPMPlans(ctx context.Context, f PMPlanFilter) ([]PMPlan, error)
	CreatePMPlan(ctx context.Context, plan PMPlan, initialSchedule *PMSchedule) (PMPlan, error)
	ListPMSchedules(ctx context.Context, f PMScheduleFilter) ([]PMSchedule, error)
	GetPMSchedule(ctx context.Context, id string) (*PMSchedule, error)
	ReschedulePMSchedule(ctx context.Context, id string, newPlannedDate, reason, rescheduledBy string, rescheduledAt time.Time) (PMSchedule, error)
	StartPMSchedule(ctx context.Context, scheduleID string, wo WorkOrder) (PMSchedule, WorkOrder, error)

	// URS 4.6 & 4.7 Field Inspections
	ListInspectionTemplates(ctx context.Context, f InspectionTemplateFilter) ([]InspectionTemplate, error)
	GetInspectionTemplate(ctx context.Context, id string) (*InspectionTemplate, error)
	CreateInspectionTemplate(ctx context.Context, tpl InspectionTemplate) (InspectionTemplate, error)
	ListInspections(ctx context.Context, status, assetID string) ([]InspectionSummary, error)
	SaveInspectionReadings(ctx context.Context, woID string, templateID string, readings []EvaluatedReading, updatedAt time.Time) (WorkOrder, error)
}
