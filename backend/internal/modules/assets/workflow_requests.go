package assets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type workflowProposal struct {
	BaseVersion     int                        `json:"base_version"`
	Fields          map[string]json.RawMessage `json:"fields"`
	ManagerApproval bool                       `json:"manager_approval,omitempty"`
	AppliedAt       *time.Time                 `json:"applied_at,omitempty"`
}

type workflowRequest struct {
	ID            string                     `json:"id"`
	AssetID       string                     `json:"asset_id"`
	Type          string                     `json:"request_type"`
	Fields        map[string]json.RawMessage `json:"proposed_changes"`
	EffectiveDate *string                    `json:"effective_date"`
	Reason        string                     `json:"reason"`
	Status        string                     `json:"status"`
	RequestedBy   string                     `json:"requested_by"`
	RequestedAt   time.Time                  `json:"requested_at"`
	ReviewedBy    *string                    `json:"reviewed_by"`
	ReviewedAt    *time.Time                 `json:"reviewed_at"`
	ReviewNotes   *string                    `json:"review_notes"`
	AppliedAt     *time.Time                 `json:"applied_at"`
	Proposal      workflowProposal           `json:"-"`
}

const workflowRequestColumns = "id, asset_id, request_type, proposed_changes, to_char(effective_date, 'YYYY-MM-DD'), reason, status, requested_by, requested_at, reviewed_by, reviewed_at, review_notes"

func scanWorkflowRequest(row interface{ Scan(...any) error }) (workflowRequest, error) {
	var request workflowRequest
	var proposed json.RawMessage
	if err := row.Scan(&request.ID, &request.AssetID, &request.Type, &proposed, &request.EffectiveDate, &request.Reason, &request.Status, &request.RequestedBy, &request.RequestedAt, &request.ReviewedBy, &request.ReviewedAt, &request.ReviewNotes); err != nil {
		return request, err
	}
	if err := json.Unmarshal(proposed, &request.Proposal); err != nil || request.Proposal.BaseVersion == 0 {
		// Older proposals can still appear in the review history.
		request.Proposal = workflowProposal{}
		_ = json.Unmarshal(proposed, &request.Fields)
		return request, nil
	}
	request.Fields, request.AppliedAt = request.Proposal.Fields, request.Proposal.AppliedAt
	return request, nil
}

func (request workflowRequest) result(asset workflowAsset) workflowResult {
	return workflowResult{
		ID: asset.ID, Version: asset.Version, Status: asset.Status,
		RequestID: request.ID, RequestStatus: request.Status, AppliedAt: request.AppliedAt,
	}
}

