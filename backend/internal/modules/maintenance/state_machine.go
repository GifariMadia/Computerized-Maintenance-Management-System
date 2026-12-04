package maintenance

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

// allowedTransitions defines the strict Work Order state machine (URS 4.2, 4.8, 4.10–4.12).
var allowedTransitions = map[domain.WorkOrderStatus]map[domain.WorkOrderStatus]bool{
	domain.WOOpen: {
		domain.WOInProgress:  true,
		domain.WOWaitingPart: true,
		domain.WOCancelled:   true,
	},
	domain.WOInProgress: {
		domain.WOWaitingPart:         true,
		domain.WOPendingVerification: true,
		domain.WOCancelled:           true,
	},
	domain.WOWaitingPart: {
		domain.WOInProgress: true,
		domain.WOCancelled:  true,
	},
	domain.WOPendingVerification: {
		domain.WORework: true,
		domain.WOClosed: true,
	},
	domain.WORework: {
		domain.WOInProgress:          true,
		domain.WOWaitingPart:         true,
		domain.WOPendingVerification: true,
		domain.WOCancelled:           true,
	},
	domain.WOClosed:    {},
	domain.WOCancelled: {},
}

// CanTransition returns true if moving from current to target is permitted by the WO state machine.
func CanTransition(current, target domain.WorkOrderStatus) bool {
	if current == target {
		return true
	}
	targets, ok := allowedTransitions[current]
	if !ok {
		return false
	}
	return targets[target]
}

// ValidateTransition returns a 409 CONFLICT DomainError if transitioning from current to target is invalid.
func ValidateTransition(current, target domain.WorkOrderStatus) error {
	if current == target {
		return nil
	}
	if !CanTransition(current, target) {
		return errConflict(
			"INVALID_STATE_TRANSITION",
			fmt.Sprintf("Transisi status Work Order dari %s ke %s tidak diperbolehkan (URS 4.10–4.12).", current, target),
			map[string]string{
				"current_status": string(current),
				"target_status":  string(target),
			},
		)
	}
	return nil
}

// ComputeVerificationStatus derives the verification_status indicator from WO fields.
func ComputeVerificationStatus(wo WorkOrder) VerificationStatus {
	switch wo.Status {
	case domain.WOClosed:
		return VerificationApproved
	case domain.WORework:
		return VerificationRework
	case domain.WOPendingVerification:
		if wo.VerifiedAt != nil {
			return VerificationApproved
		}
		return VerificationPending
	default:
		return VerificationNotSubmitted
	}
}

func isValidOperatingCondition(v OperatingCondition) bool {
	switch v {
	case OperatingStopped, OperatingLimitedOperation, OperatingStillRunning:
		return true
	default:
		return false
	}
}

func isValidPriority(v domain.Priority) bool {
	switch v {
	case domain.PriorityEmergency, domain.PriorityHigh, domain.PriorityMedium, domain.PriorityLow:
		return true
	default:
		return false
	}
}

func isValidWOType(v WorkOrderType) bool {
	switch v {
	case WOTypeBreakdown, WOTypePreventive, WOTypeInspection, WOTypeCorrective:
		return true
	default:
		return false
	}
}

func isValidWOStatus(v domain.WorkOrderStatus) bool {
	switch v {
	case domain.WOOpen, domain.WOInProgress, domain.WOWaitingPart,
		domain.WOPendingVerification, domain.WORework, domain.WOClosed, domain.WOCancelled:
		return true
	default:
		return false
	}
}

func isValidWorkResult(v WorkResult) bool {
	switch v {
	case WorkResultCompleted, WorkResultPartiallyCompleted, WorkResultNeedsFollowUp:
		return true
	default:
		return false
	}
}

func isValidDowntimeType(v DowntimeType) bool {
	switch v {
	case DowntimePlanned, DowntimeUnplanned:
		return true
	default:
		return false
	}
}

func isValidPMBasis(v PMScheduleBasis) bool {
	return v == PMBasisCalendar || v == PMBasisOperatingHours
}

func isValidPMUnit(v PMIntervalUnit) bool {
	switch v {
	case PMUnitDays, PMUnitWeeks, PMUnitMonths, PMUnitHours:
		return true
	default:
		return false
	}
}

func isValidInspectionFrequency(v InspectionFrequency) bool {
	switch v {
	case FreqDaily, FreqWeekly, FreqMonthly, FreqQuarterly, FreqCustom:
		return true
	default:
		return false
	}
}

// SeverityLabel returns the Bahasa Indonesia label required by URS 4.7 (Normal/Peringatan/Kritis).
func SeverityLabel(s ReadingSeverity) string {
	switch s {
	case SeverityCritical:
		return "KRITIS"
	case SeverityWarning:
		return "PERINGATAN"
	default:
		return "NORMAL"
	}
}

