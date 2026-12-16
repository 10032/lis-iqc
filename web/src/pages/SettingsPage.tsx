import React, { useEffect, useRef, useState } from 'react';
import { format } from 'date-fns';
import { Lock } from 'lucide-react';
import { toast } from 'sonner';
import { z } from 'zod';
import {
  api,
  hasAdvancedAuthToken,
  isNumericDataType,
  setAdvancedAuthToken,
  type AutoBackupConfig,
  type HospitalSettings,
  type Instrument,
  type LotBatchDetail,
  type Operator,
  type PanelPreset,
  type QCLot,
  type RuleConfig,
  type Section,
  type TEaPreset,
  type TestItem,
} from '../api/client';
import { useConfirm } from '../components/ConfirmProvider';
import { DataToolsTab } from './settings/DataToolsTab';
import { PrintOptionsTab } from './settings/PrintOptionsTab';
import { InstrumentsItemsTab } from './settings/InstrumentsItemsTab';
import { LotsTargetsTab } from './settings/LotsTargetsTab';
import { OperatorsTab } from './settings/OperatorsTab';
import { SettingsModals } from './settings/SettingsModals';
import { Button } from '../components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '../components/ui/tabs';
import { useI18n } from '../i18n';

interface SettingsPageProps {
  unlocked: boolean;
  onUnlock: () => void;
  onLock: () => void;
  operatorName: string;
  refreshKey: number;
  onDataChanged: () => void;
}

const RULE_LIST: { key: keyof RuleConfig; label: string; desc: string }[] = [
  { key: '1-2s', label: '1-2s', desc: '单点超出 ±2SD（通常作警告）' },
  { key: '1-3s', label: '1-3s', desc: '单点超出 ±3SD（随机误差）' },
  { key: '2-2s', label: '2-2s', desc: '连续2点同侧超 ±2SD（含跨水平）' },
  { key: 'R-4s', label: 'R-4s', desc: '极差 ≥ 4SD（跨水平或同水平）' },
  { key: '2of3-2s', label: '2of3-2s', desc: '3点中2点同侧超 ±2SD' },
  { key: '3-1s', label: '3-1s', desc: '连续3点同侧超 ±1SD' },
  { key: '4-1s', label: '4-1s', desc: '连续4点同侧超 ±1SD' },
  { key: '7T', label: '7T', desc: '连续7点持续上升或下降' },
  { key: '8x', label: '8x', desc: '连续8点落于均值同侧' },
  { key: '10x', label: '10x', desc: '连续10点落于均值同侧' },
  { key: '12x', label: '12x', desc: '连续12点落于均值同侧' },
];

const DEFAULT_RULES: RuleConfig = {
  '1-2s': { enabled: true, level: 'warning' },
  '1-3s': { enabled: true, level: 'out_of_control' },
  '2-2s': { enabled: true, level: 'out_of_control' },
  'R-4s': { enabled: true, level: 'out_of_control' },
  '2of3-2s': { enabled: false, level: 'out_of_control' },
  '3-1s': { enabled: false, level: 'out_of_control' },
  '4-1s': { enabled: true, level: 'out_of_control' },
  '7T': { enabled: false, level: 'out_of_control' },
  '8x': { enabled: false, level: 'out_of_control' },
  '10x': { enabled: true, level: 'out_of_control' },
  '12x': { enabled: false, level: 'out_of_control' },
};

