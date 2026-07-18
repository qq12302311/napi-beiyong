package controller

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupRelayRetryTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	common.UsingSQLite = true
	common.UsingMySQL = false
	common.UsingPostgreSQL = false
	common.RedisEnabled = false
	common.MemoryCacheEnabled = true

	dsn := "file:relay_retry_test?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite db: %v", err)
	}
	model.DB = db
	model.LOG_DB = db

	if err := db.AutoMigrate(&model.Channel{}, &model.Ability{}); err != nil {
		t.Fatalf("failed to migrate test tables: %v", err)
	}

	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	return db
}

func insertTestChannel(t *testing.T, db *gorm.DB, id int, name, group, modelName string) *model.Channel {
	t.Helper()

	weight := uint(1)
	priority := int64(0)
	autoBan := 0
	channel := &model.Channel{
		Id:          id,
		Type:        constant.ChannelTypeOpenAI,
		Key:         "test-key",
		Status:      common.ChannelStatusEnabled,
		Name:        name,
		Weight:      &weight,
		Priority:    &priority,
		AutoBan:     &autoBan,
		CreatedTime: int64(id),
		Models:      modelName,
		Group:       group,
	}
	if err := db.Create(channel).Error; err != nil {
		t.Fatalf("failed to create channel: %v", err)
	}
	if err := channel.AddAbilities(nil); err != nil {
		t.Fatalf("failed to add channel abilities: %v", err)
	}
	return channel
}

func TestGetChannelRetrySwitchesToFallbackGroup(t *testing.T) {
	setupRelayRetryTestDB(t)
	insertTestChannel(t, model.DB, 101, "primary-bad-group", "group2", "claude-3-5-sonnet")
	fallbackChannel := insertTestChannel(t, model.DB, 102, "fallback-good-group", "group1", "claude-3-5-sonnet")
	model.InitChannelCache()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	common.SetContextKey(ctx, constant.ContextKeyUsingGroup, "group2")
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	common.SetContextKey(ctx, constant.ContextKeyTokenFallbackGroups, []string{"group2", "group1"})
	common.SetContextKey(ctx, constant.ContextKeyFallbackGroupIndex, 0)
	common.SetContextKey(ctx, constant.ContextKeyAutoGroup, "group2")
	common.SetContextKey(ctx, constant.ContextKeyChannelId, 101)
	common.SetContextKey(ctx, constant.ContextKeyChannelName, "primary-bad-group")
	common.SetContextKey(ctx, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
	common.SetContextKey(ctx, constant.ContextKeyChannelAutoBan, false)
	common.SetContextKey(ctx, constant.ContextKeyChannelKey, "primary-key")
	common.SetContextKey(ctx, constant.ContextKeyOriginalModel, "claude-3-5-sonnet")
	ctx.Set("auto_ban", false)

	info := &relaycommon.RelayInfo{
		TokenGroup:      "group2",
		OriginModelName: "claude-3-5-sonnet",
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelId: 101, ChannelType: constant.ChannelTypeOpenAI},
	}

	retryParam := &service.RetryParam{
		Ctx:        ctx,
		TokenGroup: "group2",
		ModelName:  "claude-3-5-sonnet",
		Retry:      common.GetPointer(1),
	}

	channel, err := getChannel(ctx, info, retryParam)
	if err != nil {
		t.Fatalf("expected retry to select fallback group, got error: %v", err)
	}
	if channel == nil {
		t.Fatalf("expected retry to select fallback channel")
	}
	if channel.Id != fallbackChannel.Id {
		t.Fatalf("expected fallback channel %d, got %d", fallbackChannel.Id, channel.Id)
	}
	if got := common.GetContextKeyString(ctx, constant.ContextKeyAutoGroup); got != "group1" {
		t.Fatalf("expected auto_group to switch to group1, got %q", got)
	}
	if info.ChannelMeta == nil || info.ChannelMeta.ChannelId != fallbackChannel.Id {
		t.Fatalf("expected relay info channel meta to refresh to fallback channel %d, got %+v", fallbackChannel.Id, info.ChannelMeta)
	}
}
