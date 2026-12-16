-- +goose Up
-- +goose StatementBegin
ALTER TABLE qc_records ADD COLUMN reagent_lot_no TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd
