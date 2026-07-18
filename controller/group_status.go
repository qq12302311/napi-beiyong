package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/tidwall/gjson"
)

type GroupStatusPoint struct {
	MinuteTimestamp    int64 `json:"minute_timestamp"`
	Normal             bool  `json:"normal"`
	Sampled            bool  `json:"sampled"`
	EnabledChannels    int   `json:"enabled_channels"`
	AvailableModels    int   `json:"available_models"`
	TestedChannels     int   `json:"tested_channels"`
	SuccessfulChannels int   `json:"successful_channels"`
	FailedChannels     int   `json:"failed_channels"`
	ResponseTimeMs     int   `json:"response_time_ms"`
	PingMs             int   `json:"ping_ms"`
}

type GroupStatusResponse struct {
	Group              string                         `json:"group"`
	TotalChannels      int                            `json:"total_channels"`
	EnabledChannels    int                            `json:"enabled_channels"`
	DisabledChannels   int                            `json:"disabled_channels"`
	AvailableModels    int                            `json:"available_models"`
	TestedChannels     int                            `json:"tested_channels"`
	SuccessfulChannels int                            `json:"successful_channels"`
	FailedChannels     int                            `json:"failed_channels"`
	ResponseTimeMs     int                            `json:"response_time_ms"`
	PingMs             int                            `json:"ping_ms"`
	Uptime             float64                        `json:"uptime"`
	Status             string                         `json:"status"`
	LastTestTime       int64                          `json:"last_test_time"`
	Models             []string                       `json:"models"`
	ChannelTypes       []model.GroupChannelTypeStatus `json:"channel_types"`
	StatusHistory      []GroupStatusPoint             `json:"status_history"`
}

var (
	groupStatusHistoryMu         sync.Mutex
	groupStatusHistoryByGroup    = make(map[string][]GroupStatusPoint)
	groupStatusHistoryLastMinute int64
	groupStatusPingMu            sync.Mutex
	groupStatusPingCache         = make(map[string]groupStatusPingCacheItem)
	groupStatusMonitorOnce       sync.Once
	groupStatusMonitorMu         sync.RWMutex
	groupStatusMonitorRunning    bool
	groupStatusMonitorLastRun    int64
	groupStatusMonitorNextRun    int64
)

const (
	groupStatusHistoryLimit       = 60 * 24 * 30
	groupStatusMaxDays            = 30
	groupStatusDefaultDays        = 7
	groupStatusTimelineBuckets    = 60
	groupStatusPingTimeout        = 3 * time.Second
	groupStatusPingCacheTTL       = 55 * time.Second
	groupStatusMaxPingTargets     = 8
	groupStatusSampleRetentionDay = 31
	groupStatusSampleConcurrency  = 8
	groupStatusSampleMaxWait      = 50 * time.Second
	groupStatusProbePrompt        = "Reply only: OK"
	groupStatusProbeJSONPath      = "choices.0.message.content"
	groupStatusProbeExpectedValue = "OK"
)

type groupStatusPingCacheItem struct {
	ms        int
	ok        bool
	expiresAt time.Time
}

type groupStatusBucket struct {
	count           int
	normalCount     int
	enabled         int
	models          int
	responseSum     int
	responseCount   int
	pingSum         int
	pingCount       int
	tested          int
	successful      int
	failed          int
	minuteTimestamp int64
}

type groupStatusTestAggregate struct {
	normal             bool
	testedChannels     int
	successfulChannels int
	failedChannels     int
	responseTimeMs     int
}

type groupStatusCollectedSample struct {
	group  string
	point  GroupStatusPoint
	sample model.GroupStatusMonitorSample
}

func groupStatusChannelTestModels(channel *model.Channel, summary model.GroupStatusSummary) []string {
	modelSet := make(map[string]struct{})
	models := make([]string, 0, len(summary.Models)+len(channel.GetModels())+1)
	addModel := func(modelName string) {
		modelName = strings.TrimSpace(modelName)
		if modelName == "" {
			return
		}
		if _, exists := modelSet[modelName]; exists {
			return
		}
		modelSet[modelName] = struct{}{}
		models = append(models, modelName)
	}

	if channel.TestModel != nil {
		addModel(*channel.TestModel)
	}
	for i := len(summary.Models) - 1; i >= 0; i-- {
		modelName := summary.Models[i]
		if model.IsChannelEnabledForGroupModel(summary.Group, modelName, channel.Id) {
			addModel(modelName)
		}
	}
	for _, modelName := range channel.GetModels() {
		addModel(modelName)
	}
	if len(models) == 0 {
		addModel("gpt-4o-mini")
	}
	return models
}

