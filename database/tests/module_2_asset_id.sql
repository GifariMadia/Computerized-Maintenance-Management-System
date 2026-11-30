\set ON_ERROR_STOP on

DO $$
BEGIN
    IF current_database() <> 'cmms_module2_test' THEN
        RAISE EXCEPTION 'Jalankan uji ini di database sementara cmms_module2_test.';
    END IF;
END $$;

BEGIN;

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

\ir ../migrations/001_core_auth_rbac_audit.sql
\ir ../migrations/002_assets_machine_card.sql

DO $$
DECLARE
    maintenance_id UUID;
    utility_id UUID;
    original_asset assets%ROWTYPE;
    saved_asset assets%ROWTYPE;
    violated_constraint TEXT;
BEGIN
    SELECT id INTO STRICT maintenance_id FROM divisions WHERE code = 'MAINTENANCE';
    SELECT id INTO STRICT utility_id FROM divisions WHERE code = 'UTILITY';

    INSERT INTO assets (asset_code, qr_code_value, name, asset_type, category, division_id, criticality)
    VALUES ('TEST-M2-001', 'TEST-QR-001', 'Motor uji', 'PRODUCTION_MACHINE', 'Motor', maintenance_id, 'LOW')
    RETURNING * INTO original_asset;

    BEGIN
        -- QR dan divisi berbeda agar konflik yang diuji berasal dari kode aset.
        INSERT INTO assets (asset_code, qr_code_value, name, asset_type, category, division_id, criticality)
        VALUES ('TEST-M2-001', 'TEST-QR-002', 'Pompa uji', 'UTILITY_SYSTEM', 'Pompa', utility_id, 'LOW');
        RAISE EXCEPTION 'URS 3.2: kode aset duplikat diterima.';
    EXCEPTION WHEN unique_violation THEN
        GET STACKED DIAGNOSTICS violated_constraint = CONSTRAINT_NAME;
        IF violated_constraint IS DISTINCT FROM 'assets_asset_code_key' THEN
            RAISE;
        END IF;
    END;

    SELECT * INTO STRICT saved_asset FROM assets WHERE asset_code = 'TEST-M2-001';
    IF saved_asset IS DISTINCT FROM original_asset THEN
        RAISE EXCEPTION 'URS 3.2: data aset pertama berubah setelah percobaan duplikat.';
    END IF;

    INSERT INTO assets (asset_code, qr_code_value, name, asset_type, category, division_id, criticality)
    VALUES ('TEST-M2-002', 'TEST-QR-002', 'Pompa uji', 'UTILITY_SYSTEM', 'Pompa', utility_id, 'LOW');

    IF (SELECT COUNT(*) FROM assets) <> 2 THEN
        RAISE EXCEPTION 'URS 3.2: database uji seharusnya berisi dua aset yang berhasil disimpan.';
    END IF;
END $$;

ROLLBACK;

\echo 'LULUS URS 3.2 (database): kode baru diterima, duplikat ditolak, aset pertama tetap sama.'
