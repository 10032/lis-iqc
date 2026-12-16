import React from 'react';
import { Copy, Download, PackagePlus, Plus, Trash2, Upload } from 'lucide-react';
import { toast } from 'sonner';
import { api, dataTypeLabel, isNumericDataType, type HospitalSettings, type Instrument, type Section, type TestItem } from '../../api/client';
import { useConfirm } from '../../components/ConfirmProvider';

interface InstrumentsItemsTabProps {
  sections: Section[];
  instruments: Instrument[];
  selectedInstId: number;
  setSelectedInstId: (id: number) => void;
  instItemsForList: TestItem[];
  hospital: HospitalSettings;
  setHospital: React.Dispatch<React.SetStateAction<HospitalSettings>>;
  configMsg: string;
  setConfigMsg: (msg: string) => void;
  newSecName: string;
  setNewSecName: (name: string) => void;
  configImportRef: React.RefObject<HTMLInputElement | null>;
  handleConfigImport: (e: React.ChangeEvent<HTMLInputElement>) => Promise<void>;
  setInstModalOpen: (open: boolean) => void;
  setCloneTargetInst: (inst: Instrument) => void;
  setCloneForm: React.Dispatch<React.SetStateAction<{ name: string; include_lots: boolean }>>;
  setCloneModalOpen: (open: boolean) => void;
  openPanelModal: () => void;
  openNewItem: (instId: number) => void;
  openEditItem: (it: TestItem) => void;
  loadAll: () => Promise<void>;
  onDataChanged: () => void;
}

