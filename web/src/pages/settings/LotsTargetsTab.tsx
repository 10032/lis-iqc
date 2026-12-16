import React from 'react';
import { Plus, RefreshCw } from 'lucide-react';
import { toast } from 'sonner';
import { api, isNumericDataType, type Instrument, type QCLot, type TestItem } from '../../api/client';
import { useConfirm } from '../../components/ConfirmProvider';

interface LotsTargetsTabProps {
  instruments: Instrument[];
  items: TestItem[];
  selectedItemId: number;
  setSelectedItemId: (id: number) => void;
  currentLotItem: TestItem | undefined;
  lots: QCLot[];
  setLots: (lots: QCLot[]) => void;
  openBatchReplace: () => Promise<void>;
  openNewLot: () => void;
  openEditLot: (l: QCLot) => void;
  onDataChanged: () => void;
}

export const LotsTargetsTab: React.FC<LotsTargetsTabProps> = ({
  instruments,
  items,
  selectedItemId,
  setSelectedItemId,
  currentLotItem,
  lots,
  setLots,
  openBatchReplace,
  openNewLot,
  openEditLot,
  onDataChanged,
}) => {
  const { confirm } = useConfirm();

  return (
    <div className="space-y-3 rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <span className="font-medium text-[#475569]">选择检验项目：</span>
          <select
            value={selectedItemId}
            onChange={(e) => setSelectedItemId(Number(e.target.value))}
            className="rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
          >
            {items.map((it) => {
              const inst = instruments.find((i) => i.id === it.instrument_id);
              return (
                <option key={it.id} value={it.id}>
                  {inst?.name} · {it.code} {it.name}
                </option>
              );
            })}
          </select>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => void openBatchReplace()}
            className="inline-flex items-center gap-1 rounded border border-zinc-300 bg-zinc-100 px-3 py-1.5 font-medium text-[#111318] hover:bg-zinc-200/70"
          >
            <RefreshCw className="h-3.5 w-3.5" /> 同批号一键批量换批
          </button>
          {currentLotItem && (
            <button
              type="button"
              onClick={openNewLot}
              className="inline-flex items-center gap-1 rounded bg-zinc-900 px-3 py-1.5 text-white"
            >
              <Plus className="h-3.5 w-3.5" /> 新增批号水平
            </button>
          )}
        </div>
      </div>

      <table className="w-full border-collapse text-left tabular-nums">
        <thead>
          <tr className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-[#475569]">
            <th className="px-3 py-2">水平</th>
            <th className="px-3 py-2">批号</th>
            <th className="px-3 py-2">靶值 / 预期</th>
            <th className="px-3 py-2">启用日期</th>
            <th className="px-3 py-2">有效期</th>
            <th className="px-3 py-2">状态</th>
            <th className="px-3 py-2 text-right">操作</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[#F1F5F9]">
          {lots.map((l) => (
            <tr key={l.id}>
              <td className="px-3 py-2 font-medium">
                {l.level_name}
                {l.is_provisional && (
                  <span className="ml-1.5 rounded bg-[#FEF3C7] px-1.5 py-0.5 text-[10px] text-[#B45309]">暂定</span>
                )}
                {l.is_third_party !== false && (
                  <span className="ml-1.5 rounded bg-zinc-100 px-1.5 py-0.5 text-[10px] text-zinc-700">第三方</span>
                )}
              </td>
              <td className="px-3 py-2">
                <div>{l.lot_no}</div>
                {l.manufacturer && <div className="text-[10px] text-[#667085]">{l.manufacturer}</div>}
              </td>
              <td className="px-3 py-2">
                {isNumericDataType(currentLotItem?.data_type) && !(currentLotItem?.data_type === 'pcr_ct' && l.target_sd <= 0 && l.expected_value)
                  ? `${l.target_mean} ± ${l.target_sd}${l.expected_value ? ` (${l.expected_value})` : ''}`
                  : l.expected_value}
              </td>
              <td className="px-3 py-2">{l.start_date || '-'}</td>
              <td className="px-3 py-2">{l.expiry_date || '-'}</td>
              <td className="px-3 py-2">
                <button
                  type="button"
                  onClick={async () => {
                    await api.updateLot(l.id, { ...l, active: !l.active });
                    setLots(await api.listLots(currentLotItem!.id));
                    onDataChanged();
                  }}
                  className={`rounded px-2 py-0.5 text-[11px] font-medium ${
                    l.active ? 'bg-[#DCFCE7] text-[#15803D]' : 'bg-[#F1F5F9] text-[#64748B]'
                  }`}
                >
                  {l.active ? '在用' : '停用'}
                </button>
              </td>
              <td className="px-3 py-2 text-right">
                <button type="button" onClick={() => openEditLot(l)} className="mr-3 text-[#111318] hover:underline">
                  编辑
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    const ok = await confirm({
                      title: '删除批号',
                      description: '确认删除该批号？',
                      confirmText: '确认删除',
                      destructive: true,
                    });
                    if (!ok) return;
                    await api.deleteLot(l.id);
                    toast.success('已删除批号');
                    setLots(await api.listLots(currentLotItem!.id));
                    onDataChanged();
                  }}
                  className="text-[#DC2626]"
                >
                  删除
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};
