import React, { useState } from 'react';
import { format } from 'date-fns';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { AlertTriangle, ArrowRight, Calculator, CheckCircle2, Copy, Cpu, FlaskConical, Play, ShieldAlert, Sparkles } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Finding, type ProvisionalReadyAlert } from '../api/client';
import { Modal } from '../components/Modal';
import { Badge } from '../components/ui/badge';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '../components/ui/card';

interface DashboardPageProps {
  onNavigate: (
    tab: 'entry' | 'charts' | 'ooc' | 'reports' | 'settings',
    instrumentId?: number,
    focus?: { itemId?: number; highlightRecordIds?: number[]; grubbsLotId?: number },
  ) => void;
  refreshKey: number;
}

const SEV_BADGE: Record<Finding['severity'], { variant: 'destructive' | 'warning' | 'secondary' | 'outline'; label: string }> = {
  P0: { variant: 'destructive', label: 'P0 紧急' },
  P1: { variant: 'warning', label: 'P1 建议' },
  P2: { variant: 'secondary', label: 'P2 关注' },
  P3: { variant: 'outline', label: 'P3 提示' },
};

export const DashboardPage: React.FC<DashboardPageProps> = ({ onNavigate, refreshKey }) => {
  const qc = useQueryClient();
  const [confirmProv, setConfirmProv] = useState<ProvisionalReadyAlert | null>(null);

  const { data } = useQuery({
    queryKey: ['dashboard', refreshKey],
    queryFn: () => api.dashboard(),
  });
  const { data: pendingOOC = [] } = useQuery({
    queryKey: ['ooc-pending', refreshKey],
    queryFn: () => api.listOOCEvents('pending').then((l) => l.slice(0, 6)),
  });
  const { data: findingsRes } = useQuery({
    queryKey: ['v2-findings-dashboard', refreshKey],
    queryFn: () => api.v2Findings(),
  });

  const progressList = data?.instrument_progress || [];
  const pendingInstruments = progressList.filter((p) => p.total_lots > 0 && p.done_lots < p.total_lots);
  const provReady = data?.provisional_ready || [];
  const pendingCount = data?.pending_ooc_count ?? 0;
  const expiryCount = data?.expiry_alerts.length ?? 0;
  const topFindings = findingsRes?.top_findings || [];

  const handleCopyBrief = async () => {
    const todayStr = format(new Date(), 'MM-dd');
    const total = data?.today_count ?? 0;
    const ooc = data?.today_ooc_count ?? 0;
    const inCtrl = Math.max(0, total - ooc);
    const parts: string[] = [
      `【${todayStr} 室内质控简报】今日实测 ${total} 条，在控 ${inCtrl} 条，失控 ${ooc} 条，待处理失控 ${pendingCount} 项。`,
    ];
    if (pendingOOC.length > 0) {
      const oocSummary = pendingOOC
        .slice(0, 4)
        .map((e) => `${e.instrument_name}-${e.test_item_name}(${e.level_name}) ${(e.violated_rules || []).join('/')}`)
        .join('；');
      parts.push(`待处理明细：${oocSummary}${pendingOOC.length > 4 ? ' 等' : ''}。`);
    }
    if (pendingInstruments.length > 0) {
      parts.push(`未日清仪器：${pendingInstruments.map((p) => `${p.instrument_name}(${p.done_lots}/${p.total_lots})`).join('、')}。`);
    }
    if (expiryCount > 0) {
      parts.push(`效期预警：${expiryCount} 个质控批号临期或超期，请及时更换。`);
    }
    try {
      await navigator.clipboard.writeText(parts.join(' '));
      toast.success('今日质控简报已复制到剪贴板，可直接粘贴至科室群');
    } catch {
      toast.error('剪贴板写入失败，请手动检查浏览器权限');
    }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-[#111318]">科室质控总览</h1>
          <p className="mt-0.5 text-xs text-[#667085]">实时汇总今日室内质控进度、智能异常检测发现与质控品效期状态</p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="default" onClick={() => void handleCopyBrief()}>
            <Copy className="h-3.5 w-3.5" />
            复制今日简报
          </Button>
          <Button onClick={() => onNavigate('entry')} size="default">
            <Play className="h-3.5 w-3.5" />
            开始今日录入
          </Button>
        </div>
      </div>

      {/* 顶部一体式分割指标栏 */}
      <Card className="overflow-hidden">
        <div className="grid grid-cols-2 divide-y divide-[#EEF0F4] lg:grid-cols-4 lg:divide-x lg:divide-y-0">
          <div className="px-5 py-4">
            <div className="text-xs font-medium text-[#667085]">在用仪器 / 项目数</div>
            <div className="mt-1.5 flex items-baseline gap-2 tabular-nums">
              <span className="text-[28px] leading-none font-semibold tracking-tight text-[#111318]">
                {data?.instrument_count ?? 0}
              </span>
              <span className="text-xs text-[#667085]">台 / {data?.item_count ?? 0} 项</span>
            </div>
          </div>

          <div className="px-5 py-4">
            <div className="text-xs font-medium text-[#667085]">今日已录质控</div>
            <div className="mt-1.5 flex items-baseline gap-2 tabular-nums">
              <span className="text-[28px] leading-none font-semibold tracking-tight text-[#111318]">
                {data?.today_count ?? 0}
              </span>
              <span className="text-xs text-[#667085]">
                条 (今日失控{' '}
                <span className={(data?.today_ooc_count ?? 0) > 0 ? 'font-semibold text-red-600' : ''}>
                  {data?.today_ooc_count ?? 0}
                </span>
                )
              </span>
            </div>
          </div>

          <div className="px-5 py-4">
            <div className="flex items-center justify-between gap-2 text-xs font-medium text-[#667085]">
              <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                <span className={`h-1.5 w-1.5 shrink-0 rounded-full ${pendingCount > 0 ? 'bg-red-600' : 'bg-emerald-600'}`} />
                待闭环失控
              </span>
              <button type="button" onClick={() => onNavigate('ooc')} className="shrink-0 whitespace-nowrap text-[#111318] hover:underline">
                去处理 →
              </button>
            </div>
            <div className="mt-1.5 tabular-nums">
              <span
                className={`text-[28px] leading-none font-semibold tracking-tight ${
                  pendingCount > 0 ? 'text-red-600' : 'text-emerald-700'
                }`}
              >
                {pendingCount}
              </span>
            </div>
          </div>

          <div className="px-5 py-4">
            <div className="flex items-center gap-1.5 text-xs font-medium text-[#667085]">
              <span className={`h-1.5 w-1.5 rounded-full ${expiryCount > 0 ? 'bg-amber-500' : 'bg-emerald-600'}`} />
              批号效期预警 (≤15天)
            </div>
            <div className="mt-1.5 flex items-baseline gap-2 tabular-nums">
              <span
                className={`text-[28px] leading-none font-semibold tracking-tight ${
                  expiryCount > 0 ? 'text-amber-600' : 'text-emerald-700'
                }`}
              >
                {expiryCount}
              </span>
              <span className="text-xs text-[#667085]">个批号</span>
            </div>
          </div>
        </div>
      </Card>

      {/* 在用仪器快捷入口 + 今日日清进度 */}
      <Card>
        <CardContent className="px-5 py-4">
          <div className="mb-3 flex items-center justify-between text-xs">
            <span className="inline-flex items-center gap-2 font-semibold text-[#111318]">
              <Cpu className="h-3.5 w-3.5 text-[#667085]" />
              在用仪器快捷录入（今日日清进度）
            </span>
            {progressList.length === 0 ? (
              <button type="button" onClick={() => onNavigate('settings')} className="font-medium text-[#111318] hover:underline">
                前往系统设置配置仪器 →
              </button>
            ) : pendingInstruments.length > 0 ? (
              <span className="inline-flex items-center gap-1.5 rounded-full bg-amber-50 px-2.5 py-0.5 text-[11px] font-medium text-amber-700 ring-1 ring-amber-200/80">
                今日尚有 {pendingInstruments.length} 台仪器待开机质控：
                {pendingInstruments.slice(0, 3).map((p) => (
                  <button
                    key={p.instrument_id}
                    type="button"
                    onClick={() => onNavigate('entry', p.instrument_id)}
                    className="underline decoration-amber-400 underline-offset-2 hover:text-amber-900"
                  >
                    {p.instrument_name}
                  </button>
                ))}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700">
                <CheckCircle2 className="h-3 w-3" /> 全部在用仪器今日已完成开机质控
              </span>
            )}
          </div>
          {progressList.length === 0 ? (
            <div className="py-2 text-xs text-[#667085]">暂无仪器配置，请点击左侧「系统设置」维护专业组、仪器与检验项目。</div>
          ) : (
            <div className="flex flex-wrap gap-2">
              {progressList.map((p) => {
                const allDone = p.total_lots > 0 && p.done_lots >= p.total_lots;
                return (
                  <button
                    key={p.instrument_id}
                    type="button"
                    onClick={() => onNavigate('entry', p.instrument_id)}
                    className="group inline-flex items-center gap-2 rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] px-3 py-1.5 text-xs text-[#111318] transition-colors hover:border-zinc-400 hover:bg-white"
                  >
                    <span className="text-[11px] text-[#667085]">{p.section_name}</span>
                    <span className="font-medium">{p.instrument_name}</span>
                    <Badge variant={allDone ? 'success' : 'secondary'} className="px-1.5 py-0 text-[10px]">
                      {p.done_lots}/{p.total_lots} {allDone ? '已完成' : '待录'}
                    </Badge>
                    {p.ooc_count > 0 && (
                      <Badge variant="destructive" className="px-1.5 py-0 text-[10px]">
                        失控 {p.ooc_count}
                      </Badge>
                    )}
                    <ArrowRight className="h-3 w-3 text-[#98A2B3] transition-transform group-hover:translate-x-0.5 group-hover:text-[#111318]" />
                  </button>
                );
              })}
            </div>
          )}
        </CardContent>
      </Card>

      {/* 智能质控分析 · 本月需关注 Top 5 Findings */}
      {topFindings.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Sparkles className="h-4 w-4 text-zinc-700" />
              智能质控分析 · 本月需关注 ({topFindings.length})
            </CardTitle>
            <button type="button" onClick={() => onNavigate('reports')} className="text-xs font-medium text-[#667085] hover:text-[#111318]">
              查看完整月度分析 →
            </button>
          </CardHeader>
          <div className="divide-y divide-[#F1F3F6]">
            {topFindings.map((f) => {
              const sev = SEV_BADGE[f.severity] || SEV_BADGE.P3;
              return (
                <div key={f.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs hover:bg-[#F8F9FB]">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge variant={sev.variant}>{sev.label}</Badge>
                      <Badge variant="outline">{f.category}</Badge>
                      <span className="font-semibold text-[#111318]">{f.title}</span>
                    </div>
                    <p className="mt-1 text-[#475467]">{f.summary}</p>
                    <p className="mt-0.5 text-[11px] text-[#667085]">建议：{f.suggestion}</p>
                  </div>
                  {f.test_item_id ? (
                    <Button
                      variant="outline"
                      size="xs"
                      onClick={() => {
                        const grubbsLotId =
                          f.id.startsWith('lot-prov-') && typeof f.metrics?.qc_lot_id === 'number'
                            ? f.metrics.qc_lot_id
                            : undefined;
                        onNavigate('charts', undefined, {
                          itemId: f.test_item_id,
                          highlightRecordIds: f.evidence_record_ids || [],
                          grubbsLotId,
                        });
                      }}
                    >
                      {f.id.startsWith('lot-prov-') ? '试算 Grubbs 靶值 →' : '查看质控图 →'}
                    </Button>
                  ) : null}
                </div>
              );
            })}
          </div>
        </Card>
      )}

      {/* 20天暂定靶值满期转常规提醒 */}
      {provReady.length > 0 && (
        <Card className="border-zinc-300 bg-zinc-50/80">
          <CardContent className="px-5 py-3.5 text-xs">
            <div className="mb-2.5 flex items-center gap-2 font-semibold text-[#111318]">
              <Calculator className="h-4 w-4 text-zinc-700" />
              新批号已满 20 次测定，建议确立常规靶值 ({provReady.length} 项)
            </div>
            <div className="flex flex-wrap gap-2">
              {provReady.map((p) => (
                <button
                  key={p.qc_lot_id}
                  type="button"
                  onClick={() => setConfirmProv(p)}
                  className="inline-flex items-center gap-2 rounded-lg border border-[#E4E7EC] bg-white px-3 py-1.5 text-[#111318] shadow-2xs transition-colors hover:border-zinc-400"
                >
                  <span className="font-medium">
                    {p.instrument_name} · {p.test_item_name} ({p.level_name})
                  </span>
                  <span className="tabular-nums text-[#667085]">累计 {p.count} 次 → 对比并转常规</span>
                </button>
              ))}
            </div>
          </CardContent>
        </Card>
      )}

      {/* 双栏：待处理失控 + 效期预警 */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <ShieldAlert className="h-4 w-4 text-red-600" />
              待处理失控记录
            </CardTitle>
            <button type="button" onClick={() => onNavigate('ooc')} className="text-xs font-medium text-[#667085] hover:text-[#111318]">
              全部失控 →
            </button>
          </CardHeader>
          <div className="divide-y divide-[#F1F3F6]">
            {pendingOOC.length === 0 ? (
              <div className="flex items-center justify-center gap-2 py-10 text-xs text-[#667085]">
                <CheckCircle2 className="h-4 w-4 text-emerald-600" />
                当前无待处理失控记录
              </div>
            ) : (
              pendingOOC.map((ev) => (
                <div key={ev.id} className="flex items-center justify-between px-4 py-3 text-xs transition-colors hover:bg-[#F8F9FB]">
                  <div>
                    <div className="font-medium text-[#111318]">
                      {ev.instrument_name} · {ev.test_item_name} ({ev.level_name})
                    </div>
                    <div className="mt-0.5 tabular-nums text-[#667085]">
                      {ev.measured_at} | 结果: <span className="font-semibold text-red-600">{ev.raw_value}</span> | 规则:{' '}
                      {ev.violated_rules?.join(', ')}
                    </div>
                  </div>
                  <Button variant="outline" size="xs" onClick={() => onNavigate('ooc')} className="border-red-200 bg-red-50 text-red-700 hover:bg-red-100">
                    处理闭环
                  </Button>
                </div>
              ))
            )}
          </div>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <AlertTriangle className="h-4 w-4 text-amber-600" />
              质控品效期预警
            </CardTitle>
            <button type="button" onClick={() => onNavigate('settings')} className="text-xs font-medium text-[#667085] hover:text-[#111318]">
              批号管理 →
            </button>
          </CardHeader>
          <div className="divide-y divide-[#F1F3F6]">
            {!data || data.expiry_alerts.length === 0 ? (
              <div className="flex items-center justify-center gap-2 py-10 text-xs text-[#667085]">
                <FlaskConical className="h-4 w-4 text-emerald-600" />
                所有在用质控品均在有效期内
              </div>
            ) : (
              data.expiry_alerts.map((a) => (
                <div key={a.qc_lot_id} className="flex items-center justify-between px-4 py-3 text-xs">
                  <div>
                    <div className="font-medium text-[#111318]">
                      {a.instrument_name} · {a.test_item_name} ({a.level_name})
                    </div>
                    <div className="mt-0.5 tabular-nums text-[#667085]">
                      {a.alert_reason ? `[${a.alert_reason}] ` : ''}批号: {a.lot_no} · 有效期至 {a.expiry_date}
                    </div>
                  </div>
                  <Badge variant={a.alert_level === 'expired' ? 'destructive' : 'warning'}>
                    {a.days_left < 0 ? `已过期 ${Math.abs(a.days_left)} 天` : `剩 ${a.days_left} 天`}
                  </Badge>
                </div>
              ))
            )}
          </div>
        </Card>
      </div>

      <Modal
        open={!!confirmProv}
        title={`确立常规靶值：${confirmProv?.test_item_name} (${confirmProv?.level_name})`}
        onClose={() => setConfirmProv(null)}
      >
        {confirmProv && (
          <div className="space-y-4 text-xs tabular-nums">
            <div className="grid grid-cols-2 gap-3">
              <div className="rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] p-3.5">
                <div className="text-[#667085]">当前暂定靶值</div>
                <div className="mt-1.5 font-semibold text-[#111318]">Mean: {confirmProv.current_mean}</div>
                <div className="text-[#475467]">SD: {confirmProv.current_sd}</div>
              </div>
              <div className="rounded-lg border border-zinc-300 bg-zinc-50 p-3.5">
                <div className="font-medium text-[#111318]">累积 {confirmProv.count} 次实测统计</div>
                <div className="mt-1.5 font-semibold text-[#111318]">Mean: {confirmProv.cumulative_mean}</div>
                <div className="text-[#475467]">
                  SD: {confirmProv.cumulative_sd} (CV: {confirmProv.cumulative_cv}%)
                </div>
              </div>
            </div>
            <p className="text-[#667085]">确认后将把累积均值与 SD 设为常规靶值，并重新判读该批号数据。</p>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setConfirmProv(null)}>
                取消
              </Button>
              <Button
                onClick={async () => {
                  await api.applyTarget(confirmProv.qc_lot_id, confirmProv.cumulative_mean, confirmProv.cumulative_sd);
                  setConfirmProv(null);
                  toast.success('已确立常规靶值并完成重算');
                  void qc.invalidateQueries();
                }}
              >
                确认转为常规靶值
              </Button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
};