func createWorkflowRequest(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor, proposal workflowProposal, requestType, status string, effectiveDate *string, reason string) (workflowRequest, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM asset_change_requests
			WHERE asset_id = $1 AND request_type = $2 AND proposed_changes->>'base_version' = $3
				AND (status = 'PENDING' OR (status = 'APPROVED' AND proposed_changes->>'applied_at' IS NULL)))`,
		asset.ID, requestType, fmt.Sprint(proposal.BaseVersion)).Scan(&exists)
	if err != nil {
		return workflowRequest{}, err
	}
	if exists {
		return workflowRequest{}, workflowFailure(http.StatusConflict, "ASSET_CHANGE_PENDING", "Sudah ada permintaan serupa untuk versi aset ini.")
	}
	data, err := json.Marshal(proposal)
	if err != nil {
		return workflowRequest{}, err
	}
	request, err := scanWorkflowRequest(tx.QueryRowContext(ctx, `
		INSERT INTO asset_change_requests (asset_id, request_type, proposed_changes, effective_date, reason, status, requested_by)
		VALUES ($1,$2,$3::jsonb,$4,$5,$6,$7) RETURNING `+workflowRequestColumns,
		asset.ID, requestType, data, effectiveDate, reason, status, actor.ID))
	if err != nil {
		return request, err
	}
	after, err := json.Marshal(request)
	if err != nil {
		return request, err
	}
	return request, workflowAudit(ctx, tx, actor, "CREATE", "ASSET_CHANGE_REQUEST", request.ID, asset.Code, reason, nil, after)
}

func (h *Handler) ListAssetChangeRequests(w http.ResponseWriter, r *http.Request) {
	h.withAssetWorkflow(w, r, "read", func(ctx context.Context, tx *sql.Tx, asset workflowAsset, _ workflowActor) (int, any, error) {
		rows, err := tx.QueryContext(ctx, "SELECT "+workflowRequestColumns+" FROM asset_change_requests WHERE asset_id = $1 ORDER BY requested_at DESC, id DESC", asset.ID)
		if err != nil {
			return 0, nil, err
		}
		defer rows.Close()
		requests := make([]workflowRequest, 0)
		for rows.Next() {
			request, err := scanWorkflowRequest(rows)
			if err != nil {
				return 0, nil, err
			}
			requests = append(requests, request)
		}
		return http.StatusOK, map[string]any{"items": requests}, rows.Err()
	})
}

func (h *Handler) RequestDeactivation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Version       int    `json:"version"`
		Reason        string `json:"reason"`
		EffectiveDate string `json:"effective_date"`
	}
	if err := workflowDecode(w, r, &input); err != nil {
		workflowResponseError(w, err)
		return
	}
	reason, err := normalizeWorkflowText(input.Reason, "reason", workflowTextLimit{2000, false})
	input.Reason = reason
	if err != nil {
		workflowResponseError(w, err)
		return
	}
	if !workflowDate(input.EffectiveDate) {
		workflowResponseError(w, workflowFieldError("effective_date", "Gunakan format tanggal YYYY-MM-DD."))
		return
	}
	h.withAssetWorkflow(w, r, "write", func(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor) (int, any, error) {
		if err := workflowCheckVersion(asset, input.Version); err != nil {
			return 0, nil, err
		}
		if err := checkWorkflowDeactivationBlockers(ctx, tx, asset.ID); err != nil {
			return 0, nil, err
		}
		proposal := workflowProposal{
			BaseVersion:     asset.Version,
			Fields:          map[string]json.RawMessage{"status": json.RawMessage(`"DEACTIVATED"`)},
			ManagerApproval: asset.Criticality == "CRITICAL",
		}
		requestStatus := "PENDING"
		httpStatus := http.StatusAccepted
		result := workflowResult{ID: asset.ID, Version: asset.Version, Status: asset.Status}
		if !proposal.ManagerApproval && actor.Role != "TECHNICIAN" {
			requestStatus = "APPROVED"
			if input.EffectiveDate <= workflowToday() {
				applied, err := applyWorkflowAsset(ctx, tx, asset, actor, proposal.Fields, input.Reason, true)
				if err != nil {
					return 0, nil, err
				}
				result, httpStatus = applied, http.StatusOK
				now := time.Now().UTC()
				proposal.AppliedAt = &now
			}
		}
		request, err := createWorkflowRequest(ctx, tx, asset, actor, proposal, "DEACTIVATION", requestStatus, &input.EffectiveDate, input.Reason)
		result.RequestID, result.RequestStatus, result.AppliedAt = request.ID, request.Status, request.AppliedAt
		return httpStatus, result, err
	})
}

func workflowToday() string {
	return time.Now().In(time.FixedZone("WIB", 7*60*60)).Format(time.DateOnly)
}

func checkWorkflowDeactivationBlockers(ctx context.Context, tx *sql.Tx, id string) error {
	var workOrders, plans, schedules int
	err := tx.QueryRowContext(ctx, `
		SELECT
		 (SELECT COUNT(*) FROM work_orders WHERE asset_id = $1 AND status NOT IN ('CLOSED', 'CANCELLED')),
		 (SELECT COUNT(*) FROM pm_plans WHERE asset_id = $1 AND is_active),
		 (SELECT COUNT(*) FROM pm_schedules WHERE asset_id = $1 AND status IN ('SCHEDULED', 'IN_PROGRESS', 'RESCHEDULED'))`,
		id).Scan(&workOrders, &plans, &schedules)
	if err != nil || workOrders+plans+schedules == 0 {
		return err
	}
	return workflowFailure(http.StatusConflict, "ASSET_HAS_ACTIVE_MAINTENANCE",
		fmt.Sprintf("Selesaikan atau alihkan pekerjaan aktif terlebih dahulu. Ada %d WO terbuka, %d rencana PM aktif, dan %d jadwal PM aktif.", workOrders, plans, schedules))
}

func (h *Handler) ReviewAssetChange(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Decision string `json:"decision"`
		Notes    string `json:"notes"`
	}
	if err := workflowDecode(w, r, &input); err != nil {
		workflowResponseError(w, err)
		return
	}
	switch input.Decision {
	case "APPROVED", "REJECTED", "APPLIED":
	default:
		workflowResponseError(w, workflowFieldError("decision", "Pilih keputusan yang valid."))
		return
	}
	notes, err := normalizeWorkflowText(input.Notes, "notes", workflowTextLimit{2000, true})
	input.Notes = notes
	if err != nil {
		workflowResponseError(w, err)
		return
	}
	requestID := r.PathValue("requestId")
	if !workflowID(requestID) {
		workflowResponseError(w, workflowRequestNotFound())
		return
	}
	h.withAssetWorkflow(w, r, "review", func(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor) (int, any, error) {
		request, err := scanWorkflowRequest(tx.QueryRowContext(ctx, "SELECT "+workflowRequestColumns+" FROM asset_change_requests WHERE id = $1 AND asset_id = $2 FOR UPDATE", requestID, asset.ID))
		if errors.Is(err, sql.ErrNoRows) {
			err = workflowRequestNotFound()
		}
		if err != nil {
			return 0, nil, err
		}
		if request.RequestedBy == actor.ID ||
			(request.Type == "DEACTIVATION" && (request.Proposal.ManagerApproval || asset.Criticality == "CRITICAL") && actor.Role != "MANAGER") {
			return 0, nil, workflowForbidden()
		}
		result, err := reviewWorkflowRequest(ctx, tx, asset, actor, request, input.Decision, input.Notes)
		return http.StatusOK, result, err
	})
}

func workflowRequestNotFound() error {
	return workflowFailure(http.StatusNotFound, "ASSET_CHANGE_REQUEST_NOT_FOUND", "Permintaan perubahan aset tidak ditemukan.")
}

func reviewWorkflowRequest(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor, request workflowRequest, decision, notes string) (workflowResult, error) {
	result := request.result(asset)
	deactivation := request.Type == "DEACTIVATION"
	scheduled := deactivation && request.Status == "APPROVED" && request.AppliedAt == nil
	if (decision == "APPLIED" && !scheduled) ||
		(decision != "APPLIED" && request.Status != "PENDING" && !(decision == "REJECTED" && scheduled)) {
		return result, workflowFailure(http.StatusConflict, "ASSET_CHANGE_REQUEST_REVIEWED", "Permintaan sudah diproses.")
	}
	before, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	if decision != "REJECTED" {
		if request.Proposal.BaseVersion != asset.Version {
			return result, workflowStale()
		}
		if err := workflowCheckVersion(asset, request.Proposal.BaseVersion); err != nil {
			return result, err
		}
		apply := true
		if deactivation {
			if request.EffectiveDate == nil || !workflowDate(*request.EffectiveDate) {
				return result, workflowFieldError("effective_date", "Permintaan tidak memiliki tanggal efektif yang valid.")
			}
			if err := checkWorkflowDeactivationBlockers(ctx, tx, asset.ID); err != nil {
				return result, err
			}
			apply = *request.EffectiveDate <= workflowToday()
			if !apply && decision == "APPLIED" {
				return result, workflowFailure(http.StatusConflict, "DEACTIVATION_NOT_DUE", "Tanggal efektif penonaktifan belum tiba.")
			}
		} else {
			if err := checkWorkflowApprovalScope(ctx, tx, asset, actor, request.Fields); err != nil {
				return result, err
			}
		}
		if apply {
			result, err = applyWorkflowAsset(ctx, tx, asset, actor, request.Fields, request.Reason, deactivation)
			if err != nil {
				return result, err
			}
			now := time.Now().UTC()
			request.Proposal.AppliedAt = &now
		}
	}
	proposed, err := json.Marshal(request.Proposal)
	if err != nil {
		return result, err
	}
	var auditAction string
	if decision == "APPLIED" {
		auditAction = "UPDATE"
		request, err = scanWorkflowRequest(tx.QueryRowContext(ctx,
			"UPDATE asset_change_requests SET proposed_changes = $2::jsonb WHERE id = $1 RETURNING "+workflowRequestColumns,
			request.ID, proposed))
	} else {
		auditAction = "APPROVE"
		if decision == "REJECTED" {
			auditAction = "REJECT"
			if scheduled {
				auditAction = "CANCEL"
			}
		}
		request, err = scanWorkflowRequest(tx.QueryRowContext(ctx, `
			UPDATE asset_change_requests SET status = $2::text, reviewed_by = $3, reviewed_at = NOW(), review_notes = NULLIF($4, ''),
				proposed_changes = CASE WHEN $2 = 'REJECTED' THEN proposed_changes ELSE $5::jsonb END
			WHERE id = $1 RETURNING `+workflowRequestColumns,
			request.ID, decision, actor.ID, notes, proposed))
	}
	if err != nil {
		return result, err
	}
	after, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	if notes == "" {
		notes = request.Reason
	}
	if err := workflowAudit(ctx, tx, actor, auditAction, "ASSET_CHANGE_REQUEST", request.ID, asset.Code, notes, before, after); err != nil {
		return result, err
	}
	result.RequestID, result.RequestStatus, result.AppliedAt = request.ID, request.Status, request.AppliedAt
	return result, nil
}

func checkWorkflowApprovalScope(ctx context.Context, tx *sql.Tx, asset workflowAsset, actor workflowActor, fields map[string]json.RawMessage) error {
	division, area := asset.DivisionID, asset.AreaID
	if fields["division_id"] != nil {
		if err := json.Unmarshal(fields["division_id"], &division); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM divisions WHERE id = $1 AND is_active)", division).Scan(&active); err != nil {
			return err
		}
		if !active {
			return workflowFieldError("division_code", "Divisi tujuan sudah tidak aktif.")
		}
	}
	if fields["area_id"] != nil {
		if err := json.Unmarshal(fields["area_id"], &area); err != nil {
			return err
		}
		if area != nil {
			var active bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM plants_areas WHERE id = $1 AND is_active)", area).Scan(&active); err != nil {
				return err
			}
			if !active {
				return workflowFieldError("area_id", "Area tujuan sudah tidak aktif.")
			}
		}
	}
	return requireWorkflowScope(ctx, tx, actor, division, area, true)
}
