package ratio_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/pkg/clientdetect"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A group with no stored value admits every client, so a group never has to be
// configured before it can be used.
func TestGetGroupClientLimitsReportsUnrestrictedGroup(t *testing.T) {
	require.NoError(t, UpdateGroupClientLimitsByJSONString(`{}`))

	allowed, limited := GetGroupClientLimits("default")
	assert.False(t, limited)
	assert.Empty(t, allowed)

	allowed, limited = GetGroupClientLimits("")
	assert.False(t, limited, "an empty group name has no stored value")
	assert.Empty(t, allowed)
}

// The stored value is normalized to console order without duplicates, and the
// restriction reads back through the same names the console sends.
func TestUpdateGroupClientLimitsNormalizesStoredValue(t *testing.T) {
	require.NoError(t, UpdateGroupClientLimitsByJSONString(
		`{"vip":" hermes , codex ,codex,","svip":"claude_code"}`))

	vip, limited := GetGroupClientLimits("vip")
	require.True(t, limited)
	assert.Equal(t, []clientdetect.Kind{clientdetect.KindCodex, clientdetect.KindHermes}, vip)

	svip, limited := GetGroupClientLimits("svip")
	require.True(t, limited)
	assert.Equal(t, []clientdetect.Kind{clientdetect.KindClaudeCode}, svip)

	// A group that is not in the payload is unrestricted, and the previous
	// payload must not survive the update.
	require.NoError(t, UpdateGroupClientLimitsByJSONString(`{"svip":"claude_code"}`))
	_, limited = GetGroupClientLimits("vip")
	assert.False(t, limited, "a group left out of the update is unrestricted again")
}

// An entry naming no supported client leaves the group unrestricted instead of
// locking every request out, because the client could never match.
func TestUpdateGroupClientLimitsDropsEntriesNamingNoClient(t *testing.T) {
	require.NoError(t, UpdateGroupClientLimitsByJSONString(
		`{"vip":" , ","svip":"not_a_client"}`))

	_, limited := GetGroupClientLimits("vip")
	assert.False(t, limited)

	_, limited = GetGroupClientLimits("svip")
	assert.False(t, limited, "an unknown client cannot restrict a group")
}

// Validation rejects a client this build does not support so a typo is reported
// to the console rather than silently narrowing the group.
func TestCheckGroupClientLimitsRejectsUnknownClient(t *testing.T) {
	require.NoError(t, CheckGroupClientLimits(`{"vip":"codex,hermes"}`))
	require.NoError(t, CheckGroupClientLimits(`{}`))
	require.NoError(t, CheckGroupClientLimits(`{"vip":""}`))

	assert.Error(t, CheckGroupClientLimits(`{"vip":"codex,not_a_client"}`))
	assert.Error(t, CheckGroupClientLimits(`not json`))
}

// The console writes group_client_limits through the layered option path, which
// serializes the whole GroupRatioSetting struct. This checks that the round trip
// survives that serialization, which is what reaches the database.
func TestGroupClientLimitsRoundTripsThroughConfigExport(t *testing.T) {
	require.NoError(t, UpdateGroupClientLimitsByJSONString(`{"vip":"codex,hermes"}`))

	exported := config.GlobalConfig.ExportAllConfigs()
	serialized, ok := exported["group_ratio_setting.group_client_limits"]
	require.True(t, ok, "the option key must be exported for the console to read it")
	assert.JSONEq(t, `{"vip":"codex,hermes"}`, serialized)

	// Simulate a restart: clear the in-memory value then reload from the stored
	// option, as LoadOptionsFromDatabase does.
	GetGroupRatioSetting().GroupClientLimits.Clear()
	_, limited := GetGroupClientLimits("vip")
	assert.False(t, limited)

	cfg := config.GlobalConfig.Get("group_ratio_setting")
	require.NotNil(t, cfg)
	config.UpdateConfigFromMap(cfg, map[string]string{"group_client_limits": serialized})

	vip, limited := GetGroupClientLimits("vip")
	require.True(t, limited)
	assert.Len(t, vip, 2)
}
