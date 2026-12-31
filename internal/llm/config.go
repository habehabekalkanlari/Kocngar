// Package llm handles optional synthetic content. It has no routing authority.
package llm

type Config struct {
	Enabled             bool    `yaml:"enabled"`
	Provider            string  `yaml:"provider"`
	APIKeyEnv           string  `yaml:"api_key_env"`
	Model               string  `yaml:"model"`
	BaseURL             string  `yaml:"base_url"`
	DailyBudgetUSD      float64 `yaml:"daily_budget_usd"`
	CampaignBudgetUSD   float64 `yaml:"campaign_budget_usd"`
	TimeoutSeconds      int     `yaml:"timeout_seconds"`
	MaxTokensPerCall    int     `yaml:"max_tokens_per_call"`
	InputUSDPerMillion  float64 `yaml:"input_usd_per_million"`
	OutputUSDPerMillion float64 `yaml:"output_usd_per_million"`
}

func Defaults() Config {
	return Config{APIKeyEnv: "ARTEXFIGHT_LLM_API_KEY", DailyBudgetUSD: 5, CampaignBudgetUSD: 1, TimeoutSeconds: 10, MaxTokensPerCall: 1500, InputUSDPerMillion: 10, OutputUSDPerMillion: 40}
}

type Usage struct{ Input, Output int64 }
