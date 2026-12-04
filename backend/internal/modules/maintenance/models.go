package maintenance

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

// OperatingCondition matches breakdown_reports.operating_condition CHECK constraint (URS 4.1).
type OperatingCondition string

const (
	OperatingStopped          OperatingCondition = "STOPPED"
	OperatingLimitedOperation OperatingCondition = "LIMITED_OPERATION"
	OperatingStillRunning     OperatingCondition = "STILL_RUNNING"
)

// BreakdownStatus matches breakdown_reports.status CHECK constraint.
type BreakdownStatus string

const (
	BreakdownOpen       BreakdownStatus = "OPEN"
	BreakdownInProgress BreakdownStatus = "IN_PROGRESS"
	BreakdownResolved   BreakdownStatus = "RESOLVED"
	BreakdownCancelled  BreakdownStatus = "CANCELLED"
)

// WorkOrderType matches work_orders.wo_type CHECK constraint.
type WorkOrderType string

const (
	WOTypeBreakdown  WorkOrderType = "BREAKDOWN"
	WOTypePreventive WorkOrderType = "PREVENTIVE"
	WOTypeInspection WorkOrderType = "INSPECTION"
	WOTypeCorrective WorkOrderType = "CORRECTIVE"
)

// WorkResult matches work_orders.work_result CHECK constraint (URS 4.10b).
type WorkResult string

const (
	WorkResultCompleted          WorkResult = "COMPLETED"
	WorkResultPartiallyCompleted WorkResult = "PARTIALLY_COMPLETED"
	WorkResultNeedsFollowUp      WorkResult = "NEEDS_FOLLOW_UP"
)

// DowntimeType matches work_orders.downtime_type CHECK constraint.
type DowntimeType string

const (
	DowntimePlanned   DowntimeType = "PLANNED"
	DowntimeUnplanned DowntimeType = "UNPLANNED"
)

// VerificationStatus distinguishes unverified vs supervisor-approved PENDING_VERIFICATION state
// while keeping work_orders.status strictly compliant with DB CHECK constraints.
type VerificationStatus string

const (
	VerificationNotSubmitted VerificationStatus = "NOT_SUBMITTED"
	VerificationPending      VerificationStatus = "PENDING"
	VerificationApproved     VerificationStatus = "APPROVED"
	VerificationRework       VerificationStatus = "REWORK"
)

// PMScheduleBasis matches pm_plans.schedule_basis CHECK constraint (URS 4.4).
type PMScheduleBasis string

const (
	PMBasisCalendar       PMScheduleBasis = "CALENDAR"
	PMBasisOperatingHours PMScheduleBasis = "OPERATING_HOURS"
)

// PMIntervalUnit matches pm_plans.interval_unit CHECK constraint.
type PMIntervalUnit string

const (
	PMUnitDays   PMIntervalUnit = "DAYS"
	PMUnitWeeks  PMIntervalUnit = "WEEKS"
	PMUnitMonths PMIntervalUnit = "MONTHS"
	PMUnitHours  PMIntervalUnit = "HOURS"
)

// PMScheduleStatus matches pm_schedules.status CHECK constraint (URS 4.4–4.5).
type PMScheduleStatus string

const (
	PMScheduled   PMScheduleStatus = "SCHEDULED"
	PMInProgress  PMScheduleStatus = "IN_PROGRESS"
	PMCompleted   PMScheduleStatus = "COMPLETED"
	PMRescheduled PMScheduleStatus = "RESCHEDULED"
	PMSkipped     PMScheduleStatus = "SKIPPED"
)

// InspectionFrequency matches inspection_templates.frequency CHECK constraint (URS 4.6).
type InspectionFrequency string

const (
	FreqDaily     InspectionFrequency = "DAILY"
	FreqWeekly    InspectionFrequency = "WEEKLY"
	FreqMonthly   InspectionFrequency = "MONTHLY"
	FreqQuarterly InspectionFrequency = "QUARTERLY"
	FreqCustom    InspectionFrequency = "CUSTOM"
)

// ReadingSeverity represents evaluated inspection severity (URS 4.7).
type ReadingSeverity string

const (
	SeverityNormal   ReadingSeverity = "NORMAL"
	SeverityWarning  ReadingSeverity = "WARNING"
	SeverityCritical ReadingSeverity = "CRITICAL"
)

