import type { components } from './v2';

type V2Schemas = components['schemas'];

export type OperatorRole = 'inspector' | 'reviewer';
export type DataType = 'quantitative' | 'qualitative' | 'semi_quantitative' | 'sco_cutoff' | 'pcr_ct';

export function isNumericDataType(dt?: DataType | string): boolean {
  return dt === 'quantitative' || dt === 'sco_cutoff' || dt === 'pcr_ct';
}

export function dataTypeLabel(dt?: DataType | string): string {
  switch (dt) {
    case 'qualitative':
      return '纯定性';
    case 'semi_quantitative':
      return '半定量/滴度';
    case 'sco_cutoff':
      return 'S/CO比值';
    case 'pcr_ct':
      return 'PCR Ct值';
    default:
      return '定量';
  }
}
export type QCStatus = 'in_control' | 'warning' | 'out_of_control';
export type EventStatus = 'pending' | 'handled' | 'reviewed';

export interface RuleSetting {
  enabled: boolean;
  level: 'warning' | 'out_of_control';
}

export interface RuleConfig {
  '1-2s': RuleSetting;
  '1-3s': RuleSetting;
  '2-2s': RuleSetting;
  'R-4s': RuleSetting;
  '2of3-2s': RuleSetting;
  '3-1s': RuleSetting;
  '4-1s': RuleSetting;
  '7T': RuleSetting;
  '8x': RuleSetting;
  '10x': RuleSetting;
  '12x': RuleSetting;
}

export interface Operator {
  id: number;
  name: string;
  role: OperatorRole;
  has_pin: boolean;
  has_signature?: boolean;
  pin?: string;
  active: boolean;
  created_at: string;
}

export interface Section {
  id: number;
  name: string;
  sort_order: number;
}

export interface Instrument {
  id: number;
  section_id: number;
  section_name?: string;
  name: string;
  model: string;
  serial_no: string;
  active: boolean;
}

export interface TestItem {
  id: number;
  instrument_id: number;
  code: string;
  name: string;
  unit: string;
  data_type: DataType;
  allowed_cv: number;
  tea_percent: number;
  qual_options: string[];
  semi_levels: string[];
  semi_tolerance: number;
  cutoff_value?: number;
  rules: RuleConfig;
  include_cross_level: boolean;
  active: boolean;
}

export interface QCLot {
  id: number;
  test_item_id: number;
  level_name: string;
  level_order: number;
  lot_no: string;
  target_mean: number;
  target_sd: number;
  expected_value: string;
  start_date: string;
  expiry_date: string;
  opened_at?: string;
  open_stability_days?: number;
  is_provisional: boolean;
  is_third_party?: boolean;
  manufacturer?: string;
  active: boolean;
}

export interface LotTargetHistory {
  id: number;
  qc_lot_id: number;
  old_mean: number;
  old_sd: number;
  new_mean: number;
  new_sd: number;
  source_desc: string;
  changed_by: string;
  changed_at: string;
}

export interface QCRecord {
  id: number;
  test_item_id: number;
  qc_lot_id: number;
  measured_at: string;
  batch_no: number;
  run_type: 'routine' | 'retest';
  raw_value: string;
  numeric_value: number | null;
  z_score: number | null;
  status: QCStatus;
  violated_rules: string[];
  excluded_from_stats: boolean;
  evidence?: number[];
  operator_name: string;
  reagent_lot_no?: string;
  note: string;
  created_at: string;
  level_name?: string;
  lot_no?: string;
}

export interface AutoDiagnosis {
  error_type: string;
  error_type_label: string;
  scope_hint: string;
  possible_causes: string[];
  suggested_actions: string[];
  draft_cause: string;
  draft_action: string;
}

export interface OutOfControlEvent {
  id: number;
  qc_record_id: number;
  error_type: string;
  auto_diagnosis: AutoDiagnosis;
  cause_category: string;
  cause_detail: string;
  corrective_action: string;
  patient_impact_scope?: string;
  patient_impact_action?: string;
  retest_record_id: number | null;
  excluded_from_stats: boolean;
  handler_name: string;
  reviewer_name: string;
  status: EventStatus;
  reviewed_at: string;
  updated_at: string;
  instrument_name?: string;
  test_item_id?: number;
  test_item_code?: string;
  test_item_name?: string;
  level_name?: string;
  lot_no?: string;
  measured_at?: string;
  raw_value?: string;
  z_score?: number | null;
  violated_rules?: string[];
}

