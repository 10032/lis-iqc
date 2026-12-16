package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"lis-iqc/internal/model"
)

// StandardHeaders 标准导入模板表头。
var StandardHeaders = []string{
	"测定日期",
	"批次",
	"测定类型",
	"项目代码",
	"质控水平",
	"质控批号",
	"测定结果",
	"原始数值",
	"操作人",
	"备注",
}

// DefaultMapping 默认列映射（标准字段名 -> 文件列名）。
func DefaultMapping() map[string]string {
	return map[string]string{
		"measured_at":   "测定日期",
		"batch_no":      "批次",
		"run_type":      "测定类型",
		"item_code":     "项目代码",
		"level_name":    "质控水平",
		"lot_no":        "质控批号",
		"raw_value":     "测定结果",
		"numeric_value": "原始数值",
		"operator_name": "操作人",
		"note":          "备注",
	}
}

// BuildStandardTemplateXLSX 生成标准 Excel 导入模板（含填写示例）。
func BuildStandardTemplateXLSX() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for idx, h := range StandardHeaders {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	examples := [][]any{
		{"2026-12-01", 1, "常规", "GLU", "水平1", "LOT2026A", "5.52", 5.52, "张检验", "示例-定量"},
		{"2026-12-01", 1, "常规", "HBsAg", "阳性质控", "IMM2026P", "阳性", 42.5, "张检验", "示例-定性(原始数值可选)"},
		{"2026-12-01", 1, "常规", "URINE-PRO", "弱阳性", "URI2026W", "1+", "", "张检验", "示例-半定量"},
	}
	for rIdx, row := range examples {
		for cIdx, v := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("write xlsx template: %w", err)
	}
	return buf.Bytes(), nil
}

// ParsedTable 从上传文件解析出的原始表头与行数据。
type ParsedTable struct {
	Headers []string            `json:"headers"`
	Rows    []map[string]string `json:"rows"`
}

// ParseSpreadsheet 解析 .xlsx 或 .csv 文件。
func ParseSpreadsheet(filename string, data []byte) (ParsedTable, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".csv":
		return parseCSV(data)
	case ".xlsx", ".xlsm":
		return parseXLSX(data)
	default:
		return ParsedTable{}, fmt.Errorf("不支持的文件格式 %q，请上传 .xlsx 或 .csv 文件", ext)
	}
}

func parseCSV(data []byte) (ParsedTable, error) {
	// 去除 UTF-8 BOM
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	r := csv.NewReader(bytes.NewReader(data))
	r.TrimLeadingSpace = true
	var records [][]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ParsedTable{}, fmt.Errorf("解析 CSV 失败: %w", err)
		}
		records = append(records, rec)
	}
	return tableFromMatrix(records)
}

func parseXLSX(data []byte) (ParsedTable, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return ParsedTable{}, fmt.Errorf("解析 Excel 失败: %w", err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return ParsedTable{}, fmt.Errorf("Excel 文件中未找到工作表")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return ParsedTable{}, fmt.Errorf("读取工作表失败: %w", err)
	}
	return tableFromMatrix(rows)
}

func tableFromMatrix(matrix [][]string) (ParsedTable, error) {
	if len(matrix) == 0 {
		return ParsedTable{}, fmt.Errorf("文件内容为空")
	}
	headers := make([]string, len(matrix[0]))
	for i, h := range matrix[0] {
		headers[i] = strings.TrimSpace(h)
	}
	rows := make([]map[string]string, 0, max(0, len(matrix)-1))
	for _, rawRow := range matrix[1:] {
		empty := true
		rowMap := make(map[string]string, len(headers))
		for cIdx, h := range headers {
			if h == "" {
				continue
			}
			val := ""
			if cIdx < len(rawRow) {
				val = strings.TrimSpace(rawRow[cIdx])
			}
			if val != "" {
				empty = false
			}
			rowMap[h] = val
		}
		if !empty {
			rows = append(rows, rowMap)
		}
	}
	return ParsedTable{Headers: headers, Rows: rows}, nil
}

