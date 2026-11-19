-- +goose Up
-- Scanner stub (D-M3) claims PENDING assets with a lease instead of holding a
-- transaction across the S3 read (database rule: no TX across S3/HTTP calls).
--   claim:    UPDATE ... SET scan_lease_until = now() + lease, scan_attempts + 1
--             WHERE id IN (SELECT ... WHERE scan_state = 'PENDING' AND lease expired
--                          ORDER BY created_at LIMIT n FOR UPDATE SKIP LOCKED)
--   finalize: short TX (no I/O) sets scan_state and clears the lease.
-- Served by idx_uploaded_assets_scan_pending (created_at) WHERE scan_state = 'PENDING'
-- (00007); no new index. Neither column is indexed, so lease updates stay HOT.
-- Constant defaults: metadata-only ADD COLUMN on PostgreSQL ≥ 11 (no table rewrite).
ALTER TABLE messaging.uploaded_assets
    ADD COLUMN scan_attempts integer NOT NULL DEFAULT 0,
    ADD COLUMN scan_lease_until timestamptz,
    ADD CONSTRAINT chk_uploaded_assets_scan_attempts CHECK (scan_attempts >= 0);

-- +goose Down
ALTER TABLE messaging.uploaded_assets
    DROP CONSTRAINT chk_uploaded_assets_scan_attempts,
    DROP COLUMN scan_lease_until,
    DROP COLUMN scan_attempts;
