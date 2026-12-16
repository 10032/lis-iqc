import React from 'react';
import { api } from '../../api/client';
import { Modal } from '../../components/Modal';
import type { SettingsModalsProps } from './SettingsModals';

export const InstrumentPanelModals: React.FC<SettingsModalsProps> = ({
  sections,
  panels,
  selectedPanelId,
  setSelectedPanelId,
  checkedPanelCodes,
  setCheckedPanelCodes,
  panelModalOpen,
  setPanelModalOpen,
  handleApplyPanel,
  instModalOpen,
  setInstModalOpen,
  newInst,
  setNewInst,
  setSelectedInstId,
  cloneModalOpen,
  setCloneModalOpen,
  cloneTargetInst,
  cloneForm,
  setCloneForm,
  setConfigMsg,
  loadAll,
  onDataChanged,
}) => (
  <>
      {/* 新增仪器弹窗 */}
      <Modal open={instModalOpen} title="新增检验仪器" onClose={() => setInstModalOpen(false)}>
        <div className="space-y-3 text-xs">
          <label className="block">
            <span className="text-[#475569]">所属专业组*</span>
            <select
              value={newInst.section_id}
              onChange={(e) => setNewInst({ ...newInst, section_id: Number(e.target.value) })}
              className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
            >
              {sections.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </label>
          <label className="block">
            <span className="text-[#475569]">仪器名称*</span>
            <input
              type="text"
              placeholder="如：AU5800 全自动生化仪"
              value={newInst.name}
              onChange={(e) => setNewInst({ ...newInst, name: e.target.value })}
              className="mt-1 w-full rounded border border-[#CBD5E1] px-2.5 py-1.5"
            />
          </label>
          <div className="grid grid-cols-2 gap-3">
            <label className="block">
              <span className="text-[#475569]">仪器型号</span>
              <input
                type="text"
                value={newInst.model}
                onChange={(e) => setNewInst({ ...newInst, model: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2.5 py-1.5"
              />
            </label>
            <label className="block">
              <span className="text-[#475569]">序列号</span>
              <input
                type="text"
                value={newInst.serial_no}
                onChange={(e) => setNewInst({ ...newInst, serial_no: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2.5 py-1.5"
              />
            </label>
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" onClick={() => setInstModalOpen(false)} className="rounded border border-[#CBD5E1] px-3 py-1.5">
              取消
            </button>
            <button
              type="button"
              onClick={async () => {
                if (!newInst.name.trim() || !newInst.section_id) return;
                const created = await api.createInstrument(newInst);
                setSelectedInstId(created.id);
                setNewInst({ ...newInst, name: '', model: '', serial_no: '' });
                setInstModalOpen(false);
                await loadAll();
                onDataChanged();
              }}
              className="rounded bg-zinc-900 px-3.5 py-1.5 text-white"
            >
              保存仪器
            </button>
          </div>
        </div>
      </Modal>

      {/* 克隆仪器弹窗 */}
      <Modal open={cloneModalOpen} title={`克隆仪器：${cloneTargetInst?.name}`} onClose={() => setCloneModalOpen(false)}>
        <div className="space-y-3 text-xs">
          <p className="text-[#64748B]">将复制原仪器的全部检验项目与 Westgard 规则配置，适合同型号多台仪器快速建档。</p>
          <label className="block">
            <span className="text-[#475569]">新仪器名称*</span>
            <input
              type="text"
              value={cloneForm.name}
              onChange={(e) => setCloneForm({ ...cloneForm, name: e.target.value })}
              className="mt-1 w-full rounded border border-[#CBD5E1] px-2.5 py-1.5"
            />
          </label>
          <label className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={cloneForm.include_lots}
              onChange={(e) => setCloneForm({ ...cloneForm, include_lots: e.target.checked })}
            />
            <span>同时复制当前在用批号与靶值</span>
          </label>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" onClick={() => setCloneModalOpen(false)} className="rounded border border-[#CBD5E1] px-3 py-1.5">
              取消
            </button>
            <button
              type="button"
              onClick={async () => {
                if (!cloneTargetInst || !cloneForm.name.trim()) return;
                const res = await api.cloneInstrument(cloneTargetInst.id, cloneForm.name.trim(), cloneForm.include_lots);
                setSelectedInstId(res.id);
                setCloneModalOpen(false);
                setConfigMsg(`已克隆新仪器并复制 ${res.items_cloned} 个项目`);
                await loadAll();
                onDataChanged();
              }}
              className="rounded bg-zinc-900 px-3.5 py-1.5 text-white"
            >
              确认克隆
            </button>
          </div>
        </div>
      </Modal>

      {/* 从套餐批量添加项目弹窗 */}
      <Modal open={panelModalOpen} title="从常见检验套餐批量添加项目" onClose={() => setPanelModalOpen(false)} maxWidthClass="max-w-2xl">
        <div className="space-y-3 text-xs">
          <div className="flex flex-wrap gap-1.5">
            {panels.map((p) => (
              <button
                key={p.id}
                type="button"
                onClick={() => {
                  setSelectedPanelId(p.id);
                  setCheckedPanelCodes(p.items.map((i) => i.code));
                }}
                className={`rounded border px-2.5 py-1 font-medium ${
                  selectedPanelId === p.id ? 'border-zinc-900 bg-zinc-100 text-[#111318]' : 'border-[#E2E8F0] text-[#475569]'
                }`}
              >
                {p.name}
              </button>
            ))}
          </div>

          <div className="grid max-h-60 grid-cols-2 gap-1.5 overflow-y-auto rounded border border-[#E2E8F0] p-2.5 md:grid-cols-3">
            {panels
              .find((p) => p.id === selectedPanelId)
              ?.items.map((pi) => (
                <label key={pi.code} className="flex cursor-pointer items-center gap-1.5 rounded bg-[#F8FAFC] px-2 py-1">
                  <input
                    type="checkbox"
                    checked={checkedPanelCodes.includes(pi.code)}
                    onChange={(e) =>
                      setCheckedPanelCodes((prev) =>
                        e.target.checked ? [...prev, pi.code] : prev.filter((c) => c !== pi.code),
                      )
                    }
                  />
                  <span className="font-medium">{pi.code}</span>
                  <span className="text-[#64748B]">{pi.name}</span>
                </label>
              ))}
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" onClick={() => setPanelModalOpen(false)} className="rounded border border-[#CBD5E1] px-3 py-1.5">
              取消
            </button>
            <button type="button" onClick={() => void handleApplyPanel()} className="rounded bg-zinc-900 px-3.5 py-1.5 text-white">
              确认批量添加到当前仪器 ({checkedPanelCodes.length} 项)
            </button>
          </div>
        </div>
      </Modal>

      {/* 同批号一键批量换批弹窗 */}
  </>
);
