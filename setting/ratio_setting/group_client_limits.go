package ratio_setting

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/pkg/clientdetect"
	"github.com/QuantumNous/new-api/types"
)

// GroupClientLimits maps a group name to the clients allowed to use it, in the
// same comma separated form the console sends. A group with no entry admits
// every client, so the restriction is opt-in per group.
type GroupClientLimits map[string]string

// GetGroupClientLimits returns the clients a group admits. The second result is
// false when the group admits every client, which is also the case for an entry
// that names no supported client: a restriction that could never match would
// lock the group out entirely, so it reads as unrestricted.
func GetGroupClientLimits(name string) ([]clientdetect.Kind, bool) {
	setting := GetGroupRatioSetting()
	if setting.GroupClientLimits == nil || name == "" {
		return nil, false
	}
	value, ok := setting.GroupClientLimits.Get(name)
	if !ok {
		return nil, false
	}
	allowed := clientdetect.ParseList(value)
	if len(allowed) == 0 {
		return nil, false
	}
	return allowed, true
}

// CheckGroupClientLimits rejects a stored value naming a client this build does
// not support, so a stale name cannot silently narrow a group.
func CheckGroupClientLimits(jsonStr string) error {
	limits := make(map[string]string)
	if err := json.Unmarshal([]byte(jsonStr), &limits); err != nil {
		return err
	}
	for group, value := range limits {
		for part := range strings.SplitSeq(value, ",") {
			client := strings.TrimSpace(part)
			if client == "" {
				continue
			}
			if !clientdetect.IsKnown(client) {
				return fmt.Errorf("unsupported client for group %s: %s", group, client)
			}
		}
	}
	return nil
}

// UpdateGroupClientLimitsByJSONString stores the limits read from the console,
// normalizing every entry to the supported clients it names and dropping an
// entry that names none, which leaves that group unrestricted.
func UpdateGroupClientLimitsByJSONString(jsonStr string) error {
	input := make(map[string]string)
	if err := json.Unmarshal([]byte(jsonStr), &input); err != nil {
		return err
	}
	setting := GetGroupRatioSetting()
	if setting.GroupClientLimits == nil {
		setting.GroupClientLimits = types.NewRWMap[string, string]()
	}
	setting.GroupClientLimits.Clear()
	for group, value := range input {
		allowed := clientdetect.ParseList(value)
		if len(allowed) == 0 {
			continue
		}
		setting.GroupClientLimits.Set(group, clientdetect.FormatList(allowed))
	}
	return nil
}