// EvaluateReading classifies a numeric field inspection measurement against parameter thresholds
// into NORMAL, WARNING (PERINGATAN), or CRITICAL (KRITIS) per URS 4.7.
//
// It supports both:
//   - Upper/lower band definitions (e.g., normal [0, 2.8], warning [2.8, 7.1], critical_min 7.1)
//   - Two-sided symmetric/asymmetric envelopes (e.g., normal [18, 25], warning [15, 30], critical [12, 35])
func EvaluateReading(value float64, spec InspectionParameterSpec) ReadingSeverity {
	hasNormalMin := spec.NormalMin != nil
	hasNormalMax := spec.NormalMax != nil

	if hasNormalMin || hasNormalMax {
		aboveMin := !hasNormalMin || value >= *spec.NormalMin
		belowMax := !hasNormalMax || value <= *spec.NormalMax
		if aboveMin && belowMax {
			return SeverityNormal
		}

		// High-side excursion
		if hasNormalMax && value > *spec.NormalMax {
			// Band style: critical_min starts at or above normal_max (e.g., vibration >= 7.1 mm/s)
			if spec.CriticalMin != nil && *spec.CriticalMin >= *spec.NormalMax && value >= *spec.CriticalMin {
				return SeverityCritical
			}
			// Envelope style: critical_max is outer upper bound (e.g., temp >= 35 C)
			if spec.CriticalMax != nil && *spec.CriticalMax >= *spec.NormalMax && value >= *spec.CriticalMax {
				return SeverityCritical
			}
			// Exceeded upper warning limit -> critical
			if spec.WarningMax != nil && value > *spec.WarningMax {
				return SeverityCritical
			}
			return SeverityWarning
		}

		// Low-side excursion
		if hasNormalMin && value < *spec.NormalMin {
			// Band style: critical_max sits at or below normal_min
			if spec.CriticalMax != nil && *spec.CriticalMax <= *spec.NormalMin && value <= *spec.CriticalMax {
				return SeverityCritical
			}
			// Envelope style: critical_min is outer lower bound (e.g., temp <= 12 C)
			if spec.CriticalMin != nil && *spec.CriticalMin <= *spec.NormalMin && value <= *spec.CriticalMin {
				return SeverityCritical
			}
			// Below lower warning limit -> critical
			if spec.WarningMin != nil && value < *spec.WarningMin {
				return SeverityCritical
			}
			return SeverityWarning
		}
	}

	// Fallback when no normal band is specified.
	if (spec.CriticalMin != nil && value <= *spec.CriticalMin) ||
		(spec.CriticalMax != nil && value >= *spec.CriticalMax) {
		return SeverityCritical
	}
	if (spec.WarningMin != nil && value <= *spec.WarningMin) ||
		(spec.WarningMax != nil && value >= *spec.WarningMax) {
		return SeverityWarning
	}
	return SeverityNormal
}

// EvaluateReadingsBatch evaluates a slice of field inspection measurements against template parameters.
func EvaluateReadingsBatch(inputs []ReadingInput, params []InspectionParameterSpec, recordedAt time.Time) ([]EvaluatedReading, ReadingCounts, ReadingSeverity, error) {
	specByName := make(map[string]InspectionParameterSpec, len(params))
	for _, p := range params {
		specByName[strings.ToLower(strings.TrimSpace(p.ParamName))] = p
	}

	results := make([]EvaluatedReading, 0, len(inputs))
	counts := ReadingCounts{}
	overall := SeverityNormal

	for _, in := range inputs {
		key := strings.ToLower(strings.TrimSpace(in.ParamName))
		spec, ok := specByName[key]
		if !ok {
			return nil, ReadingCounts{}, "", errValidation("Nama parameter tidak terdaftar di template inspeksi.", map[string]string{"readings": strings.TrimSpace(in.ParamName)})
		}
		unit := strings.TrimSpace(spec.Unit)
		if submittedUnit := strings.TrimSpace(in.Unit); submittedUnit != "" && submittedUnit != unit {
			return nil, ReadingCounts{}, "", errValidation("Satuan pengukuran tidak sesuai dengan template inspeksi.", map[string]string{"readings": strings.TrimSpace(in.ParamName)})
		}
		if in.Value == nil || math.IsNaN(*in.Value) || math.IsInf(*in.Value, 0) {
			return nil, ReadingCounts{}, "", errValidation("Nilai pengukuran wajib berupa angka valid.", map[string]string{"readings": strings.TrimSpace(in.ParamName)})
		}
		value := *in.Value
		severity := EvaluateReading(value, spec)

		switch severity {
		case SeverityCritical:
			counts.Critical++
			overall = SeverityCritical
		case SeverityWarning:
			counts.Warning++
			if overall != SeverityCritical {
				overall = SeverityWarning
			}
		default:
			counts.Normal++
		}

		eval := EvaluatedReading{
			ParamName:        strings.TrimSpace(in.ParamName),
			Value:            value,
			Unit:             unit,
			Status:           severity,
			StatusLabel:      SeverityLabel(severity),
			RequiresFollowUp: severity != SeverityNormal,
			Notes:            strings.TrimSpace(in.Notes),
			RecordedAt:       recordedAt,
		}
		eval.NormalMin = spec.NormalMin
		eval.NormalMax = spec.NormalMax
		eval.WarningMin = spec.WarningMin
		eval.WarningMax = spec.WarningMax
		eval.CriticalMin = spec.CriticalMin
		eval.CriticalMax = spec.CriticalMax
		results = append(results, eval)
	}

	return results, counts, overall, nil
}
