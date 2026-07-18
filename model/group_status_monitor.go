package model

import (
	"time"

	"gorm.io/gorm/clause"
)

type GroupStatusMonitorSample struct {
	Id                 uint      `json:"id" gorm:"primaryKey"`
	GroupName          string    `json:"group" gorm:"column:group_name;type:varchar(64);uniqueIndex:idx_group_monitor_minute"`
	MinuteTimestamp    int64     `json:"minute_timestamp" gorm:"uniqueIndex:idx_group_monitor_minute;index"`
	Normal             bool      `json:"normal"`
	TotalChannels      int       `json:"total_channels"`
	EnabledChannels    int       `json:"enabled_channels"`
	DisabledChannels   int       `json:"disabled_channels"`
	AvailableModels    int       `json:"available_models"`
	TestedChannels     int       `json:"tested_channels"`
	SuccessfulChannels int       `json:"successful_channels"`
	FailedChannels     int       `json:"failed_channels"`
	ResponseTimeMs     int       `json:"response_time_ms"`
	PingMs             int       `json:"ping_ms"`
	CreatedAt          time.Time `json:"created_at"`
}

func SaveGroupStatusMonitorSamples(samples []GroupStatusMonitorSample) error {
	if len(samples) == 0 {
		return nil
	}
	return DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "group_name"}, {Name: "minute_timestamp"}},
		UpdateAll: true,
	}).Create(&samples).Error
}

func GetGroupStatusMonitorSamples(since int64) ([]GroupStatusMonitorSample, error) {
	var samples []GroupStatusMonitorSample
	err := DB.Where("minute_timestamp >= ?", since).
		Order("minute_timestamp asc").
		Find(&samples).Error
	return samples, err
}

func DeleteOldGroupStatusMonitorSamples(before int64) error {
	return DB.Where("minute_timestamp < ?", before).Delete(&GroupStatusMonitorSample{}).Error
}
