package api

import (
	"context"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
)

type OkResponse struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

func (s *Server) registerV2PublicRoutes(hapi huma.API) {
	huma.Get(hapi, "/api/v2/instruments", s.v2ListInstruments)
	huma.Get(hapi, "/api/v2/items", s.v2ListItems)
	huma.Get(hapi, "/api/v2/lots", s.v2ListLots)
	huma.Get(hapi, "/api/v2/lots/{id}/target-history", s.v2LotTargetHistory)
	huma.Post(hapi, "/api/v2/lots/{id}/apply-target", s.v2ApplyLotTarget)

	huma.Get(hapi, "/api/v2/records", s.v2ListRecords)
	huma.Post(hapi, "/api/v2/records/batch", s.v2BatchRecords)

	huma.Get(hapi, "/api/v2/ooc-events", s.v2ListOOCEvents)
	huma.Put(hapi, "/api/v2/ooc-events/{id}", s.v2HandleOOCEvent)
	huma.Post(hapi, "/api/v2/ooc-events/{id}/retest", s.v2RetestOOCEvent)
	huma.Post(hapi, "/api/v2/ooc-events/{id}/review", s.v2ReviewOOCEvent)

	huma.Get(hapi, "/api/v2/events", s.v2ListEvents)
	huma.Post(hapi, "/api/v2/events", s.v2CreateEvent)
	huma.Delete(hapi, "/api/v2/events/{id}", s.v2DeleteEvent)

	huma.Get(hapi, "/api/v2/reports/monthly", s.v2MonthlyReport)
}

type V2InstrumentsInput struct {
	Q      string `query:"q"`
	Limit  int    `query:"limit" default:"500"`
	Offset int    `query:"offset" default:"0"`
}

type V2InstrumentsOutput struct {
	Body struct {
		Total       int                `json:"total"`
		Instruments []model.Instrument `json:"instruments"`
	}
}

func (s *Server) v2ListInstruments(ctx context.Context, in *V2InstrumentsInput) (*V2InstrumentsOutput, error) {
	list, err := s.Store.ListActiveInstruments(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询仪器失败", err)
	}
	if q := strings.ToLower(strings.TrimSpace(in.Q)); q != "" {
		filtered := make([]model.Instrument, 0)
		for _, inst := range list {
			if strings.Contains(strings.ToLower(inst.Name), q) ||
				strings.Contains(strings.ToLower(inst.SectionName), q) ||
				strings.Contains(strings.ToLower(inst.Model), q) {
				filtered = append(filtered, inst)
			}
		}
		list = filtered
	}
	total := len(list)
	limit := min(max(in.Limit, 1), 2000)
	offset := max(in.Offset, 0)
	if offset >= total {
		list = []model.Instrument{}
	} else {
		end := min(offset+limit, total)
		list = list[offset:end]
	}
	out := &V2InstrumentsOutput{}
	out.Body.Total = total
	out.Body.Instruments = list
	return out, nil
}

type V2ItemsInput struct {
	InstrumentID int64  `query:"instrument_id"`
	Q            string `query:"q"`
	Limit        int    `query:"limit" default:"500"`
	Offset       int    `query:"offset" default:"0"`
}
type V2ItemsOutput struct {
	Body struct {
		Items []model.TestItem `json:"items"`
	}
}

