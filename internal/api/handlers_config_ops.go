package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"lis-iqc/internal/db"
	"lis-iqc/internal/importer"
	"lis-iqc/internal/model"
)

func (s *Server) handleConfigImportTemplate(w http.ResponseWriter, r *http.Request) {
	data, err := importer.BuildConfigTemplateXLSX()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	filename := url.PathEscape("基础配置批量导入模板.xlsx")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", filename))
	_, _ = w.Write(data)
}

func (s *Server) handleConfigImport(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请上传 .xlsx 或 .csv 文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows, err := importer.ParseConfigSpreadsheet(header.Filename, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	defRules, _ := json.Marshal(model.DefaultRuleConfig())
	today := time.Now().Format("2006-01-02")
	createdInsts, createdItems, createdLots := 0, 0, 0

	for _, row := range rows {
		// 1. 专业组
		var secID int64
		err := tx.QueryRowContext(r.Context(), `SELECT id FROM sections WHERE name=?`, row.SectionName).Scan(&secID)
		if errors.Is(err, sql.ErrNoRows) {
			res, err := tx.ExecContext(r.Context(), `INSERT INTO sections(name, sort_order) VALUES (?, 0)`, row.SectionName)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			secID, _ = res.LastInsertId()
		}

		// 2. 仪器
		var instID int64
		err = tx.QueryRowContext(r.Context(), `SELECT id FROM instruments WHERE section_id=? AND name=?`, secID, row.InstrumentName).Scan(&instID)
		if errors.Is(err, sql.ErrNoRows) {
			res, err := tx.ExecContext(r.Context(), `INSERT INTO instruments(section_id, name, model, active) VALUES (?, ?, ?, 1)`, secID, row.InstrumentName, row.Model)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			instID, _ = res.LastInsertId()
			createdInsts++
		}

		// 3. 项目
		var itemID int64
		err = tx.QueryRowContext(r.Context(), `SELECT id FROM test_items WHERE instrument_id=? AND upper(code)=upper(?)`, instID, row.Code).Scan(&itemID)
		if errors.Is(err, sql.ErrNoRows) {
			res, err := tx.ExecContext(r.Context(), `
				INSERT INTO test_items(instrument_id, code, name, unit, data_type, allowed_cv, tea_percent, rules_json, include_cross_level, active)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, 1)`,
				instID, row.Code, row.Name, row.Unit, string(row.DataType), row.AllowedCV, row.TEaPercent, string(defRules))
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			itemID, _ = res.LastInsertId()
			createdItems++
		}

		// 4. 批号水平
		var lotID int64
		err = tx.QueryRowContext(r.Context(), `SELECT id FROM qc_lots WHERE test_item_id=? AND level_name=? AND lot_no=?`, itemID, row.LevelName, row.LotNo).Scan(&lotID)
		if errors.Is(err, sql.ErrNoRows) {
			var lvlOrder int
			_ = tx.QueryRowContext(r.Context(), `SELECT count(*) + 1 FROM qc_lots WHERE test_item_id=? AND active=1`, itemID).Scan(&lvlOrder)
			if _, err := tx.ExecContext(r.Context(), `
				INSERT INTO qc_lots(test_item_id, level_name, level_order, lot_no, target_mean, target_sd, expected_value, start_date, expiry_date, active)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
				itemID, row.LevelName, lvlOrder, row.LotNo, row.TargetMean, row.TargetSD, row.ExpectedValue, today, row.ExpiryDate,
			); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			createdLots++
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created_instruments": createdInsts,
		"created_items":       createdItems,
		"created_lots":        createdLots,
	})
}

// --- 常见检验套餐 ---

type panelItemPreset struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Unit       string  `json:"unit"`
	DataType   string  `json:"data_type"`
	AllowedCV  float64 `json:"allowed_cv"`
	TEaPercent float64 `json:"tea_percent"`
}

type panelPreset struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Items []panelItemPreset `json:"items"`
}

var builtinPanels = []panelPreset{
	{
		ID:   "biochem",
		Name: "生化常规套餐 (肝肾功/血糖/血脂/电解质)",
		Items: []panelItemPreset{
			{Code: "GLU", Name: "葡萄糖", Unit: "mmol/L", DataType: "quantitative", AllowedCV: 2.5, TEaPercent: 7.0},
			{Code: "ALT", Name: "丙氨酸氨基转移酶", Unit: "U/L", DataType: "quantitative", AllowedCV: 4.0, TEaPercent: 16.0},
			{Code: "AST", Name: "天门冬氨酸氨基转移酶", Unit: "U/L", DataType: "quantitative", AllowedCV: 4.0, TEaPercent: 15.0},
			{Code: "TBIL", Name: "总胆红素", Unit: "μmol/L", DataType: "quantitative", AllowedCV: 4.0, TEaPercent: 15.0},
			{Code: "TP", Name: "总蛋白", Unit: "g/L", DataType: "quantitative", AllowedCV: 2.0, TEaPercent: 5.0},
			{Code: "ALB", Name: "白蛋白", Unit: "g/L", DataType: "quantitative", AllowedCV: 2.5, TEaPercent: 6.0},
			{Code: "UREA", Name: "尿素", Unit: "mmol/L", DataType: "quantitative", AllowedCV: 3.0, TEaPercent: 8.0},
			{Code: "CREA", Name: "肌酐", Unit: "μmol/L", DataType: "quantitative", AllowedCV: 3.5, TEaPercent: 12.0},
			{Code: "UA", Name: "尿酸", Unit: "μmol/L", DataType: "quantitative", AllowedCV: 3.0, TEaPercent: 12.0},
			{Code: "TC", Name: "总胆固醇", Unit: "mmol/L", DataType: "quantitative", AllowedCV: 3.0, TEaPercent: 9.0},
			{Code: "TG", Name: "甘油三酯", Unit: "mmol/L", DataType: "quantitative", AllowedCV: 4.0, TEaPercent: 14.0},
			{Code: "K", Name: "钾", Unit: "mmol/L", DataType: "quantitative", AllowedCV: 1.5, TEaPercent: 4.0},
			{Code: "NA", Name: "钠", Unit: "mmol/L", DataType: "quantitative", AllowedCV: 1.0, TEaPercent: 3.0},
			{Code: "CL", Name: "氯", Unit: "mmol/L", DataType: "quantitative", AllowedCV: 1.5, TEaPercent: 4.0},
		},
	},
	{
		ID:   "cbc",
		Name: "血常规套餐 (五分类)",
		Items: []panelItemPreset{
			{Code: "WBC", Name: "白细胞计数", Unit: "10^9/L", DataType: "quantitative", AllowedCV: 3.5, TEaPercent: 15.0},
			{Code: "RBC", Name: "红细胞计数", Unit: "10^12/L", DataType: "quantitative", AllowedCV: 1.8, TEaPercent: 6.0},
			{Code: "HGB", Name: "血红蛋白", Unit: "g/L", DataType: "quantitative", AllowedCV: 1.5, TEaPercent: 6.0},
			{Code: "PLT", Name: "血小板计数", Unit: "10^9/L", DataType: "quantitative", AllowedCV: 5.0, TEaPercent: 20.0},
			{Code: "HCT", Name: "红细胞压积", Unit: "%", DataType: "quantitative", AllowedCV: 2.5, TEaPercent: 6.0},
		},
	},
	{
		ID:   "coag",
		Name: "凝血常规套餐",
		Items: []panelItemPreset{
			{Code: "PT", Name: "凝血酶原时间", Unit: "s", DataType: "quantitative", AllowedCV: 3.0, TEaPercent: 15.0},
			{Code: "APTT", Name: "活化部分凝血活酶时间", Unit: "s", DataType: "quantitative", AllowedCV: 3.0, TEaPercent: 15.0},
			{Code: "FIB", Name: "纤维蛋白原", Unit: "g/L", DataType: "quantitative", AllowedCV: 5.0, TEaPercent: 20.0},
			{Code: "TT", Name: "凝血酶时间", Unit: "s", DataType: "quantitative", AllowedCV: 4.0, TEaPercent: 15.0},
		},
	},
	{
		ID:   "immuno",
		Name: "传染病免疫定性套餐",
		Items: []panelItemPreset{
			{Code: "HBsAg", Name: "乙肝表面抗原", Unit: "S/CO", DataType: "qualitative"},
			{Code: "Anti-HCV", Name: "丙肝抗体", Unit: "S/CO", DataType: "qualitative"},
			{Code: "HIV", Name: "艾滋病抗体", Unit: "S/CO", DataType: "qualitative"},
			{Code: "TP-Ab", Name: "梅毒螺旋体抗体", Unit: "S/CO", DataType: "qualitative"},
		},
	},
}

func (s *Server) handleListPanels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, builtinPanels)
}

func (s *Server) handleApplyPanel(w http.ResponseWriter, r *http.Request) {
	instID, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效仪器ID")
		return
	}
	var req struct {
		Items []panelItemPreset `json:"items"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "请至少勾选一个项目")
		return
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	defRules, _ := json.Marshal(model.DefaultRuleConfig())
	added := 0
	for _, p := range req.Items {
		var exists int
		_ = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM test_items WHERE instrument_id=? AND upper(code)=upper(?)`, instID, p.Code).Scan(&exists)
		if exists > 0 {
			continue
		}
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO test_items(instrument_id, code, name, unit, data_type, allowed_cv, tea_percent, rules_json, include_cross_level, active)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, 1)`,
			instID, p.Code, p.Name, p.Unit, p.DataType, p.AllowedCV, p.TEaPercent, string(defRules),
		); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		added++
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added})
}

// --- 克隆仪器 ---

func (s *Server) handleCloneInstrument(w http.ResponseWriter, r *http.Request) {
	srcID, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效仪器ID")
		return
	}
	var req struct {
		Name        string `json:"name"`
		IncludeLots bool   `json:"include_lots"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写新仪器名称")
		return
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	var secID int64
	var modelStr string
	if err := tx.QueryRowContext(r.Context(), `SELECT section_id, model FROM instruments WHERE id=?`, srcID).Scan(&secID, &modelStr); err != nil {
		writeError(w, http.StatusNotFound, "源仪器不存在")
		return
	}
	res, err := tx.ExecContext(r.Context(), `INSERT INTO instruments(section_id, name, model, serial_no, active) VALUES (?, ?, ?, '', 1)`, secID, strings.TrimSpace(req.Name), modelStr)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	newInstID, _ := res.LastInsertId()

	itemRows, err := tx.QueryContext(r.Context(), `
		SELECT id, code, name, unit, data_type, allowed_cv, tea_percent, qual_options_json, semi_levels_json, semi_tolerance, rules_json, include_cross_level
		FROM test_items WHERE instrument_id=? AND active=1`, srcID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type srcItem struct {
		oldID     int64
		code      string
		name      string
		unit      string
		dt        string
		acv, tea  float64
		qJSON     string
		sJSON     string
		tol       int
		rulesJSON string
		cross     int
	}
	var srcItems []srcItem
	for itemRows.Next() {
		var si srcItem
		if err := itemRows.Scan(&si.oldID, &si.code, &si.name, &si.unit, &si.dt, &si.acv, &si.tea, &si.qJSON, &si.sJSON, &si.tol, &si.rulesJSON, &si.cross); err == nil {
			srcItems = append(srcItems, si)
		}
	}
	_ = itemRows.Close()

	for _, si := range srcItems {
		rItem, err := tx.ExecContext(r.Context(), `
			INSERT INTO test_items(instrument_id, code, name, unit, data_type, allowed_cv, tea_percent, qual_options_json, semi_levels_json, semi_tolerance, rules_json, include_cross_level, active)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
			newInstID, si.code, si.name, si.unit, si.dt, si.acv, si.tea, si.qJSON, si.sJSON, si.tol, si.rulesJSON, si.cross)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		newItemID, _ := rItem.LastInsertId()
		if req.IncludeLots {
			_, _ = tx.ExecContext(r.Context(), `
				INSERT INTO qc_lots(test_item_id, level_name, level_order, lot_no, target_mean, target_sd, expected_value, start_date, expiry_date, active)
				SELECT ?, level_name, level_order, lot_no, target_mean, target_sd, expected_value, start_date, expiry_date, 1
				FROM qc_lots WHERE test_item_id=? AND active=1`, newItemID, si.oldID)
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": newInstID, "items_cloned": len(srcItems)})
}

// --- 规则同步应用到本仪器全部定量项目 ---

func (s *Server) handleApplyRulesToInstrument(w http.ResponseWriter, r *http.Request) {
	instID, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效仪器ID")
		return
	}
	var req struct {
		Rules             model.RuleConfig `json:"rules"`
		IncludeCrossLevel bool             `json:"include_cross_level"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	rulesJSON, _ := json.Marshal(req.Rules)
	crossInt := 0
	if req.IncludeCrossLevel {
		crossInt = 1
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(r.Context(), `
		UPDATE test_items SET rules_json=?, include_cross_level=?
		WHERE instrument_id=? AND data_type IN ('quantitative','sco_cutoff','pcr_ct') AND active=1`,
		string(rulesJSON), crossInt, instID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	rows, _ := tx.QueryContext(r.Context(), `SELECT id FROM test_items WHERE instrument_id=? AND data_type IN ('quantitative','sco_cutoff','pcr_ct') AND active=1`, instID)
	var itemIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			itemIDs = append(itemIDs, id)
		}
	}
	if rows != nil {
		_ = rows.Close()
	}
	for _, id := range itemIDs {
		if err := db.ReevaluateItemTx(r.Context(), tx, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": len(itemIDs)})
}

// --- 同批号一键批量换批 ---

func (s *Server) handleActiveLotNos(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT l.lot_no, count(*) as cnt
		FROM qc_lots l WHERE l.active=1 AND l.lot_no != ''
		GROUP BY l.lot_no ORDER BY cnt DESC, l.lot_no ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	type lotGroup struct {
		LotNo string `json:"lot_no"`
		Count int    `json:"count"`
	}
	out := make([]lotGroup, 0)
	for rows.Next() {
		var lg lotGroup
		if err := rows.Scan(&lg.LotNo, &lg.Count); err == nil {
			out = append(out, lg)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLotsByLotNo(w http.ResponseWriter, r *http.Request) {
	lotNo := strings.TrimSpace(r.URL.Query().Get("lot_no"))
	if lotNo == "" {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT l.id, l.test_item_id, l.level_name, l.level_order, l.lot_no, l.target_mean, l.target_sd, l.expected_value,
		       i.name, t.code, t.name, t.data_type
		FROM qc_lots l
		JOIN test_items t ON l.test_item_id = t.id
		JOIN instruments i ON t.instrument_id = i.id
		WHERE l.active=1 AND l.lot_no=?
		ORDER BY i.id ASC, t.id ASC, l.level_order ASC`, lotNo)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	type lotDetail struct {
		ID             int64          `json:"id"`
		TestItemID     int64          `json:"test_item_id"`
		LevelName      string         `json:"level_name"`
		LevelOrder     int            `json:"level_order"`
		LotNo          string         `json:"lot_no"`
		TargetMean     float64        `json:"target_mean"`
		TargetSD       float64        `json:"target_sd"`
		ExpectedValue  string         `json:"expected_value"`
		InstrumentName string         `json:"instrument_name"`
		TestItemCode   string         `json:"test_item_code"`
		TestItemName   string         `json:"test_item_name"`
		DataType       model.DataType `json:"data_type"`
	}
	out := make([]lotDetail, 0)
	for rows.Next() {
		var d lotDetail
		if err := rows.Scan(&d.ID, &d.TestItemID, &d.LevelName, &d.LevelOrder, &d.LotNo, &d.TargetMean, &d.TargetSD, &d.ExpectedValue,
			&d.InstrumentName, &d.TestItemCode, &d.TestItemName, &d.DataType); err == nil {
			out = append(out, d)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBatchReplaceLot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NewLotNo   string `json:"new_lot_no"`
		StartDate  string `json:"start_date"`
		ExpiryDate string `json:"expiry_date"`
		Items      []struct {
			OldLotID      int64   `json:"old_lot_id"`
			TargetMean    float64 `json:"target_mean"`
			TargetSD      float64 `json:"target_sd"`
			ExpectedValue string  `json:"expected_value"`
		} `json:"items"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.NewLotNo) == "" || len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "请填写新批号并至少保留一个项目")
		return
	}
	if req.StartDate == "" {
		req.StartDate = time.Now().Format("2006-01-02")
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	replaced := 0
	for _, it := range req.Items {
		var testItemID int64
		var levelName string
		var levelOrder int
		var dataType string
		if err := tx.QueryRowContext(r.Context(), `
			SELECT l.test_item_id, l.level_name, l.level_order, t.data_type
			FROM qc_lots l JOIN test_items t ON l.test_item_id = t.id
			WHERE l.id=?`, it.OldLotID).
			Scan(&testItemID, &levelName, &levelOrder, &dataType); err != nil {
			continue
		}
		if model.DataType(dataType).IsNumeric() && !(model.DataType(dataType) == model.DataTypePCRCt && strings.TrimSpace(it.ExpectedValue) != "") && it.TargetSD <= 0 {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("定量水平 %s 的新批号 SD 必须大于 0", levelName))
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE qc_lots SET active=0 WHERE id=?`, it.OldLotID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO qc_lots(test_item_id, level_name, level_order, lot_no, target_mean, target_sd, expected_value, start_date, expiry_date, active)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
			testItemID, levelName, levelOrder, strings.TrimSpace(req.NewLotNo), it.TargetMean, it.TargetSD, it.ExpectedValue, req.StartDate, req.ExpiryDate,
		); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		replaced++
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"replaced": replaced})
}

// --- 自动静默备份 ---

func (s *Server) handleGetAutoBackup(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.GetAutoBackupConfig(r.Context()))
}

func (s *Server) handleSaveAutoBackup(w http.ResponseWriter, r *http.Request) {
	var cfg db.AutoBackupConfig
	if err := decodeJSON(r, &cfg); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := s.Store.SaveAutoBackupConfig(r.Context(), cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRunAutoBackup(w http.ResponseWriter, r *http.Request) {
	dest, err := s.Store.RunAutoBackup(r.Context(), true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"file": dest})
}

func (s *Server) handleListAutoBackups(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.ListAutoBackups(r.Context()))
}

func (s *Server) handleDownloadAutoBackup(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("file")
	full, err := s.Store.ResolveAutoBackupPath(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeFile(w, r, full)
}

func (s *Server) handleRestoreAutoBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File string `json:"file"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	full, err := s.Store.ResolveAutoBackupPath(r.Context(), req.File)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := os.Open(full)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	if err := s.Store.RestoreFrom(f); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
