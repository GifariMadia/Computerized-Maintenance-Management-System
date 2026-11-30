package dashboard

import (
	"net/http"
	"strings"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

const dateLayout = "2006-01-02"

// DashboardFilter captures query parameters shared across Module 1 endpoints (URS 2.1).
type DashboardFilter struct {
	DateFrom      string
	DateTo        string
	Division      string
	Area          string
	Line          string
	AssetCategory string
	WOType        string
	WOStatus      string
	Shift         string
}

// validDivisions lists the 4 canonical divisions currently seeded in cmms_db.
// Input validation only — NOT an authorization boundary (Track 1 RBAC / T2-35-04).
// Dynamic/DB-backed division lookup (e.g. PROJECT, WORKSHOP) awaits Migration 005 approval.
var validDivisions = map[string]bool{
	string(domain.DivisionMaintenance): true,
	string(domain.DivisionUtility):     true,
	string(domain.DivisionBuilding):    true,
	string(domain.DivisionSparePart):   true,
}

// Canonical API/DB work order types (UI "PM" maps explicitly to "PREVENTIVE").
var validWOTypes = map[string]bool{
	"BREAKDOWN":  true,
	"PREVENTIVE": true,
	"INSPECTION": true,
	"CORRECTIVE": true,
}

var validWOStatuses = map[string]bool{
	string(domain.WOOpen):                true,
	string(domain.WOInProgress):          true,
	string(domain.WOWaitingPart):         true,
	string(domain.WOPendingVerification): true,
	string(domain.WORework):              true,
	string(domain.WOClosed):              true,
	string(domain.WOCancelled):           true,
}

func validateDivisionParam(rawValues []string, present bool) (string, string) {
	if !present {
		return "", ""
	}
	if len(rawValues) > 1 {
		return "", "parameter divisi tidak boleh lebih dari satu"
	}
	normalized := strings.ToUpper(strings.TrimSpace(rawValues[0]))
	if normalized == "" {
		return "", "divisi tidak boleh kosong (gunakan MAINTENANCE, UTILITY, BUILDING, atau SPARE_PART)"
	}
	if !validDivisions[normalized] {
		return "", "divisi tidak valid (gunakan MAINTENANCE, UTILITY, BUILDING, atau SPARE_PART)"
	}
	return normalized, ""
}

func parseFilter(r *http.Request) (DashboardFilter, map[string]string) {
	q := r.URL.Query()
	divValues, hasDivision := q["division"]
	division, divErr := validateDivisionParam(divValues, hasDivision)

	f := DashboardFilter{
		DateFrom:      strings.TrimSpace(q.Get("from")),
		DateTo:        strings.TrimSpace(q.Get("to")),
		Division:      division,
		Area:          strings.TrimSpace(q.Get("area")),
		Line:          strings.TrimSpace(q.Get("line")),
		AssetCategory: strings.TrimSpace(q.Get("asset_category")),
		WOType:        strings.ToUpper(strings.TrimSpace(q.Get("wo_type"))),
		WOStatus:      strings.ToUpper(strings.TrimSpace(q.Get("wo_status"))),
		Shift:         strings.TrimSpace(q.Get("shift")),
	}

	fields := make(map[string]string)

	var fromTime, toTime time.Time
	var fromOK, toOK bool

	if f.DateFrom != "" {
		t, err := time.Parse(dateLayout, f.DateFrom)
		if err != nil {
			fields["from"] = "format tanggal harus YYYY-MM-DD"
		} else {
			fromTime, fromOK = t, true
		}
	}
	if f.DateTo != "" {
		t, err := time.Parse(dateLayout, f.DateTo)
		if err != nil {
			fields["to"] = "format tanggal harus YYYY-MM-DD"
		} else {
			toTime, toOK = t, true
		}
	}
	if fromOK && toOK && fromTime.After(toTime) {
		fields["from"] = "tanggal mulai tidak boleh lebih besar dari tanggal akhir"
	}

	if divErr != "" {
		fields["division"] = divErr
	}
	if f.WOType != "" && !validWOTypes[f.WOType] {
		fields["wo_type"] = "jenis WO tidak valid (gunakan BREAKDOWN, PREVENTIVE, INSPECTION, atau CORRECTIVE)"
	}
	if f.WOStatus != "" && !validWOStatuses[f.WOStatus] {
		fields["wo_status"] = "status WO tidak valid"
	}

	if len(fields) > 0 {
		return f, fields
	}
	return f, nil
}

// --- Overview DTOs (URS 2.1, 2.2, 2.3) ---

type OverviewSummary struct {
	TotalAssets       *int     `json:"total_assets"`
	OpenBreakdowns    *int     `json:"open_breakdowns"`
	OverdueWorkOrders *int     `json:"overdue_work_orders"`
	PMCompliancePct   *float64 `json:"pm_compliance_pct"`
}

type AssetStatusCount struct {
	Status string `json:"status"`
	Count  *int   `json:"count"`
}

type WorkOrderStatusCount struct {
	Status string `json:"status"`
	Count  *int   `json:"count"`
}

type OverviewResponse struct {
	Module             string                 `json:"module"`
	Owner              string                 `json:"owner"`
	URSRef             []string               `json:"urs_ref"`
	Summary            OverviewSummary        `json:"summary"`
	AssetsByStatus     []AssetStatusCount     `json:"assets_by_status"`
	WorkOrdersByStatus []WorkOrderStatusCount `json:"work_orders_by_status"`
	Note               string                 `json:"note,omitempty"`
}

// --- KPI DTOs (URS 2.4, 2.7) ---

type KPIMetricItem struct {
	Code               string   `json:"code"`
	Name               *string  `json:"name,omitempty"`
	Value              *float64 `json:"value"`
	Unit               *string  `json:"unit"`
	Status             string   `json:"status"`
	TargetValue        *float64 `json:"target_value,omitempty"`
	WarningThreshold   *float64 `json:"warning_threshold,omitempty"`
	CriticalThreshold  *float64 `json:"critical_threshold,omitempty"`
	Version            *int     `json:"version,omitempty"`
	EffectiveFrom      *string  `json:"effective_from,omitempty"`
	ApprovedBy         *string  `json:"approved_by"`
	DefinitionApproved bool     `json:"definition_approved"`
}

type KPIResponse struct {
	URSRef  []string        `json:"urs_ref"`
	Metrics []KPIMetricItem `json:"metrics"`
}

// --- Breakdown & Downtime DTOs (URS 2.4) ---

type BreakdownDowntimeItem struct {
	ID              string   `json:"id,omitempty"`
	Label           string   `json:"label"`
	AssetCode       *string  `json:"asset_code,omitempty"`
	Division        *string  `json:"division,omitempty"`
	DowntimeMinutes *float64 `json:"downtime_minutes"`
	IncidentCount   *int     `json:"incident_count"`
	Shift           *string  `json:"shift,omitempty"`
}

type BreakdownDowntimeResponse struct {
	URSRef []string                `json:"urs_ref"`
	Items  []BreakdownDowntimeItem `json:"items"`
}

// --- Maintenance Costs DTOs (URS 2.5, 2.9) ---

type MaintenanceCostSummary struct {
	PlannedCost   *float64 `json:"planned_cost"`
	UnplannedCost *float64 `json:"unplanned_cost"`
	BreakdownCost *float64 `json:"breakdown_cost"`
	BudgetAmount  *float64 `json:"budget_amount"`
	Currency      *string  `json:"currency,omitempty"`
}

type MaintenanceCostItem struct {
	PeriodLabel   string   `json:"period_label"`
	Division      *string  `json:"division,omitempty"`
	PlannedCost   *float64 `json:"planned_cost"`
	UnplannedCost *float64 `json:"unplanned_cost"`
	BreakdownCost *float64 `json:"breakdown_cost"`
	BudgetAmount  *float64 `json:"budget_amount"`
}

type MaintenanceCostResponse struct {
	URSRef  []string                `json:"urs_ref"`
	Summary *MaintenanceCostSummary `json:"summary"`
	Items   []MaintenanceCostItem   `json:"items"`
}

// --- Spare Part Analysis DTOs (URS 2.6, 2.10 — Net Warehouse Issue) ---

type SparePartUsageSummary struct {
	TotalNetWarehouseIssue *float64 `json:"total_net_warehouse_issue"`
	DateBasis              string   `json:"date_basis"`
}

type SparePartTrendItem struct {
	PeriodLabel       string   `json:"period_label"`
	NetWarehouseIssue *float64 `json:"net_warehouse_issue"`
}

type SparePartAnalysisItem struct {
	PartCode             string   `json:"part_code"`
	PartName             string   `json:"part_name"`
	TheoreticalQty       *float64 `json:"theoretical_qty"`
	NetWarehouseIssueQty *float64 `json:"net_warehouse_issue_qty"`
	CurrentStock         *float64 `json:"current_stock"`
	ReorderPoint         *float64 `json:"reorder_point"`
	Unit                 *string  `json:"unit,omitempty"`
	MovementCategory     *string  `json:"movement_category"`
	StockoutRisk         *bool    `json:"stockout_risk"`
}

type SparePartAnalysisResponse struct {
	URSRef        []string                `json:"urs_ref"`
	Summary       *SparePartUsageSummary  `json:"summary"`
	MonthlyTrends []SparePartTrendItem    `json:"monthly_trends"`
	YearlyTrends  []SparePartTrendItem    `json:"yearly_trends"`
	Items         []SparePartAnalysisItem `json:"items"`
}

func strPtr(s string) *string { return &s }