func (s *Server) v2ListItems(ctx context.Context, in *V2ItemsInput) (*V2ItemsOutput, error) {
	q := `SELECT ` + db.TestItemSelectCols + ` FROM test_items WHERE active = 1`
	var args []any
	if in.InstrumentID > 0 {
		q += ` AND instrument_id = ?`
		args = append(args, in.InstrumentID)
	}
	if kw := strings.TrimSpace(in.Q); kw != "" {
		q += ` AND (code LIKE ? OR name LIKE ?)`
		like := "%" + kw + "%"
		args = append(args, like, like)
	}
	limit := min(max(in.Limit, 1), 2000)
	offset := max(in.Offset, 0)
	q += ` ORDER BY id ASC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.Store.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询项目失败", err)
	}
	items, err := db.CollectRows(rows, db.ScanTestItem)
	if err != nil {
		return nil, huma.Error500InternalServerError("解析项目失败", err)
	}
	out := &V2ItemsOutput{}
	out.Body.Items = items
	return out, nil
}

type V2LotsInput struct {
	TestItemID int64 `query:"test_item_id"`
}
type V2LotsOutput struct {
	Body struct {
		Lots []model.QCLot `json:"lots"`
	}
}

func (s *Server) v2ListLots(ctx context.Context, in *V2LotsInput) (*V2LotsOutput, error) {
	q := db.QCLotSelectSQL
	var args []any
	if in.TestItemID > 0 {
		q += ` WHERE test_item_id = ?`
		args = append(args, in.TestItemID)
	}
	q += ` ORDER BY test_item_id ASC, level_order ASC, id ASC`
	rows, err := s.Store.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询批号失败", err)
	}
	defer rows.Close()
	out := &V2LotsOutput{}
	out.Body.Lots = make([]model.QCLot, 0)
	for rows.Next() {
		if l, err := db.ScanQCLot(rows); err == nil {
			out.Body.Lots = append(out.Body.Lots, l)
		}
	}
	return out, nil
}

type V2LotIDInput struct {
	ID int64 `path:"id"`
}
type V2TargetHistoryOutput struct {
	Body struct {
		History []model.LotTargetHistory `json:"history"`
	}
}

func (s *Server) v2LotTargetHistory(ctx context.Context, in *V2LotIDInput) (*V2TargetHistoryOutput, error) {
	hist, err := s.Store.QueryLotTargetHistory(ctx, in.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询靶值履历失败", err)
	}
	out := &V2TargetHistoryOutput{}
	out.Body.History = hist
	return out, nil
}

type V2ApplyTargetInput struct {
	ID   int64 `path:"id"`
	Body struct {
		TargetMean float64 `json:"target_mean"`
		TargetSD   float64 `json:"target_sd"`
		ChangedBy  string  `json:"changed_by"`
		SourceDesc string  `json:"source_desc"`
	}
}

func (s *Server) v2ApplyLotTarget(ctx context.Context, in *V2ApplyTargetInput) (*OkResponse, error) {
	if err := s.Store.ApplyLotTarget(ctx, in.ID, in.Body.TargetMean, in.Body.TargetSD, in.Body.ChangedBy, in.Body.SourceDesc); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	out := &OkResponse{}
	out.Body.OK = true
	return out, nil
}

type V2RecordsInput struct {
	TestItemID int64  `query:"test_item_id"`
	StartDate  string `query:"start_date"`
	EndDate    string `query:"end_date"`
	Limit      int    `query:"limit" default:"500"`
	Offset     int    `query:"offset" default:"0"`
}
type V2RecordsOutput struct {
	Body struct {
		Total   int              `json:"total"`
		Records []model.QCRecord `json:"records"`
	}
}

func (s *Server) v2ListRecords(ctx context.Context, in *V2RecordsInput) (*V2RecordsOutput, error) {
	if in.TestItemID <= 0 {
		return nil, huma.Error400BadRequest("请提供有效的 test_item_id")
	}
	recs, err := s.Store.QueryRecordsByItem(ctx, in.TestItemID, in.StartDate, in.EndDate)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询质控记录失败", err)
	}
	total := len(recs)
	limit := min(max(in.Limit, 1), 2000)
	offset := max(in.Offset, 0)
	if offset >= total {
		recs = []model.QCRecord{}
	} else {
		end := min(offset+limit, total)
		recs = recs[offset:end]
	}
	out := &V2RecordsOutput{}
	out.Body.Total = total
	out.Body.Records = recs
	return out, nil
}

type V2BatchRecordsInput struct {
	Body db.BatchInsertInput
}

func (s *Server) v2BatchRecords(ctx context.Context, in *V2BatchRecordsInput) (*V2RecordsOutput, error) {
	recs, err := s.Store.BatchInsertRecords(ctx, in.Body)
	if err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	out := &V2RecordsOutput{}
	out.Body.Records = recs
	return out, nil
}

type V2OOCListInput struct {
	Status string `query:"status"`
	Month  string `query:"month"`
	Limit  int    `query:"limit" default:"200"`
	Offset int    `query:"offset" default:"0"`
}
type V2OOCListOutput struct {
	Body struct {
		Events []model.OutOfControlEvent `json:"events"`
	}
}

func (s *Server) v2ListOOCEvents(ctx context.Context, in *V2OOCListInput) (*V2OOCListOutput, error) {
	q := db.OOCEventSelectSQL + ` WHERE 1=1`
	var args []any
	if in.Status != "" {
		q += ` AND e.status = ?`
		args = append(args, in.Status)
	}
	if in.Month != "" {
		q += ` AND substr(r.measured_at, 1, 7) = ?`
		args = append(args, in.Month)
	}
	limit := min(max(in.Limit, 1), 1000)
	offset := max(in.Offset, 0)
	q += ` ORDER BY r.measured_at DESC, e.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.Store.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询失控事件失败", err)
	}
	evs, err := db.CollectRows(rows, db.ScanOOCEvent)
	if err != nil {
		return nil, huma.Error500InternalServerError("解析失控事件失败", err)
	}
	out := &V2OOCListOutput{}
	out.Body.Events = evs
	return out, nil
}

