import React, { useEffect, useState } from 'react';
import { Activity, KeyRound, LogIn } from 'lucide-react';
import { api, type Operator } from '../api/client';
import { useI18n } from '../i18n';
import { Button } from './ui/button';

interface LoginScreenProps {
  operators: Operator[];
  onLoggedIn: (op: Operator) => void;
}

export const LoginScreen: React.FC<LoginScreenProps> = ({ operators, onLoggedIn }) => {
  const { lang, setLang, t } = useI18n();
  const [selectedId, setSelectedId] = useState<number>(operators[0]?.id || 0);
  const [pin, setPin] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (operators.length > 0 && !operators.some((o) => o.id === selectedId)) {
      setSelectedId(operators[0].id);
    }
  }, [operators]);

  const activeOp = operators.find((o) => o.id === selectedId);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedId) {
      setErr('请选择登录人员');
      return;
    }
    setBusy(true);
    setErr('');
    try {
      const res = await api.authLogin(selectedId, pin);
      setPin('');
      onLoggedIn(res.operator);
    } catch (error: unknown) {
      setErr(error instanceof Error ? error.message : '登录失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[#F6F7F8] p-4 text-[#111318]">
      <form
        onSubmit={(e) => void handleSubmit(e)}
        className="w-full max-w-sm space-y-4 rounded-2xl border border-[#E4E7EC] bg-white p-6 shadow-[0_12px_32px_rgba(15,23,42,0.06)]"
      >
        <div className="flex items-center justify-between gap-3 border-b border-[#F1F3F6] pb-4">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-zinc-900 text-white shadow-xs">
              <Activity className="h-4 w-4" />
            </div>
            <div>
              <h1 className="text-sm font-semibold text-[#111318]">{t('检验科室内质控系统')}</h1>
              <p className="text-[11px] text-[#667085]">{t('请选择工作站操作员登录')}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={() => setLang(lang === 'zh-CN' ? 'en-US' : 'zh-CN')}
            className="rounded-md border border-[#E4E7EC] px-2 py-1 text-[11px] font-medium text-[#475467] hover:bg-[#F8F9FB]"
          >
            {lang === 'zh-CN' ? 'EN' : '中文'}
          </button>
        </div>

        <label className="block text-xs">
          <span className="font-medium text-[#475467]">{t('登录人员')}</span>
          <select
            value={selectedId}
            onChange={(e) => {
              setSelectedId(Number(e.target.value));
              setErr('');
            }}
            className="mt-1.5 w-full rounded-lg border border-[#D8DCE3] bg-white px-3 py-2 text-xs font-medium text-[#111318] focus:border-zinc-900 focus:outline-none"
          >
            {operators.map((op) => (
              <option key={op.id} value={op.id}>
                {op.name}（{t(op.role === 'reviewer' ? '审核组长' : '检验员')}）
              </option>
            ))}
          </select>
        </label>

        {activeOp?.has_pin ? (
          <label className="block text-xs">
            <span className="flex items-center gap-1 font-medium text-[#475467]">
              <KeyRound className="h-3.5 w-3.5" /> {t('个人 PIN 码')}
            </span>
            <input
              type="password"
              autoFocus
              placeholder={t('请输入个人 PIN 码')}
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              className="mt-1.5 w-full rounded-lg border border-[#D8DCE3] px-3 py-2 text-xs focus:border-zinc-900 focus:outline-none"
            />
          </label>
        ) : (
          <div className="rounded-lg border border-[#E4E7EC] bg-[#F8FAFC] px-3 py-2 text-[11px] text-[#667085]">
            {t('该人员暂未设置个人 PIN 码，可直接点击登录（建议在「系统设置 → 人员管理」补充 PIN）。')}
          </div>
        )}

        {err && <div className="rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700">{err}</div>}

        <Button type="submit" disabled={busy || operators.length === 0} className="w-full">
          <LogIn className="h-3.5 w-3.5" />
          {busy ? t('登录中...') : t('登录工作站')}
        </Button>

        <p className="text-center text-[11px] text-[#98A2B3]">
          {t('忘记 PIN 请联系组长或工程师在「系统设置 → 人员管理」中重置')}
        </p>
      </form>
    </div>
  );
};
