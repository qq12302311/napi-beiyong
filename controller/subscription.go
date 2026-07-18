package controller

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---- Shared types ----

type SubscriptionPlanDTO struct {
	Plan model.SubscriptionPlan `json:"plan"`
}

type BillingPreferenceRequest struct {
	BillingPreference string `json:"billing_preference"`
}

type subscriptionAnalysisDailyUsage struct {
	Date       string `json:"date"`
	Quota      int64  `json:"quota"`
	TokenUsed  int64  `json:"token_used"`
	Requests   int64  `json:"requests"`
	ActiveSubs int    `json:"active_subscriptions"`
}

type subscriptionAnalysisUserRow struct {
	UserId                  int                                `json:"user_id"`
	Username                string                             `json:"username"`
	DisplayName             string                             `json:"display_name"`
	Group                   string                             `json:"group"`
	SubscriptionCount       int                                `json:"subscription_count"`
	ActiveSubscriptionCount int                                `json:"active_subscription_count"`
	AmountTotal             int64                              `json:"amount_total"`
	AmountUsed              int64                              `json:"amount_used"`
	UsedPercent             float64                            `json:"used_percent"`
	DailyQuota              int64                              `json:"daily_quota"`
	PeriodQuota             int64                              `json:"period_quota"`
	PeriodTokens            int64                              `json:"period_tokens"`
	PeriodCalls             int64                              `json:"period_calls"`
	Subscriptions           []subscriptionAnalysisSubscription `json:"subscriptions"`
}

type subscriptionAnalysisSubscription struct {
	Id          int     `json:"id"`
	PlanId      int     `json:"plan_id"`
	PlanTitle   string  `json:"plan_title"`
	PriceAmount float64 `json:"price_amount"`
	Currency    string  `json:"currency"`
	Status      string  `json:"status"`
	Source      string  `json:"source"`
	StartTime   int64   `json:"start_time"`
	EndTime     int64   `json:"end_time"`
	AmountTotal int64   `json:"amount_total"`
	AmountUsed  int64   `json:"amount_used"`
	UsedPercent float64 `json:"used_percent"`
}

type subscriptionAnalysisPlanRow struct {
	PlanId              int     `json:"plan_id"`
	PlanTitle           string  `json:"plan_title"`
	Subscribers         int     `json:"subscribers"`
	ActiveSubscribers   int     `json:"active_subscribers"`
	TotalRevenue        float64 `json:"total_revenue"`
	TotalQuota          int64   `json:"total_quota"`
	CurrentUsedQuota    int64   `json:"current_used_quota"`
	PeriodConsumedQuota int64   `json:"period_consumed_quota"`
	AvgUsedPercent      float64 `json:"avg_used_percent"`
}

type subscriptionAnalysisUsageSummary struct {
	Quota     int64 `json:"quota"`
	TokenUsed int64 `json:"token_used"`
	Requests  int64 `json:"requests"`
}

// ---- User APIs ----

func GetSubscriptionPlans(c *gin.Context) {
	var plans []model.SubscriptionPlan
	if err := model.DB.Where("enabled = ?", true).Order("sort_order desc, id desc").Find(&plans).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	result := make([]SubscriptionPlanDTO, 0, len(plans))
	for _, p := range plans {
		result = append(result, SubscriptionPlanDTO{
			Plan: p,
		})
	}
	common.ApiSuccess(c, result)
}

func GetSubscriptionSelf(c *gin.Context) {
	userId := c.GetInt("id")
	settingMap, _ := model.GetUserSetting(userId, false)
	pref := common.NormalizeBillingPreference(settingMap.BillingPreference)

	// Get all subscriptions (including expired)
	allSubscriptions, err := model.GetAllUserSubscriptions(userId)
	if err != nil {
		allSubscriptions = []model.SubscriptionSummary{}
	}

	// Get active subscriptions for backward compatibility
	activeSubscriptions, err := model.GetAllActiveUserSubscriptions(userId)
	if err != nil {
		activeSubscriptions = []model.SubscriptionSummary{}
	}

	common.ApiSuccess(c, gin.H{
		"billing_preference": pref,
		"subscriptions":      activeSubscriptions, // all active subscriptions
		"all_subscriptions":  allSubscriptions,    // all subscriptions including expired
	})
}

