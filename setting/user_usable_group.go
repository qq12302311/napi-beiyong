package setting

import (
	"encoding/json"
	"sync"

	"github.com/QuantumNous/new-api/common"
)

var userUsableGroups = map[string]string{
	"default": "默认分组",
	"vip":     "vip分组",
}
var userUsableGroupsMutex sync.RWMutex

var disabledGroups = map[string]bool{}
var disabledGroupsMutex sync.RWMutex

func GetUserUsableGroupsCopy() map[string]string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	copyUserUsableGroups := make(map[string]string)
	for k, v := range userUsableGroups {
		copyUserUsableGroups[k] = v
	}
	return copyUserUsableGroups
}

func FilterDisabledGroups(groups map[string]string) map[string]string {
	disabledGroupsMutex.RLock()
	defer disabledGroupsMutex.RUnlock()

	filteredGroups := make(map[string]string)
	for groupName, desc := range groups {
		if disabledGroups[groupName] {
			continue
		}
		filteredGroups[groupName] = desc
	}
	return filteredGroups
}

func IsGroupDisabled(groupName string) bool {
	disabledGroupsMutex.RLock()
	defer disabledGroupsMutex.RUnlock()

	return disabledGroups[groupName]
}

func DisabledGroups2JSONString() string {
	disabledGroupsMutex.RLock()
	defer disabledGroupsMutex.RUnlock()

	groups := make([]string, 0, len(disabledGroups))
	for groupName, disabled := range disabledGroups {
		if disabled {
			groups = append(groups, groupName)
		}
	}
	jsonBytes, err := json.Marshal(groups)
	if err != nil {
		common.SysLog("error marshalling disabled groups: " + err.Error())
		return "[]"
	}
	return string(jsonBytes)
}

func UpdateDisabledGroupsByJSONString(jsonStr string) error {
	var groups []string
	if err := json.Unmarshal([]byte(jsonStr), &groups); err != nil {
		return err
	}

	nextDisabledGroups := make(map[string]bool)
	for _, groupName := range groups {
		if groupName == "" {
			continue
		}
		nextDisabledGroups[groupName] = true
	}

	disabledGroupsMutex.Lock()
	defer disabledGroupsMutex.Unlock()

	disabledGroups = nextDisabledGroups
	return nil
}

func UserUsableGroups2JSONString() string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	jsonBytes, err := json.Marshal(userUsableGroups)
	if err != nil {
		common.SysLog("error marshalling user groups: " + err.Error())
	}
	return string(jsonBytes)
}

func UpdateUserUsableGroupsByJSONString(jsonStr string) error {
	userUsableGroupsMutex.Lock()
	defer userUsableGroupsMutex.Unlock()

	userUsableGroups = make(map[string]string)
	return json.Unmarshal([]byte(jsonStr), &userUsableGroups)
}

func GetUsableGroupDescription(groupName string) string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	if desc, ok := userUsableGroups[groupName]; ok {
		return desc
	}
	return groupName
}
