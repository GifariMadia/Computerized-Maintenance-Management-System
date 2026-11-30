-- Modul 2: tanggal instalasi dan berkas lampiran untuk pratinjau lokal.
BEGIN;

ALTER TABLE assets ADD COLUMN IF NOT EXISTS installation_date DATE;

CREATE TABLE IF NOT EXISTS asset_document_contents (
    document_id UUID PRIMARY KEY REFERENCES asset_documents(id) ON DELETE RESTRICT,
    content     BYTEA NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 10485760)
);

COMMIT;