// MaterialTxType matches wo_material_transactions.tx_type CHECK constraint (URS 4.8–4.9).
type MaterialTxType string

const (
	MaterialTxRequest MaterialTxType = "REQUEST"
	MaterialTxIssue   MaterialTxType = "ISSUE"
	MaterialTxReturn  MaterialTxType = "RETURN"
)

// StandardMaterial represents an item inside pm_plans.standard_materials JSONB.
type StandardMaterial struct {
	PartCode string  `json:"part_code"`
	Qty      float64 `json:"qty"`
	Unit     string  `json:"unit"`
}

// ChecklistItem represents a step inside pm_plans.checklist_template or work_orders.checklist_results.
type ChecklistItem struct {
	Code      string `json:"code"`
	Task      string `json:"task"`
	Completed bool   `json:"completed,omitempty"`
	Result    string `json:"result,omitempty"`
	Notes     string `json:"notes,omitempty"`
}

// InspectionParameterSpec defines threshold limits for a parameter inside inspection_templates.parameters.
type InspectionParameterSpec struct {
	ParamName   string   `json:"param_name"`
	Unit        string   `json:"unit"`
	NormalMin   *float64 `json:"normal_min,omitempty"`
	NormalMax   *float64 `json:"normal_max,omitempty"`
	WarningMin  *float64 `json:"warning_min,omitempty"`
	WarningMax  *float64 `json:"warning_max,omitempty"`
	CriticalMin *float64 `json:"critical_min,omitempty"`
	CriticalMax *float64 `json:"critical_max,omitempty"`
}

// EvaluatedReading stores a single evaluated field inspection measurement (URS 4.7).
type EvaluatedReading struct {
	ParamName        string          `json:"param_name"`
	Value            float64         `json:"value"`
	Unit             string          `json:"unit"`
	Status           ReadingSeverity `json:"status"`
	StatusLabel      string          `json:"status_label"`
	NormalMin        *float64        `json:"normal_min,omitempty"`
	NormalMax        *float64        `json:"normal_max,omitempty"`
	WarningMin       *float64        `json:"warning_min,omitempty"`
	WarningMax       *float64        `json:"warning_max,omitempty"`
	CriticalMin      *float64        `json:"critical_min,omitempty"`
	CriticalMax      *float64        `json:"critical_max,omitempty"`
	RequiresFollowUp bool            `json:"requires_follow_up"`
	Notes            string          `json:"notes,omitempty"`
	RecordedAt       time.Time       `json:"recorded_at"`
}

// AssetRef holds lightweight reference metadata for seeded/joined display.
type AssetRef struct {
	ID           string              `json:"id"`
	AssetCode    string              `json:"asset_code"`
	Name         string              `json:"name"`
	AssetType    string              `json:"asset_type"`
	DivisionID   string              `json:"division_id"`
	DivisionCode domain.DivisionCode `json:"division_code"`
	AreaCodes    []string            `json:"-"`
	Status       domain.AssetStatus  `json:"status"`
}

// BreakdownReport mirrors database/migrations/003_maintenance_operations.sql breakdown_reports.
type BreakdownReport struct {
	ID                 string             `json:"id"`
	ReportNo           string             `json:"report_no"`
	AssetID            string             `json:"asset_id"`
	AssetCode          string             `json:"asset_code,omitempty"`
	AssetName          string             `json:"asset_name,omitempty"`
	WorkRequestRef     string             `json:"work_request_ref,omitempty"`
	Symptom            string             `json:"symptom"`
	ProblemCategory    string             `json:"problem_category,omitempty"`
	OperatingCondition OperatingCondition `json:"operating_condition"`
	ImpactDescription  string             `json:"impact_description,omitempty"`
	Priority           domain.Priority    `json:"priority"`
	IsSafetyHazard     bool               `json:"is_safety_hazard"`
	K3EscalatedAt      *time.Time         `json:"k3_escalated_at,omitempty"`
	ReportedBy         string             `json:"reported_by"`
	OccurredAt         time.Time          `json:"occurred_at"`
	RecordedAt         time.Time          `json:"recorded_at"`
	DowntimeStartedAt  *time.Time         `json:"downtime_started_at,omitempty"`
	Status             BreakdownStatus    `json:"status"`
	LinkedWOID         *string            `json:"linked_wo_id,omitempty"`
	LinkedWONumber     string             `json:"linked_wo_number,omitempty"`
}