func testGroupStatusChannel(channel *model.Channel, summary model.GroupStatusSummary) (bool, int64) {
	var elapsed int64
	for _, testModel := range groupStatusChannelTestModels(channel, summary) {
		tik := time.Now()
		result := testChannelWithPrompt(channel, testModel, "", false, groupStatusProbePrompt)
		elapsed = time.Since(tik).Milliseconds()
		channel.UpdateResponseTime(elapsed)

		if result.localErr == nil && result.newAPIError == nil && validateGroupStatusProbeResponse(result.responseBody) == nil {
			return true, elapsed
		}
	}
	return false, elapsed
}

func validateGroupStatusProbeResponse(respBody []byte) error {
	body := strings.TrimSpace(string(respBody))
	if body == "" {
		return fmt.Errorf("empty probe response")
	}

	result := gjson.Get(body, groupStatusProbeJSONPath)
	if !result.Exists() {
		return fmt.Errorf("probe response missing JSON path %s", groupStatusProbeJSONPath)
	}
	actual := strings.TrimSpace(result.String())
	if actual != groupStatusProbeExpectedValue {
		return fmt.Errorf("probe response %s = %q, expected %q", groupStatusProbeJSONPath, actual, groupStatusProbeExpectedValue)
	}
	return nil
}

func isGroupNormal(summary model.GroupStatusSummary) bool {
	return summary.EnabledChannels > 0 && summary.AvailableModels > 0
}

func getGroupStatus(summary model.GroupStatusSummary) string {
	if !isGroupNormal(summary) {
		return "outage"
	}
	if summary.DisabledChannels > 0 || summary.EnabledChannels < summary.TotalChannels {
		return "degraded"
	}
	return "operational"
}

func resolveSummaryHealthMeta(summary model.GroupStatusSummary) (string, bool, string) {
	status := getGroupStatus(summary)
	switch status {
	case "outage":
		return "abnormal", false, "当前分组没有启用渠道或可用模型"
	case "degraded":
		return "partial", false, "当前分组存在异常渠道，分组监控显示为部分异常"
	default:
		return "normal", true, ""
	}
}

func getGroupStatusFromSample(sample *model.GroupStatusMonitorSample, summary model.GroupStatusSummary) string {
	if sample == nil || sample.TestedChannels == 0 {
		return getGroupStatus(summary)
	}
	if sample.SuccessfulChannels == sample.TestedChannels {
		return "operational"
	}
	if sample.SuccessfulChannels > 0 {
		return "degraded"
	}
	return "outage"
}

func getGroupStatusMonitorGroupSet() map[string]struct{} {
	raw := strings.TrimSpace(common.GroupStatusMonitorGroups)
	if raw == "" || raw == "[]" {
		return nil
	}

	groups := make([]string, 0)
	if strings.HasPrefix(raw, "[") {
		_ = json.Unmarshal([]byte(raw), &groups)
	} else {
		groups = strings.Split(raw, ",")
	}

	groupSet := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group != "" {
			groupSet[group] = struct{}{}
		}
	}
	if len(groupSet) == 0 {
		return nil
	}
	return groupSet
}

func filterGroupStatusSummaries(summaries []model.GroupStatusSummary) []model.GroupStatusSummary {
	groupSet := getGroupStatusMonitorGroupSet()
	if len(groupSet) == 0 {
		return summaries
	}

	filtered := make([]model.GroupStatusSummary, 0, len(summaries))
	for _, summary := range summaries {
		if _, ok := groupSet[summary.Group]; ok {
			filtered = append(filtered, summary)
		}
	}
	return filtered
}

func normalizePingTarget(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String(), true
}

