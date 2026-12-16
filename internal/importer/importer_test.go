package importer

import (
	"testing"

	"lis-iqc/internal/model"
)

func TestBuildAndParseTemplateXLSX(t *testing.T) {
	t.Parallel()
	data, err := BuildStandardTemplateXLSX()
	if err != nil {
		t.Fatalf("BuildStandardTemplateXLSX: %v", err)
	}
	table, err := ParseSpreadsheet("template.xlsx", data)
	if err != nil {
		t.Fatalf("ParseSpreadsheet xlsx: %v", err)
	}
	if len(table.Rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(table.Rows))
	}

	ctx := LookupContext{
		ItemsByCode: map[string]model.TestItem{
			"GLU":       {ID: 1, Code: "GLU", DataType: model.DataTypeQuantitative},
			"HBSAG":     {ID: 2, Code: "HBsAg", DataType: model.DataTypeQualitative},
			"URINE-PRO": {ID: 3, Code: "URINE-PRO", DataType: model.DataTypeSemiQuantitative},
		},
		LotsByItemKey: map[string]model.QCLot{
			"1|水平1|LOT2026A":  {ID: 10, TestItemID: 1, LevelName: "水平1", LotNo: "LOT2026A"},
			"2|阳性质控|IMM2026P": {ID: 20, TestItemID: 2, LevelName: "阳性质控", LotNo: "IMM2026P"},
			"3|弱阳性|URI2026W":  {ID: 30, TestItemID: 3, LevelName: "弱阳性", LotNo: "URI2026W"},
		},
		ExistingKeys: map[string]bool{
			"10|2026-12-01|1": true,
		},
	}

	preview := MapAndValidate(table, DefaultMapping(), ctx, "默认操作员")
	if len(preview) != 3 {
		t.Fatalf("got %d preview rows, want 3", len(preview))
	}
	for _, r := range preview {
		if !r.Valid {
			t.Errorf("row %d expected valid, got err: %s", r.RowNum, r.ErrorMsg)
		}
	}
	if !preview[0].Duplicate {
		t.Errorf("row 0 expected duplicate=true")
	}
}

func TestParseCSVWithBOMAndCustomMapping(t *testing.T) {
	t.Parallel()
	csvContent := "\xEF\xBB\xBFDate,Code,Lvl,Val\n2026/12/2,GLU,L1,5.61\n"
	table, err := ParseSpreadsheet("lis.csv", []byte(csvContent))
	if err != nil {
		t.Fatalf("ParseSpreadsheet csv: %v", err)
	}
	mapping := map[string]string{
		"measured_at": "Date",
		"item_code":   "Code",
		"level_name":  "Lvl",
		"raw_value":   "Val",
	}
	ctx := LookupContext{
		ItemsByCode: map[string]model.TestItem{
			"GLU": {ID: 1, Code: "GLU", DataType: model.DataTypeQuantitative},
		},
		LotsByItemKey: map[string]model.QCLot{
			"1|L1|": {ID: 11, TestItemID: 1, LevelName: "L1", LotNo: "LOT1"},
		},
		ExistingKeys: map[string]bool{},
	}
	preview := MapAndValidate(table, mapping, ctx, "李四")
	if len(preview) != 1 || !preview[0].Valid || preview[0].MeasuredAt != "2026-12-02" || preview[0].NumericValue == nil || *preview[0].NumericValue != 5.61 {
		t.Fatalf("unexpected csv preview: %+v", preview)
	}
}
