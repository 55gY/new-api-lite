package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/dto"
	"github.com/55gY/new-api-lite/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type listModelsResponse struct {
	Success bool               `json:"success"`
	Data    []dto.OpenAIModels `json:"data"`
	Object  string             `json:"object"`
}

func setupModelListControllerTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	initModelListColumnNames(t)

	gin.SetMode(gin.TestMode)
	common.UsingSQLite = true
	common.RedisEnabled = false

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	model.LOG_DB = db

	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Channel{}, &model.Ability{}, &model.Model{}, &model.Vendor{}))

	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	return db
}

func initModelListColumnNames(t *testing.T) {
	t.Helper()

	originalIsMasterNode := common.IsMasterNode
	originalSQLitePath := common.SQLitePath
	originalUsingSQLite := common.UsingSQLite
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")
	defer func() {
		common.IsMasterNode = originalIsMasterNode
		common.SQLitePath = originalSQLitePath
		common.UsingSQLite = originalUsingSQLite
		if hadSQLDSN {
			require.NoError(t, os.Setenv("SQL_DSN", originalSQLDSN))
		} else {
			require.NoError(t, os.Unsetenv("SQL_DSN"))
		}
	}()

	common.IsMasterNode = false
	common.SQLitePath = fmt.Sprintf("file:%s_init?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	common.UsingSQLite = true
	require.NoError(t, os.Setenv("SQL_DSN", "local"))

	require.NoError(t, model.InitDB())
	if model.DB != nil {
		sqlDB, err := model.DB.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	}
}

func decodeListModelsResponse(t *testing.T, recorder *httptest.ResponseRecorder) map[string]struct{} {
	t.Helper()

	require.Equal(t, http.StatusOK, recorder.Code)
	var payload listModelsResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	require.True(t, payload.Success)
	require.Equal(t, "list", payload.Object)

	ids := make(map[string]struct{}, len(payload.Data))
	for _, item := range payload.Data {
		ids[item.Id] = struct{}{}
	}
	return ids
}

func TestListModelsIncludesEnabledModels(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.Create(&model.User{
		Id:       1001,
		Username: "model-list-user",
		Password: "password",
		Group:    "default",
		Status:   common.UserStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&model.Channel{
		Id:     1,
		Type:   constant.ChannelTypeOpenAI,
		Key:    "test-key",
		Name:   "enabled-model-list-channel",
		Status: common.ChannelStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: "zz-routing-visible-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-routing-empty-rule-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-routing-missing-rule-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-secondary-model", ChannelId: 1, Enabled: true},
	}).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	ctx.Set("id", 1001)

	ListModels(ctx, constant.ChannelTypeOpenAI)

	ids := decodeListModelsResponse(t, recorder)
	require.Contains(t, ids, "zz-routing-visible-model")
	require.Contains(t, ids, "zz-routing-empty-rule-model")
	require.Contains(t, ids, "zz-routing-missing-rule-model")
	require.Contains(t, ids, "zz-secondary-model")
}

func TestListModelsExcludesDisabledChannelsAndRestores(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.Create(&model.User{
		Id:       1002,
		Username: "model-list-status-user",
		Password: "password",
		Group:    "default",
		Status:   common.UserStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&[]model.Channel{
		{Id: 1, Type: constant.ChannelTypeOpenAI, Key: "enabled-key", Name: "enabled", Status: common.ChannelStatusEnabled},
		{Id: 2, Type: constant.ChannelTypeOpenAI, Key: "manual-key", Name: "manual", Status: common.ChannelStatusManuallyDisabled},
		{Id: 3, Type: constant.ChannelTypeOpenAI, Key: "auto-key", Name: "auto", Status: common.ChannelStatusAutoDisabled},
	}).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: "zz-status-enabled-model", ChannelId: 1, Status: common.ChannelStatusEnabled, Enabled: true},
		{Group: "default", Model: "zz-status-manual-model", ChannelId: 2, Status: common.ChannelStatusEnabled, Enabled: true},
		{Group: "default", Model: "zz-status-auto-model", ChannelId: 3, Status: common.ChannelStatusEnabled, Enabled: true},
	}).Error)

	listModels := func() map[string]struct{} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		ctx.Set("id", 1002)
		ListModels(ctx, constant.ChannelTypeOpenAI)
		return decodeListModelsResponse(t, recorder)
	}

	ids := listModels()
	require.Contains(t, ids, "zz-status-enabled-model")
	require.NotContains(t, ids, "zz-status-manual-model")
	require.NotContains(t, ids, "zz-status-auto-model")

	require.NoError(t, db.Model(&model.Channel{}).Where("id IN ?", []int{2, 3}).Update("status", common.ChannelStatusEnabled).Error)
	ids = listModels()
	require.Contains(t, ids, "zz-status-manual-model")
	require.Contains(t, ids, "zz-status-auto-model")
}

