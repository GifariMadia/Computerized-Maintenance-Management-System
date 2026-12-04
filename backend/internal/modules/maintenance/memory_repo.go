package maintenance

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

const (
	pilotDivMaintenance = "11111111-1111-4111-8111-000000000001"
	pilotDivUtility     = "11111111-1111-4111-8111-000000000002"
	pilotDivBuilding    = "11111111-1111-4111-8111-000000000003"
	pilotDivSparePart   = "11111111-1111-4111-8111-000000000004"

	pilotUserTech1 = "22222222-2222-4222-8222-000000000001"
	pilotUserTech2 = "22222222-2222-4222-8222-000000000002"
	pilotUserSpv   = "22222222-2222-4222-8222-000000000003"
	pilotUserInsp  = "22222222-2222-4222-8222-000000000004"
)

// memoryRepository is a thread-safe in-memory pilot repository seeded with
// PT Bintang Toedjoe Site Pulogadung data so local pilot & unit tests run seamlessly without live PostgreSQL.
type memoryRepository struct {
	mu                  sync.RWMutex
	assets              map[string]AssetRef
	spareParts          map[string]SparePart
	breakdowns          map[string]BreakdownReport
	workOrders          map[string]WorkOrder
	etaHistory          map[string][]WOETAHistory
	shiftLogs           map[string][]WOShiftLog
	materialTxs         map[string][]WOMaterialTransaction
	externalTxIndex     map[string]string
	pmPlans             map[string]PMPlan
	pmSchedules         map[string]PMSchedule
	inspectionTemplates map[string]InspectionTemplate
	bdSeq               int
	woSeq               int
}

func newMemoryRepository() *memoryRepository {
	r := &memoryRepository{
		assets:              make(map[string]AssetRef),
		spareParts:          make(map[string]SparePart),
		breakdowns:          make(map[string]BreakdownReport),
		workOrders:          make(map[string]WorkOrder),
		etaHistory:          make(map[string][]WOETAHistory),
		shiftLogs:           make(map[string][]WOShiftLog),
		materialTxs:         make(map[string][]WOMaterialTransaction),
		externalTxIndex:     make(map[string]string),
		pmPlans:             make(map[string]PMPlan),
		pmSchedules:         make(map[string]PMSchedule),
		inspectionTemplates: make(map[string]InspectionTemplate),
	}
	r.seed()
	return r
}

func ptrFloat(v float64) *float64 { return &v }
func ptrStr(s string) *string     { return &s }
func ptrTime(t time.Time) *time.Time {
	return &t
}

