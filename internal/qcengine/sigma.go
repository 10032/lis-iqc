package qcengine

import "lis-iqc/internal/model"

// SigmaRecommendation 官方 Westgard Sigma Rules 推荐方案。
type SigmaRecommendation struct {
	Sigma            float64          `json:"sigma"`
	Grade            string           `json:"grade"`
	RecommendedRules []string         `json:"recommended_rules"`
	ControlCountN    int              `json:"control_count_n"`
	RunsR            int              `json:"runs_r"`
	Summary          string           `json:"summary"`
	RuleConfig       model.RuleConfig `json:"rule_config"`
}

// RecommendBySigma 按 Westgard 官方 4 档 Sigma Rules 生成最优规则与质控频次建议。
func RecommendBySigma(sigma float64) SigmaRecommendation {
	cfg := model.RuleConfig{
		R1_2s:    model.RuleSetting{Enabled: false, Level: model.StatusWarning},
		R1_3s:    model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R2_2s:    model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		RR_4s:    model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		R2of3_2s: model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		R3_1s:    model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		R4_1s:    model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		R7T:      model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		R8x:      model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		R10x:     model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
		R12x:     model.RuleSetting{Enabled: false, Level: model.StatusOutOfControl},
	}

	switch {
	case sigma >= 6.0:
		return SigmaRecommendation{
			Sigma:            sigma,
			Grade:            "世界级 (≥6σ)",
			RecommendedRules: []string{"1-3s"},
			ControlCountN:    2,
			RunsR:            1,
			Summary:          "性能优异，仅需启用 1-3s 单规则（N=2, R=1），假失控率极低。",
			RuleConfig:       cfg,
		}
	case sigma >= 5.0:
		cfg.R2_2s.Enabled = true
		cfg.RR_4s.Enabled = true
		return SigmaRecommendation{
			Sigma:            sigma,
			Grade:            "优秀 (5σ–6σ)",
			RecommendedRules: []string{"1-3s", "2-2s", "R-4s"},
			ControlCountN:    2,
			RunsR:            1,
			Summary:          "推荐 1-3s / 2-2s / R-4s 组合（N=2, R=1），兼顾检出能力与低假报警。",
			RuleConfig:       cfg,
		}
	case sigma >= 4.0:
		cfg.R2_2s.Enabled = true
		cfg.RR_4s.Enabled = true
		cfg.R4_1s.Enabled = true
		return SigmaRecommendation{
			Sigma:            sigma,
			Grade:            "良好 (4σ–5σ)",
			RecommendedRules: []string{"1-3s", "2-2s", "R-4s", "4-1s"},
			ControlCountN:    4,
			RunsR:            1,
			Summary:          "推荐 1-3s / 2-2s / R-4s / 4-1s（N=4, R=1 或 N=2, R=2），加强系统误差监控。",
			RuleConfig:       cfg,
		}
	default:
		cfg.R2_2s.Enabled = true
		cfg.RR_4s.Enabled = true
		cfg.R4_1s.Enabled = true
		cfg.R8x.Enabled = true
		return SigmaRecommendation{
			Sigma:            sigma,
			Grade:            "需改进 (<4σ)",
			RecommendedRules: []string{"1-3s", "2-2s", "R-4s", "4-1s", "8x"},
			ControlCountN:    4,
			RunsR:            2,
			Summary:          "方法学西格玛偏低，建议启用全多规则（N=4, R=2 或 N=2, R=4）并优先排查精密度或更换试剂/校准体系。",
			RuleConfig:       cfg,
		}
	}
}
