-- QR/barcode is optional. Existing QR values remain unique.
ALTER TABLE assets ALTER COLUMN qr_code_value DROP NOT NULL;