// WorkOrder mirrors database/migrations/003_maintenance_operations.sql work_orders.
type WorkOrder struct {
	ID                    string                 `json:"id"`
	WONumber              string                 `json:"wo_number"`
	WOType                WorkOrderType          `json:"wo_type"`
	AssetID               string                 `json:"asset_id"`
	AssetCode             string                 `json:"asset_code,omitempty"`
	AssetName             string                 `json:"asset_name,omitempty"`
	DivisionID            string                 `json:"division_id"`
	DivisionCode          domain.DivisionCode    `json:"division_code,omitempty"`
	BreakdownReportID     *string                `json:"breakdown_report_id,omitempty"`
	PMScheduleID          *string                `json:"pm_schedule_id,omitempty"`
	InspectionTemplateID  *string                `json:"inspection_template_id,omitempty"`
	ParentFindingRef      *string                `json:"parent_finding_ref,omitempty"`
	ExternalWORef         string                 `json:"external_wo_ref,omitempty"`
	Status                domain.WorkOrderStatus `json:"status"`
	VerificationStatus    VerificationStatus     `json:"verification_status"`
	WorkResult            *WorkResult            `json:"work_result,omitempty"`
	Priority              domain.Priority        `json:"priority"`
	AssignedTo            *string                `json:"assigned_to,omitempty"`
	AssignedBy            *string                `json:"assigned_by,omitempty"`
	PredictedCompletionAt *time.Time             `json:"predicted_completion_at,omitempty"`
	Diagnosis             string                 `json:"diagnosis,omitempty"`
	FailureCategory       string                 `json:"failure_category,omitempty"`
	RootCause             string                 `json:"root_cause,omitempty"`
	ActionTaken           string                 `json:"action_taken,omitempty"`
	ChecklistResults      []ChecklistItem        `json:"checklist_results"`
	InspectionReadings    []EvaluatedReading     `json:"inspection_readings"`
	OccurredAt            *time.Time             `json:"occurred_at,omitempty"`
	WorkStartedAt         *time.Time             `json:"work_started_at,omitempty"`
	WaitingMinutes        int                    `json:"waiting_minutes"`
	ActiveRepairMinutes   int                    `json:"active_repair_minutes"`
	AssetReadyAt          *time.Time             `json:"asset_ready_at,omitempty"`
	DowntimeType          *DowntimeType          `json:"downtime_type,omitempty"`
	LaborCost             float64                `json:"labor_cost"`
	ContractorCost        float64                `json:"contractor_cost"`
	OtherCost             float64                `json:"other_cost"`
	ManualLogRef          string                 `json:"manual_log_ref,omitempty"`
	OperationalDate       string                 `json:"operational_date"`
	OriginShift           string                 `json:"origin_shift,omitempty"`
	SubmittedBy           *string                `json:"submitted_by,omitempty"`
	SubmittedAt           *time.Time             `json:"submitted_at,omitempty"`
	VerifiedBy            *string                `json:"verified_by,omitempty"`
	VerifiedAt            *time.Time             `json:"verified_at,omitempty"`
	VerifierNotes         string                 `json:"verifier_notes,omitempty"`
	ClosedAt              *time.Time             `json:"closed_at,omitempty"`
	Version               int                    `json:"version"`
	CreatedBy             string                 `json:"created_by"`
	CreatedAt             time.Time              `json:"created_at"`
	UpdatedAt             time.Time              `json:"updated_at"`
}

// WorkOrderDetail extends WorkOrder with child operational records for GET /work-orders/{id}.
type WorkOrderDetail struct {
	WorkOrder
	ETAHistory           []WOETAHistory          `json:"eta_history"`
	ShiftLogs            []WOShiftLog            `json:"shift_logs"`
	MaterialTransactions []WOMaterialTransaction `json:"material_transactions"`
	TotalMaterialCost    float64                 `json:"total_material_cost"`
}