type V2HandleOOCInput struct {
	ID   int64 `path:"id"`
	Body db.HandleOOCInput
}

func (s *Server) v2HandleOOCEvent(ctx context.Context, in *V2HandleOOCInput) (*OkResponse, error) {
	if err := s.Store.HandleOOCEvent(ctx, in.ID, in.Body); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	out := &OkResponse{}
	out.Body.OK = true
	return out, nil
}

type V2RetestOOCInput struct {
	ID   int64 `path:"id"`
	Body struct {
		RawValue     string `json:"raw_value"`
		OperatorName string `json:"operator_name"`
		Note         string `json:"note"`
	}
}
type V2RecordOutput struct {
	Body model.QCRecord
}

func (s *Server) v2RetestOOCEvent(ctx context.Context, in *V2RetestOOCInput) (*V2RecordOutput, error) {
	rec, err := s.Store.RetestOOCEvent(ctx, in.ID, in.Body.RawValue, in.Body.OperatorName, in.Body.Note)
	if err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	return &V2RecordOutput{Body: rec}, nil
}

type V2ReviewOOCInput struct {
	ID   int64 `path:"id"`
	Body struct {
		ReviewerName string `json:"reviewer_name"`
	}
}

func (s *Server) v2ReviewOOCEvent(ctx context.Context, in *V2ReviewOOCInput) (*OkResponse, error) {
	if strings.TrimSpace(in.Body.ReviewerName) == "" {
		return nil, huma.Error400BadRequest("请填写复核人")
	}
	res, err := s.Store.DB.ExecContext(ctx, `
		UPDATE out_of_control_events
		SET reviewer_name=?, status='reviewed', reviewed_at=datetime('now','localtime'), updated_at=datetime('now','localtime')
		WHERE id=?`, strings.TrimSpace(in.Body.ReviewerName), in.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("复核失败", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, huma.Error404NotFound("失控事件不存在")
	}
	out := &OkResponse{}
	out.Body.OK = true
	return out, nil
}

type V2EventsInput struct {
	InstrumentID int64 `query:"instrument_id"`
}
type V2EventsOutput struct {
	Body struct {
		Events []model.QCEvent `json:"events"`
	}
}

func (s *Server) v2ListEvents(ctx context.Context, in *V2EventsInput) (*V2EventsOutput, error) {
	q := `SELECT id, instrument_id, test_item_id, event_date, event_type, note, operator_name FROM qc_events WHERE 1=1`
	var args []any
	if in.InstrumentID > 0 {
		q += ` AND instrument_id = ?`
		args = append(args, in.InstrumentID)
	}
	q += ` ORDER BY event_date DESC, id DESC LIMIT 200`
	rows, err := s.Store.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询事件失败", err)
	}
	defer rows.Close()
	out := &V2EventsOutput{}
	out.Body.Events = make([]model.QCEvent, 0)
	for rows.Next() {
		var ev model.QCEvent
		if rows.Scan(&ev.ID, &ev.InstrumentID, &ev.TestItemID, &ev.EventDate, &ev.EventType, &ev.Note, &ev.OperatorName) == nil {
			out.Body.Events = append(out.Body.Events, ev)
		}
	}
	return out, nil
}

