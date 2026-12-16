import React from 'react';
import { api, isNumericDataType } from '../../api/client';
import { Modal } from '../../components/Modal';
import type { SettingsModalsProps } from './SettingsModals';

export const LotConfigModals: React.FC<SettingsModalsProps> = ({
  batchReplaceOpen,
  setBatchReplaceOpen,
  activeLotGroups,
  oldLotNoSelected,
  setOldLotNoSelected,
  batchLotRows,
  setBatchLotRows,
  batchNewLotNo,
  setBatchNewLotNo,
  batchNewExpiry,
  setBatchNewExpiry,
  handleCommitBatchReplace,
  lotModalOpen,
  setLotModalOpen,
  editingLot,
  setEditingLot,
  currentLotItem,
  handleSaveLot,
}) => (
  <>
      <Modal open={batchReplaceOpen} title="同批号一键批量换批" onClose={() => setBatchReplaceOpen(false)} maxWidthClass="max-w-3xl">
        <div className="space-y-3 text-xs">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            <label className="block">
              <span className="font-medium text-[#475569]">选择在用旧批号</span>
              <select
                value={oldLotNoSelected}
                onChange={async (e) => {
                  setOldLotNoSelected(e.target.value);
                  setBatchLotRows(await api.lotsByLotNo(e.target.value));
                }}
                className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
              >
                {activeLotGroups.map((g) => (
                  <option key={g.lot_no} value={g.lot_no}>
                    {g.lot_no} (关联 {g.count} 个项目)
                  </option>
                ))}
              </select>
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">新批号*</span>
              <input
                type="text"
                placeholder="输入新批号"
                value={batchNewLotNo}
                onChange={(e) => setBatchNewLotNo(e.target.value)}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2.5 py-1.5"
              />
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">新有效期</span>
              <input
                type="date"
                value={batchNewExpiry}
                onChange={(e) => setBatchNewExpiry(e.target.value)}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2.5 py-1.5 tabular-nums"
              />
            </label>
          </div>

          <div className="max-h-60 overflow-auto rounded border border-[#E2E8F0]">
            <table className="w-full border-collapse text-left tabular-nums">
              <thead>
                <tr className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-[#475569]">
                  <th className="px-2.5 py-1.5">仪器 · 项目 (水平)</th>
                  <th className="px-2.5 py-1.5">新靶值 / 预期</th>
                  <th className="px-2.5 py-1.5">新 SD</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {batchLotRows.map((row, idx) => (
                  <tr key={row.id}>
                    <td className="px-2.5 py-1.5">
                      {row.instrument_name} · {row.test_item_code} ({row.level_name})
                    </td>
                    <td className="px-2.5 py-1.5">
                      {isNumericDataType(row.data_type) ? (
                        <input
                          type="number"
                          step="any"
                          value={row.target_mean}
                          onChange={(e) => {
                            const next = [...batchLotRows];
                            next[idx] = { ...row, target_mean: Number(e.target.value) };
                            setBatchLotRows(next);
                          }}
                          className="w-28 rounded border border-[#CBD5E1] px-2 py-0.5"
                        />
                      ) : (
                        <input
                          type="text"
                          value={row.expected_value}
                          onChange={(e) => {
                            const next = [...batchLotRows];
                            next[idx] = { ...row, expected_value: e.target.value };
                            setBatchLotRows(next);
                          }}
                          className="w-28 rounded border border-[#CBD5E1] px-2 py-0.5"
                        />
                      )}
                    </td>
                    <td className="px-2.5 py-1.5">
                      {isNumericDataType(row.data_type) ? (
                        <input
                          type="number"
                          step="any"
                          value={row.target_sd}
                          onChange={(e) => {
                            const next = [...batchLotRows];
                            next[idx] = { ...row, target_sd: Number(e.target.value) };
                            setBatchLotRows(next);
                          }}
                          className="w-24 rounded border border-[#CBD5E1] px-2 py-0.5"
                        />
                      ) : (
                        '-'
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" onClick={() => setBatchReplaceOpen(false)} className="rounded border border-[#CBD5E1] px-3 py-1.5">
              取消
            </button>
            <button type="button" onClick={() => void handleCommitBatchReplace()} className="rounded bg-zinc-900 px-3.5 py-1.5 text-white">
              停旧启新（批量换批）
            </button>
          </div>
        </div>
      </Modal>

      {/* 项目与 Westgard 规则配置弹窗（新增时支持顺带建初始批号 + 规则同步） */}
      <Modal
        open={lotModalOpen}
        title={`${editingLot.id ? '编辑' : '新增'}批号水平 - ${currentLotItem?.name}`}
        onClose={() => setLotModalOpen(false)}
      >
        <div className="space-y-3 text-xs">
          <div className="grid grid-cols-2 gap-3">
            <label className="block">
              <span className="text-[#475569]">水平名称*</span>
              <input
                type="text"
                value={editingLot.level_name || ''}
                onChange={(e) => setEditingLot({ ...editingLot, level_name: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
              />
            </label>
            <label className="block">
              <span className="text-[#475569]">质控品批号*</span>
              <input
                type="text"
                value={editingLot.lot_no || ''}
                onChange={(e) => setEditingLot({ ...editingLot, lot_no: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
              />
            </label>
          </div>
          {isNumericDataType(currentLotItem?.data_type) ? (
            <div className="space-y-3">
              <div className="grid grid-cols-2 gap-3">
                <label className="block">
                  <span className="text-[#475569]">设定靶值 (Mean)</span>
                  <input
                    type="number"
                    step="any"
                    value={editingLot.target_mean ?? 0}
                    onChange={(e) => setEditingLot({ ...editingLot, target_mean: Number(e.target.value) })}
                    className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
                  />
                </label>
                <label className="block">
                  <span className="text-[#475569]">设定标准差 (SD)</span>
                  <input
                    type="number"
                    step="any"
                    value={editingLot.target_sd ?? 0}
                    onChange={(e) => setEditingLot({ ...editingLot, target_sd: Number(e.target.value) })}
                    className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
                  />
                </label>
              </div>
              {(currentLotItem?.data_type === 'sco_cutoff' || currentLotItem?.data_type === 'pcr_ct') && (
                <label className="block">
                  <span className="text-[#475569]">
                    {currentLotItem?.data_type === 'pcr_ct' ? '阴性对照预期值（填 Undetected 则不要求 SD>0）' : '预期阴阳结论（阳性 / 阴性，可选）'}
                  </span>
                  <input
                    type="text"
                    value={editingLot.expected_value || ''}
                    onChange={(e) => setEditingLot({ ...editingLot, expected_value: e.target.value })}
                    className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
                  />
                </label>
              )}
            </div>
          ) : (
            <label className="block">
              <span className="text-[#475569]">预期结果 (如 阴性 / 阳性 / 1+)</span>
              <input
                type="text"
                value={editingLot.expected_value || ''}
                onChange={(e) => setEditingLot({ ...editingLot, expected_value: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
              />
            </label>
          )}
          <div className="grid grid-cols-2 gap-3">
            <label className="block">
              <span className="text-[#475569]">启用日期</span>
              <input
                type="date"
                value={editingLot.start_date || ''}
                onChange={(e) => setEditingLot({ ...editingLot, start_date: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
              />
            </label>
            <label className="block">
              <span className="text-[#475569]">有效期至</span>
              <input
                type="date"
                value={editingLot.expiry_date || ''}
                onChange={(e) => setEditingLot({ ...editingLot, expiry_date: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
              />
            </label>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <label className="block">
              <span className="text-[#475569]">开瓶 / 复溶日期（可选）</span>
              <input
                type="date"
                value={editingLot.opened_at || ''}
                onChange={(e) => setEditingLot({ ...editingLot, opened_at: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
              />
            </label>
            <label className="block">
              <span className="text-[#475569]">开瓶稳定天数（0=不限）</span>
              <input
                type="number"
                min={0}
                value={editingLot.open_stability_days ?? 0}
                onChange={(e) => setEditingLot({ ...editingLot, open_stability_days: Math.max(0, Number(e.target.value)) })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
              />
            </label>
          </div>
          {isNumericDataType(currentLotItem?.data_type) && (
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={editingLot.is_provisional ?? false}
                onChange={(e) => setEditingLot({ ...editingLot, is_provisional: e.target.checked })}
              />
              <span>标记为「新批号暂定靶值」（满 20 次测定后将提醒确立常规靶值）</span>
            </label>
          )}
          <div className="grid grid-cols-1 gap-2 rounded border border-[#E2E8F0] bg-[#F8FAFC] p-2.5 md:grid-cols-2">
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={editingLot.is_third_party ?? true}
                onChange={(e) => setEditingLot({ ...editingLot, is_third_party: e.target.checked })}
              />
              <span>第三方独立质控品（ISO 15189 推荐）</span>
            </label>
            <input
              type="text"
              placeholder="质控品厂商 / 货号（如 Bio-Rad）"
              value={editingLot.manufacturer || ''}
              onChange={(e) => setEditingLot({ ...editingLot, manufacturer: e.target.value })}
              className="rounded border border-[#CBD5E1] bg-white px-2 py-1"
            />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" onClick={() => setLotModalOpen(false)} className="rounded border border-[#CBD5E1] px-3 py-1.5">
              取消
            </button>
            <button type="button" onClick={() => void handleSaveLot()} className="rounded bg-zinc-900 px-3.5 py-1.5 text-white">
              保存批号
            </button>
          </div>
        </div>
      </Modal>
  </>
);