func (r *memoryRepository) seed() {
	now := nowWIBTime()
	today := now.Format("2006-01-02")

	// Seed realistic PT Bintang Toedjoe Site Pulogadung assets across Engineering divisions.
	seedAssets := []AssetRef{
		{
			ID:           "33333333-3333-4333-8333-000000000001",
			AssetCode:    "AST-PRD-001",
			Name:         "Tablet Press Fette P2020 (Line Solid 1)",
			AssetType:    "PRODUCTION_MACHINE",
			DivisionID:   pilotDivMaintenance,
			DivisionCode: domain.DivisionMaintenance,
			AreaCodes:    []string{"PROD-SOLID", "SITE-PLG"},
			Status:       domain.AssetBreakdown,
		},
		{
			ID:           "33333333-3333-4333-8333-000000000002",
			AssetCode:    "AST-PRD-002",
			Name:         "Blister Packaging Uhlmann UPS4 (Line Pack 2)",
			AssetType:    "PRODUCTION_MACHINE",
			DivisionID:   pilotDivMaintenance,
			DivisionCode: domain.DivisionMaintenance,
			AreaCodes:    []string{"PROD-SOLID", "SITE-PLG"},
			Status:       domain.AssetUnderMaintenance,
		},
		{
			ID:           "33333333-3333-4333-8333-000000000003",
			AssetCode:    "AST-UTL-001",
			Name:         "Chiller Carrier 30XA 400TR (Utility Plant)",
			AssetType:    "UTILITY_SYSTEM",
			DivisionID:   pilotDivUtility,
			DivisionCode: domain.DivisionUtility,
			AreaCodes:    []string{"UTIL-HVAC", "SITE-PLG"},
			Status:       domain.AssetActive,
		},
		{
			ID:           "33333333-3333-4333-8333-000000000004",
			AssetCode:    "AST-UTL-002",
			Name:         "AHU Cleanroom Grade C (Sterile Line 1)",
			AssetType:    "UTILITY_SYSTEM",
			DivisionID:   pilotDivUtility,
			DivisionCode: domain.DivisionUtility,
			AreaCodes:    []string{"UTIL-HVAC", "SITE-PLG"},
			Status:       domain.AssetActive,
		},
		{
			ID:           "33333333-3333-4333-8333-000000000005",
			AssetCode:    "AST-BLD-001",
			Name:         "Genset Perkins 1000 kVA (Power House)",
			AssetType:    "BUILDING_FACILITY",
			DivisionID:   pilotDivBuilding,
			DivisionCode: domain.DivisionBuilding,
			AreaCodes:    []string{"BLDG-WH", "SITE-PLG"},
			Status:       domain.AssetStandby,
		},
	}
	for _, a := range seedAssets {
		r.assets[a.ID] = a
	}

	// Seed Spare Parts (URS 4.8–4.9)
	syncTime := now.Add(-15 * time.Minute)
	seedParts := []SparePart{
		{
			ID:                "44444444-4444-4444-8444-000000000001",
			PartCode:          "SP-BRG-6205",
			Description:       "Bearing SKF 6205-2RS Deep Groove",
			Unit:              "PCS",
			WarehouseLoc:      "WH-ENG-A01",
			AvailableStock:    14,
			ReorderPoint:      ptrFloat(5),
			UnitCost:          85000,
			InventorySyncedAt: ptrTime(syncTime),
			CreatedAt:         now.Add(-720 * time.Hour),
			UpdatedAt:         syncTime,
		},
		{
			ID:                "44444444-4444-4444-8444-000000000002",
			PartCode:          "SP-SEAL-MC40",
			Description:       "Mechanical Seal 40mm Viton Food-Grade",
			Unit:              "SET",
			WarehouseLoc:      "WH-ENG-B03",
			AvailableStock:    1,
			ReorderPoint:      ptrFloat(3),
			UnitCost:          650000,
			InventorySyncedAt: ptrTime(syncTime),
			CreatedAt:         now.Add(-720 * time.Hour),
			UpdatedAt:         syncTime,
		},
		{
			ID:                "44444444-4444-4444-8444-000000000003",
			PartCode:          "SP-BLT-B52",
			Description:       "V-Belt B-52 Optibelt Industrial",
			Unit:              "PCS",
			WarehouseLoc:      "WH-ENG-A04",
			AvailableStock:    8,
			ReorderPoint:      ptrFloat(4),
			UnitCost:          120000,
			InventorySyncedAt: ptrTime(syncTime),
			CreatedAt:         now.Add(-720 * time.Hour),
			UpdatedAt:         syncTime,
		},
		{
			ID:                "44444444-4444-4444-8444-000000000004",
			PartCode:          "SP-FLT-HEPA14",
			Description:       "Filter HEPA H14 610x610x150mm GMP",
			Unit:              "UNIT",
			WarehouseLoc:      "WH-UTL-C02",
			AvailableStock:    4,
			ReorderPoint:      ptrFloat(2),
			UnitCost:          1450000,
			InventorySyncedAt: ptrTime(syncTime),
			CreatedAt:         now.Add(-720 * time.Hour),
			UpdatedAt:         syncTime,
		},
	}
	for _, sp := range seedParts {
		r.spareParts[sp.ID] = sp
	}

	// Seed Breakdown Reports (URS 4.1)
	bd1ID := "55555555-5555-4555-8555-000000000001"
	bd2ID := "55555555-5555-4555-8555-000000000002"
	bd1Occurred := now.Add(-3 * time.Hour)
	bd1Recorded := now.Add(-2*time.Hour - 50*time.Minute)
	bd2Occurred := now.Add(-90 * time.Minute)
	bd2Recorded := now.Add(-85 * time.Minute)

	r.breakdowns[bd1ID] = BreakdownReport{
		ID:                 bd1ID,
		ReportNo:           fmt.Sprintf("BD-%d-0001", now.Year()),
		AssetID:            seedAssets[0].ID,
		AssetCode:          seedAssets[0].AssetCode,
		AssetName:          seedAssets[0].Name,
		WorkRequestRef:     "WR-PRD-2026-081",
		Symptom:            "Main drive motor overheat & vibrasi tinggi pada turret compression",
		ProblemCategory:    "MECHANICAL",
		OperatingCondition: OperatingStopped,
		ImpactDescription:  "Line Solid 1 berhenti produksi batch Extra Joss Sachet",
		Priority:           domain.PriorityEmergency,
		IsSafetyHazard:     true,
		K3EscalatedAt:      ptrTime(bd1Recorded),
		ReportedBy:         pilotUserTech1,
		OccurredAt:         bd1Occurred,
		RecordedAt:         bd1Recorded,
		DowntimeStartedAt:  ptrTime(bd1Occurred),
		Status:             BreakdownInProgress,
	}
	r.breakdowns[bd2ID] = BreakdownReport{
		ID:                 bd2ID,
		ReportNo:           fmt.Sprintf("BD-%d-0002", now.Year()),
		AssetID:            seedAssets[1].ID,
		AssetCode:          seedAssets[1].AssetCode,
		AssetName:          seedAssets[1].Name,
		WorkRequestRef:     "WR-PRD-2026-082",
		Symptom:            "Sealing roller suhu tidak stabil di 145°C, blister reject meningkat",
		ProblemCategory:    "ELECTRICAL_INSTRUMENT",
		OperatingCondition: OperatingLimitedOperation,
		ImpactDescription:  "Output packaging turun 30%",
		Priority:           domain.PriorityHigh,
		IsSafetyHazard:     false,
		ReportedBy:         pilotUserTech2,
		OccurredAt:         bd2Occurred,
		RecordedAt:         bd2Recorded,
		Status:             BreakdownOpen,
	}
	r.bdSeq = 2

	// Seed PM Plans & Schedules (URS 4.4–4.5)
	pmPlan1ID := "66666666-6666-4666-8666-000000000001"
	pmPlan2ID := "66666666-6666-4666-8666-000000000002"
	r.pmPlans[pmPlan1ID] = PMPlan{
		ID:                 pmPlan1ID,
		AssetID:            seedAssets[2].ID,
		AssetCode:          seedAssets[2].AssetCode,
		AssetName:          seedAssets[2].Name,
		PlanYear:           now.Year(),
		Title:              "PM Bulanan Chiller Carrier 30XA — Pembersihan Condenser & Cek Refrigerant",
		ScheduleBasis:      PMBasisCalendar,
		IntervalValue:      1,
		IntervalUnit:       PMUnitMonths,
		WorkInstruction:    "Periksa tekanan suction/discharge, bersihkan coil condenser, cek arus kompresor 3-fasa.",
		SafetyRequirements: "LOTO panel utama Chiller, APD sarung tangan & kacamata pelindung.",
		ChecklistTemplate: []ChecklistItem{
			{Code: "CHK-01", Task: "Cek tekanan suction & discharge refrigerant"},
			{Code: "CHK-02", Task: "Bersihkan condenser coil dan strainer"},
			{Code: "CHK-03", Task: "Ukur arus motor kompresor R-S-T"},
		},
		StandardMaterials: []StandardMaterial{
			{PartCode: "SP-BLT-B52", Qty: 1, Unit: "PCS"},
		},
		IsActive:  true,
		CreatedBy: pilotUserSpv,
		CreatedAt: now.Add(-30 * 24 * time.Hour),
		UpdatedAt: now.Add(-30 * 24 * time.Hour),
	}
	r.pmPlans[pmPlan2ID] = PMPlan{
		ID:                 pmPlan2ID,
		AssetID:            seedAssets[3].ID,
		AssetCode:          seedAssets[3].AssetCode,
		AssetName:          seedAssets[3].Name,
		PlanYear:           now.Year(),
		Title:              "PM 500 Jam Operasi AHU Cleanroom Grade C — Cek Filter HEPA & Belt Blower",
		ScheduleBasis:      PMBasisOperatingHours,
		IntervalValue:      500,
		IntervalUnit:       PMUnitHours,
		WorkInstruction:    "Cek differential pressure Magnehelic HEPA H14, inspeksi V-Belt blower dan bearing shaft.",
		SafetyRequirements: "Gunakan gowning cleanroom Grade C & pastikan koordinasi QA sebelum shutdown AHU.",
		ChecklistTemplate: []ChecklistItem{
			{Code: "CHK-01", Task: "Catat Differential Pressure pre-filter & HEPA H14"},
			{Code: "CHK-02", Task: "Inspeksi tension V-Belt blower"},
		},
		StandardMaterials: []StandardMaterial{
			{PartCode: "SP-FLT-HEPA14", Qty: 1, Unit: "UNIT"},
		},
		IsActive:  true,
		CreatedBy: pilotUserSpv,
		CreatedAt: now.Add(-20 * 24 * time.Hour),
		UpdatedAt: now.Add(-20 * 24 * time.Hour),
	}

	pmSched1ID := "77777777-7777-4777-8777-000000000001"
	pmSched2ID := "77777777-7777-4777-8777-000000000002"
	r.pmSchedules[pmSched1ID] = PMSchedule{
		ID:                  pmSched1ID,
		PMPlanID:            pmPlan1ID,
		PMPlanTitle:         r.pmPlans[pmPlan1ID].Title,
		AssetID:             seedAssets[2].ID,
		AssetCode:           seedAssets[2].AssetCode,
		AssetName:           seedAssets[2].Name,
		OriginalPlannedDate: now.AddDate(0, 0, 2).Format("2006-01-02"),
		PlannedDate:         now.AddDate(0, 0, 2).Format("2006-01-02"),
		Status:              PMScheduled,
		CreatedAt:           now.Add(-15 * 24 * time.Hour),
	}
	r.pmSchedules[pmSched2ID] = PMSchedule{
		ID:                  pmSched2ID,
		PMPlanID:            pmPlan2ID,
		PMPlanTitle:         r.pmPlans[pmPlan2ID].Title,
		AssetID:             seedAssets[3].ID,
		AssetCode:           seedAssets[3].AssetCode,
		AssetName:           seedAssets[3].Name,
		OriginalPlannedDate: now.AddDate(0, 0, 5).Format("2006-01-02"),
		PlannedDate:         now.AddDate(0, 0, 7).Format("2006-01-02"),
		TargetOpHours:       ptrFloat(4500),
		RescheduleReason:    "Penyesuaian jadwal kampanye produksi batch steril Line 1",
		RescheduledBy:       ptrStr(pilotUserSpv),
		RescheduledAt:       ptrTime(now.Add(-24 * time.Hour)),
		Status:              PMRescheduled,
		CreatedAt:           now.Add(-15 * 24 * time.Hour),
	}

	// Seed Inspection Templates (URS 4.6)
	tpl1ID := "88888888-8888-4888-8888-000000000001"
	tpl2ID := "88888888-8888-4888-8888-000000000002"
	r.inspectionTemplates[tpl1ID] = InspectionTemplate{
		ID:             tpl1ID,
		AssetID:        ptrStr(seedAssets[2].ID),
		AssetType:      "UTILITY_SYSTEM",
		InspectionType: "Inspeksi Vibrasi, Suhu Bearing & Tegangan Motor Chiller (ISO 10816)",
		Frequency:      FreqWeekly,
		Parameters: []InspectionParameterSpec{
			{
				ParamName:   "Vibrasi Motor",
				Unit:        "mm/s",
				NormalMin:   ptrFloat(0),
				NormalMax:   ptrFloat(2.8),
				WarningMin:  ptrFloat(2.8),
				WarningMax:  ptrFloat(7.1),
				CriticalMin: ptrFloat(7.1),
			},
			{
				ParamName:   "Suhu Bearing",
				Unit:        "°C",
				NormalMin:   ptrFloat(20),
				NormalMax:   ptrFloat(65),
				WarningMin:  ptrFloat(65),
				WarningMax:  ptrFloat(80),
				CriticalMin: ptrFloat(80),
			},
			{
				ParamName:   "Tegangan 3-Fasa",
				Unit:        "V",
				NormalMin:   ptrFloat(370),
				NormalMax:   ptrFloat(390),
				WarningMin:  ptrFloat(360),
				WarningMax:  ptrFloat(400),
				CriticalMin: ptrFloat(350),
				CriticalMax: ptrFloat(410),
			},
		},
		IsActive:  true,
		CreatedBy: pilotUserInsp,
		CreatedAt: now.Add(-45 * 24 * time.Hour),
	}
	r.inspectionTemplates[tpl2ID] = InspectionTemplate{
		ID:             tpl2ID,
		AssetID:        ptrStr(seedAssets[3].ID),
		AssetType:      "UTILITY_SYSTEM",
		InspectionType: "Inspeksi Rutin Cleanroom AHU Grade C (GMP)",
		Frequency:      FreqDaily,
		Parameters: []InspectionParameterSpec{
			{
				ParamName:   "Suhu Ruang",
				Unit:        "°C",
				NormalMin:   ptrFloat(18),
				NormalMax:   ptrFloat(25),
				WarningMin:  ptrFloat(15),
				WarningMax:  ptrFloat(28),
				CriticalMin: ptrFloat(12),
				CriticalMax: ptrFloat(30),
			},
			{
				ParamName:   "Differential Pressure HEPA",
				Unit:        "Pa",
				NormalMin:   ptrFloat(15),
				NormalMax:   ptrFloat(30),
				WarningMin:  ptrFloat(10),
				WarningMax:  ptrFloat(45),
				CriticalMin: ptrFloat(5),
				CriticalMax: ptrFloat(60),
			},
		},
		IsActive:  true,
		CreatedBy: pilotUserInsp,
		CreatedAt: now.Add(-45 * 24 * time.Hour),
	}

	// Seed Work Orders across states (URS 4.2–4.12)
	wo1ID := "99999999-9999-4999-8999-000000000001"
	wo2ID := "99999999-9999-4999-8999-000000000002"
	wo3ID := "99999999-9999-4999-8999-000000000003"
	wo4ID := "99999999-9999-4999-8999-000000000004"

	unplanned := DowntimeUnplanned
	planned := DowntimePlanned
	completedRes := WorkResultCompleted

	wo1ETA := now.Add(3 * time.Hour)
	r.workOrders[wo1ID] = WorkOrder{
		ID:                    wo1ID,
		WONumber:              fmt.Sprintf("WO-%d-0001", now.Year()),
		WOType:                WOTypeBreakdown,
		AssetID:               seedAssets[0].ID,
		AssetCode:             seedAssets[0].AssetCode,
		AssetName:             seedAssets[0].Name,
		DivisionID:            pilotDivMaintenance,
		DivisionCode:          domain.DivisionMaintenance,
		BreakdownReportID:     ptrStr(bd1ID),
		Status:                domain.WOInProgress,
		VerificationStatus:    VerificationNotSubmitted,
		Priority:              domain.PriorityEmergency,
		AssignedTo:            ptrStr(pilotUserTech1),
		AssignedBy:            ptrStr(pilotUserSpv),
		PredictedCompletionAt: ptrTime(wo1ETA),
		Diagnosis:             "Bearing main drive shaft aus menyebabkan gesekan dan panas berlebih",
		FailureCategory:       "BEARING_FAILURE",
		ChecklistResults:      []ChecklistItem{},
		InspectionReadings:    []EvaluatedReading{},
		OccurredAt:            ptrTime(bd1Occurred),
		WorkStartedAt:         ptrTime(now.Add(-2 * time.Hour)),
		WaitingMinutes:        25,
		ActiveRepairMinutes:   95,
		DowntimeType:          &unplanned,
		OperationalDate:       today,
		OriginShift:           "SHIFT_1",
		Version:               1,
		CreatedBy:             pilotUserSpv,
		CreatedAt:             now.Add(-2*time.Hour - 30*time.Minute),
		UpdatedAt:             now.Add(-30 * time.Minute),
	}
	r.etaHistory[wo1ID] = []WOETAHistory{
		{
			ID:          "aaaaaaaa-aaaa-4aaa-8aaa-000000000001",
			WorkOrderID: wo1ID,
			PreviousETA: ptrTime(now.Add(1 * time.Hour)),
			NewETA:      wo1ETA,
			Reason:      "Pembongkaran housing turret memerlukan pengecekan alignment tambahan",
			UpdatedBy:   pilotUserSpv,
			UpdatedAt:   now.Add(-45 * time.Minute),
		},
	}
	r.shiftLogs[wo1ID] = []WOShiftLog{
		{
			ID:               "bbbbbbbb-bbbb-4bbb-8bbb-000000000001",
			WorkOrderID:      wo1ID,
			OperationalDate:  today,
			ShiftCode:        "SHIFT_1",
			PerformedBy:      pilotUserTech1,
			RecordedBy:       pilotUserSpv,
			ActionSummary:    "LOTO selesai, cover turret dibuka, bearing SKF 6205 lama dilepas",
			Blockers:         "Menunggu pembersihan shaft dan pengukuran run-out",
			WaitingPartsNote: "Bearing SKF 6205 tersedia di WH-ENG-A01",
			NextSteps:        "Pemasangan bearing baru dan trial run tanpa beban",
			StartedAt:        now.Add(-2 * time.Hour),
			EndedAt:          ptrTime(now.Add(-30 * time.Minute)),
			RecordedAt:       now.Add(-25 * time.Minute),
		},
	}

	r.workOrders[wo2ID] = WorkOrder{
		ID:                  wo2ID,
		WONumber:            fmt.Sprintf("WO-%d-0002", now.Year()),
		WOType:              WOTypeCorrective,
		AssetID:             seedAssets[1].ID,
		AssetCode:           seedAssets[1].AssetCode,
		AssetName:           seedAssets[1].Name,
		DivisionID:          pilotDivMaintenance,
		DivisionCode:        domain.DivisionMaintenance,
		Status:              domain.WOWaitingPart,
		VerificationStatus:  VerificationNotSubmitted,
		Priority:            domain.PriorityHigh,
		AssignedTo:          ptrStr(pilotUserTech2),
		AssignedBy:          ptrStr(pilotUserSpv),
		Diagnosis:           "Mechanical seal rotary union bocor oli pemanas",
		FailureCategory:     "SEAL_LEAK",
		ChecklistResults:    []ChecklistItem{},
		InspectionReadings:  []EvaluatedReading{},
		WorkStartedAt:       ptrTime(now.Add(-5 * time.Hour)),
		WaitingMinutes:      180,
		ActiveRepairMinutes: 60,
		DowntimeType:        &unplanned,
		OperationalDate:     today,
		OriginShift:         "SHIFT_1",
		Version:             1,
		CreatedBy:           pilotUserSpv,
		CreatedAt:           now.Add(-6 * time.Hour),
		UpdatedAt:           now.Add(-1 * time.Hour),
	}
	r.materialTxs[wo2ID] = []WOMaterialTransaction{
		{
			ID:               "cccccccc-cccc-4ccc-8ccc-000000000001",
			WorkOrderID:      wo2ID,
			AssetID:          seedAssets[1].ID,
			SparePartID:      seedParts[1].ID,
			PartCode:         seedParts[1].PartCode,
			PartDescription:  seedParts[1].Description,
			Unit:             seedParts[1].Unit,
			ExternalTxNo:     "REQ-ERP-2026-0001",
			TxType:           MaterialTxRequest,
			Quantity:         2,
			UnitCostSnapshot: seedParts[1].UnitCost,
			LineCost:         2 * seedParts[1].UnitCost,
			WarehouseRef:     "WH-ENG-B03",
			Reconciled:       false,
			TransactedBy:     pilotUserTech2,
			TransactedAt:     now.Add(-2 * time.Hour),
		},
	}
	r.externalTxIndex["REQ-ERP-2026-0001"] = "cccccccc-cccc-4ccc-8ccc-000000000001"

	r.workOrders[wo3ID] = WorkOrder{
		ID:                  wo3ID,
		WONumber:            fmt.Sprintf("WO-%d-0003", now.Year()),
		WOType:              WOTypePreventive,
		AssetID:             seedAssets[4].ID,
		AssetCode:           seedAssets[4].AssetCode,
		AssetName:           seedAssets[4].Name,
		DivisionID:          pilotDivBuilding,
		DivisionCode:        domain.DivisionBuilding,
		Status:              domain.WOPendingVerification,
		VerificationStatus:  VerificationPending,
		WorkResult:          &completedRes,
		Priority:            domain.PriorityMedium,
		AssignedTo:          ptrStr(pilotUserTech1),
		AssignedBy:          ptrStr(pilotUserSpv),
		Diagnosis:           "PM rutin genset Perkins 1000 kVA selesai sesuai checklist",
		ActionTaken:         "Penggantian filter oli, pengecekan tegangan aki 24V, dan warm-up test 30 menit",
		ChecklistResults:    []ChecklistItem{{Code: "CHK-01", Task: "Cek level oli & coolant", Completed: true, Result: "OK"}},
		InspectionReadings:  []EvaluatedReading{},
		WorkStartedAt:       ptrTime(now.Add(-4 * time.Hour)),
		WaitingMinutes:      10,
		ActiveRepairMinutes: 110,
		AssetReadyAt:        ptrTime(now.Add(-1 * time.Hour)),
		DowntimeType:        &planned,
		LaborCost:           350000,
		OperationalDate:     today,
		OriginShift:         "SHIFT_1",
		SubmittedBy:         ptrStr(pilotUserTech1),
		SubmittedAt:         ptrTime(now.Add(-50 * time.Minute)),
		Version:             2,
		CreatedBy:           pilotUserSpv,
		CreatedAt:           now.Add(-6 * time.Hour),
		UpdatedAt:           now.Add(-50 * time.Minute),
	}

	// Seed an INSPECTION WO with initial evaluated readings
	evalReadings, _, _, err := EvaluateReadingsBatch([]ReadingInput{
		{ParamName: "Vibrasi Motor", Value: ptrFloat(2.1), Notes: "Stabil pada beban 80%"},
		{ParamName: "Suhu Bearing", Value: ptrFloat(71.5), Notes: "Sedikit hangat, perlu monitoring"},
		{ParamName: "Tegangan 3-Fasa", Value: ptrFloat(382), Notes: "Normal seimbang"},
	}, r.inspectionTemplates[tpl1ID].Parameters, now.Add(-40*time.Minute))
	if err != nil {
		panic(fmt.Errorf("evaluate seeded inspection readings: %w", err))
	}

	r.workOrders[wo4ID] = WorkOrder{
		ID:                   wo4ID,
		WONumber:             fmt.Sprintf("WO-%d-0004", now.Year()),
		WOType:               WOTypeInspection,
		AssetID:              seedAssets[2].ID,
		AssetCode:            seedAssets[2].AssetCode,
		AssetName:            seedAssets[2].Name,
		DivisionID:           pilotDivUtility,
		DivisionCode:         domain.DivisionUtility,
		InspectionTemplateID: ptrStr(tpl1ID),
		Status:               domain.WOInProgress,
		VerificationStatus:   VerificationNotSubmitted,
		Priority:             domain.PriorityMedium,
		AssignedTo:           ptrStr(pilotUserInsp),
		AssignedBy:           ptrStr(pilotUserSpv),
		ChecklistResults:     []ChecklistItem{},
		InspectionReadings:   evalReadings,
		WorkStartedAt:        ptrTime(now.Add(-1 * time.Hour)),
		DowntimeType:         &planned,
		OperationalDate:      today,
		OriginShift:          "SHIFT_1",
		Version:              1,
		CreatedBy:            pilotUserSpv,
		CreatedAt:            now.Add(-2 * time.Hour),
		UpdatedAt:            now.Add(-40 * time.Minute),
	}
	r.woSeq = 4
}

