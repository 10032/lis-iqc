import React, { Suspense, lazy, useEffect, useState } from 'react';
import {
  Activity,
  BarChart3,
  ClipboardCheck,
  FileText,
  LayoutDashboard,
  Lock,
  LogOut,
  Menu,
  ShieldAlert,
  Unlock,
} from 'lucide-react';
import { useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { api, type Operator } from './api/client';
import { useConfirm } from './components/ConfirmProvider';
import { LoginScreen } from './components/LoginScreen';
import { Badge } from './components/ui/badge';
import { useI18n } from './i18n';
import { DashboardPage } from './pages/DashboardPage';

const EntryPage = lazy(() => import('./pages/EntryPage').then((m) => ({ default: m.EntryPage })));
const ChartsPage = lazy(() => import('./pages/ChartsPage').then((m) => ({ default: m.ChartsPage })));
const OutOfControlPage = lazy(() => import('./pages/OutOfControlPage').then((m) => ({ default: m.OutOfControlPage })));
const ReportsPage = lazy(() => import('./pages/ReportsPage').then((m) => ({ default: m.ReportsPage })));
const SettingsPage = lazy(() => import('./pages/SettingsPage').then((m) => ({ default: m.SettingsPage })));

type TabKey = 'dashboard' | 'entry' | 'charts' | 'ooc' | 'reports' | 'settings';

const DAILY_NAV: { key: TabKey; label: string; icon: React.FC<{ className?: string }> }[] = [
  { key: 'dashboard', label: '质控总览', icon: LayoutDashboard },
  { key: 'entry', label: '数据录入', icon: ClipboardCheck },
  { key: 'charts', label: '质控图与数据', icon: BarChart3 },
  { key: 'ooc', label: '失控闭环', icon: ShieldAlert },
  { key: 'reports', label: '月度报告', icon: FileText },
];

export const App: React.FC = () => {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const { promptPin } = useConfirm();
  const [tab, setTab] = useState<TabKey>('dashboard');
  const [selectedInstrumentId, setSelectedInstrumentId] = useState<number | undefined>(undefined);
  const [chartFocus, setChartFocus] = useState<{ itemId?: number; highlightRecordIds?: number[]; grubbsLotId?: number }>({});
  const [operators, setOperators] = useState<Operator[]>([]);
  const [currentOp, setCurrentOp] = useState<Operator | null>(null);
  const [pendingOOCCount, setPendingOOCCount] = useState<number>(0);
  const [settingsUnlocked, setSettingsUnlocked] = useState(false);
  const [authReady, setAuthReady] = useState(false);
  const [requireLogin, setRequireLogin] = useState(true);
  const [loggedIn, setLoggedIn] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  const loadMeta = async () => {
    try {
      const st = await api.authStatus();
      setRequireLogin(st.require_login);
      setOperators(st.operators || []);
      if (st.require_login && !st.logged_in) {
        setLoggedIn(false);
        setAuthReady(true);
        return;
      }
      setLoggedIn(true);
      if (st.operator) {
        setCurrentOp(st.operator);
      } else if (st.operators.length > 0 && (!currentOp || !st.operators.some((o) => o.id === currentOp.id))) {
        setCurrentOp(st.operators[0]);
      }
      const pending = await api.listOOCEvents('pending').catch(() => []);
      setPendingOOCCount(pending.length);
    } finally {
      setAuthReady(true);
    }
  };

  useEffect(() => {
    void loadMeta();
  }, [refreshKey]);

  useEffect(() => {
    if (requireLogin && !loggedIn) return;
    const es = new EventSource('/api/v1/events/stream');
    let timer: ReturnType<typeof setTimeout> | undefined;
    es.addEventListener('data_changed', () => {
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => setRefreshKey((k) => k + 1), 250);
    });
    return () => {
      if (timer) clearTimeout(timer);
      es.close();
    };
  }, [requireLogin, loggedIn]);

  const handleSwitchOperator = async (opId: number) => {
    const target = operators.find((o) => o.id === opId);
    if (!target) return;
    if (target.has_pin) {
      const pin = await promptPin(`请输入「${target.name}」的切换口令`);
      if (pin === null) return;
      try {
        await api.verifyPin(target.id, pin);
      } catch {
        toast.error('口令校验失败，未切换人员');
        return;
      }
    }
    setCurrentOp(target);
    toast.success(`已切换为 ${target.name}`);
  };

  const handleNavigate = (
    nextTab: TabKey,
    instId?: number,
    focus?: { itemId?: number; highlightRecordIds?: number[]; grubbsLotId?: number },
  ) => {
    if (instId) setSelectedInstrumentId(instId);
    if (focus) setChartFocus(focus);
    else if (nextTab !== 'charts') setChartFocus({});
    setTab(nextTab);
    setMobileMenuOpen(false);
  };

  const triggerRefresh = () => setRefreshKey((k) => k + 1);
  const opInitial = (currentOp?.name || '检').slice(0, 1);

  if (!authReady) {
    return <div className="flex min-h-screen items-center justify-center bg-[#F6F7F8] text-xs text-[#667085]">系统加载中...</div>;
  }

  if (requireLogin && !loggedIn) {
    return (
      <LoginScreen
        operators={operators}
        onLoggedIn={(op) => {
          setCurrentOp(op);
          setLoggedIn(true);
          triggerRefresh();
          toast.success(`欢迎登录，${op.name}`);
        }}
      />
    );
  }

  return (
    <div className="flex min-h-screen flex-col bg-[#F6F7F8] text-[#111318]">
      {/* 极简毛玻璃顶栏 */}
      <header className="no-print sticky top-0 z-30 flex h-12 items-center justify-between border-b border-[#E4E7EC] bg-white/85 px-4 backdrop-blur-md">
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={() => setMobileMenuOpen((v) => !v)}
            className="rounded-md p-1.5 text-[#475467] hover:bg-zinc-100 md:hidden"
            aria-label="切换菜单"
          >
            <Menu className="h-4 w-4" />
          </button>
          <div className="flex items-center gap-2.5">
            <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-zinc-900 text-white shadow-xs">
              <Activity className="h-3.5 w-3.5" />
            </div>
            <span className="truncate text-sm font-semibold tracking-tight text-[#111318]">检验科室内质控系统</span>
            <Badge variant="outline" className="hidden border-[#E4E7EC] bg-zinc-50 text-[10px] text-[#667085] sm:inline-flex">
              服务器版
            </Badge>
          </div>
        </div>

        <div className="flex items-center gap-2 text-xs">
          {settingsUnlocked && (
            <button
              type="button"
              onClick={() => setSettingsUnlocked(false)}
              className="hidden items-center gap-1.5 rounded-full border border-zinc-200 bg-zinc-100 px-2.5 py-1 text-[11px] font-medium text-zinc-700 transition-colors hover:bg-zinc-200/70 sm:inline-flex"
            >
              <Unlock className="h-3 w-3 text-zinc-600" />
              设置已解锁 · 锁定
            </button>
          )}

          {requireLogin ? (
            <div className="flex items-center gap-2">
              <div className="flex items-center gap-2 rounded-full border border-[#E4E7EC] bg-[#F8F9FB] py-0.5 pr-3 pl-1">
                <span className="flex h-6 w-6 items-center justify-center rounded-full bg-zinc-900 text-[11px] font-semibold text-white">
                  {opInitial}
                </span>
                <span className="text-xs font-medium text-[#111318]">
                  {currentOp?.name} ({t(currentOp?.role === 'reviewer' ? '审核组长' : '检验员')})
                </span>
              </div>
              <button
                type="button"
                onClick={async () => {
                  await api.authLogout();
                  setSettingsUnlocked(false);
                  setLoggedIn(false);
                  setTab('dashboard');
                  toast.success('已退出当前工作站会话');
                }}
                className="inline-flex items-center gap-1 rounded-full border border-[#E4E7EC] bg-white px-2.5 py-1 text-[11px] font-medium text-[#475467] hover:bg-zinc-100 hover:text-[#111318]"
              >
                <LogOut className="h-3 w-3" />
                {t('交班/退出')}
              </button>
            </div>
          ) : (
            <div className="flex items-center gap-2 rounded-full border border-[#E4E7EC] bg-[#F8F9FB] py-0.5 pr-2.5 pl-1">
              <span className="flex h-6 w-6 items-center justify-center rounded-full bg-zinc-900 text-[11px] font-semibold text-white">
                {opInitial}
              </span>
              <span className="hidden text-[11px] text-[#667085] sm:inline">操作人</span>
              <select
                value={currentOp?.id ?? ''}
                onChange={(e) => void handleSwitchOperator(Number(e.target.value))}
                className="bg-transparent text-xs font-medium text-[#111318] focus:outline-none"
              >
                {operators.map((op) => (
                  <option key={op.id} value={op.id}>
                    {op.name} ({op.role === 'reviewer' ? '审核组长' : '检验员'})
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>
      </header>

      <div className="flex flex-1">
        {/* 左侧浅灰桌面质感导航栏 */}
        <nav
          className={`no-print w-52 shrink-0 border-r border-[#E4E7EC] bg-[#F1F3F6] p-3 ${
            mobileMenuOpen ? 'fixed inset-y-12 left-0 z-20 block shadow-xl' : 'hidden md:block'
          }`}
        >
          <div className="mb-1.5 px-2.5 text-[11px] font-medium tracking-wide text-[#98A2B3]">{t('日常质控')}</div>
          <div className="space-y-1">
            {DAILY_NAV.map((item) => {
              const Icon = item.icon;
              const active = tab === item.key;
              return (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => handleNavigate(item.key)}
                  className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-xs font-medium transition-colors ${
                    active
                      ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)] ring-1 ring-black/[0.04]'
                      : 'text-[#475467] hover:bg-black/[0.04] hover:text-[#111318]'
                  }`}
                >
                  <span className="flex items-center gap-2.5">
                    <Icon className={`h-4 w-4 shrink-0 ${active ? 'text-zinc-900' : 'text-[#667085]'}`} />
                    <span>{t(item.label)}</span>
                  </span>
                  {item.key === 'ooc' && pendingOOCCount > 0 && (
                    <span className="inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-red-600 px-1 text-[10px] font-semibold tabular-nums text-white">
                      {pendingOOCCount}
                    </span>
                  )}
                </button>
              );
            })}
          </div>

          <div className="my-3.5 border-t border-[#E4E7EC]" />
          <div className="mb-1.5 px-2.5 text-[11px] font-medium tracking-wide text-[#98A2B3]">{t('系统管理')}</div>
          <button
            type="button"
            onClick={() => handleNavigate('settings')}
            className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-xs font-medium transition-colors ${
              tab === 'settings'
                ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)] ring-1 ring-black/[0.04]'
                : 'text-[#475467] hover:bg-black/[0.04] hover:text-[#111318]'
            }`}
          >
            <span className="flex items-center gap-2.5">
              {settingsUnlocked ? (
                <Unlock className={`h-4 w-4 shrink-0 ${tab === 'settings' ? 'text-zinc-900' : 'text-[#667085]'}`} />
              ) : (
                <Lock className={`h-4 w-4 shrink-0 ${tab === 'settings' ? 'text-zinc-900' : 'text-[#667085]'}`} />
              )}
              <span>{t('系统设置')}</span>
            </span>
          </button>
        </nav>

        {/* 主内容区 */}
        <main className="min-w-0 flex-1 p-4 md:p-6 print:p-0">
          <Suspense fallback={<div className="py-12 text-center text-xs text-[#667085]">页面加载中...</div>}>
            {tab === 'dashboard' && <DashboardPage onNavigate={handleNavigate} refreshKey={refreshKey} />}
            {tab === 'entry' && (
              <EntryPage
                operatorName={currentOp?.name || '张检验'}
                initialInstrumentId={selectedInstrumentId}
                refreshKey={refreshKey}
                onDataChanged={() => {
                  triggerRefresh();
                  void queryClient.invalidateQueries();
                }}
              />
            )}
            {tab === 'charts' && (
              <ChartsPage
                operatorName={currentOp?.name || '张检验'}
                initialItemId={chartFocus.itemId}
                initialHighlightIds={chartFocus.highlightRecordIds}
                initialGrubbsLotId={chartFocus.grubbsLotId}
                refreshKey={refreshKey}
                onDataChanged={() => {
                  triggerRefresh();
                  void queryClient.invalidateQueries();
                }}
              />
            )}
            {tab === 'ooc' && (
              <OutOfControlPage
                currentOperator={currentOp}
                refreshKey={refreshKey}
                onDataChanged={() => {
                  triggerRefresh();
                  void queryClient.invalidateQueries();
                }}
              />
            )}
            {tab === 'reports' && <ReportsPage operatorName={currentOp?.name || '张检验'} refreshKey={refreshKey} />}
            {tab === 'settings' && (
              <SettingsPage
                unlocked={settingsUnlocked}
                onUnlock={() => setSettingsUnlocked(true)}
                onLock={() => setSettingsUnlocked(false)}
                operatorName={currentOp?.name || '张检验'}
                refreshKey={refreshKey}
                onDataChanged={() => {
                  triggerRefresh();
                  void queryClient.invalidateQueries();
                }}
              />
            )}
          </Suspense>
        </main>
      </div>
    </div>
  );
};