export interface QCEvent {
  id: number;
  instrument_id: number;
  test_item_id: number | null;
  event_date: string;
  event_type: string;
  note: string;
  operator_name: string;
}

export interface ExpiryAlert {
  qc_lot_id: number;
  instrument_name: string;
  test_item_name: string;
  level_name: string;
  lot_no: string;
  expiry_date: string;
  days_left: number;
  alert_level: 'expired' | 'expiring';
  alert_reason?: string;
}

export interface InstrumentProgress {
  instrument_id: number;
  section_name: string;
  instrument_name: string;
  total_lots: number;
  done_lots: number;
  ooc_count: number;
}

export interface ProvisionalReadyAlert {
  qc_lot_id: number;
  instrument_name: string;
  test_item_name: string;
  level_name: string;
  lot_no: string;
  current_mean: number;
  current_sd: number;
  count: number;
  cumulative_mean: number;
  cumulative_sd: number;
  cumulative_cv: number;
}

export interface HospitalSettings {
  hospital_name: string;
  department_name: string;
}

export interface DashboardData {
  instrument_count: number;
  item_count: number;
  today_count: number;
  today_ooc_count: number;
  pending_ooc_count: number;
  expiry_alerts: ExpiryAlert[];
  instrument_progress: InstrumentProgress[];
  provisional_ready: ProvisionalReadyAlert[];
}

export interface WorkbenchRow {
  test_item_id: number;
  code: string;
  name: string;
  unit: string;
  data_type: DataType;
  qual_options: string[];
  semi_levels: string[];
  qc_lot_id: number;
  level_name: string;
  lot_no: string;
  target_mean: number;
  target_sd: number;
  expected_value: string;
  today_records: QCRecord[];
}

export interface LotStats {
  test_item_id: number;
  test_item_code: string;
  test_item_name: string;
  unit: string;
  data_type: DataType;
  qc_lot_id: number;
  level_name: string;
  lot_no: string;
  target_mean: number;
  target_sd: number;
  expected_value: string;
  allowed_cv: number;
  tea_percent: number;
  total_count: number;
  excluded_count: number;
  valid_count: number;
  in_control_count: number;
  warning_count: number;
  out_of_control_count: number;
  in_control_rate: number;
  mean: number | null;
  sd: number | null;
  cv_percent: number | null;
  bias_percent: number | null;
  sigma: number | null;
  cv_pass: boolean | null;
}

export interface MonthlyReport {
  month: string;
  instrument_id: number;
  instrument_name: string;
  section_name: string;
  stats: LotStats[];
  narrative: string;
  events: OutOfControlEvent[];
  item_charts: {
    item: TestItem;
    lots: QCLot[];
    records: QCRecord[];
  }[];
}

export interface ImportTemplate {
  id: number;
  name: string;
  instrument_id: number;
  mapping: Record<string, string>;
  created_at: string;
}

export interface PreviewRow {
  row_num: number;
  measured_at: string;
  batch_no: number;
  run_type: string;
  item_code: string;
  level_name: string;
  lot_no: string;
  raw_value: string;
  numeric_value: number | null;
  operator_name: string;
  note: string;
  test_item_id: number;
  qc_lot_id: number;
  duplicate: boolean;
  valid: boolean;
  error_msg?: string;
}

export interface TEaPreset {
  code: string;
  name: string;
  allowed_cv: number;
  tea_percent: number;
}

export interface SimulatorRequest {
  instrument_id: number;
  test_item_id: number;
  start_date: string;
  end_date: string;
  skip_weekends: boolean;
  batches_per_day: number;
  mode: 'stable' | 'drift' | 'ooc';
  ooc_count: number;
  ooc_type: 'random' | 'systematic';
  auto_retest: boolean;
  skip_existing: boolean;
  operator_name: string;
  note: string;
  seed?: number;
  sd_scale: number;
  bias_sd: number;
  drift_total_sd: number;
  drift_start_ratio: number;
  precision_decimals: number;
  correlated_levels: boolean;
  exclude_ooc_from_stats: boolean;
}

