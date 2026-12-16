import React, { useEffect, useMemo, useRef, useState } from 'react';
import { flexRender, type SortingState } from '@tanstack/react-table';
import {
  getCoreRowModel,
  getFilteredRowModel,
  getSortedRowModel,
  legacyCreateColumnHelper,
  useLegacyTable,
  type LegacyColumnDef,
} from '@tanstack/react-table/legacy';
import { format, subDays } from 'date-fns';
import { ArrowUpDown, Calculator, CalendarPlus, Edit3, GitCompare, Search, ShieldCheck, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  dataTypeLabel,
  isNumericDataType,
  type Instrument,
  type LevelEWMA,
  type QCEvent,
  type QCLot,
  type QCRecord,
  type RiskDesignResult,
  type Section,
  type TestItem,
} from '../api/client';
import { CumulativeGrubbsModal, EventModal, ParallelCompareModal } from '../components/AnalysisModals';
import { useConfirm } from '../components/ConfirmProvider';
import { CrossComparePanel } from '../components/CrossComparePanel';
import { LJChart } from '../components/LJChart';
import { PowerCurveChart } from '../components/PowerCurveChart';
import { QualTimeline } from '../components/QualTimeline';
import { YoudenChart } from '../components/YoudenChart';
import { Badge } from '../components/ui/badge';
import { Button } from '../components/ui/button';
import { Input } from '../components/ui/input';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '../components/ui/sheet';

interface ChartsPageProps {
  operatorName: string;
  initialItemId?: number;
  initialHighlightIds?: number[];
  initialGrubbsLotId?: number;
  refreshKey: number;
  onDataChanged: () => void;
}

const columnHelper = legacyCreateColumnHelper<QCRecord>();

