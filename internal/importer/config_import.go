package importer

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"lis-iqc/internal/model"
)

// ConfigHeaders 基础配置批量导入模板表头。
var ConfigHeaders = []string{
	"专业组",
	"仪器名称",
	"型号",
	"项目代码",
	"项目名称",
	"单位",
	"类型",
	"允许CV%",
	"TEa%",
	"水平",
	"批号",
	"靶值或预期",
	"SD",
	"有效期",
}

// ConfigRow 单行配置导入数据。
type ConfigRow struct {
	RowNum         int            `json:"row_num"`
	SectionName    string         `json:"section_name"`
	InstrumentName string         `json:"instrument_name"`
	Model          string         `json:"model"`
	Code           string         `json:"code"`
	Name           string         `json:"name"`
	Unit           string         `json:"unit"`
	DataType       model.DataType `json:"data_type"`
	AllowedCV      float64        `json:"allowed_cv"`
	TEaPercent     float64        `json:"tea_percent"`
	LevelName      string         `json:"level_name"`
	LotNo          string         `json:"lot_no"`
	TargetMean     float64        `json:"target_mean"`
	TargetSD       float64        `json:"target_sd"`
	ExpectedValue  string         `json:"expected_value"`
	ExpiryDate     string         `json:"expiry_date"`
}

// BuildConfigTemplateXLSX 生成基础配置批量导入 Excel 模板。
func BuildConfigTemplateXLSX() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for i, h := range ConfigHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	examples := [][]any{
		{"生化组", "AU5800 全自动生化仪", "Beckman AU5800", "GLU", "葡萄糖", "mmol/L", "定量", 2.5, 7.0, "水平1", "GLU2612L", 5.50, 0.11, "2027-06-30"},
		{"生化组", "AU5800 全自动生化仪", "Beckman AU5800", "GLU", "葡萄糖", "mmol/L", "定量", 2.5, 7.0, "水平2", "GLU2612H", 14.80, 0.30, "2027-06-30"},
		{"免疫组", "i2000SR 化学发光仪", "Abbott i2000SR", "HBsAg", "乙肝表面抗原", "S/CO", "定性", 0, 0, "阳性质控", "HB2612P", "阳性", 0, "2027-06-30"},
		{"临检组", "UF-5000 尿液分析仪", "Sysmex UF-5000", "URINE-PRO", "尿蛋白", "", "半定量", 0, 0, "弱阳性", "UP2612W", "1+", 0, "2027-06-30"},
	}
	for rIdx, row := range examples {
		for cIdx, v := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("write config template: %w", err)
	}
	return buf.Bytes(), nil
}

// ParseConfigSpreadsheet 解析基础配置导入文件。
func ParseConfigSpreadsheet(filename string, data []byte) ([]ConfigRow, error) {
	table, err := ParseSpreadsheet(filename, data)
	if err != nil {
		return nil, err
	}
	out := make([]ConfigRow, 0, len(table.Rows))
	for i, row := range table.Rows {
		rn := i + 2
		sec := strings.TrimSpace(row["专业组"])
		inst := strings.TrimSpace(row["仪器名称"])
		code := strings.TrimSpace(row["项目代码"])
		name := strings.TrimSpace(row["项目名称"])
		level := strings.TrimSpace(row["水平"])
		lotNo := strings.TrimSpace(row["批号"])
		if sec == "" || inst == "" || code == "" || name == "" || level == "" || lotNo == "" {
			return nil, fmt.Errorf("第 %d 行缺少必填列（专业组/仪器名称/项目代码/项目名称/水平/批号）", rn)
		}

		dtRaw := strings.TrimSpace(row["类型"])
		dt := model.DataTypeQuantitative
		switch dtRaw {
		case "定性", "纯定性", "qualitative":
			dt = model.DataTypeQualitative
		case "半定量", "滴度", "semi_quantitative":
			dt = model.DataTypeSemiQuantitative
		case "S/CO比值", "S/CO", "sco_cutoff":
			dt = model.DataTypeSCOCutoff
		case "PCR Ct", "Ct值", "pcr_ct":
			dt = model.DataTypePCRCt
		}

		allowedCV, _ := strconv.ParseFloat(strings.TrimSpace(row["允许CV%"]), 64)
		tea, _ := strconv.ParseFloat(strings.TrimSpace(row["TEa%"]), 64)
		targetRaw := strings.TrimSpace(row["靶值或预期"])
		sdVal, _ := strconv.ParseFloat(strings.TrimSpace(row["SD"]), 64)

		cr := ConfigRow{
			RowNum:         rn,
			SectionName:    sec,
			InstrumentName: inst,
			Model:          strings.TrimSpace(row["型号"]),
			Code:           code,
			Name:           name,
			Unit:           strings.TrimSpace(row["单位"]),
			DataType:       dt,
			AllowedCV:      allowedCV,
			TEaPercent:     tea,
			LevelName:      level,
			LotNo:          lotNo,
			ExpiryDate:     normalizeDate(row["有效期"]),
		}
		if dt.IsNumeric() && !(dt == model.DataTypePCRCt && sdVal <= 0 && targetRaw != "") {
			meanVal, err := strconv.ParseFloat(targetRaw, 64)
			if err != nil || sdVal <= 0 {
				return nil, fmt.Errorf("第 %d 行定量/S/CO/Ct项目靶值无效或 SD <= 0", rn)
			}
			cr.TargetMean = meanVal
			cr.TargetSD = sdVal
		} else {
			if targetRaw == "" {
				return nil, fmt.Errorf("第 %d 行非定量/阴性项目缺少预期结果", rn)
			}
			cr.ExpectedValue = targetRaw
		}
		out = append(out, cr)
	}
	return out, nil
}
