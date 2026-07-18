package ratio_setting

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/types"
)

// DynamicPricingTier is a price per million tokens for one input-context range.
// MaxInputTokens <= 0 means this is the final/unbounded tier.
type DynamicPricingTier = types.DynamicPricingTier
type DynamicModelPricing = types.DynamicModelPricing

var dynamicPricingMap = types.NewRWMap[string, DynamicModelPricing]()

func DynamicPricing2JSONString() string { return dynamicPricingMap.MarshalJSONString() }

func GetDynamicPricingCopy() map[string]DynamicModelPricing { return dynamicPricingMap.ReadAll() }

func GetDynamicModelPricing(name string) (DynamicModelPricing, bool) {
	if value, ok := dynamicPricingMap.Get(name); ok {
		return value, true
	}
	// Support the same simple wildcard convention as the ratio settings.
	for pattern, value := range dynamicPricingMap.ReadAll() {
		if strings.HasSuffix(pattern, "*") && strings.HasPrefix(name, strings.TrimSuffix(pattern, "*")) {
			return value, true
		}
	}
	return DynamicModelPricing{}, false
}

func normalizeDynamicPricing(p DynamicModelPricing) (DynamicModelPricing, error) {
	if len(p.Tiers) == 0 {
		return DynamicModelPricing{}, fmt.Errorf("tiers cannot be empty")
	}
	result := DynamicModelPricing{Tiers: append([]DynamicPricingTier(nil), p.Tiers...)}
	for i := range result.Tiers {
		tier := &result.Tiers[i]
		if strings.TrimSpace(tier.Name) == "" {
			return DynamicModelPricing{}, fmt.Errorf("tier name cannot be empty")
		}
		if tier.MaxInputTokens < 0 || tier.InputPrice < 0 || tier.OutputPrice < 0 || tier.CacheReadPrice < 0 || tier.CacheCreatePrice < 0 {
			return DynamicModelPricing{}, fmt.Errorf("tier values cannot be negative")
		}
	}
	sort.SliceStable(result.Tiers, func(i, j int) bool {
		if result.Tiers[i].MaxInputTokens <= 0 { return false }
		if result.Tiers[j].MaxInputTokens <= 0 { return true }
		return result.Tiers[i].MaxInputTokens < result.Tiers[j].MaxInputTokens
	})
	return result, nil
}

func NormalizeDynamicPricing(p DynamicModelPricing) (DynamicModelPricing, error) {
	return normalizeDynamicPricing(p)
}

func UpdateDynamicPricingByJSONString(value string) error {
	parsed := map[string]DynamicModelPricing{}
	if err := json.Unmarshal([]byte(value), &parsed); err != nil { return err }
	for name, pricing := range parsed {
		normalized, err := normalizeDynamicPricing(pricing)
		if err != nil { return fmt.Errorf("%s: %w", name, err) }
		parsed[name] = normalized
	}
	dynamicPricingMap = types.NewRWMap[string, DynamicModelPricing]()
	for name, pricing := range parsed { dynamicPricingMap.Set(name, pricing) }
	InvalidateExposedDataCache()
	return nil
}

func SelectDynamicPricingTier(pricing DynamicModelPricing, inputTokens int) DynamicPricingTier {
	if len(pricing.Tiers) == 0 { return DynamicPricingTier{} }
	for _, tier := range pricing.Tiers {
		if tier.MaxInputTokens <= 0 || inputTokens <= tier.MaxInputTokens { return tier }
	}
	return pricing.Tiers[len(pricing.Tiers)-1]
}
