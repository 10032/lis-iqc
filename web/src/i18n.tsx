import React, { createContext, useContext, useEffect, useState } from 'react';

export type Lang = 'zh-CN' | 'en-US';

const STORAGE_KEY = 'lis_iqc_lang';

const EN_DICT: Record<string, string> = {
  // 品牌与全局导航
  '检验科室内质控系统': 'Clinical Lab IQC System',
  '日常质控': 'Daily QC',
  '质控总览': 'Dashboard',
  '数据录入': 'Data Entry',
  '质控图与数据': 'Charts & Data',
  '失控闭环': 'OOC CAPA',
  '月度报告': 'Monthly Reports',
  '系统管理': 'Administration',
  '系统设置': 'System Settings',
  '页面加载中...': 'Loading...',
  '服务器版': 'Server',
  '在线': 'Online',
  '离线': 'Offline',
  '交班/退出': 'Switch / Logout',
  '当前操作员': 'Operator',

  // 登录页
  '请选择工作站操作员登录': 'Select workstation operator to sign in',
  '登录人员': 'Operator',
  '个人 PIN 码': 'Personal PIN',
  '请输入个人 PIN 码': 'Enter personal PIN',
  '登录工作站': 'Sign In',
  '登录中...': 'Signing in...',
  '该人员暂未设置个人 PIN 码，可直接点击登录（建议在「系统设置 → 人员管理」补充 PIN）。':
    'No PIN configured for this operator. Click Sign In directly (configuring a PIN in Settings → Operators is recommended).',
  '忘记 PIN 请联系组长或工程师在「系统设置 → 人员管理」中重置':
    'Forgot PIN? Contact your supervisor or engineer to reset it in System Settings → Operators.',

  // 系统设置页签与语言切换
  '1. 仪器与项目': '1. Instruments & Items',
  '2. 批号与靶值': '2. Lots & Targets',
  '3. 人员管理': '3. Operators',
  '4. 打印选项': '4. Print Options',
  '5. 高级参数设置': '5. Advanced Settings',
  '锁定设置': 'Lock Settings',
  '解锁进入系统设置': 'Unlock System Settings',
  '验证中...': 'Verifying...',
  '系统设置已锁定': 'System Settings Locked',
  '请输入系统设置管理员密码（初始密码 123456）': 'Enter Settings Admin Password (default: 123456)',
  '界面语言 / Language': 'Interface Language',
  '选择工作站界面显示语言（即时生效，仅保存在当前浏览器）':
    'Choose workstation display language (applies immediately in this browser).',
  '简体中文': '简体中文',
  'English': 'English',

  // 人员管理与通用操作
  '启用工作站全员登录验证（医院服务器部署推荐开启）': 'Require Workstation Operator Login (Recommended)',
  '启用全员登录': 'Require Login',
  '失控复核与月报锁月 PIN 强校验（ISO 15189 防冒名签字）': 'Require Reviewer PIN for CAPA & Month Lock (ISO 15189)',
  '强制校验组长 PIN': 'Enforce Reviewer PIN',
  '科室人员名单（用于登录切换、签名打印与月报/失控落款）': 'Department Staff (Login, E-Signature & Sign-off)',
  '添加人员': 'Add Staff',
  '检验员': 'Technician',
  '审核组长': 'Reviewer',
  '保存': 'Save',
  '取消': 'Cancel',
  '确认移除': 'Confirm Remove',
  '确认移除人员': 'Confirm Staff Removal',
  '清除 PIN': 'Clear PIN',
  '上传签名图片': 'Upload Signature',
  '更换签名图片': 'Replace Signature',
  '移除签名': 'Remove Signature',
  '自动去白底': 'Remove White BG',
};

interface I18nContextValue {
  lang: Lang;
  setLang: (lang: Lang) => void;
  t: (zhKey: string) => string;
}

const I18nContext = createContext<I18nContextValue>({
  lang: 'zh-CN',
  setLang: () => {},
  t: (k) => k,
});

function readInitialLang(): Lang {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    if (v === 'en-US' || v === 'zh-CN') return v;
  } catch {
    // 忽略无存储权限环境
  }
  return 'zh-CN';
}

export const I18nProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [lang, setLangState] = useState<Lang>(readInitialLang);

  const setLang = (next: Lang) => {
    setLangState(next);
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // 忽略存储写入异常
    }
  };

  useEffect(() => {
    document.documentElement.lang = lang;
    document.title = lang === 'en-US' ? 'LIS-IQC — Clinical Lab IQC System' : '检验科室内质控系统 (LIS-IQC)';
  }, [lang]);

  const t = (zhKey: string) => (lang === 'en-US' ? EN_DICT[zhKey] ?? zhKey : zhKey);

  return <I18nContext.Provider value={{ lang, setLang, t }}>{children}</I18nContext.Provider>;
};

export const useI18n = () => useContext(I18nContext);
