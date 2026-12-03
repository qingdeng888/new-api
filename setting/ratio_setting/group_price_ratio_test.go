package ratio_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A group configured only with a total ratio must bill every component at that
// total, which is what keeps existing groups unchanged after the refinement.
func TestGetGroupPriceRatioFallsBackToTheTotalRatio(t *testing.T) {
	previous := GroupRatio2JSONString()
	previousPrice := GroupPriceRatio2JSONString()
	t.Cleanup(func() {
		assert.NoError(t, UpdateGroupRatioByJSONString(previous))
		assert.NoError(t, UpdateGroupPriceRatioByJSONString(previousPrice))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"vip":2}`))
	require.NoError(t, UpdateGroupPriceRatioByJSONString(`{}`))

	for _, component := range AllGroupPriceComponents() {
		assert.Equal(t, 2.0, GetGroupPriceRatio("vip", component), component)
	}

	// An unknown group multiplies by one rather than producing a free charge.
	assert.Equal(t, 1.0, GetGroupPriceRatio("missing", GroupPriceInput))

	// A group whose total is zero stays free, not one.
	require.NoError(t, UpdateGroupRatioByJSONString(`{"free":0}`))
	assert.Equal(t, 0.0, GetGroupPriceRatio("free", GroupPriceInput))
}

// An explicit component wins over the total, and components the group does not
// name keep the total instead of silently becoming free.
func TestGetGroupPriceRatioPrefersExplicitComponents(t *testing.T) {
	previousPrice := GroupPriceRatio2JSONString()
	previous := GroupRatio2JSONString()
	t.Cleanup(func() {
		assert.NoError(t, UpdateGroupRatioByJSONString(previous))
		assert.NoError(t, UpdateGroupPriceRatioByJSONString(previousPrice))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"vip":2}`))
	require.NoError(t, UpdateGroupPriceRatioByJSONString(
		`{"vip":{"input":1,"cache_read":0.25}}`))

	assert.Equal(t, 1.0, GetGroupPriceRatio("vip", GroupPriceInput))
	assert.Equal(t, 0.25, GetGroupPriceRatio("vip", GroupPriceCacheRead))
	// Not named, so the total applies rather than dropping to zero.
	assert.Equal(t, 2.0, GetGroupPriceRatio("vip", GroupPriceCompletion))
	assert.Equal(t, 2.0, GetGroupPriceRatio("vip", GroupPricePerCall))

	ratios := GetGroupPriceRatios("vip")
	assert.Len(t, ratios, len(AllGroupPriceComponents()))
}

// A zero component is a deliberate free price, and must survive storage instead
// of being treated as "unset".
func TestGetGroupPriceRatioKeepsAnExplicitZero(t *testing.T) {
	previousPrice := GroupPriceRatio2JSONString()
	previous := GroupRatio2JSONString()
	t.Cleanup(func() {
		assert.NoError(t, UpdateGroupRatioByJSONString(previous))
		assert.NoError(t, UpdateGroupPriceRatioByJSONString(previousPrice))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"vip":2}`))
	require.NoError(t, UpdateGroupPriceRatioByJSONString(`{"vip":{"cache_read":0}}`))

	assert.Equal(t, 0.0, GetGroupPriceRatio("vip", GroupPriceCacheRead),
		"an explicit zero frees that component")
	assert.Equal(t, 2.0, GetGroupPriceRatio("vip", GroupPriceInput))
}

// Multipliers that could not produce a charge are rejected before they reach the
// billing path.
func TestCheckGroupPriceRatioRejectsUnusableValues(t *testing.T) {
	require.NoError(t, CheckGroupPriceRatio(`{}`))
	require.NoError(t, CheckGroupPriceRatio(`{"vip":{"input":1.5,"cache_read":0}}`))
	require.NoError(t, CheckGroupPriceRatio(`{"vip":{}}`))

	assert.Error(t, CheckGroupPriceRatio(`not json`))
	assert.Error(t, CheckGroupPriceRatio(`{"vip":{"bogus":1}}`), "unknown component")
	assert.Error(t, CheckGroupPriceRatio(`{"vip":{"input":-1}}`), "negative multiplier")
}

// Unknown components and invalid values are dropped on the way in, so a stale
// document cannot silently alter a charge.
func TestUpdateGroupPriceRatioDropsUnusableEntries(t *testing.T) {
	previousPrice := GroupPriceRatio2JSONString()
	t.Cleanup(func() { assert.NoError(t, UpdateGroupPriceRatioByJSONString(previousPrice)) })

	require.NoError(t, UpdateGroupPriceRatioByJSONString(
		`{"vip":{"input":1,"bogus":9,"completion":-2},"empty":{}}`))

	assert.Equal(t, 1.0, GetGroupPriceRatio("vip", GroupPriceInput))
	// The dropped component falls back to the group's total.
	require.NoError(t, UpdateGroupRatioByJSONString(`{"vip":3,"empty":4}`))
	assert.Equal(t, 3.0, GetGroupPriceRatio("vip", GroupPriceCompletion))
	assert.Equal(t, 4.0, GetGroupPriceRatio("empty", GroupPriceInput))
}

// The special user-group ratio replaces the group multiplier, so it scales every
// component by the same factor and leaves the refinement in proportion.
func TestResolveGroupPriceRatiosAppliesTheSpecialRatioUniformly(t *testing.T) {
	previousPrice := GroupPriceRatio2JSONString()
	previousGroup := GroupGroupRatio2JSONString()
	previous := GroupRatio2JSONString()
	t.Cleanup(func() {
		assert.NoError(t, UpdateGroupRatioByJSONString(previous))
		assert.NoError(t, UpdateGroupPriceRatioByJSONString(previousPrice))
		assert.NoError(t, UpdateGroupGroupRatioByJSONString(previousGroup))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"vip":2}`))
	require.NoError(t, UpdateGroupPriceRatioByJSONString(
		`{"vip":{"input":1,"completion":4}}`))

	total, ratios := ResolveGroupPriceRatios("user", "vip")
	assert.Equal(t, 2.0, total)
	assert.Equal(t, 1.0, ratios[GroupPriceInput])
	assert.Equal(t, 4.0, ratios[GroupPriceCompletion])

	// A special ratio of 3 against a base of 2 scales by 1.5.
	require.NoError(t, UpdateGroupGroupRatioByJSONString(`{"user":{"vip":3}}`))
	total, ratios = ResolveGroupPriceRatios("user", "vip")
	assert.Equal(t, 3.0, total)
	assert.Equal(t, 1.5, ratios[GroupPriceInput])
	assert.Equal(t, 6.0, ratios[GroupPriceCompletion])
}
