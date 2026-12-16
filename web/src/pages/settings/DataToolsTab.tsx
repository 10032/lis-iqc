import React from 'react';
import { useQuery } from '@tanstack/react-query';
import { DatabaseBackup, Download, HardDriveDownload, KeyRound, RotateCcw, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, hasAdvancedAuthToken, setAdvancedAuthToken, type AutoBackupConfig, type Instrument, type TestItem } from '../../api/client';
import { useConfirm } from '../../components/ConfirmProvider';
import { SimulatorPanel } from '../../components/SimulatorPanel';
import { ApiMcpPanel } from './ApiMcpPanel';
import { Button } from '../../components/ui/button';

interface DataToolsTabProps {
  instruments: Instrument[];
  items: TestItem[];
  operatorName: string;
  autoBackup: AutoBackupConfig;
  setAutoBackup: React.Dispatch<React.SetStateAction<AutoBackupConfig>>;
  backupMsg: string;
  setBackupMsg: (msg: string) => void;
  restoreInputRef: React.RefObject<HTMLInputElement | null>;
  handleRestoreBackup: (e: React.ChangeEvent<HTMLInputElement>) => Promise<void>;
  pwForm: { oldPw: string; newPw: string; confirmPw: string };
  setPwForm: React.Dispatch<React.SetStateAction<{ oldPw: string; newPw: string; confirmPw: string }>>;
  pwMsg: string;
  handleChangePassword: () => Promise<void>;
  onLockAdvanced: () => void;
  loadAll: () => Promise<void>;
  onDataChanged: () => void;
}