export interface GeneratedRecord extends QCRecord {
  test_item_code: string;
  test_item_name: string;
  injected_ooc?: boolean;
}

export interface PreviewChartBundle {
  item: TestItem;
  lots: QCLot[];
  records: GeneratedRecord[];
}

export interface PeriodReportRow extends LotStats {
  section_name: string;
  instrument_name: string;
}

export interface LotPreviewSummary {
  test_item_id: number;
  test_item_code: string;
  test_item_name: string;
  data_type: string;
  qc_lot_id: number;
  level_name: string;
  lot_no: string;
  count: number;
  retest_count: number;
  injected_ooc: number;
  mean: number | null;
  sd: number | null;
  cv_percent: number | null;
}

export interface PanelPreset {
  id: string;
  name: string;
  items: {
    code: string;
    name: string;
    unit: string;
    data_type: DataType;
    allowed_cv: number;
    tea_percent: number;
  }[];
}

export interface LotBatchDetail {
  id: number;
  test_item_id: number;
  level_name: string;
  level_order: number;
  lot_no: string;
  target_mean: number;
  target_sd: number;
  expected_value: string;
  instrument_name: string;
  test_item_code: string;
  test_item_name: string;
  data_type: DataType;
}

export interface AutoBackupFile {
  name: string;
  size: number;
  mod_time: string;
}

export interface APIKeyItem {
  id: number;
  name: string;
  key_prefix: string;
  scope: 'read' | 'write' | 'admin';
  active: boolean;
  last_used_at: string;
  created_at: string;
}

export interface QCCalendarResponse {
  month: string;
  days_in_month: number;
  rows: {
    test_item_id: number;
    instrument_id: number;
    instrument_name: string;
    section_name: string;
    code: string;
    name: string;
    days: {
      day: number;
      date: string;
      status: 'in_control' | 'warning' | 'out_of_control' | 'missing';
      count: number;
    }[];
  }[];
}

export interface AttachmentMeta {
  id: number;
  entity_type: 'ooc' | 'event';
  entity_id: number;
  filename: string;
  content_type: string;
  size_bytes: number;
  created_at: string;
}

export type PrintSectionKey = 'stats' | 'mu' | 'sigma' | 'narrative' | 'charts' | 'ooc' | 'signature';

export interface PrintOptions {
  orientation: 'portrait' | 'landscape';
  density: 'standard' | 'compact';
  section_order?: PrintSectionKey[];
  show_stats: boolean;
  show_mu: boolean;
  show_sigma: boolean;
  show_narrative: boolean;
  show_charts: boolean;
  show_ooc: boolean;
  show_signature: boolean;
}

export interface AuthStatusResponse {
  require_login: boolean;
  logged_in: boolean;
  operator?: Operator;
  operators: Operator[];
}

export interface AutoBackupConfig {
  enabled: boolean;
  dir: string;
  keep: number;
}

export interface SimulatorPreviewResult {
  total_count: number;
  skipped_existing_count: number;
  existing_record_count?: number;
  skipped_no_lot_items?: string[];
  lot_summaries: LotPreviewSummary[];
  records: GeneratedRecord[];
  chart_bundles?: PreviewChartBundle[];
}

let settingsToken = typeof window !== 'undefined' ? window.sessionStorage.getItem('lis_settings_token') || '' : '';
let advancedToken = typeof window !== 'undefined' ? window.sessionStorage.getItem('lis_advanced_token') || '' : '';

function setSettingsAuthToken(tok: string) {
  settingsToken = tok;
  if (typeof window !== 'undefined') {
    if (tok) window.sessionStorage.setItem('lis_settings_token', tok);
    else window.sessionStorage.removeItem('lis_settings_token');
  }
}

export function setAdvancedAuthToken(tok: string) {
  advancedToken = tok;
  if (typeof window !== 'undefined') {
    if (tok) window.sessionStorage.setItem('lis_advanced_token', tok);
    else window.sessionStorage.removeItem('lis_advanced_token');
  }
}