// PreviewRow 单行映射与校验结果。
type PreviewRow struct {
	RowNum       int      `json:"row_num"`
	MeasuredAt   string   `json:"measured_at"`
	BatchNo      int      `json:"batch_no"`
	RunType      string   `json:"run_type"`
	ItemCode     string   `json:"item_code"`
	LevelName    string   `json:"level_name"`
	LotNo        string   `json:"lot_no"`
	RawValue     string   `json:"raw_value"`
	NumericValue *float64 `json:"numeric_value"`
	OperatorName string   `json:"operator_name"`
	Note         string   `json:"note"`

	TestItemID int64  `json:"test_item_id"`
	QCLotID    int64  `json:"qc_lot_id"`
	Duplicate  bool   `json:"duplicate"`
	Valid      bool   `json:"valid"`
	ErrorMsg   string `json:"error_msg,omitempty"`
}

// LookupContext 导入匹配所需的项目与批号索引。
type LookupContext struct {
	ItemsByCode   map[string]model.TestItem
	LotsByItemKey map[string]model.QCLot // key: fmt.Sprintf("%d|%s|%s", itemID, levelName, lotNo) or without lotNo
	ExistingKeys  map[string]bool        // key: fmt.Sprintf("%d|%s|%d", lotID, measuredAt, batchNo)
}

// MapAndValidate 将解析后的表格按列映射转换为待导入预览行。
func MapAndValidate(table ParsedTable, mapping map[string]string, ctx LookupContext, defaultOperator string) []PreviewRow {
	getVal := func(row map[string]string, field string) string {
		col := strings.TrimSpace(mapping[field])
		if col == "" {
			return ""
		}
		return strings.TrimSpace(row[col])
	}

	out := make([]PreviewRow, 0, len(table.Rows))
	for i, row := range table.Rows {
		pr := PreviewRow{
			RowNum:       i + 2,
			MeasuredAt:   normalizeDate(getVal(row, "measured_at")),
			BatchNo:      1,
			RunType:      string(model.RunTypeRoutine),
			ItemCode:     getVal(row, "item_code"),
			LevelName:    getVal(row, "level_name"),
			LotNo:        getVal(row, "lot_no"),
			RawValue:     getVal(row, "raw_value"),
			OperatorName: getVal(row, "operator_name"),
			Note:         getVal(row, "note"),
			Valid:        true,
		}
		if pr.OperatorName == "" {
			pr.OperatorName = defaultOperator
		}
		if bStr := getVal(row, "batch_no"); bStr != "" {
			if b, err := strconv.Atoi(bStr); err == nil && b > 0 {
				pr.BatchNo = b
			}
		}
		rt := strings.ToLower(getVal(row, "run_type"))
		if rt == "retest" || rt == "复测" {
			pr.RunType = string(model.RunTypeRetest)
		}

		if pr.MeasuredAt == "" {
			pr.Valid = false
			pr.ErrorMsg = "测定日期格式无效（需 YYYY-MM-DD）"
			out = append(out, pr)
			continue
		}
		item, ok := ctx.ItemsByCode[strings.ToUpper(pr.ItemCode)]
		if !ok {
			pr.Valid = false
			pr.ErrorMsg = fmt.Sprintf("未找到项目代码 %q", pr.ItemCode)
			out = append(out, pr)
			continue
		}
		pr.TestItemID = item.ID

		// 查找批号：优先精确匹配 item+level+lotNo，若文件未填 lotNo 则按 item+level 匹配当前在用批号
		lotKey := fmt.Sprintf("%d|%s|%s", item.ID, pr.LevelName, pr.LotNo)
		lot, ok := ctx.LotsByItemKey[lotKey]
		if !ok && pr.LotNo == "" {
			lot, ok = ctx.LotsByItemKey[fmt.Sprintf("%d|%s|", item.ID, pr.LevelName)]
		}
		if !ok {
			pr.Valid = false
			pr.ErrorMsg = fmt.Sprintf("未匹配到质控水平/批号(%s / %s)", pr.LevelName, pr.LotNo)
			out = append(out, pr)
			continue
		}
		pr.QCLotID = lot.ID
		if pr.LotNo == "" {
			pr.LotNo = lot.LotNo
		}

		if pr.RawValue == "" {
			pr.Valid = false
			pr.ErrorMsg = "测定结果为空"
			out = append(out, pr)
			continue
		}

		numStr := getVal(row, "numeric_value")
		if item.DataType.IsNumeric() {
			target := numStr
			if target == "" {
				target = pr.RawValue
			}
			v, err := strconv.ParseFloat(target, 64)
			if err != nil {
				pr.Valid = false
				pr.ErrorMsg = fmt.Sprintf("定量结果 %q 不是有效数字", target)
				out = append(out, pr)
				continue
			}
			pr.NumericValue = &v
		} else if numStr != "" {
			if v, err := strconv.ParseFloat(numStr, 64); err == nil {
				pr.NumericValue = &v
			}
		}

		dupKey := fmt.Sprintf("%d|%s|%d", lot.ID, pr.MeasuredAt, pr.BatchNo)
		if ctx.ExistingKeys[dupKey] {
			pr.Duplicate = true
		}
		out = append(out, pr)
	}
	return out
}

func normalizeDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "/", "-")
	for _, layout := range []string{"2006-01-02", "2006-1-2", "20060102"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// ExportMonthlyXLSX 将月度统计汇总、质控明细及失控记录导出为多工作表 Excel。
func ExportMonthlyXLSX(month, instrumentName string, stats []model.LotStats, records []model.QCRecord, events []model.OutOfControlEvent) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	// Sheet 1: 统计汇总
	s1 := f.GetSheetName(0)
	_ = f.SetSheetName(s1, "月度汇总")
	s1 = "月度汇总"
	sumHeaders := []string{"项目代码", "项目名称", "类型", "水平", "批号", "靶值/预期", "标定SD", "总测次", "剔除数", "有效N", "实测均值", "实测SD", "CV%", "允许CV%", "Bias%", "Sigma", "在控率%"}
	for i, h := range sumHeaders {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(s1, c, h)
	}
	for r, st := range stats {
		row := r + 2
		target := st.ExpectedValue
		if st.DataType.IsNumeric() {
			target = fmt.Sprintf("%.3f", st.TargetMean)
		}
		vals := []any{
			st.TestItemCode, st.TestItemName, st.DataType, st.LevelName, st.LotNo,
			target, st.TargetSD, st.TotalCount, st.ExcludedCount, st.ValidCount,
			ptrFloatStr(st.Mean, "%.3f"), ptrFloatStr(st.SD, "%.3f"),
			ptrFloatStr(st.CVPercent, "%.2f"), st.AllowedCV,
			ptrFloatStr(st.BiasPercent, "%.2f"), ptrFloatStr(st.Sigma, "%.2f"),
			fmt.Sprintf("%.2f", st.InControlRate),
		}
		for cIdx, v := range vals {
			c, _ := excelize.CoordinatesToCellName(cIdx+1, row)
			_ = f.SetCellValue(s1, c, v)
		}
	}

	// Sheet 2: 质控明细
	s2 := "质控明细"
	_, _ = f.NewSheet(s2)
	recHeaders := []string{"日期", "批次", "类型", "水平", "批号", "结果", "数值", "Z分数", "状态", "触发规则", "是否剔除", "操作人", "备注"}
	for i, h := range recHeaders {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(s2, c, h)
	}
	for r, rec := range records {
		row := r + 2
		vals := []any{
			rec.MeasuredAt, rec.BatchNo, rec.RunType, rec.LevelName, rec.LotNo,
			rec.RawValue, ptrFloatStr(rec.NumericValue, "%.3f"), ptrFloatStr(rec.ZScore, "%.2f"),
			rec.Status, strings.Join(rec.ViolatedRules, ","), rec.ExcludedFromStats, rec.OperatorName, rec.Note,
		}
		for cIdx, v := range vals {
			c, _ := excelize.CoordinatesToCellName(cIdx+1, row)
			_ = f.SetCellValue(s2, c, v)
		}
	}

	// Sheet 3: 失控处理记录
	s3 := "失控处理记录"
	_, _ = f.NewSheet(s3)
	evHeaders := []string{"日期", "项目", "水平", "批号", "结果", "触发规则", "误差类型", "原因分类", "原因分析", "纠正措施", "处理人", "审核人", "状态"}
	for i, h := range evHeaders {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(s3, c, h)
	}
	for r, ev := range events {
		row := r + 2
		vals := []any{
			ev.MeasuredAt, ev.TestItemName, ev.LevelName, ev.LotNo, ev.RawValue,
			strings.Join(ev.ViolatedRules, ","), ev.ErrorType, ev.CauseCategory,
			ev.CauseDetail, ev.CorrectiveAction, ev.HandlerName, ev.ReviewerName, ev.Status,
		}
		for cIdx, v := range vals {
			c, _ := excelize.CoordinatesToCellName(cIdx+1, row)
			_ = f.SetCellValue(s3, c, v)
		}
	}

	_ = month
	_ = instrumentName

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("write export xlsx: %w", err)
	}
	return buf.Bytes(), nil
}

