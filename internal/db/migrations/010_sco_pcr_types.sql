-- +goose NO TRANSACTION
-- +goose Up
PRAGMA foreign_keys = OFF;

CREATE TABLE test_items_new (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instrument_id INTEGER NOT NULL REFERENCES instruments(id) ON DELETE CASCADE,
	code TEXT NOT NULL,
	name TEXT NOT NULL,
	unit TEXT NOT NULL DEFAULT '',
	data_type TEXT NOT NULL CHECK(data_type IN ('quantitative','qualitative','semi_quantitative','sco_cutoff','pcr_ct')),
	allowed_cv REAL NOT NULL DEFAULT 0,
	tea_percent REAL NOT NULL DEFAULT 0,
	qual_options_json TEXT NOT NULL DEFAULT '["阴性","阳性"]',
	semi_levels_json TEXT NOT NULL DEFAULT '["-","±","1+","2+","3+","4+"]',
	semi_tolerance INTEGER NOT NULL DEFAULT 1,
	cutoff_value REAL NOT NULL DEFAULT 1.0,
	rules_json TEXT NOT NULL DEFAULT '{}',
	include_cross_level INTEGER NOT NULL DEFAULT 1,
	active INTEGER NOT NULL DEFAULT 1
);

INSERT INTO test_items_new(
	id, instrument_id, code, name, unit, data_type, allowed_cv, tea_percent,
	qual_options_json, semi_levels_json, semi_tolerance, cutoff_value,
	rules_json, include_cross_level, active
)
SELECT
	id, instrument_id, code, name, unit, data_type, allowed_cv, tea_percent,
	qual_options_json, semi_levels_json, semi_tolerance, 1.0,
	rules_json, include_cross_level, active
FROM test_items;

DROP TABLE test_items;
ALTER TABLE test_items_new RENAME TO test_items;

PRAGMA foreign_keys = ON;

-- +goose Down
SELECT 1;
