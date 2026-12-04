-- Preserve every PM date change; earlier overwritten changes cannot be reconstructed.
CREATE TABLE IF NOT EXISTS pm_reschedule_history (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    pm_schedule_id UUID NOT NULL REFERENCES pm_schedules(id),
    old_planned_date DATE NOT NULL,
    new_planned_date DATE NOT NULL,
    reason TEXT NOT NULL CHECK (length(trim(reason)) > 0),
    rescheduled_by UUID NOT NULL REFERENCES users(id),
    rescheduled_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_pm_reschedule_history_schedule
    ON pm_reschedule_history(pm_schedule_id, rescheduled_at, id);