type V2CreateEventInput struct {
	Body struct {
		InstrumentID int64  `json:"instrument_id"`
		TestItemID   *int64 `json:"test_item_id,omitempty"`
		EventDate    string `json:"event_date"`
		EventType    string `json:"event_type"`
		Note         string `json:"note"`
		OperatorName string `json:"operator_name"`
	}
}
type V2EventOutput struct {
	Body model.QCEvent
}

func (s *Server) v2CreateEvent(ctx context.Context, in *V2CreateEventInput) (*V2EventOutput, error) {
	if in.Body.InstrumentID <= 0 || strings.TrimSpace(in.Body.EventDate) == "" || strings.TrimSpace(in.Body.EventType) == "" {
		return nil, huma.Error400BadRequest("请提供仪器ID、事件日期与事件类型")
	}
	res, err := s.Store.DB.ExecContext(ctx, `
		INSERT INTO qc_events(instrument_id, test_item_id, event_date, event_type, note, operator_name)
		VALUES (?, ?, ?, ?, ?, ?)`,
		in.Body.InstrumentID, in.Body.TestItemID, strings.TrimSpace(in.Body.EventDate), strings.TrimSpace(in.Body.EventType), strings.TrimSpace(in.Body.Note), strings.TrimSpace(in.Body.OperatorName))
	if err != nil {
		return nil, huma.Error500InternalServerError("创建事件失败", err)
	}
	id, _ := res.LastInsertId()
	return &V2EventOutput{Body: model.QCEvent{
		ID:           id,
		InstrumentID: in.Body.InstrumentID,
		TestItemID:   in.Body.TestItemID,
		EventDate:    in.Body.EventDate,
		EventType:    in.Body.EventType,
		Note:         in.Body.Note,
		OperatorName: in.Body.OperatorName,
	}}, nil
}

func (s *Server) v2DeleteEvent(ctx context.Context, in *V2LotIDInput) (*OkResponse, error) {
	if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM qc_events WHERE id = ?`, in.ID); err != nil {
		return nil, huma.Error500InternalServerError("删除事件失败", err)
	}
	out := &OkResponse{}
	out.Body.OK = true
	return out, nil
}

type V2MonthlyReportInput struct {
	InstrumentID int64  `query:"instrument_id"`
	Month        string `query:"month"`
}
type V2MonthlyReportOutput struct {
	Body struct {
		Month          string           `json:"month"`
		InstrumentName string           `json:"instrument_name"`
		Stats          []model.LotStats `json:"stats"`
		Narrative      string           `json:"narrative"`
	}
}

func (s *Server) v2MonthlyReport(ctx context.Context, in *V2MonthlyReportInput) (*V2MonthlyReportOutput, error) {
	if in.InstrumentID <= 0 || len(in.Month) != 7 {
		return nil, huma.Error400BadRequest("请提供有效仪器 ID 与月份 (YYYY-MM)")
	}
	sum, err := s.Store.BuildMonthlySummary(ctx, in.InstrumentID, in.Month)
	if err != nil {
		return nil, huma.Error404NotFound(err.Error())
	}
	out := &V2MonthlyReportOutput{}
	out.Body.Month = sum.Month
	out.Body.InstrumentName = sum.InstrumentName
	out.Body.Stats = sum.Stats
	out.Body.Narrative = sum.Narrative
	return out, nil
}
