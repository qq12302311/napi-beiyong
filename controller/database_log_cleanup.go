package controller

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/performance_setting"
)

const databaseLogCleanupBatchSize = 1000

type DatabaseLogCleanupStatus struct {
	Running         bool   `json:"running"`
	Source          string `json:"source"`
	RetentionDays   int    `json:"retention_days"`
	Types           []int  `json:"types"`
	TargetTimestamp int64  `json:"target_timestamp"`
	Total           int64  `json:"total"`
	Deleted         int64  `json:"deleted"`
	Remaining       int64  `json:"remaining"`
	BatchSize       int    `json:"batch_size"`
	StartedAt       int64  `json:"started_at"`
	UpdatedAt       int64  `json:"updated_at"`
	FinishedAt      int64  `json:"finished_at"`
	Error           string `json:"error"`
}

var databaseLogCleanupState = struct {
	sync.Mutex
	status DatabaseLogCleanupStatus
}{}

func defaultDatabaseLogTypes() []int {
	return []int{
		model.LogTypeManage,
		model.LogTypeSystem,
		model.LogTypeError,
		model.LogTypeRefund,
	}
}

func normalizeLogTypes(logTypes []int) ([]int, error) {
	allowedTypes := map[int]bool{
		model.LogTypeManage: true,
		model.LogTypeSystem: true,
		model.LogTypeError:  true,
		model.LogTypeRefund: true,
	}
	protectedTypes := map[int]bool{
		model.LogTypeTopup:   true,
		model.LogTypeConsume: true,
	}
	seen := make(map[int]bool)
	normalized := make([]int, 0, len(logTypes))
	for _, logType := range logTypes {
		if protectedTypes[logType] {
			continue
		}
		if !allowedTypes[logType] {
			return nil, fmt.Errorf("invalid log type")
		}
		if seen[logType] {
			continue
		}
		seen[logType] = true
		normalized = append(normalized, logType)
	}
	if len(normalized) == 0 {
		return nil, fmt.Errorf("types is required")
	}
	return normalized, nil
}

func parseLogTypesValue(value string) ([]int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultDatabaseLogTypes(), nil
	}
	parts := strings.Split(value, ",")
	logTypes := make([]int, 0, len(parts))
	for _, part := range parts {
		logType, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("invalid log type")
		}
		logTypes = append(logTypes, logType)
	}
	return normalizeLogTypes(logTypes)
}

func getDatabaseLogCleanupStatus() DatabaseLogCleanupStatus {
	databaseLogCleanupState.Lock()
	defer databaseLogCleanupState.Unlock()
	status := databaseLogCleanupState.status
	if status.Types != nil {
		status.Types = append([]int(nil), status.Types...)
	}
	return status
}

func updateDatabaseLogCleanupStatus(update func(*DatabaseLogCleanupStatus)) {
	databaseLogCleanupState.Lock()
	defer databaseLogCleanupState.Unlock()
	update(&databaseLogCleanupState.status)
}

func startDatabaseLogCleanup(source string, retentionDays int, logTypes []int) (DatabaseLogCleanupStatus, bool, error) {
	if retentionDays < 1 || retentionDays > 3650 {
		return getDatabaseLogCleanupStatus(), false, fmt.Errorf("invalid retention_days, must be 1-3650")
	}
	normalizedTypes, err := normalizeLogTypes(logTypes)
	if err != nil {
		return getDatabaseLogCleanupStatus(), false, err
	}

	now := time.Now().Unix()
	targetTimestamp := model.GetDBTimestamp() - int64(retentionDays)*24*3600

	databaseLogCleanupState.Lock()
	if databaseLogCleanupState.status.Running {
		status := databaseLogCleanupState.status
		if status.Types != nil {
			status.Types = append([]int(nil), status.Types...)
		}
		databaseLogCleanupState.Unlock()
		return status, false, nil
	}
	databaseLogCleanupState.status = DatabaseLogCleanupStatus{
		Running:         true,
		Source:          source,
		RetentionDays:   retentionDays,
		Types:           append([]int(nil), normalizedTypes...),
		TargetTimestamp: targetTimestamp,
		BatchSize:       databaseLogCleanupBatchSize,
		StartedAt:       now,
		UpdatedAt:       now,
	}
	status := databaseLogCleanupState.status
	databaseLogCleanupState.Unlock()

	go runDatabaseLogCleanup(context.Background(), source, targetTimestamp, normalizedTypes)
	return status, true, nil
}

