-- Fictional data for the isolated local QA database only. Never use in production.
-- The caller must verify the server's data_directory and set cmms.qa_mode.
DO $$
BEGIN
    IF current_database() NOT IN ('cmms_module3_test', 'cmms_module3_load_test')
       OR current_setting('cmms.qa_mode', true) IS DISTINCT FROM 'isolated-fixture' THEN
        RAISE EXCEPTION 'QA fixture requires the verified isolated test database';
    END IF;
END $$;

INSERT INTO plants_areas (id, code, name, site) VALUES
    ('a0000000-0000-4000-8000-000000000001', 'QA-PRODUKSI', 'Area Produksi QA', 'Site Contoh'),
    ('a0000000-0000-4000-8000-000000000002', 'QA-UTILITY', 'Area Utility QA', 'Site Contoh'),
    ('a0000000-0000-4000-8000-000000000003', 'QA-BUILDING', 'Area Building QA', 'Site Contoh')
ON CONFLICT (id) DO NOTHING;

-- Shared test password: PilotQA-2026!  These are fictional local accounts.
INSERT INTO users (id, employee_id, username, full_name, email, password_hash, role) VALUES
    ('b0000000-0000-4000-8000-000000000001', 'QA-001', 'qa.supervisor', 'Supervisor Contoh', 'supervisor@example.invalid', 'pbkdf2_sha256$60000$Y21tcy1xYS1sb2NhbC12MQ$QTWxuM8s2Jw0aOnKKUIEoAX2Q3+4nKcLZwbzgAlWxWo', 'SUPERVISOR'),
    ('b0000000-0000-4000-8000-000000000002', 'QA-002', 'qa.teknisi', 'Teknisi Contoh', 'teknisi@example.invalid', 'pbkdf2_sha256$60000$Y21tcy1xYS1sb2NhbC12MQ$QTWxuM8s2Jw0aOnKKUIEoAX2Q3+4nKcLZwbzgAlWxWo', 'TECHNICIAN'),
    ('b0000000-0000-4000-8000-000000000003', 'QA-003', 'qa.utility', 'Teknisi Utility Contoh', 'utility@example.invalid', 'pbkdf2_sha256$60000$Y21tcy1xYS1sb2NhbC12MQ$QTWxuM8s2Jw0aOnKKUIEoAX2Q3+4nKcLZwbzgAlWxWo', 'TECHNICIAN')
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_scopes (id, user_id, division_id, area_id, can_approve, can_verify, can_export)
SELECT scope.id::uuid, scope.user_id::uuid, d.id, scope.area_id::uuid, scope.can_verify, scope.can_verify, false
FROM (VALUES
    ('c0000000-0000-4000-8000-000000000001', 'b0000000-0000-4000-8000-000000000001', 'MAINTENANCE', 'a0000000-0000-4000-8000-000000000001', true),
    ('c0000000-0000-4000-8000-000000000002', 'b0000000-0000-4000-8000-000000000001', 'UTILITY', 'a0000000-0000-4000-8000-000000000002', true),
    ('c0000000-0000-4000-8000-000000000003', 'b0000000-0000-4000-8000-000000000001', 'BUILDING', 'a0000000-0000-4000-8000-000000000003', true),
    ('c0000000-0000-4000-8000-000000000004', 'b0000000-0000-4000-8000-000000000002', 'MAINTENANCE', 'a0000000-0000-4000-8000-000000000001', false),
    ('c0000000-0000-4000-8000-000000000005', 'b0000000-0000-4000-8000-000000000003', 'UTILITY', 'a0000000-0000-4000-8000-000000000002', false)
) AS scope(id, user_id, division_code, area_id, can_verify)
JOIN divisions d ON d.code = scope.division_code
ON CONFLICT (id) DO NOTHING;

INSERT INTO assets (id, asset_code, name, asset_type, category, division_id, area_id, criticality, status, created_by)
SELECT item.id::uuid, item.code, item.name, item.asset_type, item.category, d.id, item.area_id::uuid,
       'MEDIUM', 'ACTIVE', 'b0000000-0000-4000-8000-000000000001'::uuid
FROM (VALUES
    ('d0000000-0000-4000-8000-000000000001', 'QA-MSN-001', 'Mesin Mixer Contoh', 'PRODUCTION_MACHINE', 'Mesin Produksi', 'MAINTENANCE', 'a0000000-0000-4000-8000-000000000001'),
    ('d0000000-0000-4000-8000-000000000002', 'QA-MSN-002', 'Mesin Pengemas Contoh', 'PRODUCTION_MACHINE', 'Mesin Produksi', 'MAINTENANCE', 'a0000000-0000-4000-8000-000000000001'),
    ('d0000000-0000-4000-8000-000000000003', 'QA-UTL-001', 'Pompa Utility Contoh', 'UTILITY_SYSTEM', 'Utility', 'UTILITY', 'a0000000-0000-4000-8000-000000000002'),
    ('d0000000-0000-4000-8000-000000000004', 'QA-BLD-001', 'Panel Gedung Contoh', 'BUILDING_FACILITY', 'Fasilitas', 'BUILDING', 'a0000000-0000-4000-8000-000000000003')
) AS item(id, code, name, asset_type, category, division_code, area_id)
JOIN divisions d ON d.code = item.division_code
ON CONFLICT (id) DO NOTHING;
