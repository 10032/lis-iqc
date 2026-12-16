-- +goose Up
-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS idx_qc_records_measured_at ON qc_records(measured_at);
CREATE INDEX IF NOT EXISTS idx_ooc_events_record ON out_of_control_events(qc_record_id);
-- +goose StatementEnd