func (r *memoryRepository) Mode() string {
	return "pilot_memory"
}

func (r *memoryRepository) LookupAsset(_ context.Context, assetIDOrCode string) (*AssetRef, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := strings.TrimSpace(assetIDOrCode)
	if a, ok := r.assets[key]; ok {
		cp := a
		return &cp, nil
	}
	for _, a := range r.assets {
		if strings.EqualFold(a.AssetCode, key) {
			cp := a
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memoryRepository) ListSpareParts(_ context.Context) ([]SparePart, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]SparePart, 0, len(r.spareParts))
	for _, sp := range r.spareParts {
		out = append(out, sp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PartCode < out[j].PartCode })
	return out, nil
}

func (r *memoryRepository) LookupSparePart(_ context.Context, idOrCode string) (*SparePart, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := strings.TrimSpace(idOrCode)
	if sp, ok := r.spareParts[key]; ok {
		cp := sp
		return &cp, nil
	}
	for _, sp := range r.spareParts {
		if strings.EqualFold(sp.PartCode, key) {
			cp := sp
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memoryRepository) NextBreakdownNo(_ context.Context, year int) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bdSeq++
	return fmt.Sprintf("BD-%d-%04d", year, r.bdSeq), nil
}

func (r *memoryRepository) ListBreakdowns(_ context.Context, f BreakdownFilter) ([]BreakdownReport, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	latestWork := make(map[string]WorkOrder)
	for _, wo := range r.workOrders {
		if wo.BreakdownReportID == nil {
			continue
		}
		old, exists := latestWork[*wo.BreakdownReportID]
		if !exists || wo.CreatedAt.After(old.CreatedAt) || (wo.CreatedAt.Equal(old.CreatedAt) && wo.ID > old.ID) {
			latestWork[*wo.BreakdownReportID] = wo
		}
	}
	out := make([]BreakdownReport, 0, len(r.breakdowns))
	for _, b := range r.breakdowns {
		if f.Status != "" && !strings.EqualFold(string(b.Status), f.Status) {
			continue
		}
		if f.Priority != "" && !strings.EqualFold(string(b.Priority), f.Priority) {
			continue
		}
		if f.OperatingCondition != "" && !strings.EqualFold(string(b.OperatingCondition), f.OperatingCondition) {
			continue
		}
		if f.AssetID != "" && !strings.EqualFold(b.AssetID, f.AssetID) && !strings.EqualFold(b.AssetCode, f.AssetID) {
			continue
		}
		if f.IsSafetyHazard != nil && b.IsSafetyHazard != *f.IsSafetyHazard {
			continue
		}
		if wo, ok := latestWork[b.ID]; ok {
			b.LinkedWOID = ptrStr(wo.ID)
			b.LinkedWONumber = wo.WONumber
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RecordedAt.After(out[j].RecordedAt) })
	return out, nil
}

func (r *memoryRepository) CreateBreakdown(_ context.Context, b BreakdownReport) (BreakdownReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.assets[b.AssetID]
	if !ok {
		return BreakdownReport{}, errNotFound("ASSET_NOT_FOUND", "Aset tidak ditemukan.")
	}
	if a.Status == domain.AssetDeactivated {
		return BreakdownReport{}, errConflict("ASSET_DEACTIVATED", "Aset nonaktif tidak dapat digunakan untuk pekerjaan baru.", nil)
	}
	b.AssetCode = a.AssetCode
	b.AssetName = a.Name
	a.Status = domain.AssetBreakdown
	r.assets[a.ID] = a
	r.breakdowns[b.ID] = b
	return b, nil
}

func (r *memoryRepository) NextWONumber(_ context.Context, year int) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.woSeq++
	return fmt.Sprintf("WO-%d-%04d", year, r.woSeq), nil
}

