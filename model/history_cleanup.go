package model

import "time"

type CleanupRowsResult struct {
	Table       string `json:"table"`
	DeletedRows int64  `json:"deleted_rows"`
}

func CleanupMonitorHistory(olderThanSeconds int64) ([]CleanupRowsResult, error) {
	if olderThanSeconds <= 0 {
		olderThanSeconds = 7 * 24 * 3600
	}
	cutoffUnix := GetDBTimestamp() - olderThanSeconds
	cutoffTime := time.Unix(cutoffUnix, 0)

	queries := []struct {
		table string
		sql   string
		arg   any
	}{
		{
			table: "group_status_monitor_samples",
			sql:   "DELETE FROM group_status_monitor_samples WHERE created_at < ?",
			arg:   cutoffTime,
		},
		{
			table: "group_status_snapshots",
			sql:   "DELETE FROM group_status_snapshots WHERE created_at < ?",
			arg:   cutoffUnix,
		},
		{
			table: "group_channel_probe_snapshots",
			sql:   "DELETE FROM group_channel_probe_snapshots WHERE created_at < ?",
			arg:   cutoffUnix,
		},
		{
			table: "group_model_probe_snapshots",
			sql:   "DELETE FROM group_model_probe_snapshots WHERE created_at < ?",
			arg:   cutoffUnix,
		},
		{
			table: "group_stability_dailies",
			sql:   "DELETE FROM group_stability_dailies WHERE day_timestamp < ?",
			arg:   cutoffUnix,
		},
	}

	results := make([]CleanupRowsResult, 0, len(queries))
	for _, query := range queries {
		if !DB.Migrator().HasTable(query.table) {
			results = append(results, CleanupRowsResult{
				Table:       query.table,
				DeletedRows: 0,
			})
			continue
		}
		res := DB.Exec(query.sql, query.arg)
		if res.Error != nil {
			return results, res.Error
		}
		results = append(results, CleanupRowsResult{
			Table:       query.table,
			DeletedRows: res.RowsAffected,
		})
	}
	return results, nil
}
