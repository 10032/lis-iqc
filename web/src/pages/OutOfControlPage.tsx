import React, { useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { CheckCircle2, PlusCircle, Printer, Sparkles } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Operator, type OutOfControlEvent, type QCRecord, type SingleOOCReport } from '../api/client';
import { AttachmentBox } from '../components/AttachmentBox';
import { Modal } from '../components/Modal';
import { LJChart } from '../components/LJChart';
import { Button } from '../components/ui/button';

interface OutOfControlPageProps {
  currentOperator: Operator | null;
  refreshKey: number;
  onDataChanged: () => void;
}

const QUICK_CAUSES = ['质控品复溶/混匀不均', '试剂开瓶过久/挥发', '校准曲线漂移', '加样针气泡/挂液', '拿错质控品水平'];
const QUICK_ACTIONS = ['重新混匀后复测在控', '重新定标后复测全水平在控', '更换新开瓶质控品复测', '清洗加样针与流路后复测'];
const PATIENT_IMPACT_PRESETS = [
  '开机质控未发临床报告，未波及患者标本',
  '复核前序标本与复测偏差 < 1/2 TEa，评估无显著临床风险放行',
  '已对上次在控后受影响时段标本全部复查并召回改发报告',
];

export const OutOfControlPage: React.FC<OutOfControlPageProps> = ({ currentOperator, refreshKey, onDataChanged }) => {
  const [statusFilter, setStatusFilter] = useState<string>('');
  const [selected, setSelected] = useState<OutOfControlEvent | null>(null);
  const [checkedIds, setCheckedIds] = useState<number[]>([]);
  const [retestOptions, setRetestOptions] = useState<QCRecord[]>([]);

  // 表单
  const [causeCategory, setCauseCategory] = useState('质控品因素');
  const [causeDetail, setCauseDetail] = useState('');
  const [correctiveAction, setCorrectiveAction] = useState('');
  const [patientImpactScope, setPatientImpactScope] = useState('');
  const [patientImpactAction, setPatientImpactAction] = useState('');
  const [excluded, setExcluded] = useState(false);
  const [retestId, setRetestId] = useState<number | ''>('');
  const [inlineRetestVal, setInlineRetestVal] = useState('');
  const [singleReport, setSingleReport] = useState<SingleOOCReport | null>(null);

  const { data: events = [], refetch } = useQuery({
    queryKey: ['ooc-events', statusFilter, refreshKey],
    queryFn: () => api.listOOCEvents(statusFilter || undefined),
  });

  useEffect(() => {
    setCheckedIds((prev) => prev.filter((id) => events.some((e) => e.id === id && e.status !== 'reviewed')));
    if (selected) {
      const updated = events.find((e) => e.id === selected.id) || null;
      if (updated) selectEvent(updated);
      else setSelected(null);
    } else if (events.length > 0) {
      selectEvent(events[0]);
    }
  }, [events]);

  const load = async () => {
    await refetch();
  };

  const selectEvent = (ev: OutOfControlEvent) => {
    setSelected(ev);
    setCauseCategory(ev.cause_category || '质控品因素');
    setCauseDetail(ev.cause_detail || '');
    setCorrectiveAction(ev.corrective_action || '');
    setPatientImpactScope(ev.patient_impact_scope || '');
    setPatientImpactAction(ev.patient_impact_action || '');
    setExcluded(ev.excluded_from_stats);
    setRetestId(ev.retest_record_id ?? '');
    setInlineRetestVal('');

    if (ev.test_item_id && ev.measured_at) {
      api
        .listRecords({ test_item_id: String(ev.test_item_id), start_date: ev.measured_at, end_date: ev.measured_at })
        .then((recs) => {
          setRetestOptions(recs.filter((r) => r.id !== ev.qc_record_id && r.status !== 'out_of_control'));
        });
    }
  };

  const applyDraft = () => {
    if (!selected?.auto_diagnosis) return;
    setCauseDetail(selected.auto_diagnosis.draft_cause);
    setCorrectiveAction(selected.auto_diagnosis.draft_action);
  };

  const handleSave = async () => {
    if (!selected) return;
    await api.updateOOCEvent(selected.id, {
      cause_category: causeCategory,
      cause_detail: causeDetail,
      corrective_action: correctiveAction,
      patient_impact_scope: patientImpactScope,
      patient_impact_action: patientImpactAction,
      retest_record_id: retestId === '' ? null : Number(retestId),
      excluded_from_stats: excluded,
      handler_name: currentOperator?.name || '检验员',
    });
    await load();
    onDataChanged();
  };

  const handleInlineRetest = async () => {
    if (!selected || !inlineRetestVal.trim()) return;
    const created = await api.retestOOCEvent(selected.id, inlineRetestVal.trim(), currentOperator?.name || '检验员');
    setRetestId(created.id);
    setInlineRetestVal('');
    await load();
    onDataChanged();
  };

  const [reviewerPin, setReviewerPin] = useState('');
  const { data: pinPolicy } = useQuery({
    queryKey: ['reviewer-pin-policy'],
    queryFn: () => api.getReviewerPinPolicy(),
  });

  const handleReview = async () => {
    if (!selected) return;
    if (currentOperator?.role !== 'reviewer') {
      toast.warning('请先在顶部切换为“审核组长”身份后再执行审核确认');
      return;
    }
    try {
      await api.reviewOOCEvent(selected.id, currentOperator.name, reviewerPin);
      setReviewerPin('');
      toast.success('已完成失控审核闭环');
      await load();
      onDataChanged();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '审核失败');
    }
  };

  const handleBatchReview = async () => {
    if (checkedIds.length === 0) return;
    if (currentOperator?.role !== 'reviewer') {
      toast.warning('请先在顶部切换为“审核组长”身份后再执行批量审核');
      return;
    }
    try {
      await api.batchReviewOOCEvents(checkedIds, currentOperator.name, reviewerPin);
      setCheckedIds([]);
      setReviewerPin('');
      toast.success('已完成批量审核闭环');
      await load();
      onDataChanged();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '批量审核失败');
    }
  };

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
      {/* 左侧列表 */}
      <div className="rounded-xl border border-[#E4E7EC] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.04)] lg:col-span-5">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#EEF0F4] px-4 py-3">
          <span className="text-sm font-semibold text-[#111318]">失控处理闭环台账</span>
          <div className="flex items-center gap-2">
            {checkedIds.length > 0 && (
              <div className="flex items-center gap-1.5">
                {pinPolicy?.require_reviewer_pin && (
                  <input
                    type="password"
                    placeholder="组长PIN"
                    value={reviewerPin}
                    onChange={(e) => setReviewerPin(e.target.value)}
                    className="h-7 w-20 rounded border border-[#D8DCE3] bg-white px-2 text-xs"
                  />
                )}
                <button
                  type="button"
                  onClick={() => void handleBatchReview()}
                  className="rounded bg-[#15803D] px-2.5 py-1 text-[11px] font-medium text-white hover:bg-[#166534]"
                >
                  批量审核 ({checkedIds.length})
                </button>
              </div>
            )}
            <select
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="rounded border border-[#CBD5E1] bg-white px-2 py-1 text-xs"
            >
              <option value="">全部状态</option>
              <option value="pending">待处理</option>
              <option value="handled">待审核</option>
              <option value="reviewed">已闭环</option>
            </select>
          </div>
        </div>

        <div className="max-h-[72vh] divide-y divide-[#F1F5F9] overflow-y-auto">
          {events.length === 0 ? (
            <div className="py-12 text-center text-xs text-[#64748B]">暂无失控记录</div>
          ) : (
            events.map((ev) => (
              <div
                key={ev.id}
                className={`flex items-start gap-2 px-3 py-3 text-xs transition-colors ${
                  selected?.id === ev.id ? 'bg-zinc-100/90' : 'hover:bg-[#F8F9FB]'
                }`}
              >
                {ev.status !== 'reviewed' && (
                  <input
                    type="checkbox"
                    checked={checkedIds.includes(ev.id)}
                    onChange={(e) =>
                      setCheckedIds((prev) => (e.target.checked ? [...prev, ev.id] : prev.filter((x) => x !== ev.id)))
                    }
                    className="mt-1"
                  />
                )}
                <button type="button" onClick={() => selectEvent(ev)} className="flex-1 text-left">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-[#0F172A]">
                      {ev.test_item_code} · {ev.test_item_name} ({ev.level_name})
                    </span>
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${
                        ev.status === 'reviewed'
                          ? 'bg-[#DCFCE7] text-[#15803D]'
                          : ev.status === 'handled'
                            ? 'bg-[#FEF3C7] text-[#B45309]'
                            : 'bg-[#FEE2E2] text-[#B91C1C]'
                      }`}
                    >
                      {ev.status === 'reviewed' ? '已审核闭环' : ev.status === 'handled' ? '已处理待审' : '待处理'}
                    </span>
                  </div>
                  <div className="mt-1 tabular-nums text-[#475569]">
                    {ev.instrument_name} · {ev.measured_at} · 结果: <strong className="text-[#DC2626]">{ev.raw_value}</strong> · 规则:{' '}
                    {ev.violated_rules?.join(', ')}
                  </div>
                </button>
              </div>
            ))
          )}
        </div>
      </div>

      {/* 右侧处理与智能诊断 */}
      <div className="space-y-4 lg:col-span-7">
        {!selected ? (
          <div className="rounded-md border border-[#E2E8F0] bg-white p-12 text-center text-sm text-[#64748B]">
            请在左侧选择一条失控事件进行处理
          </div>
        ) : (
          <>
            {/* 离线规则引擎自动诊断卡片 */}
            <div className="rounded-xl border border-[#E4E7EC] bg-zinc-50/70 p-4 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 font-semibold text-[#111318]">
                  <Sparkles className="h-4 w-4 text-zinc-700" />
                  离线自动诊断建议：{selected.auto_diagnosis?.error_type_label}
                </div>
                <Button size="xs" onClick={applyDraft}>
                  一键填入草稿
                </Button>
              </div>
              <p className="mt-1.5 text-[#334155]">{selected.auto_diagnosis?.scope_hint}</p>
              <div className="mt-2 grid grid-cols-1 gap-3 md:grid-cols-2">
                <div>
                  <div className="font-medium text-[#0F172A]">可能原因排查：</div>
                  <ul className="mt-1 list-disc space-y-0.5 pl-4 text-[#475569]">
                    {selected.auto_diagnosis?.possible_causes?.map((c, i) => (
                      <li key={i}>{c}</li>
                    ))}
                  </ul>
                </div>
                <div>
                  <div className="font-medium text-[#0F172A]">推荐纠正措施：</div>
                  <ul className="mt-1 list-disc space-y-0.5 pl-4 text-[#475569]">
                    {selected.auto_diagnosis?.suggested_actions?.map((a, i) => (
                      <li key={i}>{a}</li>
                    ))}
                  </ul>
                </div>
              </div>
            </div>

            {/* 人工闭环表单 + 内嵌补录复测 */}
            <div className="space-y-3 rounded-md border border-[#E2E8F0] bg-white p-4 text-xs">
              <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                <label className="block">
                  <span className="font-medium text-[#475569]">失控原因分类</span>
                  <select
                    value={causeCategory}
                    onChange={(e) => setCauseCategory(e.target.value)}
                    className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
                  >
                    <option value="质控品因素">质控品因素（复溶/混匀/效期）</option>
                    <option value="试剂因素">试剂因素（开瓶/换批/变质）</option>
                    <option value="仪器因素">仪器因素（加样针/光路/温控）</option>
                    <option value="校准因素">校准因素（定标漂移/曲线过期）</option>
                    <option value="人为操作">人为操作（拿错瓶/录入错误）</option>
                    <option value="其他原因">其他原因</option>
                  </select>
                </label>

                <label className="block">
                  <span className="font-medium text-[#475569]">已关联复测记录</span>
                  <select
                    value={retestId}
                    onChange={(e) => setRetestId(e.target.value === '' ? '' : Number(e.target.value))}
                    className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
                  >
                    <option value="">-- 暂未关联 --</option>
                    {retestOptions.map((r) => (
                      <option key={r.id} value={r.id}>
                        批{r.batch_no} ({r.level_name}): {r.raw_value} [{r.status === 'in_control' ? '在控' : '警告'}]
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              {/* 内嵌立即录入复测值 */}
              <div className="flex flex-wrap items-center gap-2 rounded border border-[#E2E8F0] bg-[#F8FAFC] p-2.5">
                <span className="font-medium text-[#334155]">直接补录复测值：</span>
                <input
                  type="text"
                  placeholder="输入复测结果（自动入库并绑定）"
                  value={inlineRetestVal}
                  onChange={(e) => setInlineRetestVal(e.target.value)}
                  className="w-52 rounded border border-[#CBD5E1] bg-white px-2.5 py-1 tabular-nums"
                />
                <button
                  type="button"
                  onClick={() => void handleInlineRetest()}
                  className="inline-flex items-center gap-1 rounded bg-[#0D9488] px-3 py-1 font-medium text-white hover:bg-[#0F766E]"
                >
                  <PlusCircle className="h-3.5 w-3.5" /> 补录并关联
                </button>
              </div>

              <div>
                <div className="mb-1 flex flex-wrap items-center gap-1.5">
                  <span className="font-medium text-[#475569]">原因详细说明</span>
                  {QUICK_CAUSES.map((c) => (
                    <button
                      key={c}
                      type="button"
                      onClick={() => setCauseDetail(c)}
                      className="rounded bg-[#F1F5F9] px-1.5 py-0.5 text-[10px] text-[#475569] hover:bg-[#E2E8F0]"
                    >
                      + {c}
                    </button>
                  ))}
                </div>
                <textarea
                  rows={2}
                  value={causeDetail}
                  onChange={(e) => setCauseDetail(e.target.value)}
                  className="w-full rounded border border-[#CBD5E1] p-2"
                />
              </div>

              <div>
                <div className="mb-1 flex flex-wrap items-center gap-1.5">
                  <span className="font-medium text-[#475569]">纠正与预防措施</span>
                  {QUICK_ACTIONS.map((a) => (
                    <button
                      key={a}
                      type="button"
                      onClick={() => setCorrectiveAction(a)}
                      className="rounded bg-[#F1F5F9] px-1.5 py-0.5 text-[10px] text-[#475569] hover:bg-[#E2E8F0]"
                    >
                      + {a}
                    </button>
                  ))}
                </div>
                <textarea
                  rows={2}
                  value={correctiveAction}
                  onChange={(e) => setCorrectiveAction(e.target.value)}
                  className="w-full rounded border border-[#CBD5E1] p-2"
                />
              </div>

              <div className="space-y-2 rounded-lg border border-zinc-200 bg-zinc-50/70 p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-semibold text-[#111318]">患者结果影响评估与召回追溯（ISO 15189 7.3.7.2）</span>
                  <div className="flex flex-wrap gap-1">
                    {PATIENT_IMPACT_PRESETS.map((p) => (
                      <button
                        key={p}
                        type="button"
                        onClick={() => setPatientImpactAction(p)}
                        className="rounded border border-zinc-200 bg-white px-1.5 py-0.5 text-[10px] text-[#475467] hover:bg-zinc-100"
                      >
                        + {p.slice(0, 12)}…
                      </button>
                    ))}
                  </div>
                </div>
                <div className="grid grid-cols-1 gap-2 md:grid-cols-3">
                  <input
                    type="text"
                    placeholder="受影响时段/标本范围（如 无或 08:30-09:15 共12例）"
                    value={patientImpactScope}
                    onChange={(e) => setPatientImpactScope(e.target.value)}
                    className="rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
                  />
                  <input
                    type="text"
                    placeholder="患者样本评估与召回处置结论"
                    value={patientImpactAction}
                    onChange={(e) => setPatientImpactAction(e.target.value)}
                    className="rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5 md:col-span-2"
                  />
                </div>
              </div>

              <label className="flex items-center gap-2">
                <input type="checkbox" checked={excluded} onChange={(e) => setExcluded(e.target.checked)} />
                <span className="font-medium text-[#0F172A]">将该失控点剔除出当月统计（不计入均值/SD/CV 与后续连续规则，仅在图上保留标记）</span>
              </label>

              <AttachmentBox entityType="ooc" entityId={selected.id} />

              <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[#F1F5F9] pt-3">
                <div className="text-[#64748B]">
                  处理人: <strong>{selected.handler_name || '-'}</strong> | 审核人: <strong>{selected.reviewer_name || '-'}</strong>
                </div>
                <div className="flex items-center gap-2">
                  <Button
                    variant="outline"
                    onClick={async () => {
                      const rep = await api.v2SingleOOCReport(selected.id);
                      setSingleReport(rep);
                    }}
                  >
                    <Printer className="h-3.5 w-3.5" />
                    单次失控报告
                  </Button>
                  <Button onClick={() => void handleSave()}>保存处理记录</Button>
                  {pinPolicy?.require_reviewer_pin && (
                    <input
                      type="password"
                      placeholder="组长PIN"
                      value={reviewerPin}
                      onChange={(e) => setReviewerPin(e.target.value)}
                      className="h-8 w-24 rounded-md border border-[#D8DCE3] bg-white px-2 text-xs"
                    />
                  )}
                  <Button
                    variant="outline"
                    onClick={() => void handleReview()}
                    className="border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100"
                  >
                    <CheckCircle2 className="h-3.5 w-3.5" />
                    组长审核闭环
                  </Button>
                </div>
              </div>
            </div>
          </>
        )}
      </div>

      {/* 单次失控一页纸 A4 报告弹窗 */}
      <Modal
        open={!!singleReport}
        title="单次室内质控失控分析与纠正报告"
        maxWidthClass="max-w-3xl"
        onClose={() => setSingleReport(null)}
      >
        {singleReport && (
          <div className="space-y-4 text-xs">
            <div className="no-print flex justify-end">
              <Button size="xs" onClick={() => window.print()}>
                <Printer className="h-3.5 w-3.5" /> 打印 / 导出 PDF
              </Button>
            </div>
            <div className="space-y-3 rounded-lg border border-[#E4E7EC] bg-white p-5">
              <div className="border-b border-[#111318] pb-2 text-center">
                <div className="text-base font-bold text-[#111318]">
                  {singleReport.hospital.hospital_name ? `${singleReport.hospital.hospital_name} ` : ''}
                  {singleReport.hospital.department_name || '临床检验科'} · 室内质控失控处理单
                </div>
                <div className="mt-0.5 text-[11px] text-[#667085] tabular-nums">
                  仪器：{singleReport.event.instrument_name} | 项目：{singleReport.event.test_item_code} · {singleReport.event.test_item_name} ({singleReport.event.level_name})
                </div>
              </div>
              <div className="grid grid-cols-2 gap-2 rounded bg-[#F8F9FB] p-3 tabular-nums">
                <div>测定日期：{singleReport.event.measured_at}</div>
                <div>质控批号：{singleReport.event.lot_no}</div>
                <div>测定结果：<strong className="text-red-600">{singleReport.event.raw_value}</strong></div>
                <div>触发规则：<strong>{singleReport.event.violated_rules?.join(', ')}</strong></div>
                <div>处理人：{singleReport.event.handler_name || '-'}</div>
                <div>审核组长：{singleReport.event.reviewer_name || '-'}</div>
              </div>
              <LJChart
                records={singleReport.recent_records}
                lots={singleReport.lots}
                highlightRecordIds={singleReport.record.evidence || [singleReport.record.id]}
                height={190}
                compact
              />
              <div className="space-y-1.5 border-t border-[#E4E7EC] pt-2">
                <div><strong>智能诊断：</strong>{singleReport.event.auto_diagnosis?.error_type_label} — {singleReport.event.auto_diagnosis?.scope_hint}</div>
                <div><strong>原因分析：</strong>{singleReport.event.cause_detail || singleReport.event.cause_category || '-'}</div>
                <div><strong>纠正措施：</strong>{singleReport.event.corrective_action || '-'}</div>
                <div>
                  <strong>患者结果影响评估（Look-back）：</strong>
                  {singleReport.event.patient_impact_scope ? `[范围：${singleReport.event.patient_impact_scope}] ` : ''}
                  {singleReport.event.patient_impact_action || '尚未填写'}
                </div>
              </div>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
};