export const SettingsPage: React.FC<SettingsPageProps> = ({
  unlocked,
  onUnlock,
  onLock,
  operatorName,
  refreshKey,
  onDataChanged,
}) => {
  const { lang, setLang, t } = useI18n();
  const { confirm } = useConfirm();
  const [isDefaultPw, setIsDefaultPw] = useState(true);
  const [passwordInput, setPasswordInput] = useState('');
  const [authError, setAuthError] = useState('');
  const [verifying, setVerifying] = useState(false);

  const [subTab, setSubTab] = useState<'items' | 'lots' | 'operators' | 'print' | 'data'>('items');
  const [advUnlocked, setAdvUnlocked] = useState<boolean>(() => hasAdvancedAuthToken());
  const [advPwInput, setAdvPwInput] = useState('');
  const [advPwErr, setAdvPwErr] = useState('');

  const [sections, setSections] = useState<Section[]>([]);
  const [instruments, setInstruments] = useState<Instrument[]>([]);
  const [items, setItems] = useState<TestItem[]>([]);
  const [lots, setLots] = useState<QCLot[]>([]);
  const [operators, setOperators] = useState<Operator[]>([]);
  const [teaPresets, setTeaPresets] = useState<TEaPreset[]>([]);
  const [panels, setPanels] = useState<PanelPreset[]>([]);

  const [selectedInstId, setSelectedInstId] = useState<number>(0);
  const [selectedItemId, setSelectedItemId] = useState<number>(0);

  // 专业组与仪器弹窗
  const [newSecName, setNewSecName] = useState('');
  const [instModalOpen, setInstModalOpen] = useState(false);
  const [newInst, setNewInst] = useState({ section_id: 0, name: '', model: '', serial_no: '' });
  const [cloneModalOpen, setCloneModalOpen] = useState(false);
  const [cloneTargetInst, setCloneTargetInst] = useState<Instrument | null>(null);
  const [cloneForm, setCloneForm] = useState({ name: '', include_lots: true });

  // 套餐弹窗 & 基础配置导入
  const [panelModalOpen, setPanelModalOpen] = useState(false);
  const [selectedPanelId, setSelectedPanelId] = useState('biochem');
  const [checkedPanelCodes, setCheckedPanelCodes] = useState<string[]>([]);
  const configImportRef = useRef<HTMLInputElement | null>(null);
  const [configMsg, setConfigMsg] = useState('');

  // 医院抬头设置
  const [hospital, setHospital] = useState<HospitalSettings>({ hospital_name: '', department_name: '临床检验科' });

  // 项目编辑弹窗（含顺带新建多水平批号）
  const [itemModalOpen, setItemModalOpen] = useState(false);
  const [editingItem, setEditingItem] = useState<Partial<TestItem> & { qualText?: string; semiText?: string }>({});
  const [initLotsEnabled, setInitLotsEnabled] = useState(true);
  const [initLots, setInitLots] = useState<
    { level_name: string; lot_no: string; target_mean: number; target_sd: number; expected_value: string; expiry_date: string }[]
  >([]);

  // 批号新增/编辑弹窗 & 同批号一键批量换批弹窗
  const [lotModalOpen, setLotModalOpen] = useState(false);
  const [editingLot, setEditingLot] = useState<Partial<QCLot>>({
    level_name: '水平1',
    lot_no: '',
    target_mean: 0,
    target_sd: 0,
    expected_value: '',
    start_date: format(new Date(), 'yyyy-MM-dd'),
    expiry_date: '',
    is_provisional: false,
    active: true,
  });
  const [batchReplaceOpen, setBatchReplaceOpen] = useState(false);
  const [activeLotGroups, setActiveLotGroups] = useState<{ lot_no: string; count: number }[]>([]);
  const [oldLotNoSelected, setOldLotNoSelected] = useState('');
  const [batchLotRows, setBatchLotRows] = useState<LotBatchDetail[]>([]);
  const [batchNewLotNo, setBatchNewLotNo] = useState('');
  const [batchNewExpiry, setBatchNewExpiry] = useState('');

  // 自动备份 + 改密
  const today = format(new Date(), 'yyyy-MM-dd');
  const restoreInputRef = useRef<HTMLInputElement | null>(null);

  const [autoBackup, setAutoBackup] = useState<AutoBackupConfig>({ enabled: true, dir: './backups', keep: 30 });
  const [backupMsg, setBackupMsg] = useState('');
  const [pwForm, setPwForm] = useState({ oldPw: '', newPw: '', confirmPw: '' });
  const [pwMsg, setPwMsg] = useState('');

  useEffect(() => {
    if (!unlocked) {
      api.settingsAuthStatus().then((res) => setIsDefaultPw(res.is_default_password)).catch(() => {});
      setAdvUnlocked(false);
      setAdvancedAuthToken('');
    }
  }, [unlocked]);

  const loadAll = async () => {
    const [secs, insts, allItems, ops, presets, panelList, abCfg, hospCfg] = await Promise.all([
      api.listSections(),
      api.listInstruments(),
      api.listItems(),
      api.listOperators(),
      api.listTEaPresets(),
      api.listPanels(),
      api.getAutoBackup(),
      api.getHospitalSettings(),
    ]);
    setSections(secs);
    setInstruments(insts);
    setItems(allItems);
    setOperators(ops);
    setTeaPresets(presets);
    setPanels(panelList);
    setAutoBackup(abCfg);
    setHospital(hospCfg);

    if (secs.length > 0 && newInst.section_id === 0) {
      setNewInst((p) => ({ ...p, section_id: secs[0].id }));
    }
    if (insts.length > 0 && !insts.some((i) => i.id === selectedInstId)) {
      setSelectedInstId(insts[0].id);
    }
    if (allItems.length > 0 && !allItems.some((i) => i.id === selectedItemId)) {
      setSelectedItemId(allItems[0].id);
    }
  };

  useEffect(() => {
    if (unlocked) void loadAll();
  }, [unlocked, refreshKey]);

  useEffect(() => {
    if (unlocked && selectedItemId > 0) {
      api.listLots(selectedItemId).then(setLots);
    } else {
      setLots([]);
    }
  }, [unlocked, selectedItemId, items]);

  const handleVerifySubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!passwordInput) {
      setAuthError('请输入系统设置管理密码');
      return;
    }
    setVerifying(true);
    setAuthError('');
    try {
      await api.verifySettingsPassword(passwordInput);
      setPasswordInput('');
      onUnlock();
    } catch (err: unknown) {
      setAuthError(err instanceof Error ? err.message : '管理密码错误');
    } finally {
      setVerifying(false);
    }
  };

  if (!unlocked) {
    return (
      <div className="flex min-h-[70vh] items-center justify-center">
        <form
          onSubmit={handleVerifySubmit}
          className="w-full max-w-sm rounded-2xl border border-[#E4E7EC] bg-white p-6 shadow-[0_8px_24px_rgba(15,23,42,0.06)]"
        >
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-zinc-900 text-white shadow-xs">
              <Lock className="h-4 w-4" />
            </div>
            <div>
              <h1 className="text-sm font-semibold text-[#111318]">系统设置已受密码保护</h1>
              <p className="text-xs text-[#667085]">防止非授权修改质控靶值、Westgard 规则或清空数据</p>
            </div>
          </div>
          <label className="mt-5 block text-xs">
            <span className="font-medium text-[#475467]">管理密码</span>
            <input
              type="password"
              autoFocus
              placeholder="请输入管理密码"
              value={passwordInput}
              onChange={(e) => setPasswordInput(e.target.value)}
              className="mt-1.5 h-9 w-full rounded-lg border border-[#D8DCE3] px-3 text-xs focus:border-zinc-900 focus:ring-2 focus:ring-zinc-900/12 focus:outline-none"
            />
          </label>
          {isDefaultPw && (
            <p className="mt-2 text-[11px] text-[#667085]">
              初始默认密码：<span className="font-semibold text-[#111318]">123456</span>（进入后可在「数据与模拟工具」修改）
            </p>
          )}
          {authError && <div className="mt-2.5 rounded-lg bg-red-50 px-2.5 py-1.5 text-xs text-red-700">{authError}</div>}
          <Button type="submit" disabled={verifying} size="default" className="mt-4 w-full">
            {verifying ? t('验证中...') : t('解锁进入系统设置')}
          </Button>
        </form>
      </div>
    );
  }

  const instItemsForList = items.filter((it) => it.instrument_id === selectedInstId);
  const currentLotItem = items.find((i) => i.id === selectedItemId);

  const openNewItem = (instId: number) => {
    setEditingItem({
      instrument_id: instId,
      code: '',
      name: '',
      unit: '',
      data_type: 'quantitative',
      allowed_cv: 0,
      tea_percent: 0,
      qualText: '阴性,弱阳性,阳性',
      semiText: '-,±,1+,2+,3+,4+',
      semi_tolerance: 1,
      include_cross_level: true,
      rules: structuredClone(DEFAULT_RULES),
      active: true,
    });
    setInitLotsEnabled(true);
    setInitLots([
      { level_name: '水平1', lot_no: '', target_mean: 0, target_sd: 0, expected_value: '', expiry_date: '' },
      { level_name: '水平2', lot_no: '', target_mean: 0, target_sd: 0, expected_value: '', expiry_date: '' },
    ]);
    setItemModalOpen(true);
  };

  const openEditItem = (it: TestItem) => {
    setEditingItem({
      ...it,
      qualText: it.qual_options.join(','),
      semiText: it.semi_levels.join(','),
      rules: structuredClone(it.rules || DEFAULT_RULES),
    });
    setInitLotsEnabled(false);
    setItemModalOpen(true);
  };

  const handleSaveItem = async () => {
    const payload = {
      ...editingItem,
      qual_options: (editingItem.qualText || '阴性,阳性')
        .split(/[,，]/)
        .map((s) => s.trim())
        .filter(Boolean),
      semi_levels: (editingItem.semiText || '-,±,1+,2+,3+,4+')
        .split(/[,，]/)
        .map((s) => s.trim())
        .filter(Boolean),
    };
    if (editingItem.id) {
      await api.updateItem(editingItem.id, payload);
    } else {
      const created = await api.createItem(payload);
      setSelectedItemId(created.id);
      if (initLotsEnabled) {
        for (const il of initLots) {
          if (!il.lot_no.trim()) continue;
          await api.createLot({
            test_item_id: created.id,
            level_name: il.level_name || '水平1',
            lot_no: il.lot_no.trim(),
            target_mean: il.target_mean,
            target_sd: il.target_sd,
            expected_value: il.expected_value,
            start_date: today,
            expiry_date: il.expiry_date,
            active: true,
          });
        }
      }
    }
    setItemModalOpen(false);
    await loadAll();
    onDataChanged();
  };

  const handleApplyRulesAll = async () => {
    if (!editingItem.instrument_id || !editingItem.rules) return;
    const ok = await confirm({
      title: '同步规则至全部定量项目',
      description: '确认将当前 Westgard 规则开关与跨水平设置同步应用到该仪器下全部定量项目？',
      confirmText: '确认同步',
    });
    if (!ok) return;
    const res = await api.applyRulesToInstrument(
      editingItem.instrument_id,
      editingItem.rules,
      editingItem.include_cross_level ?? true,
    );
    toast.success(`已同步应用到 ${res.updated} 个定量项目并重算规则`);
    await loadAll();
    onDataChanged();
  };

  const handleConfigImport = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (!f) return;
    const fd = new FormData();
    fd.append('file', f);
    setConfigMsg('');
    try {
      const res = await api.configImport(fd);
      setConfigMsg(`导入成功：新增 ${res.created_instruments} 台仪器、${res.created_items} 个项目、${res.created_lots} 个批号`);
      toast.success('批量导入配置成功');
      await loadAll();
      onDataChanged();
    } catch (err: unknown) {
      toast.error(err instanceof Error ? err.message : '批量导入失败');
    } finally {
      e.target.value = '';
    }
  };

  const openPanelModal = () => {
    const p = panels.find((x) => x.id === selectedPanelId) || panels[0];
    if (p) {
      setSelectedPanelId(p.id);
      setCheckedPanelCodes(p.items.map((i) => i.code));
    }
    setPanelModalOpen(true);
  };

  const handleApplyPanel = async () => {
    const p = panels.find((x) => x.id === selectedPanelId);
    if (!p || !selectedInstId) return;
    const chosen = p.items.filter((i) => checkedPanelCodes.includes(i.code));
    const res = await api.applyPanel(selectedInstId, chosen);
    setPanelModalOpen(false);
    setConfigMsg(`已从「${p.name}」批量添加 ${res.added} 个项目（已自动跳过重复项目）`);
    await loadAll();
    onDataChanged();
  };

  const openBatchReplace = async () => {
    const groups = await api.activeLotNos();
    setActiveLotGroups(groups);
    if (groups.length > 0) {
      setOldLotNoSelected(groups[0].lot_no);
      setBatchLotRows(await api.lotsByLotNo(groups[0].lot_no));
    } else {
      setOldLotNoSelected('');
      setBatchLotRows([]);
    }
    setBatchNewLotNo('');
    setBatchNewExpiry('');
    setBatchReplaceOpen(true);
  };

  const handleCommitBatchReplace = async () => {
    if (!batchNewLotNo.trim() || batchLotRows.length === 0) return;
    const res = await api.batchReplaceLot({
      new_lot_no: batchNewLotNo.trim(),
      start_date: today,
      expiry_date: batchNewExpiry,
      items: batchLotRows.map((r) => ({
        old_lot_id: r.id,
        target_mean: r.target_mean,
        target_sd: r.target_sd,
        expected_value: r.expected_value,
      })),
    });
    setBatchReplaceOpen(false);
    toast.success(`批量换批完成，共替换 ${res.replaced} 个项目批号`);
    if (selectedItemId > 0) setLots(await api.listLots(selectedItemId));
    onDataChanged();
  };

  const openNewLot = () => {
    setEditingLot({
      level_name: `水平${lots.length + 1}`,
      lot_no: '',
      target_mean: 0,
      target_sd: 0,
      expected_value: '',
      start_date: today,
      expiry_date: '',
      is_provisional: false,
      active: true,
    });
    setLotModalOpen(true);
  };

  const openEditLot = (l: QCLot) => {
    setEditingLot({ ...l });
    setLotModalOpen(true);
  };

  const lotSchema = z.object({
    level_name: z.string().trim().min(1, '请填写水平名称'),
    lot_no: z.string().trim().min(1, '请填写质控品批号'),
    target_mean: z.number().optional(),
    target_sd: z.number().optional(),
    start_date: z.string().optional(),
    expiry_date: z.string().optional(),
  });

  const handleSaveLot = async () => {
    if (!currentLotItem) return;
    const parsed = lotSchema.safeParse(editingLot);
    if (!parsed.success) {
      toast.error(parsed.error.issues[0]?.message || '批号参数校验失败');
      return;
    }
    if (
      isNumericDataType(currentLotItem.data_type) &&
      !(currentLotItem.data_type === 'pcr_ct' && (editingLot.expected_value || '').trim() !== '') &&
      (!editingLot.target_sd || editingLot.target_sd <= 0)
    ) {
      toast.error('定量 / S/CO / Ct 阳性批号的标准差 (SD) 必须大于 0');
      return;
    }
    if (editingLot.start_date && editingLot.expiry_date && editingLot.expiry_date < editingLot.start_date) {
      toast.error('有效期不能早于启用日期');
      return;
    }
    if (editingLot.id) {
      await api.updateLot(editingLot.id, editingLot);
    } else {
      await api.createLot({ ...editingLot, test_item_id: currentLotItem.id });
    }
    setLotModalOpen(false);
    toast.success('批号配置已保存');
    setLots(await api.listLots(currentLotItem.id));
    onDataChanged();
  };

  const handleRestoreBackup = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (!f) return;
    const ok = await confirm({
      title: '从备份恢复数据库',
      description: '确认从该 .db 备份文件恢复数据库？当前数据将被替换。',
      confirmText: '确认恢复',
      destructive: true,
    });
    if (!ok) {
      e.target.value = '';
      return;
    }
    const fd = new FormData();
    fd.append('file', f);
    try {
      await api.restoreBackup(fd);
      toast.success('数据库恢复成功');
      await loadAll();
      onDataChanged();
    } catch (err: unknown) {
      toast.error(err instanceof Error ? err.message : '恢复失败');
    } finally {
      e.target.value = '';
    }
  };

  const handleChangePassword = async () => {
    setPwMsg('');
    if (pwForm.newPw !== pwForm.confirmPw) {
      setPwMsg('两次输入的新密码不一致');
      return;
    }
    try {
      await api.changeSettingsPassword(pwForm.oldPw, pwForm.newPw);
      setPwForm({ oldPw: '', newPw: '', confirmPw: '' });
      setIsDefaultPw(false);
      setPwMsg('管理密码已更新');
    } catch (e: unknown) {
      setPwMsg(e instanceof Error ? e.message : '修改失败');
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-[#111318]">{t('系统设置')}</h1>
          <p className="mt-0.5 text-xs text-[#667085]">支持基础配置 Excel 批量导入、套餐勾选、仪器克隆与同批号一键换批</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex items-center rounded-lg border border-[#E4E7EC] bg-white p-0.5 text-xs">
            <button
              type="button"
              onClick={() => setLang('zh-CN')}
              className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                lang === 'zh-CN' ? 'bg-zinc-900 text-white' : 'text-[#475467] hover:text-[#111318]'
              }`}
            >
              简体中文
            </button>
            <button
              type="button"
              onClick={() => setLang('en-US')}
              className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                lang === 'en-US' ? 'bg-zinc-900 text-white' : 'text-[#475467] hover:text-[#111318]'
              }`}
            >
              English
            </button>
          </div>
          <Tabs value={subTab} onValueChange={(v) => setSubTab(v as typeof subTab)}>
            <TabsList>
              <TabsTrigger value="items">{t('1. 仪器与项目')}</TabsTrigger>
              <TabsTrigger value="lots">{t('2. 批号与靶值')}</TabsTrigger>
              <TabsTrigger value="operators">{t('3. 人员管理')}</TabsTrigger>
              <TabsTrigger value="print">{t('4. 打印选项')}</TabsTrigger>
              <TabsTrigger value="data">{t('5. 高级参数设置')}</TabsTrigger>
            </TabsList>
          </Tabs>
          <Button variant="outline" onClick={onLock}>
            <Lock className="h-3.5 w-3.5" />
            {t('锁定设置')}
          </Button>
        </div>
      </div>

      {/* Tab 1: 仪器与项目 */}
      {subTab === 'items' && (
        <InstrumentsItemsTab
          sections={sections}
          instruments={instruments}
          selectedInstId={selectedInstId}
          setSelectedInstId={setSelectedInstId}
          instItemsForList={instItemsForList}
          hospital={hospital}
          setHospital={setHospital}
          configMsg={configMsg}
          setConfigMsg={setConfigMsg}
          newSecName={newSecName}
          setNewSecName={setNewSecName}
          configImportRef={configImportRef}
          handleConfigImport={handleConfigImport}
          setInstModalOpen={setInstModalOpen}
          setCloneTargetInst={setCloneTargetInst}
          setCloneForm={setCloneForm}
          setCloneModalOpen={setCloneModalOpen}
          openPanelModal={openPanelModal}
          openNewItem={openNewItem}
          openEditItem={openEditItem}
          loadAll={loadAll}
          onDataChanged={onDataChanged}
        />
      )}

      {/* Tab 2: 批号与靶值 */}
      {subTab === 'lots' && (
        <LotsTargetsTab
          instruments={instruments}
          items={items}
          selectedItemId={selectedItemId}
          setSelectedItemId={setSelectedItemId}
          currentLotItem={currentLotItem}
          lots={lots}
          setLots={setLots}
          openBatchReplace={openBatchReplace}
          openNewLot={openNewLot}
          openEditLot={openEditLot}
          onDataChanged={onDataChanged}
        />
      )}

      {/* Tab 3: 人员管理 */}
      {subTab === 'operators' && (
        <OperatorsTab operators={operators} loadAll={loadAll} onDataChanged={onDataChanged} />
      )}

      {/* Tab 4: 打印选项 */}
      {subTab === 'print' && <PrintOptionsTab />}

      {/* Tab 5: 高级参数设置（独立二级密码保护） */}
      {subTab === 'data' && !advUnlocked && (
        <div className="mx-auto max-w-md space-y-3 rounded-xl border border-[#E4E7EC] bg-white p-6 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
          <div className="flex items-center gap-2 text-sm font-semibold text-[#111318]">
            <Lock className="h-4 w-4 text-[#111318]" />
            高级参数设置已锁定
          </div>
          <p className="text-[#667085]">危险操作，工程师可进。</p>
          <input
            type="password"
            placeholder="请输入高级参数二级密码"
            value={advPwInput}
            onChange={(e) => setAdvPwInput(e.target.value)}
            onKeyDown={async (e) => {
              if (e.key === 'Enter') {
                setAdvPwErr('');
                try {
                  await api.verifyAdvancedPassword(advPwInput);
                  setAdvPwInput('');
                  setAdvUnlocked(true);
                } catch (err: unknown) {
                  setAdvPwErr(err instanceof Error ? err.message : '验证失败');
                }
              }
            }}
            className="w-full rounded-lg border border-[#D8DCE3] px-3 py-2"
          />
          {advPwErr && <div className="text-red-600">{advPwErr}</div>}
          <Button
            className="w-full"
            onClick={async () => {
              setAdvPwErr('');
              try {
                await api.verifyAdvancedPassword(advPwInput);
                setAdvPwInput('');
                setAdvUnlocked(true);
              } catch (err: unknown) {
                setAdvPwErr(err instanceof Error ? err.message : '验证失败');
              }
            }}
          >
            解锁高级参数设置
          </Button>
        </div>
      )}

      {subTab === 'data' && advUnlocked && (
        <DataToolsTab
          instruments={instruments}
          items={items}
          operatorName={operatorName}
          autoBackup={autoBackup}
          setAutoBackup={setAutoBackup}
          backupMsg={backupMsg}
          setBackupMsg={setBackupMsg}
          restoreInputRef={restoreInputRef}
          handleRestoreBackup={handleRestoreBackup}
          pwForm={pwForm}
          setPwForm={setPwForm}
          pwMsg={pwMsg}
          handleChangePassword={handleChangePassword}
          onLockAdvanced={() => setAdvUnlocked(false)}
          loadAll={loadAll}
          onDataChanged={onDataChanged}
        />
      )}

      <SettingsModals
        sections={sections}
        instruments={instruments}
        teaPresets={teaPresets}
        panels={panels}
        selectedPanelId={selectedPanelId}
        setSelectedPanelId={setSelectedPanelId}
        checkedPanelCodes={checkedPanelCodes}
        setCheckedPanelCodes={setCheckedPanelCodes}
        panelModalOpen={panelModalOpen}
        setPanelModalOpen={setPanelModalOpen}
        handleApplyPanel={handleApplyPanel}
        instModalOpen={instModalOpen}
        setInstModalOpen={setInstModalOpen}
        newInst={newInst}
        setNewInst={setNewInst}
        setSelectedInstId={setSelectedInstId}
        cloneModalOpen={cloneModalOpen}
        setCloneModalOpen={setCloneModalOpen}
        cloneTargetInst={cloneTargetInst}
        cloneForm={cloneForm}
        setCloneForm={setCloneForm}
        batchReplaceOpen={batchReplaceOpen}
        setBatchReplaceOpen={setBatchReplaceOpen}
        activeLotGroups={activeLotGroups}
        oldLotNoSelected={oldLotNoSelected}
        setOldLotNoSelected={setOldLotNoSelected}
        batchLotRows={batchLotRows}
        setBatchLotRows={setBatchLotRows}
        batchNewLotNo={batchNewLotNo}
        setBatchNewLotNo={setBatchNewLotNo}
        batchNewExpiry={batchNewExpiry}
        setBatchNewExpiry={setBatchNewExpiry}
        handleCommitBatchReplace={handleCommitBatchReplace}
        itemModalOpen={itemModalOpen}
        setItemModalOpen={setItemModalOpen}
        editingItem={editingItem}
        setEditingItem={setEditingItem}
        initLotsEnabled={initLotsEnabled}
        setInitLotsEnabled={setInitLotsEnabled}
        initLots={initLots}
        setInitLots={setInitLots}
        handleApplyRulesAll={handleApplyRulesAll}
        handleSaveItem={handleSaveItem}
        lotModalOpen={lotModalOpen}
        setLotModalOpen={setLotModalOpen}
        editingLot={editingLot}
        setEditingLot={setEditingLot}
        currentLotItem={currentLotItem}
        handleSaveLot={handleSaveLot}
        setConfigMsg={setConfigMsg}
        loadAll={loadAll}
        onDataChanged={onDataChanged}
        ruleList={RULE_LIST}
        defaultRules={DEFAULT_RULES}
      />
    </div>
  );
};