func UpdateSubscriptionPreference(c *gin.Context) {
	userId := c.GetInt("id")
	var req BillingPreferenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	pref := common.NormalizeBillingPreference(req.BillingPreference)

	user, err := model.GetUserById(userId, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	current := user.GetSetting()
	current.BillingPreference = pref
	user.SetSetting(current)
	if err := user.Update(false); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"billing_preference": pref})
}

// ---- Admin APIs ----

func AdminListSubscriptionPlans(c *gin.Context) {
	var plans []model.SubscriptionPlan
	if err := model.DB.Order("sort_order desc, id desc").Find(&plans).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	result := make([]SubscriptionPlanDTO, 0, len(plans))
	for _, p := range plans {
		result = append(result, SubscriptionPlanDTO{
			Plan: p,
		})
	}
	common.ApiSuccess(c, result)
}

type AdminUpsertSubscriptionPlanRequest struct {
	Plan model.SubscriptionPlan `json:"plan"`
}

func AdminCreateSubscriptionPlan(c *gin.Context) {
	var req AdminUpsertSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	req.Plan.Id = 0
	if strings.TrimSpace(req.Plan.Title) == "" {
		common.ApiErrorMsg(c, "套餐标题不能为空")
		return
	}
	if req.Plan.PriceAmount < 0 {
		common.ApiErrorMsg(c, "价格不能为负数")
		return
	}
	if req.Plan.PriceAmount > 9999 {
		common.ApiErrorMsg(c, "价格不能超过9999")
		return
	}
	if req.Plan.Currency == "" {
		req.Plan.Currency = "USD"
	}
	req.Plan.Currency = "USD"
	if req.Plan.DurationUnit == "" {
		req.Plan.DurationUnit = model.SubscriptionDurationMonth
	}
	if req.Plan.DurationValue <= 0 && req.Plan.DurationUnit != model.SubscriptionDurationCustom {
		req.Plan.DurationValue = 1
	}
	if req.Plan.MaxPurchasePerUser < 0 {
		common.ApiErrorMsg(c, "购买上限不能为负数")
		return
	}
	if req.Plan.TotalAmount < 0 {
		common.ApiErrorMsg(c, "总额度不能为负数")
		return
	}
	req.Plan.UpgradeGroup = strings.TrimSpace(req.Plan.UpgradeGroup)
	if req.Plan.UpgradeGroup != "" {
		if _, ok := ratio_setting.GetGroupRatioCopy()[req.Plan.UpgradeGroup]; !ok {
			common.ApiErrorMsg(c, "升级分组不存在")
			return
		}
	}
	req.Plan.QuotaResetPeriod = model.NormalizeResetPeriod(req.Plan.QuotaResetPeriod)
	if req.Plan.QuotaResetPeriod == model.SubscriptionResetCustom && req.Plan.QuotaResetCustomSeconds <= 0 {
		common.ApiErrorMsg(c, "自定义重置周期需大于0秒")
		return
	}
	err := model.DB.Create(&req.Plan).Error
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateSubscriptionPlanCache(req.Plan.Id)
	common.ApiSuccess(c, req.Plan)
}

func AdminUpdateSubscriptionPlan(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	if id <= 0 {
		common.ApiErrorMsg(c, "无效的ID")
		return
	}
	var req AdminUpsertSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if strings.TrimSpace(req.Plan.Title) == "" {
		common.ApiErrorMsg(c, "套餐标题不能为空")
		return
	}
	if req.Plan.PriceAmount < 0 {
		common.ApiErrorMsg(c, "价格不能为负数")
		return
	}
	if req.Plan.PriceAmount > 9999 {
		common.ApiErrorMsg(c, "价格不能超过9999")
		return
	}
	req.Plan.Id = id
	if req.Plan.Currency == "" {
		req.Plan.Currency = "USD"
	}
	req.Plan.Currency = "USD"
	if req.Plan.DurationUnit == "" {
		req.Plan.DurationUnit = model.SubscriptionDurationMonth
	}
	if req.Plan.DurationValue <= 0 && req.Plan.DurationUnit != model.SubscriptionDurationCustom {
		req.Plan.DurationValue = 1
	}
	if req.Plan.MaxPurchasePerUser < 0 {
		common.ApiErrorMsg(c, "购买上限不能为负数")
		return
	}
	if req.Plan.TotalAmount < 0 {
		common.ApiErrorMsg(c, "总额度不能为负数")
		return
	}
	req.Plan.UpgradeGroup = strings.TrimSpace(req.Plan.UpgradeGroup)
	if req.Plan.UpgradeGroup != "" {
		if _, ok := ratio_setting.GetGroupRatioCopy()[req.Plan.UpgradeGroup]; !ok {
			common.ApiErrorMsg(c, "升级分组不存在")
			return
		}
	}
	req.Plan.QuotaResetPeriod = model.NormalizeResetPeriod(req.Plan.QuotaResetPeriod)
	if req.Plan.QuotaResetPeriod == model.SubscriptionResetCustom && req.Plan.QuotaResetCustomSeconds <= 0 {
		common.ApiErrorMsg(c, "自定义重置周期需大于0秒")
		return
	}

	err := model.DB.Transaction(func(tx *gorm.DB) error {
		// update plan (allow zero values updates with map)
		updateMap := map[string]interface{}{
			"title":                      req.Plan.Title,
			"subtitle":                   req.Plan.Subtitle,
			"price_amount":               req.Plan.PriceAmount,
			"currency":                   req.Plan.Currency,
			"duration_unit":              req.Plan.DurationUnit,
			"duration_value":             req.Plan.DurationValue,
			"custom_seconds":             req.Plan.CustomSeconds,
			"enabled":                    req.Plan.Enabled,
			"sort_order":                 req.Plan.SortOrder,
			"stripe_price_id":            req.Plan.StripePriceId,
			"creem_product_id":           req.Plan.CreemProductId,
			"max_purchase_per_user":      req.Plan.MaxPurchasePerUser,
			"total_amount":               req.Plan.TotalAmount,
			"upgrade_group":              req.Plan.UpgradeGroup,
			"quota_reset_period":         req.Plan.QuotaResetPeriod,
			"quota_reset_custom_seconds": req.Plan.QuotaResetCustomSeconds,
			"updated_at":                 common.GetTimestamp(),
		}
		if err := tx.Model(&model.SubscriptionPlan{}).Where("id = ?", id).Updates(updateMap).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateSubscriptionPlanCache(id)
	common.ApiSuccess(c, nil)
}

type AdminUpdateSubscriptionPlanStatusRequest struct {
	Enabled *bool `json:"enabled"`
}

func AdminUpdateSubscriptionPlanStatus(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	if id <= 0 {
		common.ApiErrorMsg(c, "无效的ID")
		return
	}
	var req AdminUpdateSubscriptionPlanStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.DB.Model(&model.SubscriptionPlan{}).Where("id = ?", id).Update("enabled", *req.Enabled).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateSubscriptionPlanCache(id)
	common.ApiSuccess(c, nil)
}

type AdminBindSubscriptionRequest struct {
	UserId int `json:"user_id"`
	PlanId int `json:"plan_id"`
}

func AdminBindSubscription(c *gin.Context) {
	var req AdminBindSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.UserId <= 0 || req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	msg, err := model.AdminBindSubscription(req.UserId, req.PlanId, "")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}

func AdminGetSubscriptionAnalysis(c *gin.Context) {
	now := common.GetTimestamp()
	yesterday := time.Now().AddDate(0, 0, -1)
	defaultStart := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 0, 0, 0, 0, time.Local).Unix()
	defaultEnd := defaultStart + 24*3600 - 1
	startTime, _ := strconv.ParseInt(c.DefaultQuery("start_timestamp", strconv.FormatInt(defaultStart, 10)), 10, 64)
	endTime, _ := strconv.ParseInt(c.DefaultQuery("end_timestamp", strconv.FormatInt(defaultEnd, 10)), 10, 64)
	if startTime <= 0 {
		startTime = defaultStart
	}
	if endTime <= 0 {
		endTime = defaultEnd
	}
	if endTime < startTime {
		startTime, endTime = endTime, startTime
	}
	if endTime-startTime > 180*24*3600 {
		common.ApiErrorMsg(c, "分析时间跨度不能超过 180 天")
		return
	}

	status := strings.TrimSpace(c.Query("status"))
	planId, _ := strconv.Atoi(c.Query("plan_id"))
	usernameKeyword := strings.TrimSpace(c.Query("username"))

	var subs []model.UserSubscription
	query := model.DB.Model(&model.UserSubscription{}).
		Where("start_time <= ? AND end_time >= ?", endTime, startTime)
	if status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	if planId > 0 {
		query = query.Where("plan_id = ?", planId)
	}
	if err := query.Order("id desc").Find(&subs).Error; err != nil {
		common.ApiError(c, err)
		return
	}

	userIds := make([]int, 0)
	planIds := make([]int, 0)
	userSet := map[int]struct{}{}
	planSet := map[int]struct{}{}
	for _, sub := range subs {
		if _, ok := userSet[sub.UserId]; !ok {
			userSet[sub.UserId] = struct{}{}
			userIds = append(userIds, sub.UserId)
		}
		if _, ok := planSet[sub.PlanId]; !ok {
			planSet[sub.PlanId] = struct{}{}
			planIds = append(planIds, sub.PlanId)
		}
	}

	users := map[int]model.User{}
	if len(userIds) > 0 {
		var userRows []model.User
		userQuery := model.DB.Where("id IN ?", userIds)
		if usernameKeyword != "" {
			userQuery = userQuery.Where("username LIKE ? OR display_name LIKE ?", "%"+usernameKeyword+"%", "%"+usernameKeyword+"%")
		}
		if err := userQuery.Find(&userRows).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		for _, user := range userRows {
			users[user.Id] = user
		}
	}

	plans := map[int]model.SubscriptionPlan{}
	if len(planIds) > 0 {
		var planRows []model.SubscriptionPlan
		if err := model.DB.Where("id IN ?", planIds).Find(&planRows).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		for _, plan := range planRows {
			plans[plan.Id] = plan
		}
	}

	filteredSubs := make([]model.UserSubscription, 0, len(subs))
	for _, sub := range subs {
		if _, ok := users[sub.UserId]; ok || usernameKeyword == "" {
			filteredSubs = append(filteredSubs, sub)
		}
	}
	subs = filteredSubs

	var quotaRows []model.QuotaData
	if len(userIds) > 0 {
		allowedUserIds := make([]int, 0, len(users))
		for id := range users {
			allowedUserIds = append(allowedUserIds, id)
		}
		if len(allowedUserIds) > 0 {
			err := model.DB.Table("quota_data").
				Select("user_id, username, created_at, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used").
				Where("user_id IN ? AND created_at >= ? AND created_at <= ?", allowedUserIds, startTime, endTime).
				Group("user_id, username, created_at").
				Find(&quotaRows).Error
			if err != nil {
				common.ApiError(c, err)
				return
			}
		}
	}

	userUsage := map[int]subscriptionAnalysisUsageSummary{}
	dailyUsage := map[string]*subscriptionAnalysisDailyUsage{}
	for _, row := range quotaRows {
		date := time.Unix(row.CreatedAt, 0).Format("2006-01-02")
		item := dailyUsage[date]
		if item == nil {
			item = &subscriptionAnalysisDailyUsage{Date: date}
			dailyUsage[date] = item
		}
		item.Quota += int64(row.Quota)
		item.TokenUsed += int64(row.TokenUsed)
		item.Requests += int64(row.Count)
		usage := userUsage[row.UserID]
		usage.Quota += int64(row.Quota)
		usage.TokenUsed += int64(row.TokenUsed)
		usage.Requests += int64(row.Count)
		userUsage[row.UserID] = usage
	}

	for day := time.Unix(startTime, 0); day.Unix() <= endTime; day = day.Add(24 * time.Hour) {
		date := day.Format("2006-01-02")
		item := dailyUsage[date]
		if item == nil {
			item = &subscriptionAnalysisDailyUsage{Date: date}
			dailyUsage[date] = item
		}
		dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location()).Unix()
		dayEnd := dayStart + 24*3600 - 1
		active := 0
		seen := map[int]struct{}{}
		for _, sub := range subs {
			if sub.Status != "active" || sub.StartTime > dayEnd || sub.EndTime < dayStart {
				continue
			}
			if _, ok := seen[sub.Id]; !ok {
				seen[sub.Id] = struct{}{}
				active++
			}
		}
		item.ActiveSubs = active
	}

	userRowsById := map[int]*subscriptionAnalysisUserRow{}
	planRows := map[int]*subscriptionAnalysisPlanRow{}
	totalQuota := int64(0)
	totalCurrentUsed := int64(0)
	activeCount := 0
	days := float64(endTime-startTime+1) / 86400
	if days < 1 {
		days = 1
	}
	for _, sub := range subs {
		user, hasUser := users[sub.UserId]
		if !hasUser {
			continue
		}
		plan := plans[sub.PlanId]
		usage := userUsage[sub.UserId]
		usedPercent := 0.0
		if sub.AmountTotal > 0 {
			usedPercent = float64(sub.AmountUsed) / float64(sub.AmountTotal)
		}
		isActive := sub.Status == "active" && sub.EndTime > now
		if isActive {
			activeCount++
		}
		totalQuota += sub.AmountTotal
		totalCurrentUsed += sub.AmountUsed
		userRow := userRowsById[sub.UserId]
		if userRow == nil {
			userRow = &subscriptionAnalysisUserRow{
				UserId:       sub.UserId,
				Username:     user.Username,
				DisplayName:  user.DisplayName,
				Group:        user.Group,
				PeriodQuota:  usage.Quota,
				PeriodTokens: usage.TokenUsed,
				PeriodCalls:  usage.Requests,
				DailyQuota:   int64(float64(usage.Quota) / days),
			}
			userRowsById[sub.UserId] = userRow
		}
		userRow.SubscriptionCount++
		if isActive {
			userRow.ActiveSubscriptionCount++
		}
		userRow.AmountTotal += sub.AmountTotal
		userRow.AmountUsed += sub.AmountUsed
		userRow.Subscriptions = append(userRow.Subscriptions, subscriptionAnalysisSubscription{
			Id:          sub.Id,
			PlanId:      sub.PlanId,
			PlanTitle:   plan.Title,
			PriceAmount: plan.PriceAmount,
			Currency:    plan.Currency,
			Status:      sub.Status,
			Source:      sub.Source,
			StartTime:   sub.StartTime,
			EndTime:     sub.EndTime,
			AmountTotal: sub.AmountTotal,
			AmountUsed:  sub.AmountUsed,
			UsedPercent: usedPercent,
		})
		planRow := planRows[sub.PlanId]
		if planRow == nil {
			planRow = &subscriptionAnalysisPlanRow{PlanId: sub.PlanId, PlanTitle: plan.Title}
			planRows[sub.PlanId] = planRow
		}
		planRow.Subscribers++
		if sub.Status == "active" && sub.EndTime > now {
			planRow.ActiveSubscribers++
		}
		planRow.TotalRevenue += plan.PriceAmount
		planRow.TotalQuota += sub.AmountTotal
		planRow.CurrentUsedQuota += sub.AmountUsed
		planRow.PeriodConsumedQuota += usage.Quota
		planRow.AvgUsedPercent += usedPercent
	}
	userRows := make([]subscriptionAnalysisUserRow, 0, len(userRowsById))
	for _, userRow := range userRowsById {
		if userRow.AmountTotal > 0 {
			userRow.UsedPercent = float64(userRow.AmountUsed) / float64(userRow.AmountTotal)
		}
		sort.Slice(userRow.Subscriptions, func(i, j int) bool {
			return userRow.Subscriptions[i].StartTime > userRow.Subscriptions[j].StartTime
		})
		userRows = append(userRows, *userRow)
	}

	for _, plan := range planRows {
		if plan.Subscribers > 0 {
			plan.AvgUsedPercent = plan.AvgUsedPercent / float64(plan.Subscribers)
		}
	}

	daily := make([]subscriptionAnalysisDailyUsage, 0, len(dailyUsage))
	for _, item := range dailyUsage {
		daily = append(daily, *item)
	}
	sort.Slice(daily, func(i, j int) bool { return daily[i].Date < daily[j].Date })

	plansResult := make([]subscriptionAnalysisPlanRow, 0, len(planRows))
	for _, item := range planRows {
		plansResult = append(plansResult, *item)
	}
	sort.Slice(plansResult, func(i, j int) bool {
		return plansResult[i].PeriodConsumedQuota > plansResult[j].PeriodConsumedQuota
	})
	sort.Slice(userRows, func(i, j int) bool {
		return userRows[i].PeriodQuota > userRows[j].PeriodQuota
	})

	common.ApiSuccess(c, gin.H{
		"overview": gin.H{
			"subscriptions":        len(userRows),
			"active_subscriptions": activeCount,
			"total_quota":          totalQuota,
			"current_used_quota":   totalCurrentUsed,
			"period_quota": func() int64 {
				var v int64
				for _, d := range daily {
					v += d.Quota
				}
				return v
			}(),
			"period_tokens": func() int64 {
				var v int64
				for _, d := range daily {
					v += d.TokenUsed
				}
				return v
			}(),
			"period_requests": func() int64 {
				var v int64
				for _, d := range daily {
					v += d.Requests
				}
				return v
			}(),
		},
		"daily": daily,
		"users": userRows,
		"plans": plansResult,
	})
}

// ---- Admin: user subscription management ----

func AdminListUserSubscriptions(c *gin.Context) {
	userId, _ := strconv.Atoi(c.Param("id"))
	if userId <= 0 {
		common.ApiErrorMsg(c, "无效的用户ID")
		return
	}
	subs, err := model.GetAllUserSubscriptions(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, subs)
}

type AdminCreateUserSubscriptionRequest struct {
	PlanId int `json:"plan_id"`
}

type AdminExtendUserSubscriptionsRequest struct {
	SubscriptionIds []int `json:"subscription_ids"`
	Days            int   `json:"days"`
}

func AdminExtendUserSubscriptions(c *gin.Context) {
	userId, _ := strconv.Atoi(c.Param("id"))
	if userId <= 0 {
		common.ApiErrorMsg(c, "无效的用户ID")
		return
	}
	var req AdminExtendUserSubscriptionsRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.SubscriptionIds) == 0 || req.Days <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	result, err := model.AdminExtendUserSubscriptions(userId, req.SubscriptionIds, req.Days)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	adminId := c.GetInt("id")
	model.RecordLog(userId, model.LogTypeManage, fmt.Sprintf(
		"管理员 #%d 延长生效订阅 %d 天，订阅及到期时间变更：%v",
		adminId, req.Days, result,
	))
	common.ApiSuccess(c, gin.H{"updated": result})
}