export const DataToolsTab: React.FC<DataToolsTabProps> = ({
  instruments,
  items,
  operatorName,
  autoBackup,
  setAutoBackup,
  backupMsg,
  setBackupMsg,
  restoreInputRef,
  handleRestoreBackup,
  pwForm,
  setPwForm,
  pwMsg,
  handleChangePassword,
  onLockAdvanced,
  loadAll,
  onDataChanged,
}) => {
  const { confirm } = useConfirm();
  const [advPwForm, setAdvPwForm] = React.useState({ oldPw: '', newPw: '', confirmPw: '' });
  const [advPwMsg, setAdvPwMsg] = React.useState('');
  const { data: backupFiles = [], refetch: refetchBackups } = useQuery({
    queryKey: ['auto-backup-list'],
    queryFn: () => api.listAutoBackups(),
  });
  const { data: simPolicy, refetch: refetchSimPolicy } = useQuery({
    queryKey: ['simulator-policy'],
    queryFn: () => api.getSimulatorPolicy(),
  });
  const simulatorDisabled = simPolicy?.disable_simulator ?? false;

  return (
    <div className="space-y-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-200 bg-amber-50/60 px-4 py-2.5">
        <span className="font-medium text-amber-900">当前已解锁「高级参数设置」（含模拟器、自动备份、API/MCP 密钥与密码管理）</span>
        <Button
          size="xs"
          variant="outline"
          onClick={() => {
            if (hasAdvancedAuthToken()) setAdvancedAuthToken('');
            onLockAdvanced();
          }}
        >
          锁定高级参数设置
        </Button>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E4E7EC] bg-white px-4 py-3">
        <div>
          <div className="font-semibold text-[#111318]">生产环境安全开关：禁用模拟质控生成</div>
          <div className="text-[11px] text-[#667085]">医院服务器正式上线后建议开启，防止误向临床生产库写入模拟数据</div>
        </div>
        <label className="flex cursor-pointer items-center gap-2 font-medium text-[#111318]">
          <input
            type="checkbox"
            checked={simulatorDisabled}
            onChange={async (e) => {
              const next = e.target.checked;
              await api.setSimulatorPolicy(next);
              await refetchSimPolicy();
              toast.success(next ? '已开启生产保护：禁用模拟数据生成' : '已允许使用模拟数据生成器');
            }}
          />
          <span>{simulatorDisabled ? '已禁用模拟生成' : '允许模拟生成'}</span>
        </label>
      </div>

      {simulatorDisabled ? (
        <div className="rounded-xl border border-[#E4E7EC] bg-[#F8FAFC] p-4 text-[#475467]">
          当前已开启生产环境安全保护，模拟生成质控数据功能已锁定（如需演练或培训，请在上方取消勾选）。
        </div>
      ) : (
        <SimulatorPanel
          instruments={instruments}
          items={items}
          operatorName={operatorName}
          onRefreshAll={loadAll}
          onDataChanged={onDataChanged}
        />
      )}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="space-y-3 rounded-xl border border-[#E4E7EC] bg-white p-4">
          <div className="font-semibold text-[#111318]">静默自动备份 & 手动备份恢复</div>
          <label className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={autoBackup.enabled}
              onChange={(e) => setAutoBackup({ ...autoBackup, enabled: e.target.checked })}
            />
            <span>启动及每日凌晨 02:00 自动静默备份数据库</span>
          </label>
          <div className="grid grid-cols-3 gap-2">
            <label className="col-span-2 block">
              <span className="text-[#475467]">自动备份目录</span>
              <input
                type="text"
                value={autoBackup.dir}
                onChange={(e) => setAutoBackup({ ...autoBackup, dir: e.target.value })}
                className="mt-1 w-full rounded-lg border border-[#D8DCE3] px-2.5 py-1.5"
              />
            </label>
            <label className="block">
              <span className="text-[#475467]">保留份数</span>
              <input
                type="number"
                min={1}
                max={365}
                value={autoBackup.keep}
                onChange={(e) => setAutoBackup({ ...autoBackup, keep: Number(e.target.value) || 30 })}
                className="mt-1 w-full rounded-lg border border-[#D8DCE3] px-2.5 py-1.5 tabular-nums"
              />
            </label>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              size="xs"
              onClick={async () => {
                await api.saveAutoBackup(autoBackup);
                setBackupMsg('自动备份配置已保存');
                toast.success('自动备份配置已保存');
              }}
            >
              保存备份设置
            </Button>
            <Button
              variant="outline"
              size="xs"
              onClick={async () => {
                const res = await api.runAutoBackup();
                setBackupMsg(`已立即备份至：${res.file}`);
                toast.success('备份完成');
                void refetchBackups();
              }}
            >
              立即执行一次备份
            </Button>
          </div>
          {backupMsg && <div className="text-emerald-700">{backupMsg}</div>}

          <div className="flex flex-wrap gap-2 border-t border-[#F1F3F6] pt-3">
            <a
              href="/api/v1/backup/download"
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#E4E7EC] bg-white px-3 font-medium text-[#111318] hover:bg-zinc-50"
            >
              <HardDriveDownload className="h-3.5 w-3.5" /> 下载当前 .db 备份
            </a>
            <Button variant="outline" onClick={() => restoreInputRef.current?.click()}>
              <DatabaseBackup className="h-3.5 w-3.5" /> 从备份恢复
            </Button>
            <input ref={restoreInputRef} type="file" accept=".db" className="hidden" onChange={handleRestoreBackup} />
          </div>

          <div className="border-t border-[#F1F3F6] pt-3">
            <div className="mb-1.5 font-medium text-[#475467]">最近自动备份（最多显示 10 份）</div>
            {backupFiles.length === 0 ? (
              <div className="text-[11px] text-[#98A2B3]">暂无自动备份文件，可点击上方「立即执行一次备份」</div>
            ) : (
              <div className="max-h-36 divide-y divide-[#F1F3F6] overflow-y-auto rounded-lg border border-[#E4E7EC]">
                {backupFiles.map((bf) => (
                  <div key={bf.name} className="flex items-center justify-between gap-2 px-2.5 py-1.5 text-[11px]">
                    <div className="min-w-0 truncate">
                      <span className="font-medium text-[#111318]">{bf.name}</span>
                      <span className="ml-2 text-[#667085] tabular-nums">
                        {(bf.size / 1024).toFixed(0)} KB · {bf.mod_time}
                      </span>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <a
                        href={`/api/v1/settings/auto-backup/download?file=${encodeURIComponent(bf.name)}`}
                        className="inline-flex items-center gap-0.5 text-[#475467] hover:text-[#111318]"
                      >
                        <Download className="h-3 w-3" /> 下载
                      </a>
                      <button
                        type="button"
                        onClick={async () => {
                          const ok = await confirm({
                            title: '从自动备份回滚',
                            description: `确认将数据库回滚至 ${bf.name}？当前未备份的数据将被覆盖。`,
                            confirmText: '确认回滚',
                            destructive: true,
                          });
                          if (!ok) return;
                          await api.restoreAutoBackup(bf.name);
                          toast.success('已回滚至所选自动备份');
                          await loadAll();
                          onDataChanged();
                        }}
                        className="inline-flex items-center gap-0.5 text-amber-700 hover:text-amber-900"
                      >
                        <RotateCcw className="h-3 w-3" /> 回滚
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        <div className="space-y-3 rounded-xl border border-[#E4E7EC] bg-white p-4">
          <div className="flex items-center gap-1.5 font-semibold text-[#111318]">
            <KeyRound className="h-4 w-4 text-[#111318]" />
            修改系统设置管理密码
          </div>
          <div className="grid grid-cols-1 gap-2">
            <input
              type="password"
              placeholder="原管理密码（初始为 123456）"
              value={pwForm.oldPw}
              onChange={(e) => setPwForm({ ...pwForm, oldPw: e.target.value })}
              className="rounded-lg border border-[#D8DCE3] px-2.5 py-1.5"
            />
            <input
              type="password"
              placeholder="新管理密码（至少 4 位）"
              value={pwForm.newPw}
              onChange={(e) => setPwForm({ ...pwForm, newPw: e.target.value })}
              className="rounded-lg border border-[#D8DCE3] px-2.5 py-1.5"
            />
            <input
              type="password"
              placeholder="确认新密码"
              value={pwForm.confirmPw}
              onChange={(e) => setPwForm({ ...pwForm, confirmPw: e.target.value })}
              className="rounded-lg border border-[#D8DCE3] px-2.5 py-1.5"
            />
          </div>
          {pwMsg && <div className="text-[#111318]">{pwMsg}</div>}
          <Button onClick={() => void handleChangePassword()}>更新管理密码</Button>

          <div className="border-t border-[#F1F3F6] pt-3">
            <div className="mb-2 flex items-center gap-1.5 font-semibold text-[#111318]">
              <KeyRound className="h-4 w-4 text-[#111318]" />
              修改高级参数二级密码
            </div>
            <div className="grid grid-cols-1 gap-2">
              <input
                type="password"
                placeholder="原高级密码"
                value={advPwForm.oldPw}
                onChange={(e) => setAdvPwForm({ ...advPwForm, oldPw: e.target.value })}
                className="rounded-lg border border-[#D8DCE3] px-2.5 py-1.5"
              />
              <input
                type="password"
                placeholder="新高级密码（至少 4 位）"
                value={advPwForm.newPw}
                onChange={(e) => setAdvPwForm({ ...advPwForm, newPw: e.target.value })}
                className="rounded-lg border border-[#D8DCE3] px-2.5 py-1.5"
              />
              <input
                type="password"
                placeholder="确认新高级密码"
                value={advPwForm.confirmPw}
                onChange={(e) => setAdvPwForm({ ...advPwForm, confirmPw: e.target.value })}
                className="rounded-lg border border-[#D8DCE3] px-2.5 py-1.5"
              />
            </div>
            {advPwMsg && <div className="mt-1.5 text-[#111318]">{advPwMsg}</div>}
            <Button
              className="mt-2"
              variant="outline"
              onClick={async () => {
                setAdvPwMsg('');
                if (advPwForm.newPw !== advPwForm.confirmPw) {
                  setAdvPwMsg('两次输入的新密码不一致');
                  return;
                }
                try {
                  await api.changeAdvancedPassword(advPwForm.oldPw, advPwForm.newPw);
                  setAdvPwForm({ oldPw: '', newPw: '', confirmPw: '' });
                  setAdvPwMsg('高级参数二级密码已更新');
                } catch (e: unknown) {
                  setAdvPwMsg(e instanceof Error ? e.message : '修改失败');
                }
              }}
            >
              更新高级密码
            </Button>
          </div>

          <div className="border-t border-[#F1F3F6] pt-3">
            <div className="mb-1.5 font-semibold text-red-600">危险操作：清空全部业务数据</div>
            <Button
              variant="destructive"
              onClick={async () => {
                const ok = await confirm({
                  title: '清空全部业务数据',
                  description: '确认清空全部仪器、项目、批号与质控记录吗？操作员名单与管理密码将保留。',
                  confirmText: '确认清空',
                  destructive: true,
                });
                if (!ok) return;
                await api.clearDemo();
                await loadAll();
                onDataChanged();
                toast.success('已清空全部业务数据');
              }}
            >
              <Trash2 className="h-3.5 w-3.5" /> 清空全部质控与配置数据
            </Button>
          </div>
        </div>
      </div>

      <ApiMcpPanel />
    </div>
  );
};