func pingEndpoint(raw string) (int, bool) {
	target, ok := normalizePingTarget(raw)
	if !ok {
		return 0, false
	}

	now := time.Now()
	groupStatusPingMu.Lock()
	if cached, exists := groupStatusPingCache[target]; exists && now.Before(cached.expiresAt) {
		groupStatusPingMu.Unlock()
		return cached.ms, cached.ok
	}
	groupStatusPingMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), groupStatusPingTimeout)
	defer cancel()

	parsed, err := url.Parse(target)
	if err != nil {
		return 0, false
	}
	port := parsed.Port()
	if port == "" {
		if parsed.Scheme == "http" {
			port = "80"
		} else {
			port = "443"
		}
	}
	address := net.JoinHostPort(parsed.Hostname(), port)

	dialer := &net.Dialer{Timeout: groupStatusPingTimeout}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", address)
	ms := int(time.Since(start).Milliseconds())
	if conn != nil {
		_ = conn.Close()
	}
	ok = err == nil

	groupStatusPingMu.Lock()
	groupStatusPingCache[target] = groupStatusPingCacheItem{
		ms:        ms,
		ok:        ok,
		expiresAt: now.Add(groupStatusPingCacheTTL),
	}
	groupStatusPingMu.Unlock()

	return ms, ok
}