export const ChartsPage: React.FC<ChartsPageProps> = ({
  operatorName,
  initialItemId,
  initialHighlightIds = [],
  initialGrubbsLotId,
  refreshKey,
  onDataChanged,
}) => {
  const autoOpenedGrubbsRef = useRef<number>(0);
  const { confirm } = useConfirm();
  const [sections, setSections] = useState<Section[]>([]);
  const [instruments, setInstruments] = useState<Instrument[]>([]);
  const [items, setItems] = useState<TestItem[]>([]);
  const [lots, setLots] = useState<QCLot[]>([]);
  const [records, setRecords] = useState<QCRecord[]>([]);
  const [events, setEvents] = useState<QCEvent[]>([]);
  const [ewmaLevels, setEwmaLevels] = useState<LevelEWMA[]>([]);

  const [selectedItemId, setSelectedItemId] = useState<number>(initialItemId || 0);
  const [highlightIds, setHighlightIds] = useState<number[]>(initialHighlightIds);
  const [rangeMode, setRangeMode] = useState<'month' | '30d' | '90d' | 'custom'>('month');
  const [monthFilter, setMonthFilter] = useState<string>(() => format(new Date(), 'yyyy-MM'));
  const [customStart, setCustomStart] = useState<string>(() => format(subDays(new Date(), 29), 'yyyy-MM-dd'));
  const [customEnd, setCustomEnd] = useState<string>(() => format(new Date(), 'yyyy-MM-dd'));
  const [chartType, setChartType] = useState<'lj' | 'youden' | 'risk' | 'cross'>('lj');

  // 风险 QC 设计 (Parvin MaxE(Nuf) + 蒙特卡洛功效曲线)
  const [dailyPatients, setDailyPatients] = useState(200);
  const [targetENuf, setTargetENuf] = useState(1.0);
  const [riskResult, setRiskResult] = useState<RiskDesignResult | null>(null);
  const [riskLoading, setRiskLoading] = useState(false);

  // 弹窗状态（内部详情由 AnalysisModals 独立管理）
  const [evModalOpen, setEvModalOpen] = useState(false);
  const [cumLot, setCumLot] = useState<QCLot | null>(null);
  const [cmpOpen, setCmpOpen] = useState(false);

  // 右侧滑出 Sheet 抽屉（替代记录编辑 Modal）
  const [editRec, setEditRec] = useState<QCRecord | null>(null);
  const [editVal, setEditVal] = useState('');
  const [editDate, setEditDate] = useState('');
  const [editBatch, setEditBatch] = useState(1);
  const [editExcl, setEditExcl] = useState(false);
  const [editReagentLot, setEditReagentLot] = useState('');
  const [editNote, setEditNote] = useState('');

  // TanStack Table 状态
  const [sorting, setSorting] = useState<SortingState>([]);
  const [globalFilter, setGlobalFilter] = useState('');

  useEffect(() => {
    if (initialItemId) setSelectedItemId(initialItemId);
    if (initialHighlightIds.length > 0) setHighlightIds(initialHighlightIds);
  }, [initialItemId, initialHighlightIds]);

  const loadHierarchy = async () => {
    const [secs, insts, allItems] = await Promise.all([api.listSections(), api.listInstruments(), api.listItems()]);
    setSections(secs);
    setInstruments(insts);
    setItems(allItems);
    if (allItems.length > 0 && !allItems.some((i) => i.id === selectedItemId)) {
      setSelectedItemId(allItems[0].id);
    }
  };

  const getDateRange = () => {
    const now = new Date();
    if (rangeMode === '30d') {
      return { start: format(subDays(now, 29), 'yyyy-MM-dd'), end: format(now, 'yyyy-MM-dd') };
    }
    if (rangeMode === '90d') {
      return { start: format(subDays(now, 89), 'yyyy-MM-dd'), end: format(now, 'yyyy-MM-dd') };
    }
    if (rangeMode === 'custom') {
      return { start: customStart, end: customEnd };
    }
    return { start: `${monthFilter}-01`, end: `${monthFilter}-31` };
  };

  const loadItemData = async (itemId: number) => {
    const item = items.find((i) => i.id === itemId);
    if (!item) return;
    const { start, end } = getDateRange();
    const [l, r, ev, ewma] = await Promise.all([
      api.listLots(itemId),
      api.listRecords({ test_item_id: String(itemId), start_date: start, end_date: end }),
      api.listQCEvents(item.instrument_id, itemId),
      isNumericDataType(item.data_type)
        ? api.v2ItemEWMA(itemId, start, end).catch(() => ({ test_item_id: itemId, levels: [] }))
        : Promise.resolve({ test_item_id: itemId, levels: [] }),
    ]);
    setLots(l);
    setRecords(r);
    setEvents(ev);
    setEwmaLevels(ewma.levels || []);
    if (initialGrubbsLotId && autoOpenedGrubbsRef.current !== initialGrubbsLotId) {
      const targetLot = l.find((lot) => lot.id === initialGrubbsLotId);
      if (targetLot) {
        autoOpenedGrubbsRef.current = initialGrubbsLotId;
        setCumLot(targetLot);
      }
    }
  };

  useEffect(() => {
    void loadHierarchy();
  }, [refreshKey]);

  useEffect(() => {
    setRiskResult(null);
  }, [selectedItemId]);

  useEffect(() => {
    if (selectedItemId > 0 && items.length > 0) {
      void loadItemData(selectedItemId);
    }
  }, [selectedItemId, rangeMode, monthFilter, customStart, customEnd, items]);

  const currentItem = items.find((i) => i.id === selectedItemId);

  const openEditRecord = (rec: QCRecord) => {
    setEditRec(rec);
    setEditVal(rec.raw_value);
    setEditDate(rec.measured_at);
    setEditBatch(rec.batch_no);
    setEditExcl(rec.excluded_from_stats);
    setEditReagentLot(rec.reagent_lot_no || '');
    setEditNote(rec.note);
    // 点击记录时自动高亮触发它的所有证据点连线
    if (rec.evidence && rec.evidence.length > 0) {
      setHighlightIds(rec.evidence);
    } else {
      setHighlightIds([rec.id]);
    }
  };

  const handleSaveRecord = async () => {
    if (!editRec) return;
    await api.updateRecord(editRec.id, {
      measured_at: editDate,
      batch_no: editBatch,
      run_type: editRec.run_type,
      raw_value: editVal,
      excluded_from_stats: editExcl,
      operator_name: operatorName,
      reagent_lot_no: editReagentLot.trim(),
      note: editNote,
    });
    setEditRec(null);
    toast.success('已更新质控记录并重算规则');
    await loadItemData(selectedItemId);
    onDataChanged();
  };

  const handleDeleteRecord = async (id: number) => {
    const ok = await confirm({
      title: '删除质控记录',
      description: '确认直接删除该条质控记录？删除后将立即重算该批号规则。',
      confirmText: '确认删除',
      destructive: true,
    });
    if (!ok) return;
    await api.deleteRecord(id);
    toast.success('已删除质控记录');
    await loadItemData(selectedItemId);
    onDataChanged();
  };

  const handleRunRiskDesign = async () => {
    if (!currentItem) return;
    setRiskLoading(true);
    try {
      const res = await api.v2RiskDesign(currentItem.id, {
        daily_patient_count: dailyPatients,
        target_max_enuf: targetENuf,
      });
      setRiskResult(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '计算失败');
    } finally {
      setRiskLoading(false);
    }
  };

  const columns = useMemo<LegacyColumnDef<QCRecord, any>[]>(
    () => [
      columnHelper.accessor('measured_at', {
        header: '日期 / 批次',
        cell: (info) => {
          const rec = info.row.original;
          return (
            <span className="tabular-nums">
              {rec.measured_at} <span className="text-[#667085]">批{rec.batch_no}</span>
              {rec.run_type === 'retest' && (
                <span className="ml-1 rounded-full bg-zinc-100 px-1.5 py-0.5 text-[10px] font-medium text-zinc-700">复测</span>
              )}
            </span>
          );
        },
      }),
      columnHelper.accessor('level_name', {
        header: '水平 / 批号',
        cell: (info) => {
          const rec = info.row.original;
          return (
            <span className="tabular-nums">
              {rec.level_name} <span className="text-[#667085]">({rec.lot_no})</span>
            </span>
          );
        },
      }),
      columnHelper.accessor('raw_value', {
        header: '结果',
        cell: (info) => {
          const rec = info.row.original;
          return (
            <span className={`font-semibold tabular-nums ${rec.excluded_from_stats ? 'line-through opacity-55' : ''}`}>
              {rec.raw_value}
            </span>
          );
        },
      }),
      columnHelper.accessor('z_score', {
        header: 'Z 分数',
        cell: (info) => <span className="tabular-nums text-[#475467]">{info.getValue() !== null ? info.getValue()!.toFixed(2) : '-'}</span>,
      }),
      columnHelper.accessor('status', {
        header: '判读状态',
        cell: (info) => {
          const rec = info.row.original;
          return (
            <div>
              <Badge variant={rec.status === 'out_of_control' ? 'destructive' : rec.status === 'warning' ? 'warning' : 'success'}>
                {rec.status === 'out_of_control' ? '失控' : rec.status === 'warning' ? '警告' : '在控'}
                {rec.violated_rules?.length > 0 && ` (${rec.violated_rules.join(',')})`}
              </Badge>
              {rec.excluded_from_stats && <span className="ml-1 text-[10px] text-[#667085]">[已剔除]</span>}
            </div>
          );
        },
      }),
      columnHelper.accessor('operator_name', {
        header: '操作人',
        cell: (info) => <span className="text-[#475467]">{info.getValue()}</span>,
      }),
      columnHelper.display({
        id: 'actions',
        header: () => <div className="text-right">操作</div>,
        cell: (info) => {
          const rec = info.row.original;
          return (
            <div className="text-right">
              <button type="button" onClick={() => openEditRecord(rec)} className="mr-2 text-zinc-700 hover:text-zinc-950" title="编辑/查看详情">
                <Edit3 className="inline h-3.5 w-3.5" />
              </button>
              <button type="button" onClick={() => void handleDeleteRecord(rec.id)} className="text-red-600 hover:text-red-700" title="删除">
                <Trash2 className="inline h-3.5 w-3.5" />
              </button>
            </div>
          );
        },
      }),
    ],
    [],
  );

  const table = useLegacyTable({
    data: records,
    columns,
    state: { sorting, globalFilter },
    onSortingChange: setSorting,
    onGlobalFilterChange: setGlobalFilter,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
  });

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
      {/* 左侧检验项目导航 */}
      <aside className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 shadow-[0_1px_2px_rgba(15,23,42,0.04)] lg:col-span-3">
        <div className="mb-3 space-y-2 border-b border-[#EEF0F4] pb-3">
          <div className="text-xs font-semibold text-[#111318]">检验项目导航</div>
          <div className="flex flex-wrap gap-1 text-[11px]">
            {[
              { k: 'month', l: '按月' },
              { k: '30d', l: '近30天' },
              { k: '90d', l: '近90天' },
              { k: 'custom', l: '自定义' },
            ].map((r) => (
              <button
                key={r.k}
                type="button"
                onClick={() => setRangeMode(r.k as typeof rangeMode)}
                className={`rounded-md px-2 py-0.5 transition-colors ${
                  rangeMode === r.k ? 'bg-zinc-900 text-white' : 'bg-[#F1F3F6] text-[#475467] hover:bg-zinc-200/70'
                }`}
              >
                {r.l}
              </button>
            ))}
          </div>
          {rangeMode === 'month' && (
            <input
              type="month"
              value={monthFilter}
              onChange={(e) => setMonthFilter(e.target.value)}
              className="h-7 w-full rounded-md border border-[#D8DCE3] px-2 text-[11px] tabular-nums"
            />
          )}
          {rangeMode === 'custom' && (
            <div className="grid grid-cols-2 gap-1">
              <input
                type="date"
                value={customStart}
                onChange={(e) => setCustomStart(e.target.value)}
                className="rounded-md border border-[#D8DCE3] px-1.5 py-1 text-[11px] tabular-nums"
              />
              <input
                type="date"
                value={customEnd}
                onChange={(e) => setCustomEnd(e.target.value)}
                className="rounded-md border border-[#D8DCE3] px-1.5 py-1 text-[11px] tabular-nums"
              />
            </div>
          )}
        </div>

        <div className="max-h-[68vh] space-y-3 overflow-y-auto text-xs">
          {sections.map((sec) => {
            const secInsts = instruments.filter((i) => i.section_id === sec.id);
            if (secInsts.length === 0) return null;
            return (
              <div key={sec.id}>
                <div className="mb-1 text-[11px] font-semibold text-[#98A2B3]">{sec.name}</div>
                <div className="space-y-2">
                  {secInsts.map((inst) => {
                    const instItems = items.filter((it) => it.instrument_id === inst.id);
                    return (
                      <div key={inst.id}>
                        <div className="mb-1 font-medium text-[#344054]">{inst.name}</div>
                        <div className="space-y-0.5 pl-2">
                          {instItems.map((it) => (
                            <button
                              key={it.id}
                              type="button"
                              onClick={() => {
                                setSelectedItemId(it.id);
                                setHighlightIds([]);
                              }}
                              className={`flex w-full items-center justify-between rounded-md px-2 py-1.5 text-left transition-colors ${
                                it.id === selectedItemId
                                  ? 'bg-zinc-900 font-medium text-white'
                                  : 'text-[#475467] hover:bg-[#F8F9FB]'
                              }`}
                            >
                              <span>
                                {it.code} · {it.name}
                              </span>
                              <span className={`text-[10px] ${it.id === selectedItemId ? 'text-zinc-300' : 'text-[#98A2B3]'}`}>
                                {dataTypeLabel(it.data_type)}
                              </span>
                            </button>
                          ))}
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>
      </aside>

      {/* 右侧图表与明细 */}
      <div className="space-y-4 lg:col-span-9">
        {!currentItem ? (
          <div className="rounded-xl border border-[#E4E7EC] bg-white p-10 text-center text-sm text-[#667085]">
            请在左侧选择一个检验项目查看质控图
          </div>
        ) : (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E4E7EC] bg-white p-4 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
              <div>
                <h2 className="text-base font-semibold text-[#111318]">
                  {currentItem.code} · {currentItem.name}{' '}
                  {currentItem.unit && <span className="text-xs font-normal text-[#667085]">({currentItem.unit})</span>}
                </h2>
                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-[#667085]">
                  {lots
                    .filter((l) => l.active)
                    .map((l) => (
                      <span key={l.id} className="inline-flex items-center gap-1 rounded-full bg-[#F1F3F6] px-2.5 py-0.5 tabular-nums text-[#344054]">
                        {l.level_name}({l.lot_no}):{' '}
                        {isNumericDataType(currentItem.data_type) ? `${l.target_mean} ± ${l.target_sd}` : l.expected_value}
                        {isNumericDataType(currentItem.data_type) && (
                          <button
                            type="button"
                            onClick={() => setCumLot(l)}
                            title="试算累积靶值 / Grubbs 离群值筛选"
                            className="ml-1 text-zinc-700 hover:text-zinc-950"
                          >
                            <Calculator className="inline h-3 w-3" />
                          </button>
                        )}
                      </span>
                    ))}
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                {isNumericDataType(currentItem.data_type) && (
                  <div className="flex rounded-lg bg-[#ECEEF2] p-0.5 text-xs">
                    <button
                      type="button"
                      onClick={() => setChartType('lj')}
                      className={`rounded-md px-2.5 py-1 font-medium transition-colors ${chartType === 'lj' ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]' : 'text-[#667085]'}`}
                    >
                      L-J 质控图
                    </button>
                    <button
                      type="button"
                      onClick={() => setChartType('youden')}
                      className={`rounded-md px-2.5 py-1 font-medium transition-colors ${chartType === 'youden' ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]' : 'text-[#667085]'}`}
                    >
                      Youden 双水平
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setChartType('risk');
                        if (!riskResult) void handleRunRiskDesign();
                      }}
                      className={`rounded-md px-2.5 py-1 font-medium transition-colors ${chartType === 'risk' ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]' : 'text-[#667085]'}`}
                    >
                      风险 QC 设计
                    </button>
                    <button
                      type="button"
                      onClick={() => setChartType('cross')}
                      className={`rounded-md px-2.5 py-1 font-medium transition-colors ${chartType === 'cross' ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]' : 'text-[#667085]'}`}
                    >
                      跨仪器比对
                    </button>
                  </div>
                )}
                <Button variant="outline" size="xs" onClick={() => setCmpOpen(true)}>
                  <GitCompare className="h-3.5 w-3.5" />
                  换批比对
                </Button>
                <Button variant="outline" size="xs" onClick={() => setEvModalOpen(true)}>
                  <CalendarPlus className="h-3.5 w-3.5" />
                  事件标记
                </Button>
              </div>
            </div>

            {highlightIds.length > 0 && (
              <div className="flex items-center justify-between rounded-lg border border-red-200 bg-red-50 px-3.5 py-2 text-xs text-red-800">
                <span>已高亮连线规则触发证据点（共 {highlightIds.length} 个关联测定点），可点击图上任意点查看/修改。</span>
                <button type="button" onClick={() => setHighlightIds([])} className="font-medium underline">
                  清除高亮
                </button>
              </div>
            )}

            <div>
              {isNumericDataType(currentItem.data_type) ? (
                chartType === 'lj' ? (
                  <LJChart
                    records={records}
                    lots={lots}
                    item={currentItem}
                    events={events}
                    ewmaLevels={ewmaLevels}
                    highlightRecordIds={highlightIds}
                    onSelectRecord={openEditRecord}
                  />
                ) : chartType === 'youden' ? (
                  <YoudenChart records={records} lots={lots} />
                ) : chartType === 'cross' ? (
                  <div className="rounded-xl border border-[#E4E7EC] bg-white p-4 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
                    <CrossComparePanel
                      initialCode={currentItem.code}
                      startDate={getDateRange().start}
                      endDate={getDateRange().end}
                    />
                  </div>
                ) : (
                  <div className="space-y-3 rounded-xl border border-[#E4E7EC] bg-white p-4 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
                    <div className="flex flex-wrap items-end gap-3 text-xs">
                      <label className="block">
                        <span className="text-[#475467]">日均检测标本量 (份/天)</span>
                        <Input
                          type="number"
                          value={dailyPatients}
                          onChange={(e) => setDailyPatients(Number(e.target.value) || 200)}
                          className="mt-1 w-32 tabular-nums"
                        />
                      </label>
                      <label className="block">
                        <span className="text-[#475467]">可接受目标 MaxE(Nuf)</span>
                        <Input
                          type="number"
                          step="0.1"
                          value={targetENuf}
                          onChange={(e) => setTargetENuf(Number(e.target.value) || 1.0)}
                          className="mt-1 w-32 tabular-nums"
                        />
                      </label>
                      <Button onClick={() => void handleRunRiskDesign()} disabled={riskLoading}>
                        <ShieldCheck className="h-3.5 w-3.5" />
                        {riskLoading ? '蒙特卡洛计算中...' : '计算最优质控策略与功效曲线'}
                      </Button>
                    </div>
                    {riskResult && <PowerCurveChart data={riskResult} />}
                  </div>
                )
              ) : (
                <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5">
                  <QualTimeline item={currentItem} lots={lots} records={records} onSelectRecord={openEditRecord} />
                </div>
              )}
            </div>

            {/* TanStack Table 质控记录明细 */}
            <div className="overflow-x-auto rounded-xl border border-[#E4E7EC] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#EEF0F4] px-4 py-2.5">
                <span className="text-xs font-semibold text-[#111318]">质控数据明细 ({records.length} 条)</span>
                <div className="relative w-52">
                  <Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-[#98A2B3]" />
                  <Input
                    value={globalFilter}
                    onChange={(e) => setGlobalFilter(e.target.value)}
                    placeholder="搜索日期/批号/规则/操作人"
                    className="h-7 pl-8 text-xs"
                  />
                </div>
              </div>
              <table className="w-full border-collapse text-left text-xs">
                <thead>
                  {table.getHeaderGroups().map((hg) => (
                    <tr key={hg.id} className="border-b border-[#E4E7EC] bg-[#F8F9FB] text-[#475467]">
                      {hg.headers.map((header) => (
                        <th key={header.id} className="px-3 py-2 font-medium">
                          {header.isPlaceholder ? null : header.column.getCanSort() ? (
                            <button
                              type="button"
                              onClick={header.column.getToggleSortingHandler()}
                              className="inline-flex items-center gap-1 hover:text-[#111318]"
                            >
                              {flexRender(header.column.columnDef.header, header.getContext())}
                              <ArrowUpDown className="h-3 w-3 text-[#98A2B3]" />
                            </button>
                          ) : (
                            flexRender(header.column.columnDef.header, header.getContext())
                          )}
                        </th>
                      ))}
                    </tr>
                  ))}
                </thead>
                <tbody className="divide-y divide-[#F1F3F6]">
                  {table.getRowModel().rows.map((row) => (
                    <tr key={row.id} className="hover:bg-[#F8F9FB]">
                      {row.getVisibleCells().map((cell) => (
                        <td key={cell.id} className="px-3 py-2">
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
      </div>

      <EventModal
        open={evModalOpen}
        onClose={() => setEvModalOpen(false)}
        item={currentItem}
        operatorName={operatorName}
        onSaved={() => loadItemData(selectedItemId)}
      />

      <CumulativeGrubbsModal
        lot={cumLot}
        onClose={() => setCumLot(null)}
        operatorName={operatorName}
        onApplied={async () => {
          await loadItemData(selectedItemId);
          onDataChanged();
        }}
      />

      <ParallelCompareModal open={cmpOpen} onClose={() => setCmpOpen(false)} lots={lots} />

      {/* 右侧滑出 Sheet 抽屉（点选图上记录或明细修改） */}
      <Sheet open={!!editRec} onOpenChange={(open) => !open && setEditRec(null)}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>质控记录详情与编辑</SheetTitle>
            <SheetDescription>
              {editRec?.level_name} ({editRec?.lot_no}) · {editRec?.measured_at} 第{editRec?.batch_no}批
            </SheetDescription>
          </SheetHeader>
          {editRec && (
            <div className="flex-1 space-y-4 overflow-y-auto p-5 text-xs">
              {editRec.violated_rules?.length > 0 && (
                <div className="rounded-lg border border-red-200 bg-red-50 p-3 text-red-800">
                  <div className="font-semibold">触发规则：{editRec.violated_rules.join(', ')}</div>
                  {editRec.evidence && editRec.evidence.length > 0 && (
                    <div className="mt-1 text-[11px]">关联证据点 ID：{editRec.evidence.join(', ')}（已在 L-J 图上高亮连线）</div>
                  )}
                </div>
              )}
              <div className="grid grid-cols-2 gap-3">
                <label className="block">
                  <span className="font-medium text-[#475467]">测定日期</span>
                  <Input type="date" value={editDate} onChange={(e) => setEditDate(e.target.value)} className="mt-1 tabular-nums" />
                </label>
                <label className="block">
                  <span className="font-medium text-[#475467]">批次</span>
                  <Input type="number" min={1} value={editBatch} onChange={(e) => setEditBatch(Number(e.target.value) || 1)} className="mt-1 tabular-nums" />
                </label>
              </div>
              <label className="block">
                <span className="font-medium text-[#475467]">测定结果</span>
                <Input type="text" value={editVal} onChange={(e) => setEditVal(e.target.value)} className="mt-1 tabular-nums" />
              </label>
              <label className="flex items-center gap-2">
                <input type="checkbox" checked={editExcl} onChange={(e) => setEditExcl(e.target.checked)} />
                <span>剔除出当月统计及后续连续规则计数</span>
              </label>
              <label className="block">
                <span className="font-medium text-[#475467]">关联试剂批号</span>
                <Input
                  type="text"
                  placeholder="可选，如 R2612A"
                  value={editReagentLot}
                  onChange={(e) => setEditReagentLot(e.target.value)}
                  className="mt-1"
                />
              </label>
              <label className="block">
                <span className="font-medium text-[#475467]">备注</span>
                <Input type="text" value={editNote} onChange={(e) => setEditNote(e.target.value)} className="mt-1" />
              </label>
              <div className="flex justify-end gap-2 pt-2">
                <Button variant="outline" onClick={() => setEditRec(null)}>
                  取消
                </Button>
                <Button onClick={() => void handleSaveRecord()}>保存修改并重算</Button>
              </div>
            </div>
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
};
