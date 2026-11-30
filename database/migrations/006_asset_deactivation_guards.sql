-- Keep newly active maintenance records from referring to a deactivated asset.
-- The share lock orders these writes against the asset deactivation transaction.
CREATE OR REPLACE FUNCTION cmms_require_active_maintenance_asset()
RETURNS TRIGGER AS $$
DECLARE
    asset_status TEXT;
BEGIN
    IF TG_TABLE_NAME = 'pm_plans' THEN
        IF NOT NEW.is_active THEN RETURN NEW; END IF;
    ELSIF TG_TABLE_NAME = 'work_orders' THEN
        IF NEW.status IN ('CLOSED', 'CANCELLED') THEN RETURN NEW; END IF;
    ELSE
        IF NEW.status IN ('COMPLETED', 'SKIPPED') THEN RETURN NEW; END IF;
    END IF;

    SELECT status INTO asset_status FROM assets WHERE id = NEW.asset_id FOR SHARE;
    IF asset_status = 'DEACTIVATED' THEN
        RAISE EXCEPTION 'Aset nonaktif tidak dapat dipakai untuk pekerjaan maintenance aktif.'
            USING ERRCODE = '23514', CONSTRAINT = 'maintenance_asset_must_be_active';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_open_work_order_asset ON work_orders;
CREATE TRIGGER trg_open_work_order_asset
    BEFORE INSERT OR UPDATE OF asset_id, status ON work_orders
    FOR EACH ROW EXECUTE FUNCTION cmms_require_active_maintenance_asset();

DROP TRIGGER IF EXISTS trg_active_pm_plan_asset ON pm_plans;
CREATE TRIGGER trg_active_pm_plan_asset
    BEFORE INSERT OR UPDATE OF asset_id, is_active ON pm_plans
    FOR EACH ROW EXECUTE FUNCTION cmms_require_active_maintenance_asset();

DROP TRIGGER IF EXISTS trg_active_pm_schedule_asset ON pm_schedules;
CREATE TRIGGER trg_active_pm_schedule_asset
    BEFORE INSERT OR UPDATE OF asset_id, status ON pm_schedules
    FOR EACH ROW EXECUTE FUNCTION cmms_require_active_maintenance_asset();