func TestAddChannelDefaultsToEnabledAndListsModels(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.Create(&model.User{
		Id:       1003,
		Username: "model-list-new-channel-user",
		Password: "password",
		Group:    "default",
		Status:   common.UserStatusEnabled,
	}).Error)

	requestBody, err := common.Marshal(AddChannelRequest{
		Mode: "single",
		Channel: &model.Channel{
			Type:   constant.ChannelTypeOpenAI,
			Key:    "new-channel-key",
			Name:   "new-enabled-channel",
			Models: "zz-new-channel-model",
			Group:  "default",
		},
	})
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/", strings.NewReader(string(requestBody)))
	AddChannel(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)

	var channel model.Channel
	require.NoError(t, db.Where("name = ?", "new-enabled-channel").First(&channel).Error)
	require.Equal(t, common.ChannelStatusEnabled, channel.Status)
	var ability model.Ability
	require.NoError(t, db.Where("channel_id = ? AND model = ?", channel.Id, "zz-new-channel-model").First(&ability).Error)
	require.True(t, ability.Enabled)

	listRecorder := httptest.NewRecorder()
	listContext, _ := gin.CreateTestContext(listRecorder)
	listContext.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	listContext.Set("id", 1003)
	ListModels(listContext, constant.ChannelTypeOpenAI)
	require.Contains(t, decodeListModelsResponse(t, listRecorder), "zz-new-channel-model")
}

func TestListModelsTokenLimitIncludesEnabledModels(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.Create(&model.Channel{
		Id:     1,
		Type:   constant.ChannelTypeOpenAI,
		Key:    "token-model-list-key",
		Name:   "token-model-list-channel",
		Status: common.ChannelStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: "zz-token-routing-visible-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-token-routing-empty-rule-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-token-routing-missing-rule-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-token-secondary-model", ChannelId: 1, Enabled: true},
	}).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	common.SetContextKey(ctx, constant.ContextKeyTokenModelLimitEnabled, true)
	common.SetContextKey(ctx, constant.ContextKeyTokenModelLimit, map[string]bool{
		"zz-token-routing-visible-model":      true,
		"zz-token-routing-empty-rule-model":   true,
		"zz-token-routing-missing-rule-model": true,
		"zz-token-secondary-model":            true,
		"zz-token-disabled-model":             true,
	})

	ListModels(ctx, constant.ChannelTypeOpenAI)

	ids := decodeListModelsResponse(t, recorder)
	require.Contains(t, ids, "zz-token-routing-visible-model")
	require.Contains(t, ids, "zz-token-routing-empty-rule-model")
	require.Contains(t, ids, "zz-token-routing-missing-rule-model")
	require.Contains(t, ids, "zz-token-secondary-model")
}

func TestAddAdvancedCustomChannelDefaultsToEnabledAndListsModels(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.Create(&model.User{
		Id:       1004,
		Username: "model-list-advanced-custom-user",
		Password: "password",
		Group:    "default",
		Status:   common.UserStatusEnabled,
	}).Error)

	otherSettings := `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/chat/completions","converter":"none"}]}}`
	requestBody, err := common.Marshal(AddChannelRequest{
		Mode: "single",
		Channel: &model.Channel{
			Type:          constant.ChannelTypeAdvancedCustom,
			Key:           "advanced-custom-key",
			Name:          "advanced-custom-channel",
			Models:        "zz-advanced-custom-model",
			Group:         "default",
			OtherSettings: otherSettings,
		},
	})
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/", strings.NewReader(string(requestBody)))
	AddChannel(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)

	var channel model.Channel
	require.NoError(t, db.Where("name = ?", "advanced-custom-channel").First(&channel).Error)
	require.Equal(t, common.ChannelStatusEnabled, channel.Status)
	settings := channel.GetOtherSettings()
	require.NotNil(t, settings.AdvancedCustom)
	require.Len(t, settings.AdvancedCustom.Routes, 1)
	assertAdvancedCustomRoute := settings.AdvancedCustom.Routes[0]
	require.Equal(t, "/v1/chat/completions", assertAdvancedCustomRoute.IncomingPath)
	var ability model.Ability
	require.NoError(t, db.Where("channel_id = ? AND model = ?", channel.Id, "zz-advanced-custom-model").First(&ability).Error)
	require.True(t, ability.Enabled)

	listRecorder := httptest.NewRecorder()
	listContext, _ := gin.CreateTestContext(listRecorder)
	listContext.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	listContext.Set("id", 1004)
	ListModels(listContext, constant.ChannelTypeAdvancedCustom)
	require.Contains(t, decodeListModelsResponse(t, listRecorder), "zz-advanced-custom-model")
}
