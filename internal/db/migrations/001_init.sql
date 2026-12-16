-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS operators (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	role TEXT NOT NULL CHECK(role IN ('inspector','reviewer')),
	pin TEXT NOT NULL DEFAULT '',
	active INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);

CREATE TABLE IF NOT EXISTS sections (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS instruments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	section_id INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	model TEXT NOT NULL DEFAULT '',
	serial_no TEXT NOT NULL DEFAULT '',
	active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS test_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instrument_id INTEGER NOT NULL REFERENCES instruments(id) ON DELETE CASCADE,
	code TEXT NOT NULL,
	name TEXT NOT NULL,
	unit TEXT NOT NULL DEFAULT '',
	data_type TEXT NOT NULL CHECK(data_type IN ('quantitative','qualitative','semi_quantitative')),
	allowed_cv REAL NOT NULL DEFAULT 0,
	tea_percent REAL NOT NULL DEFAULT 0,
	qual_options_json TEXT NOT NULL DEFAULT '["阴性","阳性"]',
	semi_levels_json TEXT NOT NULL DEFAULT '["-","±","1+","2+","3+","4+"]',
	semi_tolerance INTEGER NOT NULL DEFAULT 1,
	rules_json TEXT NOT NULL DEFAULT '{}',
	include_cross_level INTEGER NOT NULL DEFAULT 1,
	active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS qc_lots (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	test_item_id INTEGER NOT NULL REFERENCES test_items(id) ON DELETE CASCADE,
	level_name TEXT NOT NULL,
	level_order INTEGER NOT NULL DEFAULT 1,
	lot_no TEXT NOT NULL,
	target_mean REAL NOT NULL DEFAULT 0,
	target_sd REAL NOT NULL DEFAULT 0,
	expected_value TEXT NOT NULL DEFAULT '',
	start_date TEXT NOT NULL DEFAULT '',
	expiry_date TEXT NOT NULL DEFAULT '',
	is_provisional INTEGER NOT NULL DEFAULT 0,
	active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS qc_records (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	test_item_id INTEGER NOT NULL REFERENCES test_items(id) ON DELETE CASCADE,
	qc_lot_id INTEGER NOT NULL REFERENCES qc_lots(id) ON DELETE CASCADE,
	measured_at TEXT NOT NULL,
	batch_no INTEGER NOT NULL DEFAULT 1,
	run_type TEXT NOT NULL DEFAULT 'routine' CHECK(run_type IN ('routine','retest')),
	raw_value TEXT NOT NULL,
	numeric_value REAL,
	z_score REAL,
	status TEXT NOT NULL DEFAULT 'in_control' CHECK(status IN ('in_control','warning','out_of_control')),
	violated_rules_json TEXT NOT NULL DEFAULT '[]',
	excluded_from_stats INTEGER NOT NULL DEFAULT 0,
	operator_name TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);

CREATE INDEX IF NOT EXISTS idx_qc_records_item_date ON qc_records(test_item_id, measured_at, batch_no);
CREATE INDEX IF NOT EXISTS idx_qc_records_lot ON qc_records(qc_lot_id);

CREATE TABLE IF NOT EXISTS out_of_control_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	qc_record_id INTEGER NOT NULL UNIQUE REFERENCES qc_records(id) ON DELETE CASCADE,
	error_type TEXT NOT NULL DEFAULT '',
	auto_diagnosis_json TEXT NOT NULL DEFAULT '{}',
	cause_category TEXT NOT NULL DEFAULT '',
	cause_detail TEXT NOT NULL DEFAULT '',
	corrective_action TEXT NOT NULL DEFAULT '',
	retest_record_id INTEGER REFERENCES qc_records(id) ON DELETE SET NULL,
	excluded_from_stats INTEGER NOT NULL DEFAULT 0,
	handler_name TEXT NOT NULL DEFAULT '',
	reviewer_name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','handled','reviewed')),
	reviewed_at TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);

CREATE TABLE IF NOT EXISTS qc_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instrument_id INTEGER NOT NULL REFERENCES instruments(id) ON DELETE CASCADE,
	test_item_id INTEGER REFERENCES test_items(id) ON DELETE CASCADE,
	event_date TEXT NOT NULL,
	event_type TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	operator_name TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS import_templates (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	instrument_id INTEGER NOT NULL REFERENCES instruments(id) ON DELETE CASCADE,
	mapping_json TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);

CREATE TABLE IF NOT EXISTS app_settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
-- +goose StatementEnd