export function hasAdvancedAuthToken(): boolean {
  return advancedToken !== '';
}

function withQuery(path: string, params?: Record<string, string | number | undefined | null>): string {
  if (!params) return path;
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') {
      qs.set(k, String(v));
    }
  }
  const s = qs.toString();
  return s ? `${path}?${s}` : path;
}

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {};
  if (!(options?.body instanceof FormData)) {
    headers['Content-Type'] = 'application/json';
  }
  if (settingsToken) {
    headers['X-Settings-Token'] = settingsToken;
  }
  if (advancedToken) {
    headers['X-Advanced-Token'] = advancedToken;
  }
  const mergedHeaders = options?.headers ? { ...headers, ...(options.headers as Record<string, string>) } : headers;
  const res = await fetch(url, {
    ...options,
    headers: mergedHeaders,
  });
  if (!res.ok) {
    if (res.status === 401 && url !== '/api/v1/settings/verify' && url !== '/api/v1/settings/advanced-verify') {
      let errMsg = '';
      try {
        const cloned = await res.clone().json();
        errMsg = cloned?.error || '';
      } catch {
        // ignore
      }
      if (errMsg.includes('高级参数设置')) {
        setAdvancedAuthToken('');
      } else {
        setSettingsAuthToken('');
        setAdvancedAuthToken('');
      }
    }
    let msg = `请求失败 (${res.status})`;
    try {
      const err = await res.json();
      if (err?.error) msg = err.error;
    } catch {
      // ignore
    }
    throw new Error(msg);
  }
  return res.json();
}

const post = <T>(url: string, body?: unknown) =>
  request<T>(url, body === undefined ? { method: 'POST' } : { method: 'POST', body: JSON.stringify(body) });
const put = <T>(url: string, body: unknown) =>
  request<T>(url, { method: 'PUT', body: JSON.stringify(body) });
const del = <T>(url: string) => request<T>(url, { method: 'DELETE' });

