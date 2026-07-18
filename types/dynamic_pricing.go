package types

type DynamicPricingTier struct {
	Name             string  `json:"name"`
	MaxInputTokens   int     `json:"max_input_tokens"`
	InputPrice       float64 `json:"input_price"`
	OutputPrice      float64 `json:"output_price"`
	CacheReadPrice   float64 `json:"cache_read_price"`
	CacheCreatePrice float64 `json:"cache_create_price"`
}

type DynamicModelPricing struct {
	Tiers []DynamicPricingTier `json:"tiers"`
}
