/** 自动生成文件：由 scripts/gen-api.mjs 从 OpenAPI 3.1 规范生成，请勿手改。 */
export interface components {
  schemas: {
    AutoDiagnosis: {
      draft_action: string;
      draft_cause: string;
      error_type: string;
      error_type_label: string;
      possible_causes: string[] | null;
      scope_hint: string;
      suggested_actions: string[] | null;
    };
    BatchInsertInput: {
      $schema?: string;
      batch_no?: number;
      entries: components['schemas']['BatchRecordEntry'][] | null;
      measured_at: string;
      operator_name?: string;
      reagent_lot_no?: string;
      run_type?: string;
    };
    BatchRecordEntry: {
      note?: string;
      numeric_value?: number;
      qc_lot_id: number;
      raw_value: string;
      reagent_lot_no?: string;
      test_item_id: number;
    };
    CrossCompareInstrumentSeries: {
      instrument_id: number;
      instrument_name: string;
      lot_stats: components['schemas']['LotStats'][] | null;
      records: components['schemas']['QCRecord'][] | null;
      test_item_id: number;
      test_item_name: string;
    };
    CrossCompareResponseBody: {
      $schema?: string;
      available_codes: string[] | null;
      code: string;
      instruments: components['schemas']['CrossCompareInstrumentSeries'][] | null;
    };
    DraftSnapshotInputBody: {
      $schema?: string;
      instrument_id: number;
      month: string;
    };
    ErrorDetail: {
      location?: string;
      message?: string;
      value?: unknown;
    };
    ErrorModel: {
      $schema?: string;
      detail?: string;
      errors?: components['schemas']['ErrorDetail'][] | null;
      instance?: string;
      status?: number;
      title?: string;
      type?: string;
    };
    EWMAPoint: {
      alert: boolean;
      batch_no: number;
      ewma: number;
      lcl: number;
      measured_at: string;
      record_id: number;
      ucl: number;
    };
    Finding: {
      category: string;
      evidence_record_ids?: number[] | null;
      id: string;
      instrument_id?: number;
      instrument_name?: string;
      level_name?: string;
      metrics?: Record<string, unknown>;
      severity: string;
      suggestion: string;
      summary: string;
      test_item_code?: string;
      test_item_id?: number;
      test_item_name?: string;
      title: string;
    };
    FindingsResponseBody: {
      $schema?: string;
      end_date: string;
      findings: components['schemas']['Finding'][] | null;
      start_date: string;
      suggestions: string[] | null;
      top_findings: components['schemas']['Finding'][] | null;
    };
    GrubbsResult: {
      $schema?: string;
      clean_count: number;
      cv_percent: number;
      mean: number;
      outlier_indices: number[] | null;
      outlier_values: number[] | null;
      sd: number;
      total_count: number;
    };
    HandleOOCInput: {
      $schema?: string;
      cause_category: string;
      cause_detail: string;
      corrective_action: string;
      excluded_from_stats: boolean;
      handler_name: string;
      patient_impact_action: string;
      patient_impact_scope: string;
      retest_record_id?: number;
    };
    HospitalSettings: {
      department_name: string;
      hospital_name: string;
    };
    Instrument: {
      active: boolean;
      id: number;
      model: string;
      name: string;
      section_id: number;
      section_name?: string;
      serial_no: string;
    };
    ItemEWMAResponseBody: {
      $schema?: string;
      levels: components['schemas']['LevelEWMA'][] | null;
      test_item_id: number;
    };
    LevelEWMA: {
      level_name: string;
      lot_no: string;
      points: components['schemas']['EWMAPoint'][] | null;
      qc_lot_id: number;
    };
    LockSnapshotInputBody: {
      $schema?: string;
      reviewer_name: string;
      reviewer_pin?: string;
    };
    LongTermMULevel: {
      combined_u: number;
      coverage_factor: number;
      expanded_u: number;
      level_name: string;
      lot_no: string;
      months_covered: number;
      qc_lot_id: number;
      u_bias_percent: number;
      u_cal_percent: number;
      u_rw_percent: number;
      valid_count: number;
    };
    LongTermMUResponseBody: {
      $schema?: string;
      levels: components['schemas']['LongTermMULevel'][] | null;
      monthly_trends: components['schemas']['MonthlyTrendPoint'][] | null;
      months_window: number;
      test_item_id: number;
    };
    LotCompareResult: {
      $schema?: string;
      conclusion: string;
      diff_mean: number;
      diff_percent: number;
      f_p_value: number;
      f_statistic: number;
      mean_aligned: boolean;
      new_count: number;
      new_mean: number;
      new_sd: number;
      old_count: number;
      old_mean: number;
      old_sd: number;
      t_p_value: number;
      t_statistic: number;
      var_aligned: boolean;
    };
    LotMURow: {
      bias_percent: number;
      cv_percent: number;
      expanded_u: number;
      level_name: string;
      test_item_code: string;
      test_item_name: string;
    };
    LotStats: {
      allowed_cv: number;
      bias_percent: number | null;
      cv_pass: boolean | null;
      cv_percent: number | null;
      data_type: string;
      excluded_count: number;
      expected_value: string;
      in_control_count: number;
      in_control_rate: number;
      level_name: string;
      lot_no: string;
      mean: number | null;
      out_of_control_count: number;
      qc_lot_id: number;
      sd: number | null;
      sigma: number | null;
      target_mean: number;
      target_sd: number;
      tea_percent: number;
      test_item_code: string;
      test_item_id: number;
      test_item_name: string;
      total_count: number;
      unit: string;
      valid_count: number;
      warning_count: number;
    };
    LotTargetHistory: {
      changed_at: string;
      changed_by: string;
      id: number;
      new_mean: number;
      new_sd: number;
      old_mean: number;
      old_sd: number;
      qc_lot_id: number;
      source_desc: string;
    };
    MonthlyTrendPoint: {
      bias_percent: number | null;
      cv_percent: number | null;
      level_name: string;
      month: string;
      sigma: number | null;
      valid_count: number;
    };
    OkResponseBody: {
      $schema?: string;
      ok: boolean;
    };
    OutOfControlEvent: {
      auto_diagnosis: components['schemas']['AutoDiagnosis'];
      cause_category: string;
      cause_detail: string;
      corrective_action: string;
      error_type: string;
      excluded_from_stats: boolean;
      handler_name: string;
      id: number;
      instrument_name?: string;
      level_name?: string;
      lot_no?: string;
      measured_at?: string;
      patient_impact_action: string;
      patient_impact_scope: string;
      qc_record_id: number;
      raw_value?: string;
      retest_record_id: number | null;
      reviewed_at: string;
      reviewer_name: string;
      status: string;
      test_item_code?: string;
      test_item_id?: number;
      test_item_name?: string;
      updated_at: string;
      violated_rules?: string[] | null;
      z_score?: number;
    };
    ParallelCompareInputBody: {
      $schema?: string;
      new_lot_id?: number;
      new_values?: number[] | null;
      old_lot_id?: number;
      old_values?: number[] | null;
    };
    PowerCurveResult: {
      pfr: number;
      points: components['schemas']['PowerPoint'][] | null;
      trials: number;
    };
    PowerPoint: {
      delta_se: number;
      ped: number;
    };
    QCEvent: {
      $schema?: string;
      event_date: string;
      event_type: string;
      id: number;
      instrument_id: number;
      note: string;
      operator_name: string;
      test_item_id: number | null;
    };
    QCLot: {
      active: boolean;
      expected_value: string;
      expiry_date: string;
      id: number;
      is_provisional: boolean;
      is_third_party: boolean;
      level_name: string;
      level_order: number;
      lot_no: string;
      manufacturer: string;
      open_stability_days: number;
      opened_at: string;
      start_date: string;
      target_mean: number;
      target_sd: number;
      test_item_id: number;
    };
    QCRecord: {
      $schema?: string;
      batch_no: number;
      created_at: string;
      evidence?: number[] | null;
      excluded_from_stats: boolean;
      id: number;
      level_name?: string;
      lot_no?: string;
      measured_at: string;
      note: string;
      numeric_value: number | null;
      operator_name: string;
      qc_lot_id: number;
      raw_value: string;
      reagent_lot_no: string;
      run_type: string;
      status: string;
      test_item_id: number;
      violated_rules: string[] | null;
      z_score: number | null;
    };
    ReportSnapshot: {
      $schema?: string;
      id: number;
      instrument_id: number;
      instrument_name: string;
      locked_at: string;
      locked_by: string;
      month: string;
      payload: components['schemas']['ReportSnapshotPayload'];
      status: string;
      updated_at: string;
    };
    ReportSnapshotPayload: {
      findings: components['schemas']['Finding'][] | null;
      mu_list: components['schemas']['LotMURow'][] | null;
      suggestions: string[] | null;
      summary: string;
    };
    RiskDesignInputBody: {
      $schema?: string;
      daily_patient_count: number;
      sigma_override?: number;
      target_max_enuf: number;
    };
    RiskDesignResult: {
      $schema?: string;
      critical_se: number;
      daily_patient_count: number;
      daily_qc_frequency: number;
      ped_at_critical_se: number;
      pfr: number;
      power_curve: components['schemas']['PowerCurveResult'];
      recommended_run_size: number;
      sigma: number;
      sigma_recommendation: components['schemas']['SigmaRecommendation'];
      strategy_summary: string;
      target_max_enuf: number;
    };
    RuleConfig: {
      "1-2s": components['schemas']['RuleSetting'];
      "1-3s": components['schemas']['RuleSetting'];
      "10x": components['schemas']['RuleSetting'];
      "12x": components['schemas']['RuleSetting'];
      "2-2s": components['schemas']['RuleSetting'];
      "2of3-2s": components['schemas']['RuleSetting'];
      "3-1s": components['schemas']['RuleSetting'];
      "4-1s": components['schemas']['RuleSetting'];
      "7T": components['schemas']['RuleSetting'];
      "8x": components['schemas']['RuleSetting'];
      "R-4s": components['schemas']['RuleSetting'];
    };
    RuleSetting: {
      enabled: boolean;
      level: string;
    };
    SigmaRecommendation: {
      control_count_n: number;
      grade: string;
      recommended_rules: string[] | null;
      rule_config: components['schemas']['RuleConfig'];
      runs_r: number;
      sigma: number;
      summary: string;
    };
    SingleOOCReportResponseBody: {
      $schema?: string;
      event: components['schemas']['OutOfControlEvent'];
      hospital: components['schemas']['HospitalSettings'];
      lots: components['schemas']['QCLot'][] | null;
      recent_records: components['schemas']['QCRecord'][] | null;
      record: components['schemas']['QCRecord'];
    };
    TestItem: {
      active: boolean;
      allowed_cv: number;
      code: string;
      data_type: string;
      id: number;
      include_cross_level: boolean;
      instrument_id: number;
      name: string;
      qual_options: string[] | null;
      rules: components['schemas']['RuleConfig'];
      semi_levels: string[] | null;
      semi_tolerance: number;
      tea_percent: number;
      unit: string;
    };
    V2ApplyTargetInputBody: {
      $schema?: string;
      changed_by: string;
      source_desc: string;
      target_mean: number;
      target_sd: number;
    };
    V2CreateEventInputBody: {
      $schema?: string;
      event_date: string;
      event_type: string;
      instrument_id: number;
      note: string;
      operator_name: string;
      test_item_id?: number;
    };
    V2EventsOutputBody: {
      $schema?: string;
      events: components['schemas']['QCEvent'][] | null;
    };
    V2InstrumentsOutputBody: {
      $schema?: string;
      instruments: components['schemas']['Instrument'][] | null;
    };
    V2ItemsOutputBody: {
      $schema?: string;
      items: components['schemas']['TestItem'][] | null;
    };
    V2LotsOutputBody: {
      $schema?: string;
      lots: components['schemas']['QCLot'][] | null;
    };
    V2MonthlyReportOutputBody: {
      $schema?: string;
      instrument_name: string;
      month: string;
      narrative: string;
      stats: components['schemas']['LotStats'][] | null;
    };
    V2OOCListOutputBody: {
      $schema?: string;
      events: components['schemas']['OutOfControlEvent'][] | null;
    };
    V2RecordsOutputBody: {
      $schema?: string;
      records: components['schemas']['QCRecord'][] | null;
    };
    V2RetestOOCInputBody: {
      $schema?: string;
      note: string;
      operator_name: string;
      raw_value: string;
    };
    V2ReviewOOCInputBody: {
      $schema?: string;
      reviewer_name: string;
    };
    V2TargetHistoryOutputBody: {
      $schema?: string;
      history: components['schemas']['LotTargetHistory'][] | null;
    };
  };
}
