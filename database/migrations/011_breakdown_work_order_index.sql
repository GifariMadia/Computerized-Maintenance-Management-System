CREATE INDEX IF NOT EXISTS idx_work_orders_breakdown_created
    ON work_orders (breakdown_report_id, created_at DESC, id DESC)
    WHERE breakdown_report_id IS NOT NULL;
