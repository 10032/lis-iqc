import React from 'react';
import { Save, Sparkles } from 'lucide-react';
import { isNumericDataType, type DataType } from '../../api/client';
import { Modal } from '../../components/Modal';
import type { SettingsModalsProps } from './SettingsModals';

export const ItemConfigModal: React.FC<SettingsModalsProps> = ({
  teaPresets,
  itemModalOpen,
  setItemModalOpen,
  editingItem,
  setEditingItem,
  initLotsEnabled,
  setInitLotsEnabled,
  initLots,
  setInitLots,
  handleApplyRulesAll,
  handleSaveItem,
  ruleList: RULE_LIST,
  defaultRules: DEFAULT_RULES,
}) => (
      <Modal
        open={itemModalOpen}
        title={editingItem.id ? `配置项目：${editingItem.name}` : '新增检验项目'}
        onClose={() => setItemModalOpen(false)}
        maxWidthClass="max-w-2xl"
      >
        <div className="space-y-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded bg-zinc-100 p-2.5">
            <span className="inline-flex items-center gap-1 font-medium text-[#111318]">
              <Sparkles className="h-3.5 w-3.5" /> 常见项目质量目标参考预置：
            </span>
            <select
              defaultValue=""
              onChange={(e) => {
                const p = teaPresets.find((x) => x.code === e.target.value);
                if (p) {
                  setEditingItem((prev) => ({
                    ...prev,
                    code: prev.code || p.code,
                    name: prev.name || p.name,
                    allowed_cv: p.allowed_cv,
                    tea_percent: p.tea_percent,
                  }));
                }
              }}
              className="rounded border border-zinc-300 bg-white px-2 py-1"
            >
              <option value="">-- 一键填入常用允许CV%与TEa% --</option>
              {teaPresets.map((p) => (
                <option key={p.code} value={p.code}>
                  {p.code} · {p.name} (CV≤{p.allowed_cv}%, TEa={p.tea_percent}%)
                </option>
              ))}
            </select>
          </div>

          <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
            <label className="block">
              <span className="text-[#475569]">项目代码*</span>
              <input
                type="text"
                value={editingItem.code || ''}
                onChange={(e) => setEditingItem({ ...editingItem, code: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
              />
            </label>
            <label className="block">
              <span className="text-[#475569]">项目名称*</span>
              <input
                type="text"
                value={editingItem.name || ''}
                onChange={(e) => setEditingItem({ ...editingItem, name: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
              />
            </label>
            <label className="block">
              <span className="text-[#475569]">单位</span>
              <input
                type="text"
                value={editingItem.unit || ''}
                onChange={(e) => setEditingItem({ ...editingItem, unit: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
              />
            </label>
            <label className="block">
              <span className="text-[#475569]">数据类型</span>
              <select
                value={editingItem.data_type || 'quantitative'}
                onChange={(e) => setEditingItem({ ...editingItem, data_type: e.target.value as DataType })}
                className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2 py-1"
              >
                <option value="quantitative">定量项目</option>
                <option value="qualitative">纯定性项目</option>
                <option value="semi_quantitative">半定量 / 滴度</option>
                <option value="sco_cutoff">S/CO 比值 (带 Cutoff 判定)</option>
                <option value="pcr_ct">PCR Ct 值 (支持 Undetected)</option>
              </select>
            </label>
            {editingItem.data_type === 'sco_cutoff' && (
              <label className="block">
                <span className="text-[#475569]">Cutoff 阴阳临界值 (≥为阳性)</span>
                <input
                  type="number"
                  step="0.01"
                  value={editingItem.cutoff_value ?? 1.0}
                  onChange={(e) => setEditingItem({ ...editingItem, cutoff_value: Number(e.target.value) || 1.0 })}
                  className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
                />
              </label>
            )}
          </div>

          {!editingItem.id && (
            <div className="space-y-2 rounded border border-zinc-300 bg-[#F8FAFC] p-3">
              <div className="flex items-center justify-between">
                <label className="flex items-center gap-2 font-semibold text-[#111318]">
                  <input
                    type="checkbox"
                    checked={initLotsEnabled}
                    onChange={(e) => setInitLotsEnabled(e.target.checked)}
                  />
                  顺带创建初始质控批号（支持一次配置多水平）
                </label>
                {initLotsEnabled && (
                  <button
                    type="button"
                    onClick={() =>
                      setInitLots([
                        ...initLots,
                        { level_name: `水平${initLots.length + 1}`, lot_no: '', target_mean: 0, target_sd: 0, expected_value: '', expiry_date: '' },
                      ])
                    }
                    className="rounded border border-zinc-300 bg-white px-2 py-0.5 text-[11px] font-medium text-[#111318]"
                  >
                    + 添加水平
                  </button>
                )}
              </div>
              {initLotsEnabled &&
                initLots.map((il, idx) => (
                  <div key={idx} className="grid grid-cols-2 gap-2 md:grid-cols-5">
                    <input
                      type="text"
                      placeholder="水平(如 水平1)"
                      value={il.level_name}
                      onChange={(e) => {
                        const next = [...initLots];
                        next[idx] = { ...il, level_name: e.target.value };
                        setInitLots(next);
                      }}
                      className="rounded border border-[#CBD5E1] bg-white px-2 py-1"
                    />
                    <input
                      type="text"
                      placeholder="批号*"
                      value={il.lot_no}
                      onChange={(e) => {
                        const next = [...initLots];
                        next[idx] = { ...il, lot_no: e.target.value };
                        setInitLots(next);
                      }}
                      className="rounded border border-[#CBD5E1] bg-white px-2 py-1"
                    />
                    {isNumericDataType(editingItem.data_type) ? (
                      <>
                        <input
                          type="number"
                          step="any"
                          placeholder="靶值 Mean"
                          value={il.target_mean || ''}
                          onChange={(e) => {
                            const next = [...initLots];
                            next[idx] = { ...il, target_mean: Number(e.target.value) };
                            setInitLots(next);
                          }}
                          className="rounded border border-[#CBD5E1] bg-white px-2 py-1 tabular-nums"
                        />
                        <input
                          type="number"
                          step="any"
                          placeholder="SD"
                          value={il.target_sd || ''}
                          onChange={(e) => {
                            const next = [...initLots];
                            next[idx] = { ...il, target_sd: Number(e.target.value) };
                            setInitLots(next);
                          }}
                          className="rounded border border-[#CBD5E1] bg-white px-2 py-1 tabular-nums"
                        />
                        {(editingItem.data_type === 'sco_cutoff' || editingItem.data_type === 'pcr_ct') && (
                          <input
                            type="text"
                            placeholder={editingItem.data_type === 'pcr_ct' ? '阴性预期(如 Undetected)' : '预期(阳性/阴性)'}
                            value={il.expected_value}
                            onChange={(e) => {
                              const next = [...initLots];
                              next[idx] = { ...il, expected_value: e.target.value };
                              setInitLots(next);
                            }}
                            className="col-span-2 rounded border border-[#CBD5E1] bg-white px-2 py-1"
                          />
                        )}
                      </>
                    ) : (
                      <input
                        type="text"
                        placeholder="预期(如 阴性/1+)"
                        value={il.expected_value}
                        onChange={(e) => {
                          const next = [...initLots];
                          next[idx] = { ...il, expected_value: e.target.value };
                          setInitLots(next);
                        }}
                        className="col-span-2 rounded border border-[#CBD5E1] bg-white px-2 py-1"
                      />
                    )}
                    <input
                      type="date"
                      title="有效期"
                      value={il.expiry_date}
                      onChange={(e) => {
                        const next = [...initLots];
                        next[idx] = { ...il, expiry_date: e.target.value };
                        setInitLots(next);
                      }}
                      className="rounded border border-[#CBD5E1] bg-white px-2 py-1 tabular-nums"
                    />
                  </div>
                ))}
            </div>
          )}

          {isNumericDataType(editingItem.data_type) && (
            <>
              <div className="grid grid-cols-2 gap-3">
                <label className="block">
                  <span className="text-[#475569]">允许 CV% 上限（可选）</span>
                  <input
                    type="number"
                    step="0.1"
                    value={editingItem.allowed_cv ?? 0}
                    onChange={(e) => setEditingItem({ ...editingItem, allowed_cv: Number(e.target.value) })}
                    className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
                  />
                </label>
                <label className="block">
                  <span className="text-[#475569]">TEa% 允许总误差（可选）</span>
                  <input
                    type="number"
                    step="0.1"
                    value={editingItem.tea_percent ?? 0}
                    onChange={(e) => setEditingItem({ ...editingItem, tea_percent: Number(e.target.value) })}
                    className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
                  />
                </label>
              </div>

              <div className="rounded border border-[#E2E8F0] p-3">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <span className="font-semibold text-[#0F172A]">Westgard 多规则开关配置</span>
                  <div className="flex items-center gap-3">
                    <label className="flex items-center gap-1.5">
                      <input
                        type="checkbox"
                        checked={editingItem.include_cross_level ?? true}
                        onChange={(e) => setEditingItem({ ...editingItem, include_cross_level: e.target.checked })}
                      />
                      启用跨水平联判
                    </label>
                    <button
                      type="button"
                      onClick={() => void handleApplyRulesAll()}
                      className="rounded border border-zinc-300 bg-zinc-100 px-2 py-0.5 text-[11px] font-medium text-[#111318] hover:bg-zinc-200/70"
                    >
                      同步到本仪器全部定量项目
                    </button>
                  </div>
                </div>
                <div className="grid grid-cols-1 gap-1.5 md:grid-cols-2">
                  {RULE_LIST.map((r) => {
                    const rules = editingItem.rules || DEFAULT_RULES;
                    const cur = rules[r.key];
                    return (
                      <div key={r.key} className="flex items-center justify-between rounded bg-[#F8FAFC] px-2 py-1">
                        <label className="flex items-center gap-1.5">
                          <input
                            type="checkbox"
                            checked={cur.enabled}
                            onChange={(e) =>
                              setEditingItem({
                                ...editingItem,
                                rules: { ...rules, [r.key]: { ...cur, enabled: e.target.checked } },
                              })
                            }
                          />
                          <span className="font-semibold">{r.label}</span>
                          <span className="text-[11px] text-[#64748B]">{r.desc}</span>
                        </label>
                        <select
                          value={cur.level}
                          onChange={(e) =>
                            setEditingItem({
                              ...editingItem,
                              rules: {
                                ...rules,
                                [r.key]: { ...cur, level: e.target.value as 'warning' | 'out_of_control' },
                              },
                            })
                          }
                          className="rounded border border-[#CBD5E1] bg-white px-1 py-0.5 text-[11px]"
                        >
                          <option value="warning">警告</option>
                          <option value="out_of_control">失控</option>
                        </select>
                      </div>
                    );
                  })}
                </div>
              </div>
            </>
          )}

          {editingItem.data_type === 'qualitative' && (
            <label className="block">
              <span className="text-[#475569]">允许结果选项（逗号分隔）</span>
              <input
                type="text"
                value={editingItem.qualText || ''}
                onChange={(e) => setEditingItem({ ...editingItem, qualText: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
              />
            </label>
          )}

          {editingItem.data_type === 'semi_quantitative' && (
            <div className="grid grid-cols-3 gap-3">
              <label className="col-span-2 block">
                <span className="text-[#475569]">有序等级序列（逗号分隔）</span>
                <input
                  type="text"
                  value={editingItem.semiText || ''}
                  onChange={(e) => setEditingItem({ ...editingItem, semiText: e.target.value })}
                  className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1"
                />
              </label>
              <label className="block">
                <span className="text-[#475569]">允许偏差级数 (±N)</span>
                <input
                  type="number"
                  min={0}
                  value={editingItem.semi_tolerance ?? 1}
                  onChange={(e) => setEditingItem({ ...editingItem, semi_tolerance: Number(e.target.value) })}
                  className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1 tabular-nums"
                />
              </label>
            </div>
          )}

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" onClick={() => setItemModalOpen(false)} className="rounded border border-[#CBD5E1] px-3 py-1.5">
              取消
            </button>
            <button
              type="button"
              onClick={() => void handleSaveItem()}
              className="inline-flex items-center gap-1 rounded bg-zinc-900 px-3.5 py-1.5 text-white"
            >
              <Save className="h-3.5 w-3.5" /> 保存项目配置
            </button>
          </div>
        </div>
      </Modal>
);
