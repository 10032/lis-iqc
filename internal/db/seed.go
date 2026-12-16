package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"lis-iqc/internal/model"
)

// InitDefaultFramework 快速创建常用检验科室项目框架（专业组、仪器、项目与在用批号），不生成质控记录。
func (s *Store) InitDefaultFramework(ctx context.Context) error {
	var instCnt int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM instruments`).Scan(&instCnt); err != nil {
		return err
	}
	if instCnt > 0 {
		return fmt.Errorf("当前已有 %d 台仪器配置，请直接在「基础配置」中新增或清空后再初始化", instCnt)
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	expFuture := now.AddDate(0, 6, 0).Format("2006-01-02")
	expSoon := now.AddDate(0, 0, 10).Format("2006-01-02")

	if _, err := tx.ExecContext(ctx, `INSERT INTO sections(name, sort_order) VALUES ('生化组',1),('免疫组',2),('临检组',3)`); err != nil {
		return err
	}

	var secBio, secImm, secClin int64
	_ = tx.QueryRowContext(ctx, `SELECT id FROM sections WHERE name='生化组'`).Scan(&secBio)
	_ = tx.QueryRowContext(ctx, `SELECT id FROM sections WHERE name='免疫组'`).Scan(&secImm)
	_ = tx.QueryRowContext(ctx, `SELECT id FROM sections WHERE name='临检组'`).Scan(&secClin)

	r1, err := tx.ExecContext(ctx, `INSERT INTO instruments(section_id, name, model, serial_no, active) VALUES (?, 'AU5800 全自动生化仪', 'Beckman AU5800', 'SN-BIO-01', 1)`, secBio)
	if err != nil {
		return err
	}
	instBio, _ := r1.LastInsertId()

	r2, err := tx.ExecContext(ctx, `INSERT INTO instruments(section_id, name, model, serial_no, active) VALUES (?, 'i2000SR 化学发光仪', 'Abbott i2000SR', 'SN-IMM-02', 1)`, secImm)
	if err != nil {
		return err
	}
	instImm, _ := r2.LastInsertId()

	r3, err := tx.ExecContext(ctx, `INSERT INTO instruments(section_id, name, model, serial_no, active) VALUES (?, 'UF-5000 尿液分析仪', 'Sysmex UF-5000', 'SN-CLI-03', 1)`, secClin)
	if err != nil {
		return err
	}
	instClin, _ := r3.LastInsertId()

	defRules, _ := json.Marshal(model.DefaultRuleConfig())

	it1, err := tx.ExecContext(ctx, `
		INSERT INTO test_items(instrument_id, code, name, unit, data_type, allowed_cv, tea_percent, rules_json, include_cross_level, active)
		VALUES (?, 'GLU', '葡萄糖', 'mmol/L', 'quantitative', 2.5, 7.0, ?, 1, 1)`, instBio, string(defRules))
	if err != nil {
		return err
	}
	gluID, _ := it1.LastInsertId()

	it2, err := tx.ExecContext(ctx, `
		INSERT INTO test_items(instrument_id, code, name, unit, data_type, allowed_cv, tea_percent, rules_json, include_cross_level, active)
		VALUES (?, 'ALT', '丙氨酸氨基转移酶', 'U/L', 'quantitative', 4.0, 16.0, ?, 1, 1)`, instBio, string(defRules))
	if err != nil {
		return err
	}
	altID, _ := it2.LastInsertId()

	it3, err := tx.ExecContext(ctx, `
		INSERT INTO test_items(instrument_id, code, name, unit, data_type, qual_options_json, rules_json, include_cross_level, active)
		VALUES (?, 'HBsAg', '乙肝表面抗原', 'S/CO', 'qualitative', '["阴性","弱阳性","阳性"]', ?, 0, 1)`, instImm, string(defRules))
	if err != nil {
		return err
	}
	hbsagID, _ := it3.LastInsertId()

	it4, err := tx.ExecContext(ctx, `
		INSERT INTO test_items(instrument_id, code, name, unit, data_type, semi_levels_json, semi_tolerance, rules_json, include_cross_level, active)
		VALUES (?, 'URINE-PRO', '尿蛋白定性', '', 'semi_quantitative', '["-","±","1+","2+","3+","4+"]', 1, ?, 0, 1)`, instClin, string(defRules))
	if err != nil {
		return err
	}
	uproID, _ := it4.LastInsertId()

	// 为各项目创建默认在用批号与靶值
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO qc_lots(test_item_id, level_name, level_order, lot_no, target_mean, target_sd, start_date, expiry_date, active) VALUES
		(?, '水平1', 1, 'GLU2612L', 5.50, 0.11, ?, ?, 1),
		(?, '水平2', 2, 'GLU2612H', 14.80, 0.30, ?, ?, 1),
		(?, '水平1', 1, 'ALT2612L', 42.0, 1.30, ?, ?, 1),
		(?, '水平2', 2, 'ALT2612H', 165.0, 4.50, ?, ?, 1)`,
		gluID, monthStart, expFuture,
		gluID, monthStart, expSoon,
		altID, monthStart, expFuture,
		altID, monthStart, expFuture,
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO qc_lots(test_item_id, level_name, level_order, lot_no, expected_value, start_date, expiry_date, active) VALUES
		(?, '阴性质控', 1, 'HB2612N', '阴性', ?, ?, 1),
		(?, '阳性质控', 2, 'HB2612P', '阳性', ?, ?, 1),
		(?, '弱阳性质控', 1, 'UP2612W', '1+', ?, ?, 1)`,
		hbsagID, monthStart, expFuture,
		hbsagID, monthStart, expFuture,
		uproID, monthStart, expSoon,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// ClearAllData 清空除操作人外的所有质控与配置数据。
func (s *Store) ClearAllData(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmts := []string{
		`DELETE FROM out_of_control_events`,
		`DELETE FROM qc_records`,
		`DELETE FROM qc_events`,
		`DELETE FROM import_templates`,
		`DELETE FROM qc_lots`,
		`DELETE FROM test_items`,
		`DELETE FROM instruments`,
		`DELETE FROM sections`,
	}
	for _, st := range stmts {
		if _, err := tx.ExecContext(ctx, st); err != nil {
			return err
		}
	}
	return tx.Commit()
}
