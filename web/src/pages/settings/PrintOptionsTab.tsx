import React, { useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, Printer } from 'lucide-react';
import { toast } from 'sonner';
import { api, type PrintOptions, type PrintSectionKey } from '../../api/client';
import { Button } from '../../components/ui/button';

const DEFAULT_ORDER: PrintSectionKey[] = ['stats', 'mu', 'sigma', 'narrative', 'charts', 'ooc', 'signature'];

const DEFAULT_PRINT_OPTS: PrintOptions = {
  orientation: 'portrait',
  density: 'standard',
  section_order: DEFAULT_ORDER,
  show_stats: true,
  show_mu: true,
  show_sigma: true,
  show_narrative: true,
  show_charts: true,
  show_ooc: true,
  show_signature: true,
};

const SECTION_META: Record<
  PrintSectionKey,
  { field: keyof Omit<PrintOptions, 'orientation' | 'density' | 'section_order'>; label: string; desc: string }
> = {
  stats: { field: 'show_stats', label: '项目月度质控统计汇总表', desc: '展示各项目靶值、实测均值、SD、CV%、Bias% 及 σ 值' },
  mu: { field: 'show_mu', label: 'ISO 15189 扩展测量不确定度 (U = 2·uc) 自动评定', desc: '展示当月月报快照自动评定的各项目扩展不确定度' },
  sigma: { field: 'show_sigma', label: '西格玛性能决策图', desc: '附带标准化 σ 方法决策散点图' },
  narrative: { field: 'show_narrative', label: '月度质控运行分析与改进总结', desc: '展示自动生成并支持微调的月度文字评价总结' },
  charts: { field: 'show_charts', label: '月度质控图（矢量）', desc: '按项目打印 L-J 质控图或定性/半定量时间轴' },
  ooc: { field: 'show_ooc', label: '当月失控及纠正措施记录', desc: '附带当月失控规则、原因分析及纠正措施台账' },
  signature: { field: 'show_signature', label: '底部签名与日期栏', desc: '打印操作/制表人、审核组长签字栏与打印日期' },
};

export const PrintOptionsTab: React.FC = () => {
  const [opts, setOpts] = useState<PrintOptions>(DEFAULT_PRINT_OPTS);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    api
      .getPrintOptions()
      .then((res) => setOpts({ ...DEFAULT_PRINT_OPTS, ...res, section_order: res.section_order?.length ? res.section_order : DEFAULT_ORDER }))
      .catch(() => {});
  }, []);

  const order = opts.section_order && opts.section_order.length > 0 ? opts.section_order : DEFAULT_ORDER;

  const moveSection = (idx: number, dir: -1 | 1) => {
    const target = idx + dir;
    if (target < 0 || target >= order.length) return;
    const next = [...order];
    [next[idx], next[target]] = [next[target], next[idx]];
    setOpts({ ...opts, section_order: next });
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const saved = await api.savePrintOptions({ ...opts, section_order: order });
      setOpts(saved);
      toast.success('月报打印布局、顺序与内容配置已保存');
    } catch (err: unknown) {
      toast.error(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-4 rounded-xl border border-[#E4E7EC] bg-white p-5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#F1F3F6] pb-3">
        <div>
          <h2 className="flex items-center gap-1.5 text-sm font-semibold text-[#111318]">
            <Printer className="h-4 w-4 text-[#111318]" />
            月度报告打印布局、顺序与内容开关
          </h2>
          <p className="mt-0.5 text-[#667085]">保存后将直接应用于「月度报告 → A4打印」页面与纸质打印输出</p>
        </div>
        <Button disabled={saving} onClick={() => void handleSave()}>
          {saving ? '保存中...' : '保存打印设置'}
        </Button>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div className="space-y-2 rounded-lg border border-[#E4E7EC] bg-[#F8FAFC] p-3.5">
          <div className="font-semibold text-[#111318]">纸张方向</div>
          <div className="flex flex-wrap gap-4 pt-1">
            <label className="flex cursor-pointer items-center gap-1.5">
              <input
                type="radio"
                checked={opts.orientation === 'portrait'}
                onChange={() => setOpts({ ...opts, orientation: 'portrait' })}
              />
              <span>A4 纵向（常规归档推荐）</span>
            </label>
            <label className="flex cursor-pointer items-center gap-1.5">
              <input
                type="radio"
                checked={opts.orientation === 'landscape'}
                onChange={() => setOpts({ ...opts, orientation: 'landscape' })}
              />
              <span>A4 横向（项目多/图表更宽）</span>
            </label>
          </div>
        </div>

        <div className="space-y-2 rounded-lg border border-[#E4E7EC] bg-[#F8FAFC] p-3.5">
          <div className="font-semibold text-[#111318]">排版密度</div>
          <div className="flex flex-wrap gap-4 pt-1">
            <label className="flex cursor-pointer items-center gap-1.5">
              <input
                type="radio"
                checked={opts.density === 'standard'}
                onChange={() => setOpts({ ...opts, density: 'standard' })}
              />
              <span>标准间距（舒展易读）</span>
            </label>
            <label className="flex cursor-pointer items-center gap-1.5">
              <input
                type="radio"
                checked={opts.density === 'compact'}
                onChange={() => setOpts({ ...opts, density: 'compact' })}
              />
              <span>紧凑省纸（缩小图表与边距）</span>
            </label>
          </div>
        </div>
      </div>

      <div className="space-y-2">
        <div className="font-semibold text-[#111318]">打印模块先后顺序与显示开关（可上下调整顺序，不勾选则隐藏）</div>
        <div className="space-y-2">
          {order.map((key, idx) => {
            const meta = SECTION_META[key];
            if (!meta) return null;
            return (
              <div
                key={key}
                className="flex items-center justify-between gap-3 rounded-lg border border-[#E4E7EC] bg-white px-3 py-2.5 hover:bg-[#F8FAFC]"
              >
                <label className="flex flex-1 cursor-pointer items-start gap-2.5">
                  <input
                    type="checkbox"
                    checked={opts[meta.field]}
                    onChange={(e) => setOpts({ ...opts, [meta.field]: e.target.checked })}
                    className="mt-0.5"
                  />
                  <div>
                    <div className="font-medium text-[#111318]">
                      <span className="mr-1.5 inline-block w-4 text-[#667085] tabular-nums">{idx + 1}.</span>
                      {meta.label}
                    </div>
                    <div className="mt-0.5 text-[11px] text-[#667085]">{meta.desc}</div>
                  </div>
                </label>
                <div className="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    disabled={idx === 0}
                    onClick={() => moveSection(idx, -1)}
                    className="rounded border border-[#D8DCE3] p-1 text-[#475467] hover:bg-zinc-100 disabled:opacity-30"
                    title="上移"
                  >
                    <ArrowUp className="h-3.5 w-3.5" />
                  </button>
                  <button
                    type="button"
                    disabled={idx === order.length - 1}
                    onClick={() => moveSection(idx, 1)}
                    className="rounded border border-[#D8DCE3] p-1 text-[#475467] hover:bg-zinc-100 disabled:opacity-30"
                    title="下移"
                  >
                    <ArrowDown className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
};