// WOETAHistory mirrors wo_eta_history (URS 4.2c).
type WOETAHistory struct {
	ID          string     `json:"id"`
	WorkOrderID string     `json:"work_order_id"`
	PreviousETA *time.Time `json:"previous_eta,omitempty"`
	NewETA      time.Time  `json:"new_eta"`
	Reason      string     `json:"reason"`
	UpdatedBy   string     `json:"updated_by"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// WOShiftLog mirrors wo_shift_logs (URS 4.10c & ALCOA 1.1).
type WOShiftLog struct {
	ID               string     `json:"id"`
	WorkOrderID      string     `json:"work_order_id"`
	OperationalDate  string     `json:"operational_date"`
	ShiftCode        string     `json:"shift_code"`
	PerformedBy      string     `json:"performed_by"`
	RecordedBy       string     `json:"recorded_by"`
	ActionSummary    string     `json:"action_summary"`
	Blockers         string     `json:"blockers,omitempty"`
	WaitingPartsNote string     `json:"waiting_parts_note,omitempty"`
	NextSteps        string     `json:"next_steps,omitempty"`
	StartedAt        time.Time  `json:"started_at"`
	EndedAt          *time.Time `json:"ended_at,omitempty"`
	RecordedAt       time.Time  `json:"recorded_at"`
}

// SparePart mirrors spare_parts (URS 4.8–4.9).
type SparePart struct {
	ID                string     `json:"id"`
	PartCode          string     `json:"part_code"`
	Description       string     `json:"description"`
	Unit              string     `json:"unit"`
	WarehouseLoc      string     `json:"warehouse_loc,omitempty"`
	AvailableStock    float64    `json:"available_stock"`
	ReorderPoint      *float64   `json:"reorder_point,omitempty"`
	UnitCost          float64    `json:"unit_cost"`
	InventorySyncedAt *time.Time `json:"inventory_synced_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// WOMaterialTransaction mirrors wo_material_transactions (URS 4.8–4.9).
type WOMaterialTransaction struct {
	ID                  string         `json:"id"`
	WorkOrderID         string         `json:"work_order_id"`
	AssetID             string         `json:"asset_id"`
	SparePartID         string         `json:"spare_part_id"`
	PartCode            string         `json:"part_code,omitempty"`
	PartDescription     string         `json:"part_description,omitempty"`
	Unit                string         `json:"unit,omitempty"`
	ExternalTxNo        string         `json:"external_tx_no,omitempty"`
	TxType              MaterialTxType `json:"tx_type"`
	Quantity            float64        `json:"quantity"`
	UnitCostSnapshot    float64        `json:"unit_cost_snapshot"`
	LineCost            float64        `json:"line_cost"`
	WarehouseRef        string         `json:"warehouse_ref,omitempty"`
	ComponentPositionID *string        `json:"component_position_id,omitempty"`
	Reconciled          bool           `json:"reconciled"`
	TransactedBy        string         `json:"transacted_by"`
	TransactedAt        time.Time      `json:"transacted_at"`
}

// PMPlan mirrors pm_plans (URS 4.4).
type PMPlan struct {
	ID                 string             `json:"id"`
	AssetID            string             `json:"asset_id"`
	AssetCode          string             `json:"asset_code,omitempty"`
	AssetName          string             `json:"asset_name,omitempty"`
	PlanYear           int                `json:"plan_year"`
	Title              string             `json:"title"`
	ScheduleBasis      PMScheduleBasis    `json:"schedule_basis"`
	IntervalValue      float64            `json:"interval_value"`
	IntervalUnit       PMIntervalUnit     `json:"interval_unit"`
	WorkInstruction    string             `json:"work_instruction,omitempty"`
	SafetyRequirements string             `json:"safety_requirements,omitempty"`
	ChecklistTemplate  []ChecklistItem    `json:"checklist_template"`
	StandardMaterials  []StandardMaterial `json:"standard_materials"`
	IsActive           bool               `json:"is_active"`
	CreatedBy          string             `json:"created_by,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
}

// PMSchedule mirrors pm_schedules (URS 4.4–4.5).
type PMSchedule struct {
	ID                  string                `json:"id"`
	PMPlanID            string                `json:"pm_plan_id"`
	PMPlanTitle         string                `json:"pm_plan_title,omitempty"`
	AssetID             string                `json:"asset_id"`
	AssetCode           string                `json:"asset_code,omitempty"`
	AssetName           string                `json:"asset_name,omitempty"`
	OriginalPlannedDate string                `json:"original_planned_date"`
	PlannedDate         string                `json:"planned_date"`
	TargetOpHours       *float64              `json:"target_op_hours,omitempty"`
	RescheduleReason    string                `json:"reschedule_reason,omitempty"`
	RescheduledBy       *string               `json:"rescheduled_by,omitempty"`
	RescheduledAt       *time.Time            `json:"rescheduled_at,omitempty"`
	RescheduleHistory   []PMRescheduleHistory `json:"reschedule_history,omitempty"`
	Status              PMScheduleStatus      `json:"status"`
	WorkOrderID         *string               `json:"work_order_id,omitempty"`
	WONumber            string                `json:"wo_number,omitempty"`
	CreatedAt           time.Time             `json:"created_at"`
}

type PMRescheduleHistory struct {
	ID             string    `json:"id"`
	OldPlannedDate string    `json:"old_planned_date"`
	NewPlannedDate string    `json:"new_planned_date"`
	Reason         string    `json:"reason"`
	RescheduledBy  string    `json:"rescheduled_by"`
	RescheduledAt  time.Time `json:"rescheduled_at"`
}

// InspectionTemplate mirrors inspection_templates (URS 4.6).
type InspectionTemplate struct {
	ID             string                    `json:"id"`
	AssetID        *string                   `json:"asset_id,omitempty"`
	AssetType      string                    `json:"asset_type,omitempty"`
	InspectionType string                    `json:"inspection_type"`
	Frequency      InspectionFrequency       `json:"frequency"`
	Parameters     []InspectionParameterSpec `json:"parameters"`
	IsActive       bool                      `json:"is_active"`
	CreatedBy      string                    `json:"created_by,omitempty"`
	CreatedAt      time.Time                 `json:"created_at"`
}

// InspectionSummary is returned by GET /api/v1/inspections.
type InspectionSummary struct {
	WorkOrderID          string                 `json:"work_order_id"`
	WONumber             string                 `json:"wo_number"`
	AssetID              string                 `json:"asset_id"`
	AssetCode            string                 `json:"asset_code,omitempty"`
	AssetName            string                 `json:"asset_name,omitempty"`
	InspectionTemplateID *string                `json:"inspection_template_id,omitempty"`
	InspectionType       string                 `json:"inspection_type,omitempty"`
	Status               domain.WorkOrderStatus `json:"status"`
	OverallStatus        ReadingSeverity        `json:"overall_status"`
	OverallStatusLabel   string                 `json:"overall_status_label"`
	HasCriticalFindings  bool                   `json:"has_critical_findings"`
	Readings             []EvaluatedReading     `json:"readings"`
	UpdatedAt            time.Time              `json:"updated_at"`
}

// --- Request & Filter DTOs ---

type BreakdownFilter struct {
	Status             string
	Priority           string
	OperatingCondition string
	AssetID            string
	IsSafetyHazard     *bool
}

type CreateBreakdownRequest struct {
	AssetID            string `json:"asset_id"`
	WorkRequestRef     string `json:"work_request_ref"`
	Symptom            string `json:"symptom"`
	ProblemCategory    string `json:"problem_category"`
	OperatingCondition string `json:"operating_condition"`
	ImpactDescription  string `json:"impact_description"`
	Priority           string `json:"priority"`
	IsSafetyHazard     bool   `json:"is_safety_hazard"`
	OccurredAt         string `json:"occurred_at"`
	DowntimeStartedAt  string `json:"downtime_started_at"`
	ReportedBy         string `json:"reported_by"`
}

type WorkOrderFilter struct {
	Status     string
	WOType     string
	Priority   string
	DivisionID string
	AssetID    string
}

type CreateWorkOrderRequest struct {
	WOType                string  `json:"wo_type"`
	AssetID               string  `json:"asset_id"`
	DivisionID            string  `json:"division_id"`
	BreakdownReportID     *string `json:"breakdown_report_id"`
	PMScheduleID          *string `json:"pm_schedule_id"`
	InspectionTemplateID  *string `json:"inspection_template_id"`
	ParentFindingRef      *string `json:"parent_finding_ref"`
	ExternalWORef         string  `json:"external_wo_ref"`
	Priority              string  `json:"priority"`
	AssignedTo            *string `json:"assigned_to"`
	PredictedCompletionAt string  `json:"predicted_completion_at"`
	OccurredAt            string  `json:"occurred_at"`
	Diagnosis             string  `json:"diagnosis"`
	DowntimeType          string  `json:"downtime_type"`
	ManualLogRef          string  `json:"manual_log_ref"`
	OriginShift           string  `json:"origin_shift"`
	CreatedBy             string  `json:"created_by"`
}

type UpdateETARequest struct {
	NewETA                string `json:"new_eta"`
	PredictedCompletionAt string `json:"predicted_completion_at"`
	Reason                string `json:"reason"`
	UpdatedBy             string `json:"updated_by"`
}

type UpdateExecutionRequest struct {
	Version             int             `json:"version"`
	Status              string          `json:"status"`
	Diagnosis           *string         `json:"diagnosis"`
	FailureCategory     *string         `json:"failure_category"`
	RootCause           *string         `json:"root_cause"`
	ActionTaken         *string         `json:"action_taken"`
	WaitingMinutes      *int            `json:"waiting_minutes"`
	ActiveRepairMinutes *int            `json:"active_repair_minutes"`
	AssetReadyAt        *string         `json:"asset_ready_at"`
	WorkResult          *string         `json:"work_result"`
	DowntimeType        *string         `json:"downtime_type"`
	LaborCost           *float64        `json:"labor_cost"`
	ContractorCost      *float64        `json:"contractor_cost"`
	OtherCost           *float64        `json:"other_cost"`
	ChecklistResults    []ChecklistItem `json:"checklist_results"`
}

type CreateShiftLogRequest struct {
	OperationalDate  string `json:"operational_date"`
	ShiftCode        string `json:"shift_code"`
	PerformedBy      string `json:"performed_by"`
	RecordedBy       string `json:"recorded_by"`
	ActionSummary    string `json:"action_summary"`
	Blockers         string `json:"blockers"`
	WaitingPartsNote string `json:"waiting_parts_note"`
	NextSteps        string `json:"next_steps"`
	StartedAt        string `json:"started_at"`
	EndedAt          string `json:"ended_at"`
}

type MaterialRequestInput struct {
	SparePartID         string  `json:"spare_part_id"`
	PartCode            string  `json:"part_code"`
	Quantity            float64 `json:"quantity"`
	WarehouseRef        string  `json:"warehouse_ref"`
	ExternalTxNo        string  `json:"external_tx_no"`
	ComponentPositionID *string `json:"component_position_id"`
	MarkWaitingPart     *bool   `json:"mark_waiting_part"`
	TransactedBy        string  `json:"transacted_by"`
}

type MaterialRequestResult struct {
	Transaction     WOMaterialTransaction `json:"transaction"`
	WorkOrder       WorkOrder             `json:"work_order"`
	StockSufficient bool                  `json:"stock_sufficient"`
	AvailableStock  float64               `json:"available_stock"`
}

type MaterialReconcileInput struct {
	SparePartID         string   `json:"spare_part_id"`
	PartCode            string   `json:"part_code"`
	TxType              string   `json:"tx_type"`
	Quantity            float64  `json:"quantity"`
	ExternalTxNo        string   `json:"external_tx_no"`
	UnitCostSnapshot    *float64 `json:"unit_cost_snapshot"`
	WarehouseRef        string   `json:"warehouse_ref"`
	ComponentPositionID *string  `json:"component_position_id"`
	ResumeWorkOrder     *bool    `json:"resume_work_order"`
	TransactedBy        string   `json:"transacted_by"`
}

type MaterialReconcileResult struct {
	Transaction       WOMaterialTransaction `json:"transaction"`
	WorkOrder         WorkOrder             `json:"work_order"`
	TotalMaterialCost float64               `json:"total_material_cost"`
}

type SubmitWorkOrderRequest struct {
	WorkResult  string `json:"work_result"`
	SubmittedBy string `json:"submitted_by"`
}

type VerifyWorkOrderRequest struct {
	Decision      string `json:"decision"`
	Approved      *bool  `json:"approved"`
	VerifierNotes string `json:"verifier_notes"`
	VerifiedBy    string `json:"verified_by"`
}

type CloseWorkOrderRequest struct {
	WorkResult string `json:"work_result"`
	ClosedBy   string `json:"closed_by"`
}

type PMPlanFilter struct {
	AssetID       string
	PlanYear      int
	ScheduleBasis string
	IsActive      *bool
}

type CreatePMPlanRequest struct {
	AssetID            string             `json:"asset_id"`
	PlanYear           int                `json:"plan_year"`
	Title              string             `json:"title"`
	ScheduleBasis      string             `json:"schedule_basis"`
	IntervalValue      float64            `json:"interval_value"`
	IntervalUnit       string             `json:"interval_unit"`
	WorkInstruction    string             `json:"work_instruction"`
	SafetyRequirements string             `json:"safety_requirements"`
	ChecklistTemplate  []ChecklistItem    `json:"checklist_template"`
	StandardMaterials  []StandardMaterial `json:"standard_materials"`
	InitialPlannedDate string             `json:"initial_planned_date"`
	CreatedBy          string             `json:"created_by"`
}

type PMScheduleFilter struct {
	Status   string
	AssetID  string
	PMPlanID string
}

type ReschedulePMRequest struct {
	PlannedDate    string `json:"planned_date"`
	NewPlannedDate string `json:"new_planned_date"`
	Reason         string `json:"reason"`
	RescheduledBy  string `json:"rescheduled_by"`
}

type StartPMRequest struct {
	AssignedTo *string `json:"assigned_to"`
	Priority   string  `json:"priority"`
	StartedBy  string  `json:"started_by"`
}

type StartPMResult struct {
	Schedule  PMSchedule `json:"schedule"`
	WorkOrder WorkOrder  `json:"work_order"`
}

type InspectionTemplateFilter struct {
	AssetID   string
	AssetType string
	Frequency string
}

type CreateInspectionTemplateRequest struct {
	AssetID        *string                   `json:"asset_id"`
	AssetType      string                    `json:"asset_type"`
	InspectionType string                    `json:"inspection_type"`
	Frequency      string                    `json:"frequency"`
	Parameters     []InspectionParameterSpec `json:"parameters"`
	CreatedBy      string                    `json:"created_by"`
}

type ReadingInput struct {
	ParamName string   `json:"param_name"`
	Value     *float64 `json:"value"`
	Unit      string   `json:"unit"`
	Notes     string   `json:"notes"`
}

type RecordReadingsRequest struct {
	TemplateID string         `json:"template_id"`
	Readings   []ReadingInput `json:"readings"`
}

type ReadingCounts struct {
	Normal   int `json:"normal"`
	Warning  int `json:"warning"`
	Critical int `json:"critical"`
}

type RecordReadingsResult struct {
	WorkOrderID         string             `json:"work_order_id"`
	TemplateID          string             `json:"template_id,omitempty"`
	OverallStatus       ReadingSeverity    `json:"overall_status"`
	OverallStatusLabel  string             `json:"overall_status_label"`
	Counts              ReadingCounts      `json:"counts"`
	HasCriticalFindings bool               `json:"has_critical_findings"`
	Readings            []EvaluatedReading `json:"readings"`
}

// DomainError carries structured HTTP error semantics across service and repository layers.
type DomainError struct {
	HTTPStatus int
	Code       string
	Message    string
	Fields     map[string]string
}

func (e *DomainError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func errValidation(message string, fields map[string]string) error {
	return &DomainError{
		HTTPStatus: 400,
		Code:       "VALIDATION_ERROR",
		Message:    message,
		Fields:     fields,
	}
}

func errNotFound(code, message string) error {
	return &DomainError{
		HTTPStatus: 404,
		Code:       code,
		Message:    message,
	}
}

func errConflict(code, message string, fields map[string]string) error {
	return &DomainError{
		HTTPStatus: 409,
		Code:       code,
		Message:    message,
		Fields:     fields,
	}
}

// WIBLocation returns Asia/Jakarta timezone (UTC+7) per URS operational standard.
func WIBLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func nowWIBTime() time.Time {
	return time.Now().In(WIBLocation())
}

// newUUID generates a RFC 4122 v4 UUID using Go standard library crypto/rand.
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Deterministic fallback should never occur on healthy OS entropy.
		now := time.Now().UnixNano()
		return fmt.Sprintf("00000000-0000-4000-8000-%012x", now&0xffffffffffff)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func marshalJSONB(v any, fallback string) []byte {
	if v == nil {
		return []byte(fallback)
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return []byte(fallback)
	}
	return b
}
