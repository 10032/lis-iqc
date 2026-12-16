-- +goose Up
-- +goose StatementBegin
ALTER TABLE qc_records ADD COLUMN evidence_json TEXT NOT NULL DEFAULT '[]';

CREATE TABLE IF NOT EXISTS monthly_report_snapshots (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instrument_id INTEGER NOT NULL DEFAULT 0,
	month TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','locked')),
	payload_json TEXT NOT NULL DEFAULT '{}',
	locked_by TEXT NOT NULL DEFAULT '',
	locked_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
	updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
	UNIQUE(instrument_id, month)
);

CREATE TABLE IF NOT EXISTS qc_risk_configs (
	test_item_id INTEGER PRIMARY KEY REFERENCES test_items(id) ON DELETE CASCADE,
	daily_patient_count INTEGER NOT NULL DEFAULT 200,
	target_max_enuf REAL NOT NULL DEFAULT 1.0,
	updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
-- +goose StatementEnd
