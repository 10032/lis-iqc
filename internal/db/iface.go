package db

import (
	"context"

	"lis-iqc/internal/model"
)

// Repository 定义数据访问抽象契约，便于单机 SQLite 平滑演进至多租户 PostgreSQL 集群。
type Repository interface {
	ListActiveInstruments(ctx context.Context) ([]model.Instrument, error)
	QueryActiveItemsByInstrument(ctx context.Context, instID int64) ([]model.TestItem, error)
	QueryLotsByItem(ctx context.Context, itemID int64) ([]model.QCLot, error)
	QueryRecordsByItem(ctx context.Context, itemID int64, startDate, endDate string) ([]model.QCRecord, error)
	QueryLotTargetHistory(ctx context.Context, lotID int64) ([]model.LotTargetHistory, error)
	BatchInsertRecords(ctx context.Context, req BatchInsertInput) ([]model.QCRecord, error)
	ApplyLotTarget(ctx context.Context, lotID int64, mean, sd float64, changedBy, sourceDesc string) error
	HandleOOCEvent(ctx context.Context, eventID int64, req HandleOOCInput) error
	RetestOOCEvent(ctx context.Context, eventID int64, rawValue, operatorName, note string) (model.QCRecord, error)
	BuildMonthlySummary(ctx context.Context, instID int64, month string) (MonthlySummary, error)
	VerifyReviewerPin(ctx context.Context, reviewerName, pin string) error
}

var _ Repository = (*Store)(nil)
