-- +goose Up
-- +goose StatementBegin
ALTER TABLE qc_lots ADD COLUMN opened_at TEXT NOT NULL DEFAULT '';
ALTER TABLE qc_lots ADD COLUMN open_stability_days INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd
