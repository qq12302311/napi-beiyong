package service

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
)

type RetryParam struct {
	Ctx          *gin.Context
	TokenGroup   string
	ModelName    string
	Retry        *int
	resetNextTry bool
}

func getFallbackGroups(ctx *gin.Context, tokenGroup string) []string {
	if ctx == nil {
		return nil
	}
	fallbackGroups := common.GetContextKeyStringSlice(ctx, constant.ContextKeyTokenFallbackGroups)
	if len(fallbackGroups) == 0 {
		return nil
	}
	result := make([]string, 0, len(fallbackGroups))
	for _, group := range fallbackGroups {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}
		result = append(result, group)
	}
	if len(result) == 0 {
		return nil
	}
	if tokenGroup == "auto" {
		return result
	}
	if result[0] == tokenGroup {
		return result
	}
	return append([]string{tokenGroup}, result...)
}

func getFallbackGroupStartIndex(ctx *gin.Context) int {
	if ctx == nil {
		return 0
	}
	if lastGroupIndex, exists := common.GetContextKey(ctx, constant.ContextKeyFallbackGroupIndex); exists {
		if idx, ok := lastGroupIndex.(int); ok && idx >= 0 {
			return idx
		}
	}
	return 0
}

func setFallbackGroupIndex(ctx *gin.Context, idx int) {
	if ctx == nil {
		return
	}
	common.SetContextKey(ctx, constant.ContextKeyFallbackGroupIndex, idx)
}

func selectChannelFromGroupSequence(param *RetryParam, groups []string) (*model.Channel, string, error) {
	if len(groups) == 0 {
		return nil, param.TokenGroup, nil
	}
	startGroupIndex := getFallbackGroupStartIndex(param.Ctx)
	if startGroupIndex >= len(groups) {
		startGroupIndex = len(groups) - 1
	}
	crossGroupRetry := common.GetContextKeyBool(param.Ctx, constant.ContextKeyTokenCrossGroupRetry)

	var channel *model.Channel
	for i := startGroupIndex; i < len(groups); i++ {
		group := groups[i]
		priorityRetry := 0
		if !crossGroupRetry {
			priorityRetry = param.GetRetry()
			if i > startGroupIndex {
				priorityRetry = 0
			}
		}
		logger.LogDebug(param.Ctx, "Selecting fallback group: %s, priorityRetry: %d", group, priorityRetry)

		selected, err := model.GetRandomSatisfiedChannel(group, param.ModelName, priorityRetry)
		if err != nil {
			return nil, group, err
		}
		if selected == nil {
			logger.LogDebug(param.Ctx, "No available channel in fallback group %s for model %s at priorityRetry %d, trying next group", group, param.ModelName, priorityRetry)
			setFallbackGroupIndex(param.Ctx, i+1)
			param.SetRetry(0)
			continue
		}

		channel = selected
		common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, group)
		setFallbackGroupIndex(param.Ctx, i)
		return channel, group, nil
	}
	return nil, groups[len(groups)-1], nil
}

func (p *RetryParam) GetRetry() int {
	if p.Retry == nil {
		return 0
	}
	return *p.Retry
}

func (p *RetryParam) SetRetry(retry int) {
	p.Retry = &retry
}

func (p *RetryParam) IncreaseRetry() {
	if p.resetNextTry {
		p.resetNextTry = false
		return
	}
	if p.Retry == nil {
		p.Retry = new(int)
	}
	*p.Retry++
}

func (p *RetryParam) ResetRetryNextTry() {
	p.resetNextTry = true
}

func (p *RetryParam) MaxRetryTimes() int {
	maxRetryTimes := common.RetryTimes
	if p == nil || p.Ctx == nil {
		return maxRetryTimes
	}
	if !common.GetContextKeyBool(p.Ctx, constant.ContextKeyTokenCrossGroupRetry) {
		return maxRetryTimes
	}
	groups := getFallbackGroups(p.Ctx, p.TokenGroup)
	if len(groups) <= 1 {
		return maxRetryTimes
	}
	return len(groups) - 1
}

func (p *RetryParam) AdvanceToNextFallbackGroup() bool {
	if p == nil || p.Ctx == nil {
		return false
	}
	if !common.GetContextKeyBool(p.Ctx, constant.ContextKeyTokenCrossGroupRetry) {
		return false
	}

	groups := getFallbackGroups(p.Ctx, p.TokenGroup)
	if len(groups) <= 1 {
		return false
	}

	currentGroup := strings.TrimSpace(common.GetContextKeyString(p.Ctx, constant.ContextKeyAutoGroup))
	currentIndex := getFallbackGroupStartIndex(p.Ctx)
	if currentGroup != "" {
		for i, group := range groups {
			if group == currentGroup {
				currentIndex = i
				break
			}
		}
	}
	if currentIndex >= len(groups)-1 {
		return false
	}

	nextIndex := currentIndex + 1
	setFallbackGroupIndex(p.Ctx, nextIndex)
	p.SetRetry(0)
	p.ResetRetryNextTry()
	logger.LogInfo(p.Ctx, common.MessageWithRequestId("cross-group retry switched fallback cursor from "+groups[currentIndex]+" to "+groups[nextIndex], p.Ctx.GetString(common.RequestIdKey)))
	return true
}

// CacheGetRandomSatisfiedChannel tries to get a random channel that satisfies the requirements.
// 尝试获取一个满足要求的随机渠道。
//
// For "auto" tokenGroup with cross-group Retry enabled:
// 对于启用了跨分组重试的 "auto" tokenGroup：
//
//   - Each group will exhaust all its priorities before moving to the next group.
//     每个分组会用完所有优先级后才会切换到下一个分组。
//
//   - Uses ContextKeyAutoGroupIndex to track current group index.
//     使用 ContextKeyAutoGroupIndex 跟踪当前分组索引。
//
//   - Uses ContextKeyAutoGroupRetryIndex to track the global Retry count when current group started.
//     使用 ContextKeyAutoGroupRetryIndex 跟踪当前分组开始时的全局重试次数。
//
//   - priorityRetry = Retry - startRetryIndex, represents the priority level within current group.
//     priorityRetry = Retry - startRetryIndex，表示当前分组内的优先级级别。
//
//   - When GetRandomSatisfiedChannel returns nil (priorities exhausted), moves to next group.
//     当 GetRandomSatisfiedChannel 返回 nil（优先级用完）时，切换到下一个分组。
//
// Example flow (2 groups, each with 2 priorities, RetryTimes=3):
// 示例流程（2个分组，每个有2个优先级，RetryTimes=3）：
//
//	Retry=0: GroupA, priority0 (startRetryIndex=0, priorityRetry=0)
//	         分组A, 优先级0
//
//	Retry=1: GroupA, priority1 (startRetryIndex=0, priorityRetry=1)
//	         分组A, 优先级1
//
//	Retry=2: GroupA exhausted → GroupB, priority0 (startRetryIndex=2, priorityRetry=0)
//	         分组A用完 → 分组B, 优先级0
//
//	Retry=3: GroupB, priority1 (startRetryIndex=2, priorityRetry=1)
//	         分组B, 优先级1
func CacheGetRandomSatisfiedChannel(param *RetryParam) (*model.Channel, string, error) {
	var channel *model.Channel
	var err error
	selectGroup := param.TokenGroup
	userGroup := common.GetContextKeyString(param.Ctx, constant.ContextKeyUserGroup)

	if param.TokenGroup == "auto" {
		if len(setting.GetAutoGroups()) == 0 {
			return nil, selectGroup, errors.New("auto groups is not enabled")
		}
		autoGroups := getFallbackGroups(param.Ctx, param.TokenGroup)
		if len(autoGroups) == 0 {
			autoGroups = GetUserAutoGroup(userGroup)
		}
		channel, selectGroup, err = selectChannelFromGroupSequence(param, autoGroups)
		if err != nil {
			return nil, selectGroup, err
		}
	} else {
		fallbackGroups := getFallbackGroups(param.Ctx, param.TokenGroup)
		if common.GetContextKeyBool(param.Ctx, constant.ContextKeyTokenCrossGroupRetry) && len(fallbackGroups) > 1 {
			channel, selectGroup, err = selectChannelFromGroupSequence(param, fallbackGroups)
			if err != nil {
				return nil, selectGroup, err
			}
		} else {
			channel, err = model.GetRandomSatisfiedChannel(param.TokenGroup, param.ModelName, param.GetRetry())
			if err != nil {
				return nil, param.TokenGroup, err
			}
		}
	}
	return channel, selectGroup, nil
}
