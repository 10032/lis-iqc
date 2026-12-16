-- +goose Up
-- +goose StatementBegin
ALTER TABLE sections ADD COLUMN org_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE instruments ADD COLUMN org_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE operators ADD COLUMN org_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE api_keys ADD COLUMN org_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE monthly_report_snapshots ADD COLUMN org_id INTEGER NOT NULL DEFAULT 1;

CREATE INDEX IF NOT EXISTS idx_instruments_org ON instruments(org_id, active);
CREATE INDEX IF NOT EXISTS idx_operators_org ON operators(org_id, active);
CREATE INDEX IF NOT EXISTS idx_api_keys_org ON api_keys(org_id, active);
-- +goose StatementEnd