func AdminListActiveUserSubscriptions(c *gin.Context) {
	rows, err := model.GetActiveSubscriptionsForAdmin()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, rows)
}

func AdminBatchExtendUserSubscriptions(c *gin.Context) {
	var req AdminExtendUserSubscriptionsRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.SubscriptionIds) == 0 || req.Days <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	result, err := model.AdminBatchExtendUserSubscriptions(req.SubscriptionIds, req.Days)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	adminId := c.GetInt("id")
	byUser := make(map[int][]model.SubscriptionExtension)
	for _, item := range result {
		byUser[item.UserId] = append(byUser[item.UserId], item)
	}
	for userId, items := range byUser {
		model.RecordLog(userId, model.LogTypeManage, fmt.Sprintf(
			"管理员 #%d 批量延长生效订阅 %d 天，订阅及到期时间变更：%v",
			adminId, req.Days, items,
		))
	}
	common.ApiSuccess(c, gin.H{
		"updated": result,
		"users":   len(byUser),
	})
}

// AdminCreateUserSubscription creates a new user subscription from a plan (no payment).
func AdminCreateUserSubscription(c *gin.Context) {
	userId, _ := strconv.Atoi(c.Param("id"))
	if userId <= 0 {
		common.ApiErrorMsg(c, "无效的用户ID")
		return
	}
	var req AdminCreateUserSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	msg, err := model.AdminBindSubscription(userId, req.PlanId, "")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}

// AdminInvalidateUserSubscription cancels a user subscription immediately.
func AdminInvalidateUserSubscription(c *gin.Context) {
	subId, _ := strconv.Atoi(c.Param("id"))
	if subId <= 0 {
		common.ApiErrorMsg(c, "无效的订阅ID")
		return
	}
	msg, err := model.AdminInvalidateUserSubscription(subId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}

// AdminDeleteUserSubscription hard-deletes a user subscription.
func AdminDeleteUserSubscription(c *gin.Context) {
	subId, _ := strconv.Atoi(c.Param("id"))
	if subId <= 0 {
		common.ApiErrorMsg(c, "无效的订阅ID")
		return
	}
	msg, err := model.AdminDeleteUserSubscription(subId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}