func getGroupPingMs(targets []string) int {
	if len(targets) == 0 {
		return 0
	}
	limit := len(targets)
	if limit > groupStatusMaxPingTargets {
		limit = groupStatusMaxPingTargets
	}

	total := 0
	count := 0
	for _, target := range targets[:limit] {
		if ms, ok := pingEndpoint(target); ok && ms > 0 {
			total += ms
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return total / count
}

func testGroupChannels(summary model.GroupStatusSummary) groupStatusTestAggregate {
	aggregate := groupStatusTestAggregate{
		normal: isGroupNormal(summary),
	}

	channelIds := lo.Uniq(summary.ChannelIds)
	if len(channelIds) == 0 {
		return aggregate
	}

	responseTimeTotal := 0
	for _, channelId := range channelIds {
		channel, err := model.CacheGetChannel(channelId)
		if err != nil {
			channel, err = model.GetChannelById(channelId, true)
		}
		if err != nil || channel == nil {
			aggregate.failedChannels++
			continue
		}

		aggregate.testedChannels++
		ok, milliseconds := testGroupStatusChannel(channel, summary)
		if ok {
			aggregate.successfulChannels++
			responseTimeTotal += int(milliseconds)
			continue
		}
		aggregate.failedChannels++
	}

	if aggregate.successfulChannels > 0 {
		aggregate.responseTimeMs = responseTimeTotal / aggregate.successfulChannels
	}
	aggregate.normal = aggregate.testedChannels > 0 && aggregate.successfulChannels == aggregate.testedChannels
	return aggregate
}

func appendGroupStatusHistory(group string, point GroupStatusPoint) {
	history := append(groupStatusHistoryByGroup[group], point)
	if len(history) > groupStatusHistoryLimit {
		history = history[len(history)-groupStatusHistoryLimit:]
	}
	groupStatusHistoryByGroup[group] = history
}

func recordGroupStatusHistory(summaries []model.GroupStatusSummary) error {
	currentMinute := time.Now().Unix() / 60
	timestamp := currentMinute * 60

	groupStatusHistoryMu.Lock()
	if groupStatusHistoryLastMinute == currentMinute {
		groupStatusHistoryMu.Unlock()
		return nil
	}
	groupStatusHistoryLastMinute = currentMinute
	groupStatusHistoryMu.Unlock()

	results := make(chan groupStatusCollectedSample, len(summaries))
	sem := make(chan struct{}, groupStatusSampleConcurrency)
	var wg sync.WaitGroup

	for _, summary := range summaries {
		summary := summary
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			testAggregate := testGroupChannels(summary)
			pingMs := getGroupPingMs(summary.PingTargets)
			responseTimeMs := summary.ResponseTimeMs
			if testAggregate.responseTimeMs > 0 {
				responseTimeMs = testAggregate.responseTimeMs
			}
			point := GroupStatusPoint{
				MinuteTimestamp:    timestamp,
				Normal:             testAggregate.normal,
				Sampled:            true,
				EnabledChannels:    summary.EnabledChannels,
				AvailableModels:    summary.AvailableModels,
				TestedChannels:     testAggregate.testedChannels,
				SuccessfulChannels: testAggregate.successfulChannels,
				FailedChannels:     testAggregate.failedChannels,
				ResponseTimeMs:     responseTimeMs,
				PingMs:             pingMs,
			}
			results <- groupStatusCollectedSample{
				group: summary.Group,
				point: point,
				sample: model.GroupStatusMonitorSample{
					GroupName:          summary.Group,
					MinuteTimestamp:    timestamp,
					Normal:             point.Normal,
					TotalChannels:      summary.TotalChannels,
					EnabledChannels:    summary.EnabledChannels,
					DisabledChannels:   summary.DisabledChannels,
					AvailableModels:    summary.AvailableModels,
					TestedChannels:     point.TestedChannels,
					SuccessfulChannels: point.SuccessfulChannels,
					FailedChannels:     point.FailedChannels,
					ResponseTimeMs:     point.ResponseTimeMs,
					PingMs:             point.PingMs,
				},
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
		close(results)
	}()

	var firstErr error
	timeout := time.NewTimer(groupStatusSampleMaxWait)
	defer timeout.Stop()

	for remaining := len(summaries); remaining > 0; {
		select {
		case result, ok := <-results:
			if !ok {
				remaining = 0
				continue
			}
			remaining--
			groupStatusHistoryMu.Lock()
			appendGroupStatusHistory(result.group, result.point)
			groupStatusHistoryMu.Unlock()

			if err := model.SaveGroupStatusMonitorSamples([]model.GroupStatusMonitorSample{result.sample}); err != nil && firstErr == nil {
				firstErr = err
			}
		case <-done:
			remaining = 0
		case <-timeout.C:
			if firstErr == nil {
				firstErr = nil
			}
			common.SysLog("group status monitor sample timed out; unfinished groups will be retried in next minute")
			remaining = 0
		}
	}
	if firstErr != nil {
		return firstErr
	}
	before := time.Now().AddDate(0, 0, -groupStatusSampleRetentionDay).Unix()
	_ = model.DeleteOldGroupStatusMonitorSamples(before)
	return nil
}

func compressGroupStatusSamples(samples []model.GroupStatusMonitorSample, startTimestamp int64, endTimestamp int64) ([]GroupStatusPoint, float64) {
	if endTimestamp <= startTimestamp {
		return []GroupStatusPoint{}, 0
	}
	bucketSeconds := (endTimestamp - startTimestamp) / groupStatusTimelineBuckets
	if bucketSeconds <= 0 {
		bucketSeconds = 60
	}

	buckets := make([]groupStatusBucket, groupStatusTimelineBuckets)
	for i := range buckets {
		buckets[i].minuteTimestamp = startTimestamp + int64(i)*bucketSeconds
	}

	totalSamples := 0
	normalSamples := 0
	for _, sample := range samples {
		if sample.MinuteTimestamp < startTimestamp || sample.MinuteTimestamp > endTimestamp {
			continue
		}
		index := int((sample.MinuteTimestamp - startTimestamp) / bucketSeconds)
		if index < 0 {
			continue
		}
		if index >= groupStatusTimelineBuckets {
			index = groupStatusTimelineBuckets - 1
		}

		bucket := &buckets[index]
		bucket.count++
		bucket.enabled += sample.EnabledChannels
		bucket.models += sample.AvailableModels
		if sample.Normal {
			bucket.normalCount++
			normalSamples++
		}
		if sample.ResponseTimeMs > 0 {
			bucket.responseSum += sample.ResponseTimeMs
			bucket.responseCount++
		}
		if sample.PingMs > 0 {
			bucket.pingSum += sample.PingMs
			bucket.pingCount++
		}
		bucket.tested += sample.TestedChannels
		bucket.successful += sample.SuccessfulChannels
		bucket.failed += sample.FailedChannels
		totalSamples++
	}

	points := make([]GroupStatusPoint, 0, groupStatusTimelineBuckets)
	for _, bucket := range buckets {
		point := GroupStatusPoint{
			MinuteTimestamp: bucket.minuteTimestamp,
			Sampled:         bucket.count > 0,
			Normal:          bucket.count > 0 && bucket.normalCount == bucket.count,
		}
		if bucket.count > 0 {
			point.EnabledChannels = bucket.enabled / bucket.count
			point.AvailableModels = bucket.models / bucket.count
			point.TestedChannels = bucket.tested / bucket.count
			point.SuccessfulChannels = bucket.successful / bucket.count
			point.FailedChannels = bucket.failed / bucket.count
		}
		if bucket.responseCount > 0 {
			point.ResponseTimeMs = bucket.responseSum / bucket.responseCount
		}
		if bucket.pingCount > 0 {
			point.PingMs = bucket.pingSum / bucket.pingCount
		}
		points = append(points, point)
	}

	if totalSamples == 0 {
		return points, 0
	}
	return points, float64(normalSamples) * 100 / float64(totalSamples)
}

func buildGroupStatusResponse(summaries []model.GroupStatusSummary, samples []model.GroupStatusMonitorSample, days int) []GroupStatusResponse {
	samplesByGroup := make(map[string][]model.GroupStatusMonitorSample)
	for _, sample := range samples {
		samplesByGroup[sample.GroupName] = append(samplesByGroup[sample.GroupName], sample)
	}

	groupStatusHistoryMu.Lock()
	memoryHistory := make(map[string][]GroupStatusPoint, len(groupStatusHistoryByGroup))
	for group, history := range groupStatusHistoryByGroup {
		historyCopy := make([]GroupStatusPoint, len(history))
		copy(historyCopy, history)
		memoryHistory[group] = historyCopy
	}
	groupStatusHistoryMu.Unlock()

	result := make([]GroupStatusResponse, 0, len(summaries))
	for _, summary := range summaries {
		groupSamples := samplesByGroup[summary.Group]
		history := buildRecentGroupStatusHistory(groupSamples)
		uptime := calculateGroupStatusUptime(groupSamples)
		var latestSample *model.GroupStatusMonitorSample
		if len(groupSamples) > 0 {
			latestSample = &groupSamples[len(groupSamples)-1]
		}
		if len(groupSamples) == 0 {
			history = memoryHistory[summary.Group]
			normalCount := 0
			for _, point := range history {
				if point.Sampled && point.Normal {
					normalCount++
				}
			}
			if len(history) > 0 {
				uptime = float64(normalCount) * 100 / float64(len(history))
			}
		}

		pingMs := 0
		responseTimeMs := summary.ResponseTimeMs
		testedChannels := 0
		successfulChannels := 0
		failedChannels := 0
		if latestSample != nil {
			responseTimeMs = latestSample.ResponseTimeMs
			testedChannels = latestSample.TestedChannels
			successfulChannels = latestSample.SuccessfulChannels
			failedChannels = latestSample.FailedChannels
		}
		lastTestTime := summary.LastTestTime
		if latestSample != nil && latestSample.MinuteTimestamp > lastTestTime {
			lastTestTime = latestSample.MinuteTimestamp
		}
		for i := len(groupSamples) - 1; i >= 0; i-- {
			if groupSamples[i].PingMs > 0 {
				pingMs = groupSamples[i].PingMs
				break
			}
		}
		if pingMs == 0 {
			for i := len(memoryHistory[summary.Group]) - 1; i >= 0; i-- {
				if memoryHistory[summary.Group][i].PingMs > 0 {
					pingMs = memoryHistory[summary.Group][i].PingMs
					break
				}
			}
		}

		result = append(result, GroupStatusResponse{
			Group:              summary.Group,
			TotalChannels:      summary.TotalChannels,
			EnabledChannels:    summary.EnabledChannels,
			DisabledChannels:   summary.DisabledChannels,
			AvailableModels:    summary.AvailableModels,
			TestedChannels:     testedChannels,
			SuccessfulChannels: successfulChannels,
			FailedChannels:     failedChannels,
			ResponseTimeMs:     responseTimeMs,
			PingMs:             pingMs,
			Uptime:             uptime,
			Status:             getGroupStatusFromSample(latestSample, summary),
			LastTestTime:       lastTestTime,
			Models:             summary.Models,
			ChannelTypes:       summary.ChannelTypes,
			StatusHistory:      history,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Group < result[j].Group
	})

	return result
}

func buildRecentGroupStatusHistory(samples []model.GroupStatusMonitorSample) []GroupStatusPoint {
	if len(samples) > groupStatusTimelineBuckets {
		samples = samples[len(samples)-groupStatusTimelineBuckets:]
	}

	points := make([]GroupStatusPoint, 0, len(samples))
	for _, sample := range samples {
		points = append(points, GroupStatusPoint{
			MinuteTimestamp:    sample.MinuteTimestamp,
			Normal:             sample.Normal,
			Sampled:            true,
			EnabledChannels:    sample.EnabledChannels,
			AvailableModels:    sample.AvailableModels,
			TestedChannels:     sample.TestedChannels,
			SuccessfulChannels: sample.SuccessfulChannels,
			FailedChannels:     sample.FailedChannels,
			ResponseTimeMs:     sample.ResponseTimeMs,
			PingMs:             sample.PingMs,
		})
	}
	return points
}

func calculateGroupStatusUptime(samples []model.GroupStatusMonitorSample) float64 {
	if len(samples) == 0 {
		return 0
	}

	normalCount := 0
	for _, sample := range samples {
		if sample.Normal {
			normalCount++
		}
	}
	return float64(normalCount) * 100 / float64(len(samples))
}

func latestGroupStatusSampleTime(samples []model.GroupStatusMonitorSample) int64 {
	var latest int64
	for _, sample := range samples {
		if sample.MinuteTimestamp > latest {
			latest = sample.MinuteTimestamp
		}
	}
	return latest
}

func getGroupStatusMonitorMeta() (int64, int64, bool, int) {
	groupStatusMonitorMu.RLock()
	defer groupStatusMonitorMu.RUnlock()

	seconds := 0
	if groupStatusMonitorNextRun > 0 {
		seconds = int(groupStatusMonitorNextRun - time.Now().Unix())
		if seconds < 0 {
			seconds = 0
		}
	}
	return groupStatusMonitorLastRun, groupStatusMonitorNextRun, groupStatusMonitorRunning, seconds
}

func setGroupStatusMonitorNextRun(nextRun int64) {
	groupStatusMonitorMu.Lock()
	groupStatusMonitorNextRun = nextRun
	groupStatusMonitorMu.Unlock()
}

func collectGroupStatusMonitorSample() {
	if !common.GroupStatusMonitorEnabled || !common.IsMasterNode {
		return
	}

	groupStatusMonitorMu.Lock()
	if groupStatusMonitorRunning {
		groupStatusMonitorMu.Unlock()
		return
	}
	groupStatusMonitorRunning = true
	groupStatusMonitorMu.Unlock()

	defer func() {
		groupStatusMonitorMu.Lock()
		groupStatusMonitorRunning = false
		groupStatusMonitorLastRun = time.Now().Unix()
		groupStatusMonitorMu.Unlock()
	}()

	groupStatus, err := model.GetAllGroupStatusSummaries()
	if err != nil {
		common.SysLog("failed to get group status summaries: " + err.Error())
		return
	}
	groupStatus = filterGroupStatusSummaries(groupStatus)

	if err := recordGroupStatusHistory(groupStatus); err != nil {
		common.SysLog("failed to save group status monitor samples: " + err.Error())
	}
}

func nextGroupStatusSampleTime(now time.Time) time.Time {
	return now.Truncate(time.Minute).Add(time.Minute)
}

func StartGroupStatusMonitorTask() {
	if !common.IsMasterNode {
		return
	}
	groupStatusMonitorOnce.Do(func() {
		go func() {
			collectGroupStatusMonitorSample()
			for {
				nextRun := nextGroupStatusSampleTime(time.Now())
				setGroupStatusMonitorNextRun(nextRun.Unix())
				time.Sleep(time.Until(nextRun))
				collectGroupStatusMonitorSample()
			}
		}()
	})
}

func getGroupStatusDays(c *gin.Context) int {
	days, err := strconv.Atoi(c.DefaultQuery("days", strconv.Itoa(groupStatusDefaultDays)))
	if err != nil {
		return groupStatusDefaultDays
	}
	switch days {
	case 7, 15, 30:
		return days
	default:
		if days < 1 {
			return groupStatusDefaultDays
		}
		if days > groupStatusMaxDays {
			return groupStatusMaxDays
		}
		return days
	}
}

func GetGroupStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")

	if !common.GroupStatusMonitorEnabled {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "分组监控未开启",
		})
		return
	}

	groupStatus, err := model.GetAllGroupStatusSummaries()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	groupStatus = filterGroupStatusSummaries(groupStatus)

	days := getGroupStatusDays(c)
	since := time.Now().AddDate(0, 0, -days).Unix()
	samples, err := model.GetGroupStatusMonitorSamples(since)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	lastSampleTime, nextSampleTime, sampling, nextRefreshSeconds := getGroupStatusMonitorMeta()
	if latestSampleTime := latestGroupStatusSampleTime(samples); latestSampleTime > lastSampleTime {
		lastSampleTime = latestSampleTime
	}

	c.JSON(http.StatusOK, gin.H{
		"success":              true,
		"message":              "",
		"data":                 buildGroupStatusResponse(groupStatus, samples, days),
		"days":                 days,
		"last_sample_time":     lastSampleTime,
		"next_sample_time":     nextSampleTime,
		"next_refresh_seconds": nextRefreshSeconds,
		"sampling":             sampling,
	})
}
