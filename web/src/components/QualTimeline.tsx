import React from 'react';
import type { QCLot, QCRecord, TestItem } from '../api/client';

interface QualTimelineProps {
  item: TestItem;
  lots: QCLot[];
  records: QCRecord[];
  onSelectRecord?: (rec: QCRecord) => void;
}

export const QualTimeline: React.FC<QualTimelineProps> = ({ item, lots, records, onSelectRecord }) => {
  const hasNumeric = records.some((r) => r.numeric_value !== null);

  if (records.length === 0) {
    return (
      <div className="flex h-36 items-center justify-center rounded-xl border border-dashed border-[#D8DCE3] bg-[#F8F9FB] text-sm text-[#667085]">
        当前区间暂无{item.data_type === 'qualitative' ? '定性' : '半定量'}质控记录
      </div>
    );
  }

  return (
    <div className="space-y-4">
      {/* 按水平分组的状态时间轴 */}
      <div className="space-y-3">
        {lots.map((lot) => {
          const lotRecs = records.filter((r) => r.qc_lot_id === lot.id);
          if (lotRecs.length === 0 && !lot.active) return null;
          return (
            <div key={lot.id} className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
              <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                <span className="font-semibold text-[#111318]">
                  {lot.level_name} <span className="font-normal text-[#667085]">(批号: {lot.lot_no})</span>
                </span>
                <span className="text-[#475467]">
                  预期结果: <strong className="text-[#111318]">{lot.expected_value || '-'}</strong>
                  {item.data_type === 'semi_quantitative' && ` (允许 ±${item.semi_tolerance} 级)`}
                </span>
              </div>

              <div className="flex flex-wrap gap-1.5">
                {lotRecs.map((rec) => {
                  const isOOC = rec.status === 'out_of_control';
                  return (
                    <button
                      key={rec.id}
                      type="button"
                      onClick={() => onSelectRecord?.(rec)}
                      title={`${rec.measured_at} (第${rec.batch_no}批): ${rec.raw_value}${rec.numeric_value !== null ? ` [${rec.numeric_value}]` : ''}`}
                      className={`flex flex-col items-center rounded-lg border px-2.5 py-1 text-[11px] tabular-nums transition-colors ${
                        isOOC
                          ? 'border-red-200 bg-red-50 text-red-700 hover:bg-red-100/70'
                          : 'border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100/70'
                      } ${rec.excluded_from_stats ? 'opacity-50 line-through' : ''}`}
                    >
                      <span className="text-[10px] text-[#667085]">{rec.measured_at.slice(5)}</span>
                      <span className="font-semibold">{rec.raw_value}</span>
                    </button>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>

      {/* 若存在 S/CO / OD / Ct 原始数值，附带辅助趋势图 */}
      {hasNumeric && <NumericSubChart lots={lots} records={records} unit={item.unit || '原始数值'} />}
    </div>
  );
};

const NumericSubChart: React.FC<{ lots: QCLot[]; records: QCRecord[]; unit: string }> = ({ lots, records, unit }) => {
  const pts = records.filter((r) => r.numeric_value !== null);
  if (pts.length === 0) return null;

  const vals = pts.map((p) => p.numeric_value as number);
  const minV = Math.min(...vals);
  const maxV = Math.max(...vals);
  const span = maxV - minV || 1;
  const width = 760;
  const height = 160;
  const padL = 48;
  const padR = 20;
  const padT = 16;
  const padB = 24;
  const plotW = width - padL - padR;
  const plotH = height - padT - padB;

  const colors = ['#18181B', '#0F766E', '#6366F1'];

  return (
    <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
      <div className="mb-1.5 text-xs font-medium text-[#475467]">附带原始数值趋势图（{unit}）</div>
      <svg viewBox={`0 0 ${width} ${height}`} className="w-full">
        <rect x={padL} y={padT} width={plotW} height={plotH} fill="none" stroke="#E4E7EC" />
        {[0, 0.5, 1].map((t) => {
          const y = padT + t * plotH;
          const v = maxV - t * span;
          return (
            <g key={t}>
              <line x1={padL} y1={y} x2={padL + plotW} y2={y} stroke="#F1F3F6" />
              <text x={padL - 6} y={y + 3} textAnchor="end" fontSize="9.5" fill="#667085" className="tabular-nums">
                {v.toFixed(2)}
              </text>
            </g>
          );
        })}
        {lots.map((lot, lIdx) => {
          const lotPts = pts.filter((p) => p.qc_lot_id === lot.id);
          if (lotPts.length === 0) return null;
          const color = colors[lIdx % colors.length];
          const coords = lotPts.map((p, i) => {
            const x = lotPts.length <= 1 ? padL + plotW / 2 : padL + (i / (lotPts.length - 1)) * plotW;
            const y = padT + ((maxV - (p.numeric_value as number)) / span) * plotH;
            return { x, y, rec: p };
          });
          return (
            <g key={lot.id}>
              <polyline
                fill="none"
                stroke={color}
                strokeWidth={1.5}
                points={coords.map((c) => `${c.x},${c.y}`).join(' ')}
              />
              {coords.map((c) => (
                <circle
                  key={c.rec.id}
                  cx={c.x}
                  cy={c.y}
                  r={3}
                  fill={c.rec.status === 'out_of_control' ? '#DC2626' : color}
                />
              ))}
            </g>
          );
        })}
      </svg>
    </div>
  );
};