export const InstrumentsItemsTab: React.FC<InstrumentsItemsTabProps> = ({
  sections,
  instruments,
  selectedInstId,
  setSelectedInstId,
  instItemsForList,
  hospital,
  setHospital,
  configMsg,
  setConfigMsg,
  newSecName,
  setNewSecName,
  configImportRef,
  handleConfigImport,
  setInstModalOpen,
  setCloneTargetInst,
  setCloneForm,
  setCloneModalOpen,
  openPanelModal,
  openNewItem,
  openEditItem,
  loadAll,
  onDataChanged,
}) => {
  const { confirm } = useConfirm();

  return (
    <div className="space-y-3">
      {/* 顶部批量工具栏 + 医院报告抬头设置 */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E4E7EC] bg-white px-4 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <a
            href="/api/v1/config/import-template"
            className="inline-flex items-center gap-1 rounded border border-zinc-300 bg-zinc-100 px-2.5 py-1 font-medium text-[#111318] hover:bg-zinc-200/70"
          >
            <Download className="h-3.5 w-3.5" /> 下载配置批量导入模板
          </a>
          <button
            type="button"
            onClick={() => configImportRef.current?.click()}
            className="inline-flex items-center gap-1 rounded bg-zinc-900 px-3 py-1 font-medium text-white hover:bg-zinc-800"
          >
            <Upload className="h-3.5 w-3.5" /> 批量导入配置 (.xlsx/.csv)
          </button>
          <input ref={configImportRef} type="file" accept=".xlsx,.xlsm,.csv" className="hidden" onChange={handleConfigImport} />
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <input
            type="text"
            placeholder="医院名称（用于月报抬头）"
            value={hospital.hospital_name}
            onChange={(e) => setHospital({ ...hospital, hospital_name: e.target.value })}
            className="w-40 rounded border border-[#CBD5E1] px-2 py-1"
          />
          <input
            type="text"
            placeholder="科室名称"
            value={hospital.department_name}
            onChange={(e) => setHospital({ ...hospital, department_name: e.target.value })}
            className="w-28 rounded border border-[#CBD5E1] px-2 py-1"
          />
          <button
            type="button"
            onClick={async () => {
              await api.saveHospitalSettings(hospital);
              setConfigMsg('已保存报告抬头设置');
            }}
            className="rounded border border-[#CBD5E1] bg-[#F8FAFC] px-2.5 py-1 hover:bg-[#F1F5F9]"
          >
            保存抬头
          </button>
        </div>
        {configMsg && <span className="font-medium text-[#15803D]">{configMsg}</span>}
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
        <div className="space-y-4 lg:col-span-5">
          <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 text-xs">
            <div className="mb-2 font-semibold text-[#0F172A]">专业组</div>
            <div className="flex gap-2">
              <input
                type="text"
                placeholder="新增专业组（如 生化组）"
                value={newSecName}
                onChange={(e) => setNewSecName(e.target.value)}
                className="flex-1 rounded border border-[#CBD5E1] px-2.5 py-1.5"
              />
              <button
                type="button"
                onClick={async () => {
                  if (!newSecName.trim()) return;
                  await api.createSection({ name: newSecName.trim() });
                  setNewSecName('');
                  await loadAll();
                  onDataChanged();
                }}
                className="inline-flex items-center gap-1 rounded bg-zinc-900 px-3 py-1.5 text-white"
              >
                <Plus className="h-3.5 w-3.5" /> 添加
              </button>
            </div>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {sections.map((s) => (
                <span key={s.id} className="inline-flex items-center gap-1.5 rounded bg-[#F1F5F9] px-2 py-1 text-[#334155]">
                  {s.name}
                  <button
                    type="button"
                    onClick={async () => {
                      const ok = await confirm({
                        title: '删除专业组',
                        description: `删除专业组 ${s.name} 将连带删除其下仪器和记录，确认？`,
                        confirmText: '确认删除',
                        destructive: true,
                      });
                      if (!ok) return;
                      await api.deleteSection(s.id);
                      toast.success(`已删除专业组 ${s.name}`);
                      await loadAll();
                      onDataChanged();
                    }}
                    className="text-[#94A3B8] hover:text-[#DC2626]"
                  >
                    ×
                  </button>
                </span>
              ))}
            </div>
          </div>

          <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 text-xs">
            <div className="mb-2.5 flex items-center justify-between">
              <span className="font-semibold text-[#0F172A]">仪器列表</span>
              <button
                type="button"
                onClick={() => setInstModalOpen(true)}
                className="inline-flex items-center gap-1 rounded bg-zinc-900 px-2.5 py-1 text-white"
              >
                <Plus className="h-3.5 w-3.5" /> 新增仪器
              </button>
            </div>

            <div className="space-y-1.5">
              {instruments.length === 0 && (
                <div className="py-6 text-center text-[#64748B]">暂无仪器，可点击上方批量导入或“+ 新增仪器”</div>
              )}
              {instruments.map((inst) => (
                <div
                  key={inst.id}
                  onClick={() => setSelectedInstId(inst.id)}
                  className={`flex cursor-pointer items-center justify-between rounded border px-3 py-2 ${
                    inst.id === selectedInstId ? 'border-zinc-300 bg-zinc-100 text-[#111318]' : 'border-[#E2E8F0] hover:bg-[#F8FAFC]'
                  }`}
                >
                  <div>
                    <span className="text-[11px] text-[#64748B]">{inst.section_name} · </span>
                    <span className="font-semibold">{inst.name}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      title="克隆整台仪器配置"
                      onClick={(e) => {
                        e.stopPropagation();
                        setCloneTargetInst(inst);
                        setCloneForm({ name: `${inst.name}-2号机`, include_lots: true });
                        setCloneModalOpen(true);
                      }}
                      className="text-[#475569] hover:text-[#111318]"
                    >
                      <Copy className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={async (e) => {
                        e.stopPropagation();
                        const ok = await confirm({
                          title: '删除仪器',
                          description: `确认删除仪器 ${inst.name}？`,
                          confirmText: '确认删除',
                          destructive: true,
                        });
                        if (!ok) return;
                        await api.deleteInstrument(inst.id);
                        toast.success(`已删除仪器 ${inst.name}`);
                        await loadAll();
                        onDataChanged();
                      }}
                      className="text-[#94A3B8] hover:text-[#DC2626]"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 text-xs lg:col-span-7">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold text-[#0F172A]">
              检验项目与 Westgard 规则
              {selectedInstId > 0 && `（${instruments.find((i) => i.id === selectedInstId)?.name || ''}）`}
            </span>
            {selectedInstId > 0 && (
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={openPanelModal}
                  className="inline-flex items-center gap-1 rounded border border-zinc-300 bg-zinc-100 px-2.5 py-1 font-medium text-[#111318] hover:bg-zinc-200/70"
                >
                  <PackagePlus className="h-3.5 w-3.5" /> 从套餐批量添加
                </button>
                <button
                  type="button"
                  onClick={() => openNewItem(selectedInstId)}
                  className="inline-flex items-center gap-1 rounded bg-zinc-900 px-3 py-1 text-white"
                >
                  <Plus className="h-3.5 w-3.5" /> 新增项目
                </button>
              </div>
            )}
          </div>
          <table className="w-full border-collapse text-left tabular-nums">
            <thead>
              <tr className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-[#475469]">
                <th className="px-2.5 py-2">代码 / 名称</th>
                <th className="px-2.5 py-2">类型</th>
                <th className="px-2.5 py-2">单位</th>
                <th className="px-2.5 py-2">质量目标 (CV% / TEa%)</th>
                <th className="px-2.5 py-2 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {instItemsForList.length === 0 ? (
                <tr>
                  <td colSpan={5} className="py-8 text-center text-[#64748B]">
                    该仪器暂无项目，可点击「从套餐批量添加」快速挂项。
                  </td>
                </tr>
              ) : (
                instItemsForList.map((it) => (
                  <tr key={it.id} className="hover:bg-[#F8FAFC]">
                    <td className="px-2.5 py-2 font-medium">
                      {it.code} · {it.name}
                    </td>
                    <td className="px-2.5 py-2 text-[#475469]">
                      {dataTypeLabel(it.data_type)}
                    </td>
                    <td className="px-2.5 py-2 text-[#475469]">{it.unit || '-'}</td>
                    <td className="px-2.5 py-2 text-[#475469]">
                      {isNumericDataType(it.data_type) && (it.allowed_cv > 0 || it.tea_percent > 0)
                        ? `CV≤${it.allowed_cv}% / TEa=${it.tea_percent}%`
                        : '-'}
                    </td>
                    <td className="px-2.5 py-2 text-right">
                      <button type="button" onClick={() => openEditItem(it)} className="mr-3 text-[#111318] hover:underline">
                        配置 / 规则
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          const ok = await confirm({
                            title: '删除检验项目',
                            description: `确认删除项目 ${it.name}？`,
                            confirmText: '确认删除',
                            destructive: true,
                          });
                          if (!ok) return;
                          await api.deleteItem(it.id);
                          toast.success(`已删除项目 ${it.name}`);
                          await loadAll();
                          onDataChanged();
                        }}
                        className="text-[#DC2626]"
                      >
                        删除
                      </button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};