export const api = {
  dashboard: () => request<DashboardData>('/api/v1/dashboard'),
  initFramework: () => post<{ ok: boolean }>('/api/v1/framework/init'),
  simulatorPreview: (payload: SimulatorRequest) => post<SimulatorPreviewResult>('/api/v1/simulator/preview', payload),
  simulatorCommit: (records: unknown[], auto_resolve_ooc = false) =>
    post<{ inserted: number }>('/api/v1/simulator/commit', { records, auto_resolve_ooc }),
  clearDemo: () => post<{ ok: boolean }>('/api/v1/demo/clear'),

  listOperators: () => request<Operator[]>('/api/v1/operators'),
  createOperator: (data: Partial<Operator>) => post<Operator>('/api/v1/operators', data),
  updateOperator: (id: number, data: Partial<Operator> & { clear_pin?: boolean }) =>
    put<{ ok: boolean }>(`/api/v1/operators/${id}`, data),
  deleteOperator: (id: number) => del<{ ok: boolean }>(`/api/v1/operators/${id}`),
  verifyPin: (id: number, pin: string) => post<{ ok: boolean }>('/api/v1/operators/verify-pin', { id, pin }),

  listSections: () => request<Section[]>('/api/v1/sections'),
  createSection: (data: Partial<Section>) => post<Section>('/api/v1/sections', data),
  deleteSection: (id: number) => del<{ ok: boolean }>(`/api/v1/sections/${id}`),

  listInstruments: () => request<Instrument[]>('/api/v1/instruments'),
  createInstrument: (data: Partial<Instrument>) => post<Instrument>('/api/v1/instruments', data),
  updateInstrument: (id: number, data: Partial<Instrument>) => put<{ ok: boolean }>(`/api/v1/instruments/${id}`, data),
  deleteInstrument: (id: number) => del<{ ok: boolean }>(`/api/v1/instruments/${id}`),

  listItems: (instrumentId?: number) => request<TestItem[]>(withQuery('/api/v1/items', { instrument_id: instrumentId })),
  createItem: (data: Partial<TestItem>) => post<TestItem>('/api/v1/items', data),
  updateItem: (id: number, data: Partial<TestItem>) => put<{ ok: boolean }>(`/api/v1/items/${id}`, data),
  deleteItem: (id: number) => del<{ ok: boolean }>(`/api/v1/items/${id}`),
  listTEaPresets: () => request<TEaPreset[]>('/api/v1/presets/tea'),

  listLots: (itemId?: number) => request<QCLot[]>(withQuery('/api/v1/lots', { test_item_id: itemId })),
  createLot: (data: Partial<QCLot>) => post<QCLot>('/api/v1/lots', data),
  updateLot: (id: number, data: Partial<QCLot>) => put<{ ok: boolean }>(`/api/v1/lots/${id}`, data),
  deleteLot: (id: number) => del<{ ok: boolean }>(`/api/v1/lots/${id}`),
  cumulativeTarget: (lotId: number) =>
    request<{ count: number; mean: number; sd: number; cv_percent: number }>(`/api/v1/lots/${lotId}/cumulative-target`),
  lotTargetHistory: (lotId: number) => request<LotTargetHistory[]>(`/api/v1/lots/${lotId}/target-history`),
  applyTarget: (lotId: number, target_mean: number, target_sd: number, source_desc?: string, changed_by?: string) =>
    post<{ ok: boolean }>(`/api/v1/lots/${lotId}/apply-target`, { target_mean, target_sd, source_desc, changed_by }),

  getWorkbench: (instrumentId: number, measuredAt: string) =>
    request<WorkbenchRow[]>(withQuery('/api/v1/workbench', { instrument_id: instrumentId, measured_at: measuredAt })),
  batchRecords: (payload: unknown) => post<QCRecord[]>('/api/v1/records/batch', payload),
  listRecords: (params: Record<string, string>) => request<QCRecord[]>(withQuery('/api/v1/records', params)),
  updateRecord: (id: number, payload: unknown) => put<{ ok: boolean }>(`/api/v1/records/${id}`, payload),
  deleteRecord: (id: number) => del<{ ok: boolean }>(`/api/v1/records/${id}`),

  listOOCEvents: (status?: string, month?: string) =>
    request<OutOfControlEvent[]>(withQuery('/api/v1/ooc-events', { status, month })),
  updateOOCEvent: (id: number, payload: unknown) => put<{ ok: boolean }>(`/api/v1/ooc-events/${id}`, payload),
  reviewOOCEvent: (id: number, reviewer_name: string, reviewer_pin?: string) =>
    post<{ ok: boolean }>(`/api/v1/ooc-events/${id}/review`, { reviewer_name, reviewer_pin }),

  listQCEvents: (instrumentId?: number, testItemId?: number) =>
    request<QCEvent[]>(withQuery('/api/v1/events', { instrument_id: instrumentId, test_item_id: testItemId })),
  createQCEvent: (payload: Partial<QCEvent>) => post<QCEvent>('/api/v1/events', payload),
  deleteQCEvent: (id: number) => del<{ ok: boolean }>(`/api/v1/events/${id}`),

  monthlyReport: (instrumentId: number, month: string) =>
    request<MonthlyReport>(withQuery('/api/v1/reports/monthly', { instrument_id: instrumentId, month })),

  listImportTemplates: (instrumentId?: number) =>
    request<ImportTemplate[]>(withQuery('/api/v1/import/templates', { instrument_id: instrumentId })),
  saveImportTemplate: (payload: Partial<ImportTemplate>) => post<ImportTemplate>('/api/v1/import/templates', payload),
  deleteImportTemplate: (id: number) => del<{ ok: boolean }>(`/api/v1/import/templates/${id}`),
  importPreview: (formData: FormData) =>
    request<{ headers: string[]; mapping: Record<string, string>; rows: PreviewRow[] }>('/api/v1/import/preview', {
      method: 'POST',
      body: formData,
    }),
  importCommit: (skip_duplicates: boolean, rows: PreviewRow[]) =>
    post<{ imported: number }>('/api/v1/import/commit', { skip_duplicates, rows }),

  restoreBackup: (formData: FormData) =>
    request<{ ok: boolean }>('/api/v1/backup/restore', { method: 'POST', body: formData }),

  settingsAuthStatus: () => request<{ is_default_password: boolean }>('/api/v1/settings/auth-status'),
  verifySettingsPassword: async (password: string) => {
    const res = await post<{ ok: boolean; token?: string }>('/api/v1/settings/verify', { password });
    if (res.token) setSettingsAuthToken(res.token);
    return res;
  },
  changeSettingsPassword: (old_password: string, new_password: string) =>
    post<{ ok: boolean }>('/api/v1/settings/change-password', { old_password, new_password }),

  configImport: (formData: FormData) =>
    request<{ created_instruments: number; created_items: number; created_lots: number }>('/api/v1/config/import', {
      method: 'POST',
      body: formData,
    }),
  listPanels: () => request<PanelPreset[]>('/api/v1/presets/panels'),
  applyPanel: (instId: number, items: PanelPreset['items']) =>
    post<{ added: number }>(`/api/v1/instruments/${instId}/apply-panel`, { items }),
  cloneInstrument: (instId: number, name: string, include_lots: boolean) =>
    post<{ id: number; items_cloned: number }>(`/api/v1/instruments/${instId}/clone`, { name, include_lots }),
  applyRulesToInstrument: (instId: number, rules: RuleConfig, include_cross_level: boolean) =>
    post<{ updated: number }>(`/api/v1/instruments/${instId}/apply-rules`, { rules, include_cross_level }),
  activeLotNos: () => request<{ lot_no: string; count: number }[]>('/api/v1/lots/active-lot-nos'),
  lotsByLotNo: (lotNo: string) => request<LotBatchDetail[]>(withQuery('/api/v1/lots/by-lot-no', { lot_no: lotNo })),
  batchReplaceLot: (payload: unknown) => post<{ replaced: number }>('/api/v1/lots/batch-replace', payload),
  retestOOCEvent: (id: number, raw_value: string, operator_name: string, note?: string) =>
    post<QCRecord>(`/api/v1/ooc-events/${id}/retest`, { raw_value, operator_name, note }),
  batchReviewOOCEvents: (ids: number[], reviewer_name: string, reviewer_pin?: string) =>
    post<{ reviewed: number }>('/api/v1/ooc-events/batch-review', { ids, reviewer_name, reviewer_pin }),
  monthlyReportAll: (month: string) => request<MonthlyReport[]>(withQuery('/api/v1/reports/monthly/all', { month })),
  getAutoBackup: () => request<AutoBackupConfig>('/api/v1/settings/auto-backup'),
  listAutoBackups: () => request<AutoBackupFile[]>('/api/v1/settings/auto-backup/list'),
  saveAutoBackup: (cfg: AutoBackupConfig) => put<{ ok: boolean }>('/api/v1/settings/auto-backup', cfg),
  runAutoBackup: () => post<{ file: string }>('/api/v1/settings/auto-backup/run'),
  restoreAutoBackup: (file: string) => post<{ ok: boolean }>('/api/v1/settings/auto-backup/restore', { file }),

  getHospitalSettings: () => request<HospitalSettings>('/api/v1/settings/hospital'),
  saveHospitalSettings: (cfg: HospitalSettings) => put<{ ok: boolean }>('/api/v1/settings/hospital', cfg),
  periodReport: (instrumentId: number, startDate: string, endDate: string) =>
    request<{ start_date: string; end_date: string; rows: PeriodReportRow[] }>(
      withQuery('/api/v1/reports/period', { instrument_id: instrumentId, start_date: startDate, end_date: endDate }),
    ),

  // V2 前沿分析、EWMA、风险 QC、平行比对、Grubbs、月报快照与单次失控报告
  v2Findings: (params?: { start_date?: string; end_date?: string; instrument_id?: number; test_item_id?: number }) =>
    request<V2FindingsResponse>(withQuery('/api/v2/analysis/findings', params)),
  v2ItemEWMA: (itemId: number, startDate?: string, endDate?: string) =>
    request<{ test_item_id: number; levels: LevelEWMA[] }>(
      withQuery(`/api/v2/items/${itemId}/ewma`, { start_date: startDate, end_date: endDate }),
    ),
  v2RiskDesign: (itemId: number, payload: { daily_patient_count: number; target_max_enuf: number; sigma_override?: number }) =>
    post<RiskDesignResult>(`/api/v2/items/${itemId}/risk-design`, payload),
  v2ParallelCompare: (payload: { old_lot_id?: number; new_lot_id?: number; old_values?: number[]; new_values?: number[] }) =>
    post<LotCompareResult>('/api/v2/lots/parallel-compare', payload),
  v2GrubbsTarget: (lotId: number, alpha = 0.05) =>
    request<GrubbsResult>(withQuery(`/api/v2/lots/${lotId}/grubbs-target`, { alpha })),
  v2ListSnapshots: (instrumentId?: number, month?: string) =>
    request<ReportSnapshot[]>(withQuery('/api/v2/reports/snapshots', { instrument_id: instrumentId, month })),
  v2CreateOrRefreshDraft: (instrument_id: number, month: string) =>
    post<ReportSnapshot>('/api/v2/reports/snapshots/draft', { instrument_id, month }),
  v2LockSnapshot: (id: number, reviewer_name: string, reviewer_pin?: string) =>
    post<ReportSnapshot>(`/api/v2/reports/snapshots/${id}/lock`, { reviewer_name, reviewer_pin }),
  v2SingleOOCReport: (eventId: number) => request<SingleOOCReport>(`/api/v2/ooc-events/${eventId}/report`),
  v2CrossCompare: (params?: { code?: string; start_date?: string; end_date?: string }) =>
    request<CrossCompareResult>(withQuery('/api/v2/items/cross-compare', params)),
  v2LongTermMU: (itemId: number, months = 6, uCal = 0) =>
    request<LongTermMUResponse>(withQuery(`/api/v2/items/${itemId}/long-term-mu`, { months, u_cal: uCal })),

  listAPIKeys: () => request<APIKeyItem[]>('/api/v1/api-keys'),
  createAPIKey: (name: string, scope: 'read' | 'write' | 'admin') =>
    post<{ id: number; name: string; key_prefix: string; scope: string; raw_key: string }>('/api/v1/api-keys', { name, scope }),
  deleteAPIKey: (id: number) => del<{ ok: boolean }>(`/api/v1/api-keys/${id}`),
  getReviewerPinPolicy: () => request<{ require_reviewer_pin: boolean }>('/api/v1/settings/reviewer-pin-policy'),
  setReviewerPinPolicy: (require_reviewer_pin: boolean) =>
    put<{ require_reviewer_pin: boolean }>('/api/v1/settings/reviewer-pin-policy', { require_reviewer_pin }),
  getSimulatorPolicy: () => request<{ disable_simulator: boolean }>('/api/v1/settings/simulator-policy'),
  setSimulatorPolicy: (disable_simulator: boolean) =>
    put<{ disable_simulator: boolean }>('/api/v1/settings/simulator-policy', { disable_simulator }),
  getPrintOptions: () => request<PrintOptions>('/api/v1/settings/print-options'),
  savePrintOptions: (opts: PrintOptions) => put<PrintOptions>('/api/v1/settings/print-options', opts),
  advancedAuthStatus: () => request<{ is_default_password: boolean }>('/api/v1/settings/advanced-auth-status'),
  verifyAdvancedPassword: async (password: string) => {
    const res = await post<{ ok: boolean; token?: string }>('/api/v1/settings/advanced-verify', { password });
    if (res.token) setAdvancedAuthToken(res.token);
    return res;
  },
  changeAdvancedPassword: (old_password: string, new_password: string) =>
    post<{ ok: boolean }>('/api/v1/settings/advanced-change-password', { old_password, new_password }),
  authStatus: () => request<AuthStatusResponse>('/api/v1/auth/status'),
  authLogin: (operator_id: number, pin: string) =>
    post<{ ok: boolean; operator: Operator; token: string }>('/api/v1/auth/login', { operator_id, pin }),
  authLogout: () => post<{ ok: boolean }>('/api/v1/auth/logout'),
  setOperatorLoginPolicy: (require_login: boolean) =>
    put<{ require_login: boolean }>('/api/v1/settings/operator-login-policy', { require_login }),
  qcCalendar: (month: string, instrumentId?: number) =>
    request<QCCalendarResponse>(withQuery('/api/v1/reports/calendar', { month, instrument_id: instrumentId || undefined })),
  listAttachments: (entity_type: 'ooc' | 'event', entity_id: number) =>
    request<AttachmentMeta[]>(withQuery('/api/v1/attachments', { entity_type, entity_id })),
  uploadOperatorSignature: (id: number, formData: FormData) =>
    request<{ ok: boolean; has_signature: boolean }>(`/api/v1/operators/${id}/signature`, { method: 'PUT', body: formData }),
  deleteOperatorSignature: (id: number) =>
    del<{ ok: boolean; has_signature: boolean }>(`/api/v1/operators/${id}/signature`),
  operatorSignatureUrl: (id: number, rev?: string | number) =>
    `/api/v1/operators/${id}/signature${rev ? `?v=${rev}` : ''}`,
  uploadAttachment: (formData: FormData) =>
    request<AttachmentMeta>('/api/v1/attachments', { method: 'POST', body: formData }),
  deleteAttachment: (id: number) => del<{ ok: boolean }>(`/api/v1/attachments/${id}`),
};

