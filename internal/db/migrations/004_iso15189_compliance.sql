-- +goose Up
-- +goose StatementBegin
ALTER TABLE out_of_control_events ADD COLUMN patient_impact_scope TEXT NOT NULL DEFAULT '';
ALTER TABLE out_of_control_events ADD COLUMN patient_impact_action TEXT NOT NULL DEFAULT '';

ALTER TABLE qc_lots ADD COLUMN is_third_party INTEGER NOT NULL DEFAULT 1;
ALTER TABLE qc_lots ADD COLUMN manufacturer TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS qc_lot_target_history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	qc_lot_id INTEGER NOT NULL REFERENCES qc_lots(id) ON DELETE CASCADE,
	old_mean REAL NOT NULL DEFAULT 0,
	old_sd REAL NOT NULL DEFAULT 0,
	new_mean REAL NOT NULL DEFAULT 0,
	new_sd REAL NOT NULL DEFAULT 0,
	source_desc TEXT NOT NULL DEFAULT '',
	changed_by TEXT NOT NULL DEFAULT '',
	changed_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE INDEX IF NOT EXISTS idx_lot_target_history ON qc_lot_target_history(qc_lot_id, id DESC);
-- +goose StatementEnd
