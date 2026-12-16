import React, { useEffect, useState } from 'react';
import { format } from 'date-fns';
import { toast } from 'sonner';
import {
  api,
  type GrubbsResult,
  type LotCompareResult,
  type LotTargetHistory,
  type QCLot,
  type TestItem,
} from '../api/client';
import { Modal } from './Modal';
import { Button } from './ui/button';
import { Input } from './ui/input';

interface EventModalProps {
  open: boolean;
  onClose: () => void;
  item: TestItem | undefined;
  operatorName: string;
  onSaved: () => Promise<void>;
}

export const EventModal: React.FC<EventModalProps> = ({ open, onClose, item, operatorName, onSaved }) => {
  const [form, setForm] = useState({
    event_date: format(new Date(), 'yyyy-MM-dd'),
    event_type: '重新定标',
    note: '',
    scope: 'item' as 'item' | 'instrument',
  });

  const handleAdd = async () => {
    if (!item) return;
    await api.createQCEvent({
      instrument_id: item.instrument_id,
      test_item_id: form.scope === 'instrument' ? null : item.id,
      event_date: form.event_date,
      event_type: form.event_type,
      note: form.note,
      operator_name: operatorName,
    });
    onClose();
    toast.success('已添加质控事件标记');
    await onSaved();
  };

  return (
    <Modal open={open} title="添加质控事件标记" onClose={onClose}>
      <div className="space-y-3 text-xs">
        <div className="grid grid-cols-2 gap-3">
          <label className="block">
            <span className="font-medium text-[#475467]">事件日期</span>
            <Input
              type="date"
              value={form.event_date}
              onChange={(e) => setForm({ ...form, event_date: e.target.value })}
              className="mt-1 tabular-nums"
            />
          </label>
          <label className="block">
            <span className="font-medium text-[#475467]">事件类型</span>
            <select
              value={form.event_type}
              onChange={(e) => setForm({ ...form, event_type: e.target.value })}
              className="mt-1 h-8 w-full rounded-lg border border-[#D8DCE3] bg-white px-2.5 text-xs"
            >
              <option value="重新定标">重新定标</option>
              <option value="更换试剂">更换试剂</option>
              <option value="仪器维护">仪器维护</option>
              <option value="更换批号">更换批号</option>
            </select>
          </label>
        </div>
        <div className="flex gap-4">
          <label className="flex items-center gap-1.5">
            <input type="radio" checked={form.scope === 'item'} onChange={() => setForm({ ...form, scope: 'item' })} />
            <span>仅当前项目</span>
          </label>
          <label className="flex items-center gap-1.5">
            <input type="radio" checked={form.scope === 'instrument'} onChange={() => setForm({ ...form, scope: 'instrument' })} />
            <span>整台仪器（影响全项目质控图）</span>
          </label>
        </div>
        <label className="block">
          <span className="font-medium text-[#475467]">说明备注</span>
          <Input
            type="text"
            placeholder="如：更换试剂R1批号并重新两点定标"
            value={form.note}
            onChange={(e) => setForm({ ...form, note: e.target.value })}
            className="mt-1"
          />
        </label>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button onClick={() => void handleAdd()}>保存标记</Button>
        </div>
      </div>
    </Modal>
  );
};

interface CumulativeGrubbsModalProps {
  lot: QCLot | null;
  onClose: () => void;
  operatorName: string;
  onApplied: () => Promise<void>;
}