export type FindingSeverity = 'P0' | 'P1' | 'P2' | 'P3';

export type Finding = Omit<V2Schemas['Finding'], 'severity'> & { severity: FindingSeverity };

export type V2FindingsResponse = Omit<V2Schemas['FindingsResponseBody'], 'findings' | 'top_findings'> & {
  findings: Finding[];
  top_findings: Finding[];
};

export type EWMAPoint = V2Schemas['EWMAPoint'];
export type LevelEWMA = Omit<V2Schemas['LevelEWMA'], 'points'> & { points: EWMAPoint[] };
export type RiskDesignResult = Omit<V2Schemas['RiskDesignResult'], 'power_curve' | 'sigma_recommendation'> & {
  power_curve: Omit<V2Schemas['RiskDesignResult']['power_curve'], 'points'> & {
    points: NonNullable<V2Schemas['RiskDesignResult']['power_curve']['points']>;
  };
  sigma_recommendation: Omit<V2Schemas['RiskDesignResult']['sigma_recommendation'], 'recommended_rules'> & {
    recommended_rules: string[];
  };
};
export type LotCompareResult = V2Schemas['LotCompareResult'];
export type GrubbsResult = V2Schemas['GrubbsResult'];
export type ReportSnapshot = Omit<V2Schemas['ReportSnapshot'], 'status' | 'payload'> & {
  status: 'draft' | 'locked';
  payload: Omit<V2Schemas['ReportSnapshotPayload'], 'findings' | 'suggestions' | 'mu_list'> & {
    findings: Finding[];
    suggestions: string[];
    mu_list: NonNullable<V2Schemas['ReportSnapshotPayload']['mu_list']>;
  };
};
export type SingleOOCReport = Omit<V2Schemas['SingleOOCReportResponseBody'], 'recent_records' | 'lots' | 'event'> & {
  event: OutOfControlEvent;
  recent_records: QCRecord[];
  lots: QCLot[];
};

export interface CrossCompareInstrumentSeries {
  instrument_id: number;
  instrument_name: string;
  test_item_id: number;
  test_item_name: string;
  lot_stats: LotStats[];
  records: QCRecord[];
}

export interface CrossCompareResult {
  code: string;
  available_codes: string[];
  instruments: CrossCompareInstrumentSeries[];
}

export interface LongTermMULevel {
  qc_lot_id: number;
  level_name: string;
  lot_no: string;
  valid_count: number;
  months_covered: number;
  u_rw_percent: number;
  u_bias_percent: number;
  u_cal_percent: number;
  combined_u: number;
  expanded_u: number;
  coverage_factor: number;
}

export interface MonthlyTrendPoint {
  month: string;
  level_name: string;
  valid_count: number;
  cv_percent: number | null;
  bias_percent: number | null;
  sigma: number | null;
}

export interface LongTermMUResponse {
  test_item_id: number;
  months_window: number;
  levels: LongTermMULevel[];
  monthly_trends: MonthlyTrendPoint[];
}