func ptrFloatStr(v *float64, layout string) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf(layout, *v)
}

// InstrumentExportBundle 全科室打包导出单台仪器的数据包。
type InstrumentExportBundle struct {
	InstrumentName string
	SectionName    string
	Stats          []model.LotStats
	Events         []model.OutOfControlEvent
}

// ExportAllMonthlyXLSX 导出全科室多工作表 Excel（首表全科汇总 + 每台仪器独立汇总 Sheet）。
func ExportAllMonthlyXLSX(month string, bundles []InstrumentExportBundle) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	s1 := f.GetSheetName(0)
	_ = f.SetSheetName(s1, "全科月度汇总")
	s1 = "全科月度汇总"
	headers := []string{"专业组", "仪器", "项目代码", "项目名称", "水平", "批号", "靶值/预期", "有效N", "实测均值", "实测SD", "CV%", "允许CV%", "Bias%", "Sigma", "在控率%"}
	for i, h := range headers {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(s1, c, h)
	}

	rowIdx := 2
	for _, b := range bundles {
		for _, st := range b.Stats {
			target := st.ExpectedValue
			if st.DataType.IsNumeric() {
				target = fmt.Sprintf("%.3f", st.TargetMean)
			}
			vals := []any{
				b.SectionName, b.InstrumentName, st.TestItemCode, st.TestItemName, st.LevelName, st.LotNo,
				target, st.ValidCount, ptrFloatStr(st.Mean, "%.3f"), ptrFloatStr(st.SD, "%.3f"),
				ptrFloatStr(st.CVPercent, "%.2f"), st.AllowedCV, ptrFloatStr(st.BiasPercent, "%.2f"),
				ptrFloatStr(st.Sigma, "%.2f"), fmt.Sprintf("%.2f", st.InControlRate),
			}
			for cIdx, v := range vals {
				c, _ := excelize.CoordinatesToCellName(cIdx+1, rowIdx)
				_ = f.SetCellValue(s1, c, v)
			}
			rowIdx++
		}

		// 每台仪器独立工作表（Sheet 名最多 31 字符且禁用非法字符）
		sheetName := sanitizeSheetName(b.InstrumentName)
		if _, err := f.NewSheet(sheetName); err == nil {
			instHeaders := []string{"项目代码", "项目名称", "水平", "批号", "靶值/预期", "有效N", "实测均值", "实测SD", "CV%", "Bias%", "Sigma", "在控率%"}
			for i, h := range instHeaders {
				c, _ := excelize.CoordinatesToCellName(i+1, 1)
				_ = f.SetCellValue(sheetName, c, h)
			}
			for r, st := range b.Stats {
				target := st.ExpectedValue
				if st.DataType.IsNumeric() {
					target = fmt.Sprintf("%.3f", st.TargetMean)
				}
				vals := []any{
					st.TestItemCode, st.TestItemName, st.LevelName, st.LotNo, target, st.ValidCount,
					ptrFloatStr(st.Mean, "%.3f"), ptrFloatStr(st.SD, "%.3f"), ptrFloatStr(st.CVPercent, "%.2f"),
					ptrFloatStr(st.BiasPercent, "%.2f"), ptrFloatStr(st.Sigma, "%.2f"), fmt.Sprintf("%.2f", st.InControlRate),
				}
				for cIdx, v := range vals {
					c, _ := excelize.CoordinatesToCellName(cIdx+1, r+2)
					_ = f.SetCellValue(sheetName, c, v)
				}
			}
		}
	}

	_ = month
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("write all monthly xlsx: %w", err)
	}
	return buf.Bytes(), nil
}

func sanitizeSheetName(name string) string {
	r := strings.NewReplacer(":", "", "\\", "", "/", "", "?", "", "*", "", "[", "", "]", "")
	s := strings.TrimSpace(r.Replace(name))
	if s == "" {
		s = "仪器"
	}
	runes := []rune(s)
	if len(runes) > 28 {
		return string(runes[:28])
	}
	return s
}
