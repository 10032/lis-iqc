import { describe, expect, it } from 'vitest';
import { format } from 'date-fns';
import { calcSummary } from '../components/LJChart';
import type { QCLot, QCRecord, TestItem } from '../api/client';

describe('LIS-IQC 前端核心统计与工具测试', () => {
  it('calcSummary 应剔除 excluded_from_stats 记录并精确计算 Mean / SD / CV% / Sigma', () => {
    const item = {
      id: 1,
      instrument_id: 1,
      code: 'GLU',
      name: '葡萄糖',
      unit: 'mmol/L',
      data_type: 'quantitative',
      allowed_cv: 5,
      tea_percent: 10,
      qual_options: [],
      semi_levels: [],
      semi_tolerance: 0,
      include_cross_level: true,
      active: true,
      rules: {} as TestItem['rules'],
    } satisfies TestItem;

    const lot = {
      id: 1,
      test_item_id: 1,
      level_name: '水平1',
      level_order: 1,
      lot_no: 'L001',
      target_mean: 5.0,
      target_sd: 0.2,
      expected_value: '',
      start_date: '2026-12-01',
      expiry_date: '2027-12-01',
      is_provisional: false,
      active: true,
    } satisfies QCLot;

    const makeRec = (id: number, val: number, status: QCRecord['status'], excluded = false): QCRecord => ({
      id,
      test_item_id: 1,
      qc_lot_id: 1,
      measured_at: '2026-12-01',
      batch_no: 1,
      run_type: 'routine',
      raw_value: String(val),
      numeric_value: val,
      z_score: 0,
      status,
      violated_rules: [],
      excluded_from_stats: excluded,
      operator_name: '张检验',
      note: '',
      created_at: '',
    });

    const records: QCRecord[] = [
      makeRec(1, 5.0, 'in_control'),
      makeRec(2, 5.2, 'in_control'),
      makeRec(3, 4.8, 'in_control'),
      makeRec(4, 9.9, 'out_of_control', true), // 已剔除，绝不能拉偏均值和 CV%
    ];

    const summary = calcSummary(records, lot, item);
    expect(summary.validCount).toBe(3);
    expect(summary.mean).toBeCloseTo(5.0, 5);
    expect(summary.sd).toBeCloseTo(0.2, 5);
    expect(summary.cv).toBeCloseTo(4.0, 5);
    expect(summary.bias).toBeCloseTo(0.0, 5);
    expect(summary.sigma).toBeCloseTo(2.5, 5);
    expect(summary.cvPass).toBe(true);
    expect(summary.inControlRate).toBe(100);
  });

  it('本地日期格式化应保持 YYYY-MM-DD 格式不偏移', () => {
    const d = new Date(2026, 11, 14, 0, 30, 0); // 本地凌晨 00:30（东八区对应 UTC 前一天）
    expect(format(d, 'yyyy-MM-dd')).toBe('2026-12-14');
  });
});