export const CumulativeGrubbsModal: React.FC<CumulativeGrubbsModalProps> = ({ lot, onClose, operatorName, onApplied }) => {
  const [cumResult, setCumResult] = useState<{ count: number; mean: number; sd: number; cv_percent: number } | null>(null);
  const [grubbsResult, setGrubbsResult] = useState<GrubbsResult | null>(null);
  const [targetHistory, setTargetHistory] = useState<LotTargetHistory[]>([]);
  const [cumError, setCumError] = useState('');

  useEffect(() => {
    if (!lot) return;
    setCumResult(null);
    setGrubbsResult(null);
    setTargetHistory([]);
    setCumError('');
    Promise.all([
      api.cumulativeTarget(lot.id),
      api.v2GrubbsTarget(lot.id).catch(() => null),
      api.lotTargetHistory(lot.id).catch(() => []),
    ])
      .then(([res, gr, hist]) => {
        setCumResult(res);
        setGrubbsResult(gr);
        setTargetHistory(hist);
      })
      .catch((e: unknown) => {
        setCumError(e instanceof Error ? e.message : '试算失败');
      });
  }, [lot]);

  const handleApply = async (mean: number, sd: number) => {
    if (!lot) return;
    await api.applyTarget(lot.id, mean, sd, '累积靶值 / Grubbs 筛选确立', operatorName);
    onClose();
    toast.success('已更新靶值并重算全部规则');
    await onApplied();
  };

  return (
    <Modal open={!!lot} title={`累积靶值与 Grubbs 离群值筛选 - ${lot?.level_name} (${lot?.lot_no})`} onClose={onClose}>
      <div className="space-y-3 text-xs">
        <div className="rounded-lg bg-[#F8F9FB] p-3 tabular-nums">
          当前设定靶值：Mean = <strong>{lot?.target_mean}</strong>，SD = <strong>{lot?.target_sd}</strong>
        </div>
        {cumError && <div className="rounded-lg bg-red-50 p-3 text-red-700">{cumError}</div>}
        {cumResult && (
          <div className="space-y-1.5 rounded-lg border border-zinc-200 bg-zinc-50 p-3 tabular-nums">
            <div className="font-semibold text-[#111318]">常规累积统计（{cumResult.count} 条在控记录）</div>
            <div>
              Mean = <strong>{cumResult.mean}</strong> | SD = <strong>{cumResult.sd}</strong> | CV% ={' '}
              <strong>{cumResult.cv_percent}%</strong>
            </div>
            <Button size="xs" onClick={() => void handleApply(cumResult.mean, cumResult.sd)} className="mt-1">
              应用常规累积靶值
            </Button>
          </div>
        )}
        {grubbsResult && (
          <div className="space-y-1.5 rounded-lg border border-zinc-300 bg-white p-3 tabular-nums">
            <div className="font-semibold text-[#111318]">
              Grubbs 离群值检验（剔除 {grubbsResult.outlier_values?.length ?? 0} 个离群点，保留 {grubbsResult.clean_count} 条）
            </div>
            {grubbsResult.outlier_values && grubbsResult.outlier_values.length > 0 && (
              <div className="text-[11px] text-amber-700">已自动筛除离群值：{grubbsResult.outlier_values.join(', ')}</div>
            )}
            <div>
              Clean Mean = <strong>{grubbsResult.mean}</strong> | Clean SD = <strong>{grubbsResult.sd}</strong> | CV% ={' '}
              <strong>{grubbsResult.cv_percent}%</strong>
            </div>
            <Button variant="outline" size="xs" onClick={() => void handleApply(grubbsResult.mean, grubbsResult.sd)} className="mt-1">
              应用 Grubbs 净化靶值
            </Button>
          </div>
        )}
        {targetHistory.length > 0 && (
          <div className="space-y-1.5 rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] p-3">
            <div className="font-semibold text-[#111318]">靶值变更履历（ISO 15189 追溯）</div>
            <div className="max-h-28 space-y-1 overflow-y-auto text-[11px] tabular-nums text-[#475467]">
              {targetHistory.map((h) => (
                <div key={h.id}>
                  {h.changed_at} · {h.old_mean}±{h.old_sd} → <strong>{h.new_mean}±{h.new_sd}</strong> ({h.source_desc}
                  {h.changed_by ? ` · ${h.changed_by}` : ''})
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
};

interface ParallelCompareModalProps {
  open: boolean;
  onClose: () => void;
  lots: QCLot[];
}

export const ParallelCompareModal: React.FC<ParallelCompareModalProps> = ({ open, onClose, lots }) => {
  const [oldLotId, setOldLotId] = useState<number>(0);
  const [newLotId, setNewLotId] = useState<number>(0);
  const [oldText, setOldText] = useState('');
  const [newText, setNewText] = useState('');
  const [result, setResult] = useState<LotCompareResult | null>(null);

  const handleRun = async () => {
    try {
      if (oldLotId > 0 && newLotId > 0) {
        if (oldLotId === newLotId) {
          toast.error('请选择两个不同的批号进行比对');
          return;
        }
        const res = await api.v2ParallelCompare({ old_lot_id: oldLotId, new_lot_id: newLotId });
        setResult(res);
        return;
      }
      const parseNums = (s: string) =>
        s
          .split(/[\s,;，；\n]+/)
          .map((x) => Number(x.trim()))
          .filter((n) => !Number.isNaN(n));
      const res = await api.v2ParallelCompare({ old_values: parseNums(oldText), new_values: parseNums(newText) });
      setResult(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '平行比对失败');
    }
  };

  return (
    <Modal open={open} title="新旧批号平行比对（Welch t 检验 + F 检验）" onClose={onClose}>
      <div className="space-y-3 text-xs">
        <div className="grid grid-cols-2 gap-3 rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] p-2.5">
          <label className="block">
            <span className="font-medium text-[#475467]">直接选用旧批号（可选）</span>
            <select
              value={oldLotId}
              onChange={(e) => setOldLotId(Number(e.target.value))}
              className="mt-1 w-full rounded-md border border-[#D8DCE3] bg-white px-2 py-1.5 text-xs"
            >
              <option value={0}>-- 手动粘贴数值 --</option>
              {lots.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.level_name} · {l.lot_no} {l.active ? '(在用)' : '(已停用)'}
                </option>
              ))}
            </select>
          </label>
          <label className="block">
            <span className="font-medium text-[#475467]">直接选用新批号（可选）</span>
            <select
              value={newLotId}
              onChange={(e) => setNewLotId(Number(e.target.value))}
              className="mt-1 w-full rounded-md border border-[#D8DCE3] bg-white px-2 py-1.5 text-xs"
            >
              <option value={0}>-- 手动粘贴数值 --</option>
              {lots.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.level_name} · {l.lot_no} {l.active ? '(在用)' : '(已停用)'}
                </option>
              ))}
            </select>
          </label>
        </div>
        {!(oldLotId > 0 && newLotId > 0) && (
          <div className="grid grid-cols-2 gap-3">
            <label className="block">
              <span className="font-medium text-[#475467]">旧批号平行测定值（空格/逗号分隔）</span>
              <textarea
                rows={4}
                value={oldText}
                onChange={(e) => setOldText(e.target.value)}
                placeholder="5.50, 5.52, 5.48, 5.51, 5.49"
                className="mt-1 w-full rounded-lg border border-[#D8DCE3] p-2 font-mono text-xs tabular-nums"
              />
            </label>
            <label className="block">
              <span className="font-medium text-[#475467]">新批号平行测定值（空格/逗号分隔）</span>
              <textarea
                rows={4}
                value={newText}
                onChange={(e) => setNewText(e.target.value)}
                placeholder="5.85, 5.88, 5.82, 5.86, 5.84"
                className="mt-1 w-full rounded-lg border border-[#D8DCE3] p-2 font-mono text-xs tabular-nums"
              />
            </label>
          </div>
        )}
        <Button onClick={() => void handleRun()}>运行 Welch t / F 检验</Button>
        {result && (
          <div className="space-y-2 rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] p-3 tabular-nums">
            <div className="grid grid-cols-2 gap-2">
              <div>旧批 (N={result.old_count}): {result.old_mean} ± {result.old_sd}</div>
              <div>新批 (N={result.new_count}): {result.new_mean} ± {result.new_sd}</div>
              <div>均值差: {result.diff_mean} ({result.diff_percent}%)</div>
              <div>
                t={result.t_statistic} (p={result.t_p_value}) | F={result.f_statistic} (p={result.f_p_value})
              </div>
            </div>
            <div className="font-medium text-[#111318]">{result.conclusion}</div>
          </div>
        )}
      </div>
    </Modal>
  );
};
