-- Photographs are linked to the originating breakdown; an AFTER photo also
-- identifies the work order that performed the repair.
CREATE TABLE IF NOT EXISTS breakdown_photos (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    breakdown_id UUID NOT NULL REFERENCES breakdown_reports(id),
    work_order_id UUID REFERENCES work_orders(id),
    phase VARCHAR(6) NOT NULL CHECK (phase IN ('BEFORE', 'AFTER')),
    mime_type VARCHAR(30) NOT NULL CHECK (mime_type IN ('image/jpeg', 'image/png', 'image/webp')),
    size_bytes INTEGER NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 5242880),
    content BYTEA NOT NULL,
    uploaded_by UUID NOT NULL REFERENCES users(id),
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((phase = 'BEFORE' AND work_order_id IS NULL) OR (phase = 'AFTER' AND work_order_id IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS idx_breakdown_photos_report ON breakdown_photos(breakdown_id, uploaded_at, id);