func runDatabaseLogCleanup(ctx context.Context, source string, targetTimestamp int64, logTypes []int) {
	common.SysLog(fmt.Sprintf("database log cleanup started: source=%s retention_target=%d types=%v", source, targetTimestamp, logTypes))
	total, err := model.CountOldLogByTypes(targetTimestamp, logTypes)
	if err != nil {
		finishDatabaseLogCleanup(err)
		return
	}
	updateDatabaseLogCleanupStatus(func(status *DatabaseLogCleanupStatus) {
		status.Total = total
		status.Remaining = total
		status.UpdatedAt = time.Now().Unix()
	})

	for {
		if ctx.Err() != nil {
			finishDatabaseLogCleanup(ctx.Err())
			return
		}
		count, err := model.DeleteOldLogBatchByTypes(ctx, targetTimestamp, logTypes, databaseLogCleanupBatchSize)
		if err != nil {
			finishDatabaseLogCleanup(err)
			return
		}
		if count == 0 {
			finishDatabaseLogCleanup(nil)
			return
		}
		updateDatabaseLogCleanupStatus(func(status *DatabaseLogCleanupStatus) {
			status.Deleted += count
			status.Remaining = status.Total - status.Deleted
			if status.Remaining < 0 {
				status.Remaining = 0
			}
			status.UpdatedAt = time.Now().Unix()
		})
		if count < databaseLogCleanupBatchSize {
			finishDatabaseLogCleanup(nil)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func finishDatabaseLogCleanup(err error) {
	updateDatabaseLogCleanupStatus(func(status *DatabaseLogCleanupStatus) {
		status.Running = false
		status.FinishedAt = time.Now().Unix()
		status.UpdatedAt = status.FinishedAt
		if err != nil {
			status.Error = err.Error()
		} else {
			status.Error = ""
			status.Remaining = 0
		}
	})
	status := getDatabaseLogCleanupStatus()
	if err != nil {
		common.SysLog(fmt.Sprintf("database log cleanup failed: source=%s deleted=%d error=%s", status.Source, status.Deleted, err.Error()))
	} else {
		common.SysLog(fmt.Sprintf("database log cleanup finished: source=%s deleted=%d", status.Source, status.Deleted))
	}
}

func StartDatabaseLogAutoCleanupTask() {
	if !common.IsMasterNode {
		return
	}
	go func() {
		time.Sleep(1 * time.Minute)
		for {
			setting := performance_setting.GetPerformanceSetting()
			intervalHours := setting.DatabaseLogAutoCleanupIntervalHours
			if intervalHours < 1 {
				intervalHours = 24
			}
			if setting.DatabaseLogAutoCleanupEnabled {
				logTypes, err := parseLogTypesValue(setting.DatabaseLogAutoCleanupTypes)
				if err != nil {
					common.SysLog("database log auto cleanup skipped: " + err.Error())
				} else {
					_, started, err := startDatabaseLogCleanup("auto", setting.DatabaseLogRetentionDays, logTypes)
					if err != nil {
						common.SysLog("database log auto cleanup failed to start: " + err.Error())
					} else if !started {
						common.SysLog("database log auto cleanup skipped: cleanup already running")
					}
				}
			}
			time.Sleep(time.Duration(intervalHours) * time.Hour)
		}
	}()
}
