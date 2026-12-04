-- Allocate numbers atomically per year and type; failed transactions may leave gaps.
CREATE TABLE IF NOT EXISTS maintenance_number_counters (
    kind VARCHAR(2) NOT NULL CHECK (kind IN ('BD', 'WO')),
    number_year INTEGER NOT NULL CHECK (number_year BETWEEN 1 AND 9999),
    last_value BIGINT NOT NULL CHECK (last_value > 0),
    PRIMARY KEY (kind, number_year)
);

-- Continue from the highest existing conventional number, not the number of rows.
INSERT INTO maintenance_number_counters (kind, number_year, last_value)
SELECT 'BD', split_part(report_no, '-', 2)::integer, max(split_part(report_no, '-', 3)::bigint)
FROM breakdown_reports WHERE report_no ~ '^BD-[0-9]{4}-[0-9]{1,12}$'
GROUP BY split_part(report_no, '-', 2)::integer
ON CONFLICT (kind, number_year) DO UPDATE SET last_value = GREATEST(maintenance_number_counters.last_value, EXCLUDED.last_value);

INSERT INTO maintenance_number_counters (kind, number_year, last_value)
SELECT 'WO', split_part(wo_number, '-', 2)::integer, max(split_part(wo_number, '-', 3)::bigint)
FROM work_orders WHERE wo_number ~ '^WO-[0-9]{4}-[0-9]{1,12}$'
GROUP BY split_part(wo_number, '-', 2)::integer
ON CONFLICT (kind, number_year) DO UPDATE SET last_value = GREATEST(maintenance_number_counters.last_value, EXCLUDED.last_value);