func (r *memoryRepository) ListWorkOrders(_ context.Context, f WorkOrderFilter) ([]WorkOrder, map[domain.WorkOrderStatus]int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	summary := map[domain.WorkOrderStatus]int{
		domain.WOOpen:                0,
		domain.WOInProgress:          0,
		domain.WOWaitingPart:         0,
		domain.WOPendingVerification: 0,
		domain.WORework:              0,
		domain.WOClosed:              0,
		domain.WOCancelled:           0,
	}

	out := make([]WorkOrder, 0, len(r.workOrders))
	for _, wo := range r.workOrders {
		wo.VerificationStatus = ComputeVerificationStatus(wo)
		summary[wo.Status]++

		if f.Status != "" && !strings.EqualFold(string(wo.Status), f.Status) {
			continue
		}
		if f.WOType != "" && !strings.EqualFold(string(wo.WOType), f.WOType) {
			continue
		}
		if f.Priority != "" && !strings.EqualFold(string(wo.Priority), f.Priority) {
			continue
		}
		if f.DivisionID != "" && !strings.EqualFold(wo.DivisionID, f.DivisionID) && !strings.EqualFold(string(wo.DivisionCode), f.DivisionID) {
			continue
		}
		if f.AssetID != "" && !strings.EqualFold(wo.AssetID, f.AssetID) && !strings.EqualFold(wo.AssetCode, f.AssetID) {
			continue
		}
		out = append(out, cloneWO(wo))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, summary, nil
}

func (r *memoryRepository) GetWorkOrder(_ context.Context, id string) (*WorkOrder, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	wo, ok := r.workOrders[id]
	if !ok {
		return nil, nil
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	cp := cloneWO(wo)
	return &cp, nil
}

func (r *memoryRepository) GetWorkOrderDetail(_ context.Context, id string) (*WorkOrderDetail, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	wo, ok := r.workOrders[id]
	if !ok {
		return nil, nil
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	detail := &WorkOrderDetail{
		WorkOrder:            cloneWO(wo),
		ETAHistory:           append([]WOETAHistory{}, r.etaHistory[id]...),
		ShiftLogs:            append([]WOShiftLog{}, r.shiftLogs[id]...),
		MaterialTransactions: append([]WOMaterialTransaction{}, r.materialTxs[id]...),
		TotalMaterialCost:    r.calcMaterialCostLocked(id),
	}
	return detail, nil
}

func (r *memoryRepository) calcMaterialCostLocked(woID string) float64 {
	var total float64
	for _, tx := range r.materialTxs[woID] {
		if !tx.Reconciled {
			continue
		}
		switch tx.TxType {
		case MaterialTxIssue:
			total += tx.Quantity * tx.UnitCostSnapshot
		case MaterialTxReturn:
			total -= tx.Quantity * tx.UnitCostSnapshot
		}
	}
	if total < 0 {
		return 0
	}
	return total
}

func (r *memoryRepository) CreateWorkOrder(_ context.Context, wo WorkOrder) (WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a, ok := r.assets[wo.AssetID]; ok {
		wo.AssetCode = a.AssetCode
		wo.AssetName = a.Name
		if wo.DivisionID == "" {
			wo.DivisionID = a.DivisionID
		}
		if wo.DivisionCode == "" {
			wo.DivisionCode = a.DivisionCode
		}
	}
	if wo.ChecklistResults == nil {
		wo.ChecklistResults = []ChecklistItem{}
	}
	if wo.InspectionReadings == nil {
		wo.InspectionReadings = []EvaluatedReading{}
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[wo.ID] = cloneWO(wo)

	if wo.BreakdownReportID != nil {
		if bd, ok := r.breakdowns[*wo.BreakdownReportID]; ok && bd.Status == BreakdownOpen {
			bd.Status = BreakdownInProgress
			r.breakdowns[bd.ID] = bd
		}
	}
	return cloneWO(wo), nil
}

func (r *memoryRepository) UpdateWorkOrderETA(_ context.Context, woID string, entry WOETAHistory) (WorkOrder, WOETAHistory, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WorkOrder{}, WOETAHistory{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if wo.Status == domain.WOClosed || wo.Status == domain.WOCancelled {
		return WorkOrder{}, WOETAHistory{}, errConflict("INVALID_STATE_TRANSITION", "ETA tidak dapat diubah pada Work Order yang sudah CLOSED atau CANCELLED.", nil)
	}
	entry.PreviousETA = wo.PredictedCompletionAt
	wo.PredictedCompletionAt = ptrTime(entry.NewETA)
	wo.Version++
	wo.UpdatedAt = entry.UpdatedAt
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[woID] = cloneWO(wo)
	r.etaHistory[woID] = append(r.etaHistory[woID], entry)
	return cloneWO(wo), entry, nil
}

func (r *memoryRepository) UpdateWorkOrderExecution(_ context.Context, woID string, expectedVersion int, updated WorkOrder) (WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if wo.Version != expectedVersion {
		return WorkOrder{}, errConflict(
			"VERSION_CONFLICT",
			fmt.Sprintf("Konflik versi optimistic locking: versi dikirim %d, versi terkini %d. Muat ulang data WO sebelum menyimpan.", expectedVersion, wo.Version),
			map[string]string{
				"expected_version": fmt.Sprintf("%d", expectedVersion),
				"current_version":  fmt.Sprintf("%d", wo.Version),
			},
		)
	}
	updated.Version = wo.Version + 1
	updated.VerificationStatus = ComputeVerificationStatus(updated)
	r.workOrders[woID] = cloneWO(updated)
	return cloneWO(updated), nil
}

func (r *memoryRepository) CreateShiftLog(_ context.Context, log WOShiftLog) (WOShiftLog, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[log.WorkOrderID]
	if !ok {
		return WOShiftLog{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if wo.Status == domain.WOClosed || wo.Status == domain.WOCancelled {
		return WOShiftLog{}, errConflict("INVALID_STATE_TRANSITION", "Catatan serah-terima shift tidak dapat ditambahkan pada WO yang sudah CLOSED/CANCELLED.", nil)
	}
	r.shiftLogs[log.WorkOrderID] = append(r.shiftLogs[log.WorkOrderID], log)
	return log, nil
}

func (r *memoryRepository) ExternalTxExists(_ context.Context, externalTxNo string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, exists := r.externalTxIndex[strings.TrimSpace(externalTxNo)]
	return exists, nil
}

func (r *memoryRepository) RecordMaterialRequest(_ context.Context, woID string, tx WOMaterialTransaction, transitionToWaitingPart bool) (WOMaterialTransaction, WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WOMaterialTransaction{}, WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if wo.Status == domain.WOClosed || wo.Status == domain.WOCancelled || wo.Status == domain.WOPendingVerification {
		return WOMaterialTransaction{}, WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", fmt.Sprintf("Permintaan spare part tidak dapat dilakukan pada WO berstatus %s.", wo.Status), nil)
	}
	if tx.ExternalTxNo != "" {
		if _, exists := r.externalTxIndex[tx.ExternalTxNo]; exists {
			return WOMaterialTransaction{}, WorkOrder{}, errConflict("DUPLICATE_EXTERNAL_TX", fmt.Sprintf("Nomor transaksi eksternal %s sudah tercatat (URS 4.9b).", tx.ExternalTxNo), nil)
		}
		r.externalTxIndex[tx.ExternalTxNo] = tx.ID
	}
	if transitionToWaitingPart && wo.Status != domain.WOWaitingPart {
		if err := ValidateTransition(wo.Status, domain.WOWaitingPart); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, err
		}
		wo.Status = domain.WOWaitingPart
		wo.Version++
		wo.UpdatedAt = tx.TransactedAt
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[woID] = cloneWO(wo)
	r.materialTxs[woID] = append(r.materialTxs[woID], tx)
	return tx, cloneWO(wo), nil
}

func (r *memoryRepository) RecordMaterialReconcile(_ context.Context, woID string, tx WOMaterialTransaction, resumeInProgress bool) (WOMaterialTransaction, WorkOrder, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WOMaterialTransaction{}, WorkOrder{}, 0, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if wo.Status == domain.WOClosed || wo.Status == domain.WOCancelled {
		return WOMaterialTransaction{}, WorkOrder{}, 0, errConflict("INVALID_STATE_TRANSITION", fmt.Sprintf("Rekonsiliasi material tidak diperbolehkan pada WO berstatus %s.", wo.Status), nil)
	}
	if _, exists := r.externalTxIndex[tx.ExternalTxNo]; exists {
		return WOMaterialTransaction{}, WorkOrder{}, 0, errConflict(
			"DUPLICATE_EXTERNAL_TX",
			fmt.Sprintf("Transaksi eksternal %s sudah pernah direkonsiliasi; duplikasi biaya dicegah (URS 4.9b).", tx.ExternalTxNo),
			map[string]string{"external_tx_no": tx.ExternalTxNo},
		)
	}
	r.externalTxIndex[tx.ExternalTxNo] = tx.ID

	if sp, exists := r.spareParts[tx.SparePartID]; exists {
		switch tx.TxType {
		case MaterialTxIssue:
			sp.AvailableStock -= tx.Quantity
			if sp.AvailableStock < 0 {
				sp.AvailableStock = 0
			}
		case MaterialTxReturn:
			sp.AvailableStock += tx.Quantity
		}
		sp.UpdatedAt = tx.TransactedAt
		r.spareParts[sp.ID] = sp
	}

	if resumeInProgress && wo.Status == domain.WOWaitingPart {
		if err := ValidateTransition(wo.Status, domain.WOInProgress); err != nil {
			return WOMaterialTransaction{}, WorkOrder{}, 0, err
		}
		wo.Status = domain.WOInProgress
		wo.Version++
		wo.UpdatedAt = tx.TransactedAt
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[woID] = cloneWO(wo)
	r.materialTxs[woID] = append(r.materialTxs[woID], tx)
	return tx, cloneWO(wo), r.calcMaterialCostLocked(woID), nil
}

func (r *memoryRepository) SubmitWorkOrder(_ context.Context, woID string, submittedBy string, submittedAt time.Time, workResult *WorkResult) (WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err := ValidateTransition(wo.Status, domain.WOPendingVerification); err != nil {
		return WorkOrder{}, err
	}
	if wo.Status == domain.WOPendingVerification {
		return WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", "Work Order sudah berstatus PENDING_VERIFICATION.", nil)
	}
	wo.Status = domain.WOPendingVerification
	wo.SubmittedBy = ptrStr(submittedBy)
	wo.SubmittedAt = ptrTime(submittedAt)
	wo.VerifiedBy = nil
	wo.VerifiedAt = nil
	if workResult != nil {
		wr := *workResult
		wo.WorkResult = &wr
	}
	wo.Version++
	wo.UpdatedAt = submittedAt
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[woID] = cloneWO(wo)
	return cloneWO(wo), nil
}

func (r *memoryRepository) VerifyWorkOrder(_ context.Context, woID string, approve bool, verifiedBy string, verifiedAt time.Time, notes string) (WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if wo.Status != domain.WOPendingVerification {
		return WorkOrder{}, errConflict(
			"INVALID_STATE_TRANSITION",
			fmt.Sprintf("Verifikasi hanya dapat dilakukan pada WO berstatus PENDING_VERIFICATION (status saat ini: %s).", wo.Status),
			map[string]string{"current_status": string(wo.Status)},
		)
	}
	if approve {
		if wo.VerifiedAt != nil {
			return WorkOrder{}, errConflict("ALREADY_VERIFIED", "Work Order ini sudah diverifikasi dan siap ditutup.", nil)
		}
		wo.VerifiedBy = ptrStr(verifiedBy)
		wo.VerifiedAt = ptrTime(verifiedAt)
		wo.VerifierNotes = notes
	} else {
		if err := ValidateTransition(wo.Status, domain.WORework); err != nil {
			return WorkOrder{}, err
		}
		wo.Status = domain.WORework
		wo.VerifiedBy = ptrStr(verifiedBy)
		wo.VerifiedAt = nil
		wo.VerifierNotes = notes
	}
	wo.Version++
	wo.UpdatedAt = verifiedAt
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[woID] = cloneWO(wo)
	return cloneWO(wo), nil
}

func (r *memoryRepository) CloseWorkOrderAtomic(_ context.Context, woID string, _ string, closedAt time.Time, workResult *WorkResult) (WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order tidak ditemukan.")
	}
	if err := ValidateTransition(wo.Status, domain.WOClosed); err != nil {
		return WorkOrder{}, err
	}
	if wo.Status != domain.WOPendingVerification || wo.VerifiedAt == nil {
		return WorkOrder{}, errConflict(
			"WO_NOT_VERIFIED",
			"Work Order harus melewati verifikasi dan disetujui Supervisor terlebih dahulu sebelum ditutup (URS 4.11–4.12).",
			map[string]string{"current_status": string(wo.Status)},
		)
	}

	wo.Status = domain.WOClosed
	wo.ClosedAt = ptrTime(closedAt)
	if workResult != nil {
		wr := *workResult
		wo.WorkResult = &wr
	} else if wo.WorkResult == nil {
		wr := WorkResultCompleted
		wo.WorkResult = &wr
	}
	wo.Version++
	wo.UpdatedAt = closedAt
	wo.VerificationStatus = VerificationApproved
	r.workOrders[woID] = cloneWO(wo)

	// Atomic side effects (URS 4.12): update linked PM schedule, Breakdown report, and Asset status
	if wo.PMScheduleID != nil {
		if sched, exists := r.pmSchedules[*wo.PMScheduleID]; exists {
			sched.Status = PMCompleted
			r.pmSchedules[sched.ID] = sched
		}
	}
	if wo.BreakdownReportID != nil {
		if bd, exists := r.breakdowns[*wo.BreakdownReportID]; exists {
			bd.Status = BreakdownResolved
			r.breakdowns[bd.ID] = bd
		}
	}
	// Closing a WO alone does not confirm that the asset is ready for operation.

	return cloneWO(wo), nil
}

func (r *memoryRepository) ListPMPlans(_ context.Context, f PMPlanFilter) ([]PMPlan, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]PMPlan, 0, len(r.pmPlans))
	for _, p := range r.pmPlans {
		if f.AssetID != "" && !strings.EqualFold(p.AssetID, f.AssetID) && !strings.EqualFold(p.AssetCode, f.AssetID) {
			continue
		}
		if f.PlanYear > 0 && p.PlanYear != f.PlanYear {
			continue
		}
		if f.ScheduleBasis != "" && !strings.EqualFold(string(p.ScheduleBasis), f.ScheduleBasis) {
			continue
		}
		if f.IsActive != nil && p.IsActive != *f.IsActive {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *memoryRepository) CreatePMPlan(_ context.Context, plan PMPlan, initialSchedule *PMSchedule) (PMPlan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a, ok := r.assets[plan.AssetID]; ok {
		plan.AssetCode = a.AssetCode
		plan.AssetName = a.Name
	}
	if plan.ChecklistTemplate == nil {
		plan.ChecklistTemplate = []ChecklistItem{}
	}
	if plan.StandardMaterials == nil {
		plan.StandardMaterials = []StandardMaterial{}
	}
	r.pmPlans[plan.ID] = plan
	if initialSchedule != nil {
		s := *initialSchedule
		s.PMPlanTitle = plan.Title
		s.AssetCode = plan.AssetCode
		s.AssetName = plan.AssetName
		r.pmSchedules[s.ID] = s
	}
	return plan, nil
}

func (r *memoryRepository) ListPMSchedules(_ context.Context, f PMScheduleFilter) ([]PMSchedule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]PMSchedule, 0, len(r.pmSchedules))
	for _, s := range r.pmSchedules {
		if f.Status != "" && !strings.EqualFold(string(s.Status), f.Status) {
			continue
		}
		if f.AssetID != "" && !strings.EqualFold(s.AssetID, f.AssetID) && !strings.EqualFold(s.AssetCode, f.AssetID) {
			continue
		}
		if f.PMPlanID != "" && !strings.EqualFold(s.PMPlanID, f.PMPlanID) {
			continue
		}
		s.RescheduleHistory = append([]PMRescheduleHistory(nil), s.RescheduleHistory...)
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PlannedDate < out[j].PlannedDate })
	return out, nil
}

func (r *memoryRepository) GetPMSchedule(_ context.Context, id string) (*PMSchedule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.pmSchedules[id]
	if !ok {
		return nil, nil
	}
	cp := s
	cp.RescheduleHistory = append([]PMRescheduleHistory(nil), s.RescheduleHistory...)
	return &cp, nil
}

func (r *memoryRepository) ReschedulePMSchedule(_ context.Context, id string, newPlannedDate, reason, rescheduledBy string, rescheduledAt time.Time) (PMSchedule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.pmSchedules[id]
	if !ok {
		return PMSchedule{}, errNotFound("PM_SCHEDULE_NOT_FOUND", "Jadwal PM tidak ditemukan.")
	}
	if s.Status == PMCompleted || s.Status == PMInProgress || s.Status == PMSkipped {
		return PMSchedule{}, errConflict(
			"INVALID_PM_STATE",
			fmt.Sprintf("Jadwal PM berstatus %s tidak dapat dijadwalkan ulang.", s.Status),
			map[string]string{"current_status": string(s.Status)},
		)
	}
	s.RescheduleHistory = append(s.RescheduleHistory, PMRescheduleHistory{
		ID: newUUID(), OldPlannedDate: s.PlannedDate, NewPlannedDate: newPlannedDate,
		Reason: reason, RescheduledBy: rescheduledBy, RescheduledAt: rescheduledAt,
	})
	s.PlannedDate = newPlannedDate
	s.RescheduleReason = reason
	s.RescheduledBy = ptrStr(rescheduledBy)
	s.RescheduledAt = ptrTime(rescheduledAt)
	s.Status = PMRescheduled
	r.pmSchedules[id] = s
	s.RescheduleHistory = append([]PMRescheduleHistory(nil), s.RescheduleHistory...)
	return s, nil
}

func (r *memoryRepository) StartPMSchedule(_ context.Context, scheduleID string, wo WorkOrder) (PMSchedule, WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.pmSchedules[scheduleID]
	if !ok {
		return PMSchedule{}, WorkOrder{}, errNotFound("PM_SCHEDULE_NOT_FOUND", "Jadwal PM tidak ditemukan.")
	}
	if s.Status == PMCompleted || s.Status == PMInProgress || s.Status == PMSkipped {
		return PMSchedule{}, WorkOrder{}, errConflict(
			"INVALID_PM_STATE",
			fmt.Sprintf("Jadwal PM berstatus %s tidak dapat dimulai lagi.", s.Status),
			map[string]string{"current_status": string(s.Status)},
		)
	}
	if plan, hasPlan := r.pmPlans[s.PMPlanID]; hasPlan && len(wo.ChecklistResults) == 0 {
		wo.ChecklistResults = append([]ChecklistItem{}, plan.ChecklistTemplate...)
	}
	if a, hasAsset := r.assets[s.AssetID]; hasAsset {
		wo.AssetCode = a.AssetCode
		wo.AssetName = a.Name
		if wo.DivisionID == "" {
			wo.DivisionID = a.DivisionID
		}
		if wo.DivisionCode == "" {
			wo.DivisionCode = a.DivisionCode
		}
		a.Status = domain.AssetUnderMaintenance
		r.assets[a.ID] = a
	}
	if wo.ChecklistResults == nil {
		wo.ChecklistResults = []ChecklistItem{}
	}
	if wo.InspectionReadings == nil {
		wo.InspectionReadings = []EvaluatedReading{}
	}
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[wo.ID] = cloneWO(wo)

	s.Status = PMInProgress
	s.WorkOrderID = ptrStr(wo.ID)
	s.WONumber = wo.WONumber
	r.pmSchedules[scheduleID] = s
	return s, cloneWO(wo), nil
}

func (r *memoryRepository) ListInspectionTemplates(_ context.Context, f InspectionTemplateFilter) ([]InspectionTemplate, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]InspectionTemplate, 0, len(r.inspectionTemplates))
	for _, t := range r.inspectionTemplates {
		if f.AssetID != "" {
			if t.AssetID == nil || !strings.EqualFold(*t.AssetID, f.AssetID) {
				continue
			}
		}
		if f.AssetType != "" && !strings.EqualFold(t.AssetType, f.AssetType) {
			continue
		}
		if f.Frequency != "" && !strings.EqualFold(string(t.Frequency), f.Frequency) {
			continue
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *memoryRepository) GetInspectionTemplate(_ context.Context, id string) (*InspectionTemplate, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.inspectionTemplates[id]
	if !ok {
		return nil, nil
	}
	cp := t
	cp.Parameters = append([]InspectionParameterSpec{}, t.Parameters...)
	return &cp, nil
}

func (r *memoryRepository) CreateInspectionTemplate(_ context.Context, tpl InspectionTemplate) (InspectionTemplate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inspectionTemplates[tpl.ID] = tpl
	return tpl, nil
}

func (r *memoryRepository) ListInspections(_ context.Context, status, assetID string) ([]InspectionSummary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]InspectionSummary, 0)
	for _, wo := range r.workOrders {
		if wo.WOType != WOTypeInspection {
			continue
		}
		if status != "" && !strings.EqualFold(string(wo.Status), status) {
			continue
		}
		if assetID != "" && !strings.EqualFold(wo.AssetID, assetID) && !strings.EqualFold(wo.AssetCode, assetID) {
			continue
		}
		overall := SeverityNormal
		for _, rd := range wo.InspectionReadings {
			if rd.Status == SeverityCritical {
				overall = SeverityCritical
				break
			}
			if rd.Status == SeverityWarning {
				overall = SeverityWarning
			}
		}
		inspType := ""
		if wo.InspectionTemplateID != nil {
			if tpl, ok := r.inspectionTemplates[*wo.InspectionTemplateID]; ok {
				inspType = tpl.InspectionType
			}
		}
		out = append(out, InspectionSummary{
			WorkOrderID:          wo.ID,
			WONumber:             wo.WONumber,
			AssetID:              wo.AssetID,
			AssetCode:            wo.AssetCode,
			AssetName:            wo.AssetName,
			InspectionTemplateID: wo.InspectionTemplateID,
			InspectionType:       inspType,
			Status:               wo.Status,
			OverallStatus:        overall,
			OverallStatusLabel:   SeverityLabel(overall),
			HasCriticalFindings:  overall == SeverityCritical,
			Readings:             append([]EvaluatedReading{}, wo.InspectionReadings...),
			UpdatedAt:            wo.UpdatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (r *memoryRepository) SaveInspectionReadings(_ context.Context, woID string, templateID string, readings []EvaluatedReading, updatedAt time.Time) (WorkOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wo, ok := r.workOrders[woID]
	if !ok {
		return WorkOrder{}, errNotFound("WORK_ORDER_NOT_FOUND", "Work Order inspeksi tidak ditemukan.")
	}
	if wo.Status == domain.WOClosed || wo.Status == domain.WOCancelled {
		return WorkOrder{}, errConflict("INVALID_STATE_TRANSITION", "Hasil pembacaan inspeksi tidak dapat dicatat pada WO yang sudah CLOSED/CANCELLED.", nil)
	}
	if templateID != "" {
		wo.InspectionTemplateID = ptrStr(templateID)
	}
	wo.InspectionReadings = append([]EvaluatedReading{}, readings...)
	if wo.Status == domain.WOOpen {
		wo.Status = domain.WOInProgress
		if wo.WorkStartedAt == nil {
			wo.WorkStartedAt = ptrTime(updatedAt)
		}
	}
	wo.Version++
	wo.UpdatedAt = updatedAt
	wo.VerificationStatus = ComputeVerificationStatus(wo)
	r.workOrders[woID] = cloneWO(wo)
	return cloneWO(wo), nil
}

func cloneWO(wo WorkOrder) WorkOrder {
	cp := wo
	if wo.ChecklistResults != nil {
		cp.ChecklistResults = append([]ChecklistItem{}, wo.ChecklistResults...)
	} else {
		cp.ChecklistResults = []ChecklistItem{}
	}
	if wo.InspectionReadings != nil {
		cp.InspectionReadings = append([]EvaluatedReading{}, wo.InspectionReadings...)
	} else {
		cp.InspectionReadings = []EvaluatedReading{}
	}
	return cp
}
