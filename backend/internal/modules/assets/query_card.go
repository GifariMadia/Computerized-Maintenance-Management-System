package assets

import (
	"net/http"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

const assetMachineCardSQL = `
	WITH asset_data AS (
		SELECT ` + assetQueryDetailFields + assetQueryTables + `
		WHERE a.id = $1::uuid AND ($2::text[] IS NULL OR d.code = ANY($2))
	), verified_work AS (
		SELECT wo.id, wo.wo_number, wo.wo_type, wo.status, wo.work_result,
			COALESCE(wo.occurred_at, breakdown.occurred_at, wo.work_started_at, wo.created_at) AS occurred_at,
			wo.closed_at, wo.verified_at, technician.full_name AS technician,
			COALESCE(
				NULLIF(breakdown.symptom, ''), NULLIF(wo.diagnosis, ''),
				pm_plan.title, template.inspection_type, NULLIF(wo.action_taken, ''), wo.wo_number
			) AS summary,
			wo.diagnosis, wo.failure_category, wo.root_cause, wo.action_taken,
			wo.active_repair_minutes, wo.waiting_minutes, wo.downtime_type,
			COALESCE(
				breakdown.downtime_started_at,
				CASE WHEN wo.downtime_type IS NOT NULL THEN wo.occurred_at END
			) AS downtime_started_at,
			wo.asset_ready_at, breakdown.report_no AS breakdown_report_no, schedule.planned_date,
			template.inspection_type, COALESCE(wo.checklist_results, '[]'::jsonb) AS checklist_results,
			COALESCE(wo.inspection_readings, '[]'::jsonb) AS inspection_readings
		FROM work_orders wo
		JOIN asset_data ON asset_data.id = wo.asset_id
		LEFT JOIN users technician ON technician.id = wo.assigned_to
		LEFT JOIN breakdown_reports breakdown ON breakdown.id = wo.breakdown_report_id AND breakdown.asset_id = wo.asset_id
		LEFT JOIN pm_schedules schedule ON schedule.id = wo.pm_schedule_id AND schedule.asset_id = wo.asset_id
		LEFT JOIN pm_plans pm_plan ON pm_plan.id = schedule.pm_plan_id AND pm_plan.asset_id = wo.asset_id
		LEFT JOIN inspection_templates template ON template.id = wo.inspection_template_id
			AND (template.asset_id IS NULL OR template.asset_id = wo.asset_id)
		WHERE wo.status = 'CLOSED' AND wo.verified_by IS NOT NULL
			AND wo.verified_at IS NOT NULL AND wo.closed_at IS NOT NULL
	), history_page AS (
		SELECT verified_work.*,
			CASE WHEN asset_ready_at > downtime_started_at
				THEN round(extract(epoch FROM asset_ready_at - downtime_started_at) / 60, 2)
			END AS downtime_minutes
		FROM verified_work
		ORDER BY occurred_at DESC, id
		LIMIT $4::integer OFFSET $5::bigint
	), merged_downtime AS (
		SELECT range_agg(tstzrange(downtime_started_at, asset_ready_at, '[)')) AS downtime_periods
		FROM verified_work
		WHERE asset_ready_at > downtime_started_at
	), position_rows AS (
		SELECT pos.id, pos.position_code, pos.position_name, pos.part_code, pos.interval_basis,
			pos.replacement_interval, pos.last_replaced_at, pos.last_replaced_op_hours,
			pos.next_target_date, pos.next_target_op_hours
		FROM asset_component_positions pos
		JOIN asset_data ON asset_data.id = pos.asset_id
	), replacement_rows AS (
		SELECT min(tx.id::text) AS id, position_rows.id AS position_id, position_rows.position_code,
			item.part_code, item.description AS part_description, verified_work.wo_number,
			sum(CASE WHEN tx.tx_type = 'ISSUE' THEN tx.quantity ELSE -tx.quantity END) AS quantity,
			max(tx.transacted_at) AS transacted_at
		FROM wo_material_transactions tx
		JOIN asset_data ON asset_data.id = tx.asset_id
		JOIN verified_work ON verified_work.id = tx.work_order_id
		JOIN position_rows ON position_rows.id = tx.component_position_id
		JOIN spare_parts item ON item.id = tx.spare_part_id
		WHERE tx.reconciled AND tx.tx_type IN ('ISSUE', 'RETURN')
		GROUP BY position_rows.id, position_rows.position_code, item.part_code, item.description, verified_work.wo_number
		HAVING sum(CASE WHEN tx.tx_type = 'ISSUE' THEN tx.quantity ELSE -tx.quantity END) > 0
	)
	SELECT jsonb_build_object(
		'asset', to_jsonb(asset_data),
		'history', COALESCE((SELECT jsonb_agg(to_jsonb(history_page) ORDER BY occurred_at DESC, id) FROM history_page), '[]'::jsonb),
		'history_total', (SELECT count(*) FROM verified_work),
		'page', $3::integer,
		'page_size', $4::integer,
		'components', COALESCE((SELECT jsonb_agg(to_jsonb(position_rows) ORDER BY position_code) FROM position_rows), '[]'::jsonb),
		'replacements', COALESCE((SELECT jsonb_agg(to_jsonb(replacement_rows) ORDER BY transacted_at DESC, id) FROM replacement_rows), '[]'::jsonb),
		'summary', (
			SELECT jsonb_build_object(
				'breakdown_count', count(*) FILTER (WHERE wo_type = 'BREAKDOWN'),
				'preventive_count', count(*) FILTER (WHERE wo_type = 'PREVENTIVE'),
				'inspection_count', count(*) FILTER (WHERE wo_type = 'INSPECTION'),
				'corrective_count', count(*) FILTER (WHERE wo_type = 'CORRECTIVE'),
				'downtime_minutes', COALESCE((
					SELECT round(sum(extract(epoch FROM upper(interval_value) - lower(interval_value))) / 60, 2)
					FROM merged_downtime
					CROSS JOIN LATERAL unnest(downtime_periods) AS intervals(interval_value)
				), 0),
				'mttr_minutes', round(avg(active_repair_minutes) FILTER (WHERE wo_type = 'BREAKDOWN' AND active_repair_minutes > 0), 2),
				'mtbf_hours', NULL
			)
			FROM verified_work
		)
	)
	FROM asset_data
`

func (h *Handler) QueryMachineCard(w http.ResponseWriter, r *http.Request) {
	if !h.assetQueryAvailable(w) {
		return
	}
	id := r.PathValue("id")
	if !assetQueryValidUUID(id) {
		response.Fail(w, http.StatusBadRequest, "INVALID_ASSET_ID", "Asset ID tidak valid.", nil)
		return
	}
	page, fields := readAssetQueryPage(r.URL.Query())
	if len(fields) > 0 {
		response.Fail(w, http.StatusBadRequest, "VALIDATION_ERROR", "Periksa kembali halaman riwayat.", fields)
		return
	}

	var data []byte
	err := h.store.DB.QueryRowContext(r.Context(), assetMachineCardSQL,
		id, assetQueryDivisionScope(r), page.page, page.size, int64(page.page-1)*int64(page.size),
	).Scan(&data)
	writeAssetQueryJSON(w, data, err)
}
