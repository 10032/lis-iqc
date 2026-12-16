import React, { useEffect, useState } from 'react';
import { format, startOfMonth, startOfQuarter, startOfYear, subMonths } from 'date-fns';
import { Archive, FileSpreadsheet, Lock, Printer, RefreshCw } from 'lucide-react';
import { toast } from 'sonner';
import {
  api,
  isNumericDataType,
  type HospitalSettings,
  type Instrument,
  type MonthlyReport,
  type Operator,
  type PeriodReportRow,
  type PrintOptions,
  type PrintSectionKey,
  type QCCalendarResponse,
  type ReportSnapshot,
} from '../api/client';
import { Badge } from '../components/ui/badge';
import { LJChart } from '../components/LJChart';
import { LongTermMUPanel } from '../components/LongTermMUPanel';
import { QualTimeline } from '../components/QualTimeline';
import { SigmaChart } from '../components/SigmaChart';
import { Button } from '../components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '../components/ui/tabs';

interface ReportsPageProps {
  operatorName: string;
  refreshKey: number;
}

export const ReportsPage: React.FC<ReportsPageProps> = ({ operatorName, refreshKey }) => {
  const [subTab, setSubTab] = useState<'monthly' | 'period' | 'calendar'>('monthly');
  const [instruments, setInstruments] = useState<Instrument[]>([]);
  const [instId, setInstId] = useState<number>(0); // 0 表示全部仪器
  const [month, setMonth] = useState<string>(() => format(new Date(), 'yyyy-MM'));
  const [reports, setReports] = useState<MonthlyReport[]>([]);
  const [narratives, setNarratives] = useState<Record<number, string>>({});
  const [operators, setOperators] = useState<Operator[]>([]);
  const [reviewerSign, setReviewerSign] = useState<string>('');
  const [hospital, setHospital] = useState<HospitalSettings>({ hospital_name: '', department_name: '临床检验科' });
  const [snapshot, setSnapshot] = useState<ReportSnapshot | null>(null);
  const [printOpts, setPrintOpts] = useState<PrintOptions>({
    orientation: 'portrait',
    density: 'standard',
    section_order: ['stats', 'mu', 'sigma', 'narrative', 'charts', 'ooc', 'signature'],
    show_stats: true,
    show_mu: true,
    show_sigma: true,
    show_narrative: true,
    show_charts: true,
    show_ooc: true,
    show_signature: true,
  });

  // 长期累积报表
  const today = format(new Date(), 'yyyy-MM-dd');
  const yearStart = format(startOfYear(new Date()), 'yyyy-MM-dd');
  const [periodStart, setPeriodStart] = useState<string>(yearStart);
  const [periodEnd, setPeriodEnd] = useState<string>(today);
  const [periodRows, setPeriodRows] = useState<PeriodReportRow[]>([]);
  const [calendarData, setCalendarData] = useState<QCCalendarResponse | null>(null);

  useEffect(() => {
    Promise.all([api.listInstruments(), api.getHospitalSettings(), api.getPrintOptions(), api.listOperators()]).then(
      ([list, hosp, pOpts, ops]) => {
        setInstruments(list);
        setHospital(hosp);
        setPrintOpts(pOpts);
        setOperators(ops);
        setReviewerSign((prev) => {
          if (prev) return prev;
          const activeReviewer = ops.find((o) => o.active && o.role === 'reviewer');
          return activeReviewer?.name || operatorName || '';
        });
      },
    );
  }, [refreshKey, operatorName]);

  const renderSignature = (name: string) => {
    const trimmed = name.trim();
    const matched = operators.find((o) => o.name === trimmed);
    if (matched?.has_signature) {
      return (
        <img
          src={api.operatorSignatureUrl(matched.id, refreshKey)}
          alt={`${trimmed}签名`}
          className="inline-block h-7 max-w-[140px] object-contain align-bottom"
        />
      );
    }
    return trimmed;
  };

  useEffect(() => {
    if (subTab === 'monthly') {
      if (instruments.length === 0) {
        setReports([]);
        setSnapshot(null);
        return;
      }
      api.v2ListSnapshots(instId, month).then((snaps) => setSnapshot(snaps[0] || null)).catch(() => setSnapshot(null));
      if (instId === 0) {
        api.monthlyReportAll(month).then((list) => {
          setReports(list);
          const next: Record<number, string> = {};
          for (const r of list) next[r.instrument_id] = r.narrative;
          setNarratives(next);
        });
      } else {
        api.monthlyReport(instId, month).then((r) => {
          setReports([r]);
          setNarratives({ [r.instrument_id]: r.narrative });
        });
      }
    } else if (subTab === 'calendar') {
      api.qcCalendar(month, instId).then(setCalendarData);
    } else {
      api.periodReport(instId, periodStart, periodEnd).then((res) => setPeriodRows(res.rows));
    }
  }, [subTab, instId, month, periodStart, periodEnd, refreshKey, instruments.length]);

  const setQuickRange = (kind: 'quarter' | 'half' | 'year') => {
    const now = new Date();
    setPeriodEnd(format(now, 'yyyy-MM-dd'));
    if (kind === 'quarter') {
      setPeriodStart(format(startOfQuarter(now), 'yyyy-MM-dd'));
    } else if (kind === 'half') {
      setPeriodStart(format(startOfMonth(subMonths(now, 5)), 'yyyy-MM-dd'));
    } else {
      setPeriodStart(format(startOfYear(now), 'yyyy-MM-dd'));
    }
  };

  const handleSaveDraftSnapshot = async () => {
    const sn = await api.v2CreateOrRefreshDraft(instId, month);
    setSnapshot(sn);
    toast.success('已生成/刷新月报分析草稿快照');
  };

  const [reviewerPin, setReviewerPin] = useState('');
  const [requirePin, setRequirePin] = useState(false);

  useEffect(() => {
    api.getReviewerPinPolicy().then((r) => setRequirePin(r.require_reviewer_pin)).catch(() => {});
  }, []);

  const handleLockSnapshot = async () => {
    if (!snapshot) return;
    try {
      const sn = await api.v2LockSnapshot(snapshot.id, reviewerSign || operatorName, reviewerPin);
      setSnapshot(sn);
      setReviewerPin('');
      toast.success(`月报快照已由 ${sn.locked_by} 锁定定稿`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '锁定月报失败');
    }
  };

  const exportUrl =
    subTab === 'monthly'
      ? instId === 0
        ? `/api/v1/reports/monthly/export-all?month=${month}`
        : `/api/v1/reports/monthly/export?instrument_id=${instId}&month=${month}`
      : `/api/v1/reports/period/export?instrument_id=${instId}&start_date=${periodStart}&end_date=${periodEnd}`;

  const reportTitlePrefix = hospital.hospital_name
    ? `${hospital.hospital_name} ${hospital.department_name}`
    : hospital.department_name || '临床检验科';

  return (
    <div className="space-y-4">
      <div className="no-print flex flex-wrap items-center justify-between gap-3">
        <Tabs value={subTab} onValueChange={(v) => setSubTab(v as 'monthly' | 'period' | 'calendar')}>
          <TabsList>
            <TabsTrigger value="monthly">月度质控报告 (A4打印)</TabsTrigger>
            <TabsTrigger value="period">长期累积统计与西格玛性能图 (季度/年度)</TabsTrigger>
            <TabsTrigger value="calendar">质控月历 / 漏检矩阵</TabsTrigger>
          </TabsList>
        </Tabs>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select
            value={instId}
            onChange={(e) => setInstId(Number(e.target.value))}
            className="rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
          >
            <option value={0}>全部仪器（全科汇总）</option>
            {instruments.map((i) => (
              <option key={i.id} value={i.id}>
                {i.section_name} - {i.name}
              </option>
            ))}
          </select>

          {subTab === 'monthly' || subTab === 'calendar' ? (
            <input
              type="month"
              value={month}
              onChange={(e) => setMonth(e.target.value)}
              className="rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5 tabular-nums"
            />
          ) : (
            <>
              <button type="button" onClick={() => setQuickRange('quarter')} className="rounded border border-[#E2E8F0] bg-white px-2 py-1">
                本季度
              </button>
              <button type="button" onClick={() => setQuickRange('half')} className="rounded border border-[#E2E8F0] bg-white px-2 py-1">
                近半年
              </button>
              <button type="button" onClick={() => setQuickRange('year')} className="rounded border border-[#E2E8F0] bg-white px-2 py-1">
                今年累计
              </button>
              <input
                type="date"
                value={periodStart}
                onChange={(e) => setPeriodStart(e.target.value)}
                className="rounded border border-[#CBD5E1] bg-white px-2 py-1 tabular-nums"
              />
              <span>至</span>
              <input
                type="date"
                value={periodEnd}
                onChange={(e) => setPeriodEnd(e.target.value)}
                className="rounded border border-[#CBD5E1] bg-white px-2 py-1 tabular-nums"
              />
            </>
          )}

          {subTab !== 'calendar' && (
            <a
              href={exportUrl}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#E4E7EC] bg-white px-3 text-xs font-medium text-[#111318] shadow-2xs hover:bg-zinc-50"
            >
              <FileSpreadsheet className="h-3.5 w-3.5" />
              导出 Excel
            </a>
          )}
          {subTab === 'monthly' && (
            <>
              <a
                href={`/api/v1/reports/monthly/export-zip?month=${month}`}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#E4E7EC] bg-white px-3 text-xs font-medium text-[#111318] shadow-2xs hover:bg-zinc-50"
              >
                <Archive className="h-3.5 w-3.5" />
                迎检归档包 (.zip)
              </a>
              <Button onClick={() => window.print()}>
                <Printer className="h-3.5 w-3.5" />
                打印 / 另存为 PDF
              </Button>
            </>
          )}
        </div>
      </div>

      {/* Tab 1: 月度质控报告 */}
      {subTab === 'monthly' && (
        <div className="space-y-4">
          {/* 月报快照定稿控制条 + ISO 15189 MU 摘要 */}
          <div className="no-print flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#E4E7EC] bg-white px-4 py-3 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-semibold text-[#111318]">月报快照归档：</span>
              {snapshot ? (
                <>
                  <Badge variant={snapshot.status === 'locked' ? 'success' : 'secondary'}>
                    {snapshot.status === 'locked' ? `已定稿 (${snapshot.locked_by} · ${snapshot.locked_at})` : `草稿 · 更新于 ${snapshot.updated_at}`}
                  </Badge>
                </>
              ) : (
                <span className="text-[#667085]">尚未生成本月分析快照</span>
              )}
            </div>
            <div className="flex items-center gap-2">
              {snapshot?.status !== 'locked' && (
                <Button variant="outline" size="xs" onClick={() => void handleSaveDraftSnapshot()}>
                  <RefreshCw className="h-3 w-3" /> {snapshot ? '刷新草稿快照' : '生成月报草稿'}
                </Button>
              )}
              {snapshot && snapshot.status !== 'locked' && (
                <>
                  {requirePin && (
                    <input
                      type="password"
                      placeholder="复核人PIN"
                      value={reviewerPin}
                      onChange={(e) => setReviewerPin(e.target.value)}
                      className="h-7 w-24 rounded-md border border-[#D8DCE3] bg-white px-2 text-xs"
                    />
                  )}
                  <Button size="xs" onClick={() => void handleLockSnapshot()}>
                    <Lock className="h-3 w-3" /> 组长锁定定稿
                  </Button>
                </>
              )}
            </div>
          </div>

          {reports.length === 0 ? (
            <div className="rounded-xl border border-[#E4E7EC] bg-white p-12 text-center text-xs text-[#667085]">
            暂无仪器数据，请先配置仪器并录入质控记录。
          </div>
        ) : (
          <div className="space-y-6 print:space-y-2">
            <style>{`@media print { @page { size: A4 ${printOpts.orientation}; margin: ${printOpts.density === 'compact' ? '6mm' : '8mm'}; } }`}</style>
            {reports.map((report, idx) => (
              <div
                key={report.instrument_id}
                className={`mx-auto ${printOpts.orientation === 'landscape' ? 'max-w-[297mm]' : 'max-w-[210mm]'} ${
                  printOpts.density === 'compact' ? 'space-y-3 p-4' : 'space-y-5 p-6'
                } rounded-md border border-[#E2E8F0] bg-white print:max-w-none print:space-y-2.5 print:border-0 print:p-0 ${
                  idx > 0 ? 'print:break-before-page' : ''
                }`}
              >
                <div className="border-b-2 border-[#0F172A] pb-3 text-center print:pb-1.5">
                  <h2 className="text-lg font-bold text-[#0F172A] print:text-base">{reportTitlePrefix}室内质控（IQC）月度评价报告</h2>
                  <div className="mt-1.5 flex flex-wrap justify-center gap-6 text-xs text-[#334155] tabular-nums print:mt-1 print:text-[11px]">
                    <span>专业组：{report.section_name}</span>
                    <span>检测仪器：{report.instrument_name}</span>
                    <span>统计月份：{report.month}</span>
                  </div>
                </div>

                {(printOpts.section_order && printOpts.section_order.length > 0
                  ? printOpts.section_order
                  : (['stats', 'mu', 'sigma', 'narrative', 'charts', 'ooc', 'signature'] as PrintSectionKey[])
                ).map((secKey) => {
                  switch (secKey) {
                    case 'mu':
                      if (!printOpts.show_mu || !snapshot?.payload.mu_list?.length) return null;
                      return (
                        <div key="mu" className="print-break-inside-avoid rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] p-3 text-xs">
                          <div className="mb-1.5 font-semibold text-[#111318]">ISO 15189 扩展测量不确定度 (U = 2·uc) 自动评定</div>
                          <div className="flex flex-wrap gap-2 tabular-nums">
                            {snapshot.payload.mu_list.map((m, mIdx) => (
                              <span key={mIdx} className="rounded border border-[#E4E7EC] bg-white px-2 py-0.5 text-[11px]">
                                {m.test_item_code}({m.level_name}): <strong>±{m.expanded_u}%</strong> (CV {m.cv_percent}%, Bias {m.bias_percent}%)
                              </span>
                            ))}
                          </div>
                        </div>
                      );
                    case 'stats':
                      if (!printOpts.show_stats) return null;
                      return (
                        <div key="stats" className="print-break-inside-avoid">
                          <h3 className="mb-2 text-xs font-bold text-[#0F172A]">项目月度质控统计汇总</h3>
                          <div className="overflow-x-auto">
                            <table className="w-full border-collapse border border-[#CBD5E1] text-[11px] tabular-nums">
                              <thead>
                                <tr className="bg-[#F8FAFC] text-[#334155]">
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-left">项目</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-left">水平 / 批号</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">靶值/预期</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">N(剔除)</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">实测均值</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">实测SD</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">CV%</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">Bias%</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">σ值</th>
                                  <th className="border border-[#CBD5E1] px-2 py-1.5 text-right">在控率</th>
                                </tr>
                              </thead>
                              <tbody>
                                {report.stats.length === 0 ? (
                                  <tr>
                                    <td colSpan={10} className="border border-[#CBD5E1] py-4 text-center text-[#64748B]">
                                      本月暂无统计数据
                                    </td>
                                  </tr>
                                ) : (
                                  report.stats.map((st) => (
                                    <tr key={st.qc_lot_id}>
                                      <td className="border border-[#CBD5E1] px-2 py-1 font-medium">
                                        {st.test_item_code} · {st.test_item_name}
                                      </td>
                                      <td className="border border-[#CBD5E1] px-2 py-1">
                                        {st.level_name} ({st.lot_no})
                                      </td>
                                      <td className="border border-[#CBD5E1] px-2 py-1 text-right">
                                        {isNumericDataType(st.data_type) && !(st.data_type === 'pcr_ct' && st.target_sd <= 0 && st.expected_value)
                                          ? `${st.target_mean}±${st.target_sd}${st.expected_value ? ` (${st.expected_value})` : ''}`
                                          : st.expected_value || '-'}
                                      </td>
                                      <td className="border border-[#CBD5E1] px-2 py-1 text-right">
                                        {st.valid_count}
                                        {st.excluded_count > 0 && `(${st.excluded_count})`}
                                      </td>
                                      <td className="border border-[#CBD5E1] px-2 py-1 text-right">{st.mean ?? '-'}</td>
                                      <td className="border border-[#CBD5E1] px-2 py-1 text-right">{st.sd ?? '-'}</td>
                                      <td
                                        className={`border border-[#CBD5E1] px-2 py-1 text-right font-medium ${
                                          st.cv_pass === false ? 'text-[#DC2626]' : ''
                                        }`}
                                      >
                                        {st.cv_percent !== null ? `${st.cv_percent}%` : '-'}
                                        {st.cv_pass === false && ' (超标)'}
                                      </td>
                                      <td className="border border-[#CBD5E1] px-2 py-1 text-right">
                                        {st.bias_percent !== null ? `${st.bias_percent}%` : '-'}
                                      </td>
                                      <td className="border border-[#CBD5E1] px-2 py-1 text-right font-medium">
                                        {st.sigma !== null ? st.sigma.toFixed(2) : '-'}
                                      </td>
                                      <td className="border border-[#CBD5E1] px-2 py-1 text-right">{st.in_control_rate.toFixed(1)}%</td>
                                    </tr>
                                  ))
                                )}
                              </tbody>
                            </table>
                          </div>
                        </div>
                      );
                    case 'sigma':
                      if (
                        !printOpts.show_sigma ||
                        !report.stats.some((s) => isNumericDataType(s.data_type) && s.tea_percent > 0 && s.cv_percent !== null)
                      ) {
                        return null;
                      }
                      return (
                        <div key="sigma" className="print-break-inside-avoid">
                          <SigmaChart rows={report.stats} />
                        </div>
                      );
                    case 'narrative':
                      if (!printOpts.show_narrative) return null;
                      return (
                        <div key="narrative" className="print-break-inside-avoid">
                          <div className="mb-1.5 flex items-center justify-between">
                            <h3 className="text-xs font-bold text-[#0F172A]">月度质控运行分析与改进总结</h3>
                            <span className="no-print text-[11px] text-[#64748B]">已自动生成，打印前可直接微调文字</span>
                          </div>
                          <textarea
                            rows={printOpts.density === 'compact' ? 3 : 5}
                            value={narratives[report.instrument_id] ?? report.narrative}
                            onChange={(e) => setNarratives((prev) => ({ ...prev, [report.instrument_id]: e.target.value }))}
                            className="w-full rounded border border-[#CBD5E1] p-2.5 text-xs leading-relaxed text-[#0F172A] print:hidden"
                          />
                          <div className="hidden whitespace-pre-wrap rounded border border-[#E2E8F0] p-2 text-[11px] leading-snug text-[#0F172A] print:block">
                            {narratives[report.instrument_id] ?? report.narrative}
                          </div>
                        </div>
                      );
                    case 'charts':
                      if (!printOpts.show_charts) return null;
                      return (
                        <div key="charts" className="space-y-3 print:space-y-2">
                          <h3 className="text-xs font-bold text-[#0F172A]">月度质控图（矢量）</h3>
                          <div className="space-y-3 print:space-y-2">
                            {report.item_charts.map((bundle) => (
                              <div key={bundle.item.id} className="print-break-inside-avoid rounded border border-[#E2E8F0] p-3 print:p-2">
                                <div className="mb-1 text-xs font-semibold text-[#0F172A] print:text-[11px]">
                                  {bundle.item.code} · {bundle.item.name}
                                </div>
                                {isNumericDataType(bundle.item.data_type) ? (
                                  <LJChart
                                    records={bundle.records}
                                    lots={bundle.lots}
                                    item={bundle.item}
                                    height={printOpts.density === 'compact' ? 155 : 185}
                                    compact
                                  />
                                ) : (
                                  <QualTimeline item={bundle.item} lots={bundle.lots} records={bundle.records} />
                                )}
                              </div>
                            ))}
                          </div>
                        </div>
                      );
                    case 'ooc':
                      if (!printOpts.show_ooc) return null;
                      return (
                        <div key="ooc" className="print-break-inside-avoid">
                          <h3 className="mb-2 text-xs font-bold text-[#0F172A]">当月失控及纠正措施记录 ({report.events.length} 次)</h3>
                          <table className="w-full border-collapse border border-[#CBD5E1] text-[11px]">
                            <thead>
                              <tr className="bg-[#F8FAFC] text-[#334155]">
                                <th className="border border-[#CBD5E1] px-2 py-1 text-left">日期</th>
                                <th className="border border-[#CBD5E1] px-2 py-1 text-left">项目/水平</th>
                                <th className="border border-[#CBD5E1] px-2 py-1 text-left">规则</th>
                                <th className="border border-[#CBD5E1] px-2 py-1 text-left">原因分析</th>
                                <th className="border border-[#CBD5E1] px-2 py-1 text-left">纠正措施</th>
                                <th className="border border-[#CBD5E1] px-2 py-1 text-left">状态</th>
                              </tr>
                            </thead>
                            <tbody>
                              {report.events.length === 0 ? (
                                <tr>
                                  <td colSpan={6} className="border border-[#CBD5E1] py-3 text-center text-[#64748B]">
                                    本月无失控事件
                                  </td>
                                </tr>
                              ) : (
                                report.events.map((ev) => (
                                  <tr key={ev.id}>
                                    <td className="border border-[#CBD5E1] px-2 py-1 tabular-nums">{ev.measured_at}</td>
                                    <td className="border border-[#CBD5E1] px-2 py-1">
                                      {ev.test_item_name} ({ev.level_name})
                                    </td>
                                    <td className="border border-[#CBD5E1] px-2 py-1 tabular-nums">{ev.violated_rules?.join(',')}</td>
                                    <td className="border border-[#CBD5E1] px-2 py-1">{ev.cause_detail || ev.cause_category || '-'}</td>
                                    <td className="border border-[#CBD5E1] px-2 py-1">{ev.corrective_action || '-'}</td>
                                    <td className="border border-[#CBD5E1] px-2 py-1">
                                      {ev.status === 'reviewed' ? '已闭环' : ev.status === 'handled' ? '已处理' : '待处理'}
                                    </td>
                                  </tr>
                                ))
                              )}
                            </tbody>
                          </table>
                        </div>
                      );
                    case 'signature':
                      if (!printOpts.show_signature) return null;
                      return (
                        <div
                          key="signature"
                          className="print-break-inside-avoid flex items-end justify-between border-t border-[#CBD5E1] pt-4 text-xs text-[#334155]"
                        >
                          <div>
                            操作/制表人：
                            <span className="inline-flex min-w-24 items-end justify-center border-b border-[#94A3B8] px-2 pb-0.5">
                              {renderSignature(operatorName)}
                            </span>
                          </div>
                          <div className="flex items-end gap-1.5">
                            <span>审核组长：</span>
                            <span className="inline-flex min-w-24 items-end justify-center border-b border-[#94A3B8] px-2 pb-0.5">
                              {renderSignature(reviewerSign)}
                            </span>
                            <select
                              aria-label="选择审核组长"
                              value={operators.some((o) => o.name === reviewerSign) ? reviewerSign : ''}
                              onChange={(e) => {
                                if (e.target.value) setReviewerSign(e.target.value);
                              }}
                              className="no-print ml-1 rounded border border-[#CBD5E1] bg-white px-1.5 py-0.5 text-[11px] text-[#475469]"
                            >
                              <option value="">切换审核人</option>
                              {[...operators]
                                .filter((o) => o.active)
                                .sort((a, b) => Number(b.role === 'reviewer') - Number(a.role === 'reviewer'))
                                .map((o) => (
                                  <option key={o.id} value={o.name}>
                                    {o.name}（{o.role === 'reviewer' ? '审核组长' : '检验员'}）
                                  </option>
                                ))}
                            </select>
                          </div>
                          <div className="tabular-nums">打印日期：{format(new Date(), 'yyyy-MM-dd')}</div>
                        </div>
                      );
                  }
                })}
              </div>
            ))}
          </div>
          )}
        </div>
      )}

      {/* Tab 2: 长期累积统计与西格玛性能图 */}
      {subTab === 'period' && (
        <div className="space-y-4">
          <SigmaChart rows={periodRows} />

          <div className="overflow-x-auto rounded-md border border-[#E2E8F0] bg-white">
            <div className="border-b border-[#E2E8F0] px-4 py-2.5 text-xs font-semibold text-[#0F172A] tabular-nums">
              长期累积室内质控统计 ({periodStart} 至 {periodEnd}，共 {periodRows.length} 个水平批号)
            </div>
            <table className="w-full border-collapse text-left text-xs tabular-nums">
              <thead>
                <tr className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-[#475569]">
                  <th className="px-3 py-2">仪器</th>
                  <th className="px-3 py-2">项目</th>
                  <th className="px-3 py-2">水平 / 批号</th>
                  <th className="px-3 py-2 text-right">有效N</th>
                  <th className="px-3 py-2 text-right">累积均值</th>
                  <th className="px-3 py-2 text-right">累积SD</th>
                  <th className="px-3 py-2 text-right">长期CV%</th>
                  <th className="px-3 py-2 text-right">平均Bias%</th>
                  <th className="px-3 py-2 text-right">σ值</th>
                  <th className="px-3 py-2 text-right">失控次</th>
                  <th className="px-3 py-2 text-right">在控率</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {periodRows.length === 0 ? (
                  <tr>
                    <td colSpan={11} className="py-10 text-center text-[#64748B]">
                      该时间区间内暂无质控测定数据
                    </td>
                  </tr>
                ) : (
                  periodRows.map((r) => (
                    <tr key={`${r.instrument_name}-${r.qc_lot_id}`} className="hover:bg-[#F8FAFC]">
                      <td className="px-3 py-2 text-[#475569]">{r.instrument_name}</td>
                      <td className="px-3 py-2 font-medium">
                        {r.test_item_code} · {r.test_item_name}
                      </td>
                      <td className="px-3 py-2">
                        {r.level_name} ({r.lot_no})
                      </td>
                      <td className="px-3 py-2 text-right">{r.valid_count}</td>
                      <td className="px-3 py-2 text-right">{r.mean ?? '-'}</td>
                      <td className="px-3 py-2 text-right">{r.sd ?? '-'}</td>
                      <td className={`px-3 py-2 text-right font-medium ${r.cv_pass === false ? 'text-[#DC2626]' : ''}`}>
                        {r.cv_percent !== null ? `${r.cv_percent}%` : '-'}
                      </td>
                      <td className="px-3 py-2 text-right">{r.bias_percent !== null ? `${r.bias_percent}%` : '-'}</td>
                      <td className="px-3 py-2 text-right font-semibold text-[#111318]">
                        {r.sigma !== null ? r.sigma.toFixed(2) : '-'}
                      </td>
                      <td className="px-3 py-2 text-right text-[#DC2626]">{r.out_of_control_count}</td>
                      <td className="px-3 py-2 text-right">{r.in_control_rate.toFixed(1)}%</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          <LongTermMUPanel instrumentId={instId} />
        </div>
      )}

      {subTab === 'calendar' && calendarData && (
        <div className="space-y-3 rounded-xl border border-[#E4E7EC] bg-white p-4 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
            <div>
              <h3 className="text-sm font-semibold text-[#111318]">
                {calendarData.month} 全科室质控月历与漏检矩阵（共 {calendarData.rows.length} 个在用项目）
              </h3>
              <p className="text-[#667085]">按日汇总各项目最高风险状态，便于快速排查周末/节假日以外的漏检</p>
            </div>
            <div className="flex flex-wrap items-center gap-3 text-[11px] text-[#475467]">
              <span className="inline-flex items-center gap-1"><span className="h-3 w-3 rounded bg-emerald-500" /> 在控</span>
              <span className="inline-flex items-center gap-1"><span className="h-3 w-3 rounded bg-amber-400" /> 警告</span>
              <span className="inline-flex items-center gap-1"><span className="h-3 w-3 rounded bg-red-500" /> 失控</span>
              <span className="inline-flex items-center gap-1"><span className="h-3 w-3 rounded border border-[#E2E8F0] bg-[#F1F5F9]" /> 未测/漏检</span>
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-[11px]">
              <thead>
                <tr className="border-b border-[#E2E8F0] text-[#475467]">
                  <th className="sticky left-0 z-10 bg-white px-2 py-1.5 text-left">仪器 / 项目</th>
                  {Array.from({ length: calendarData.days_in_month }, (_, i) => i + 1).map((d) => (
                    <th key={d} className="min-w-[22px] px-0.5 py-1.5 text-center font-normal tabular-nums">
                      {d}
                    </th>
                  ))}
                  <th className="px-2 py-1.5 text-right">实测天</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {calendarData.rows.length === 0 ? (
                  <tr>
                    <td colSpan={calendarData.days_in_month + 2} className="py-8 text-center text-[#667085]">
                      暂无在用检验项目
                    </td>
                  </tr>
                ) : (
                  calendarData.rows.map((row) => {
                    const testedDays = row.days.filter((c) => c.count > 0).length;
                    return (
                      <tr key={row.test_item_id} className="hover:bg-[#F8FAFC]">
                        <td className="sticky left-0 z-10 whitespace-nowrap bg-white px-2 py-1.5 font-medium text-[#111318]">
                          <span className="text-[#667085]">{row.instrument_name} · </span>
                          {row.code} {row.name}
                        </td>
                        {row.days.map((c) => {
                          const cls =
                            c.status === 'out_of_control'
                              ? 'bg-red-500 text-white'
                              : c.status === 'warning'
                                ? 'bg-amber-400 text-zinc-900'
                                : c.status === 'in_control'
                                  ? 'bg-emerald-500 text-white'
                                  : 'bg-[#F1F5F9] text-transparent';
                          return (
                            <td key={c.day} className="p-0.5 text-center">
                              <div
                                title={`${row.name} ${c.date}：${c.count > 0 ? `已测 ${c.count} 条 (${c.status})` : '未测'}`}
                                className={`mx-auto flex h-5 w-5 items-center justify-center rounded text-[10px] tabular-nums ${cls}`}
                              >
                                {c.count > 0 ? c.count : ''}
                              </div>
                            </td>
                          );
                        })}
                        <td className="px-2 py-1.5 text-right font-medium tabular-nums text-[#334155]">
                          {testedDays}/{calendarData.days_in_month}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
};
