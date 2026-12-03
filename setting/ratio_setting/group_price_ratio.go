package ratio_setting

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/QuantumNous/new-api/types"
)

// The price components a group multiplier can be refined into. The names are
// stored verbatim in group_price_ratio, so they must not be renamed without
// migrating the stored document.
const (
	GroupPriceInput      = "input"
	GroupPriceCompletion = "completion"
	GroupPriceCacheRead  = "cache_read"
	GroupPriceCacheWrite = "cache_write"
	GroupPricePerCall    = "per_call"
)

// allGroupPriceComponents is the console order of every component.
var allGroupPriceComponents = []string{
	GroupPriceInput,
	GroupPriceCompletion,
	GroupPriceCacheRead,
	GroupPriceCacheWrite,
	GroupPricePerCall,
}

// AllGroupPriceComponents returns every component in console order.
func AllGroupPriceComponents() []string {
	return append([]string(nil), allGroupPriceComponents...)
}

// IsGroupPriceComponent reports whether name is a supported component.
func IsGroupPriceComponent(name string) bool {
	for _, component := range allGroupPriceComponents {
		if component == name {
			return true
		}
	}
	return false
}

// GetGroupPriceRatio returns the multiplier a group applies to one price
// component. A component the group does not set falls back to that group's
// total ratio, which is what keeps a group configured before the refinement
// existed billing exactly as it did; a group with neither, or an unknown group,
// multiplies by one.
func GetGroupPriceRatio(group, component string) float64 {
	if setting := GetGroupRatioSetting(); setting.GroupPriceRatio != nil {
		if priceRatios, ok := setting.GroupPriceRatio.Get(group); ok {
			if ratio, ok := priceRatios[component]; ok && isValidGroupPriceRatio(ratio) {
				return ratio
			}
		}
	}
	if ratio, ok := groupRatioMap.Get(group); ok && isValidGroupPriceRatio(ratio) {
		return ratio
	}
	return 1
}

// GetGroupPriceRatios returns every component multiplier for a group, resolving
// the same fallbacks as GetGroupPriceRatio. Callers billing one request need all
// of them at once.
func GetGroupPriceRatios(group string) map[string]float64 {
	ratios := make(map[string]float64, len(allGroupPriceComponents))
	for _, component := range allGroupPriceComponents {
		ratios[component] = GetGroupPriceRatio(group, component)
	}
	return ratios
}

// isValidGroupPriceRatio rejects a multiplier that could not produce a charge:
// NaN, infinite, or negative values would silently corrupt quota arithmetic.
func isValidGroupPriceRatio(ratio float64) bool {
	return !math.IsNaN(ratio) && !math.IsInf(ratio, 0) && ratio >= 0
}

// CheckGroupPriceRatio rejects a stored document naming an unknown component or
// carrying a multiplier that cannot produce a charge, so a typo is reported to
// the console instead of being billed.
func CheckGroupPriceRatio(jsonStr string) error {
	document := make(map[string]map[string]float64)
	if err := json.Unmarshal([]byte(jsonStr), &document); err != nil {
		return err
	}
	for group, ratios := range document {
		for component, ratio := range ratios {
			if !IsGroupPriceComponent(component) {
				return fmt.Errorf("unknown price component for group %s: %s", group, component)
			}
			if !isValidGroupPriceRatio(ratio) {
				return fmt.Errorf("invalid %s ratio for group %s", component, group)
			}
		}
	}
	return nil
}

// UpdateGroupPriceRatioByJSONString stores the per-component multipliers read
// from the console, dropping unknown components and invalid values so a stale
// document cannot break billing.
func UpdateGroupPriceRatioByJSONString(jsonStr string) error {
	document := make(map[string]map[string]float64)
	if err := json.Unmarshal([]byte(jsonStr), &document); err != nil {
		return err
	}
	setting := GetGroupRatioSetting()
	if setting.GroupPriceRatio == nil {
		setting.GroupPriceRatio = types.NewRWMap[string, map[string]float64]()
	}
	setting.GroupPriceRatio.Clear()
	for group, ratios := range document {
		clean := make(map[string]float64, len(ratios))
		for component, ratio := range ratios {
			if !IsGroupPriceComponent(component) || !isValidGroupPriceRatio(ratio) {
				continue
			}
			clean[component] = ratio
		}
		if len(clean) == 0 {
			continue
		}
		setting.GroupPriceRatio.Set(group, clean)
	}
	return nil
}

// GroupPriceRatio2JSONString renders the document for the option endpoint.
func GroupPriceRatio2JSONString() string {
	setting := GetGroupRatioSetting()
	if setting.GroupPriceRatio == nil {
		return "{}"
	}
	return setting.GroupPriceRatio.MarshalJSONString()
}

// ResolveGroupPriceRatios returns the effective component multipliers for a
// request, together with the total ratio the group bills at. A user group
// special ratio replaces the group's own multiplier, so it scales every
// component by the same factor and leaves the refinement intact.
func ResolveGroupPriceRatios(userGroup, usingGroup string) (float64, map[string]float64) {
	priceRatios := GetGroupPriceRatios(usingGroup)
	totalRatio := GetGroupRatio(usingGroup)
	specialRatio, hasSpecial := GetGroupGroupRatio(userGroup, usingGroup)
	if !hasSpecial {
		return totalRatio, priceRatios
	}
	if totalRatio > 0 {
		factor := specialRatio / totalRatio
		for component, ratio := range priceRatios {
			priceRatios[component] = ratio * factor
		}
	} else {
		for component := range priceRatios {
			priceRatios[component] = specialRatio
		}
	}
	return specialRatio, priceRatios
}

// GetRefinedGroupPriceRatios returns only the components a group explicitly
// refines, already scaled by an optional user-group special ratio. A component
// that is absent from the result falls back to the group's total ratio, so a
// caller can render a breakdown without listing every component.
func GetRefinedGroupPriceRatios(userGroup, usingGroup string) map[string]float64 {
	setting := GetGroupRatioSetting()
	if setting.GroupPriceRatio == nil {
		return nil
	}
	stored, ok := setting.GroupPriceRatio.Get(usingGroup)
	if !ok || len(stored) == 0 {
		return nil
	}

	totalRatio := GetGroupRatio(usingGroup)
	specialRatio, hasSpecial := GetGroupGroupRatio(userGroup, usingGroup)

	refined := make(map[string]float64, len(stored))
	for component, ratio := range stored {
		if !IsGroupPriceComponent(component) || !isValidGroupPriceRatio(ratio) {
			continue
		}
		if hasSpecial {
			if totalRatio > 0 {
				ratio = ratio * (specialRatio / totalRatio)
			} else {
				ratio = specialRatio
			}
		}
		refined[component] = ratio
	}
	if len(refined) == 0 {
		return nil
	}
	return refined
}
