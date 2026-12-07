package model

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/55gY/new-api-lite/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type legacyLiteUser struct {
	Id              int            `gorm:"primaryKey"`
	Username        string         `gorm:"unique;index"`
	Password        string         `gorm:"not null"`
	DisplayName     string         `gorm:"index"`
	Role            int            `gorm:"default:1"`
	Status          int            `gorm:"default:1"`
	Email           string         `gorm:"index"`
	AccessToken     *string        `gorm:"column:access_token;uniqueIndex"`
	RequestCount    int            `gorm:"default:0"`
	Group           string         `gorm:"default:'default'"`
	AffCode         string         `gorm:"column:aff_code;uniqueIndex"`
	AffCount        int            `gorm:"column:aff_count;default:0"`
	InviterId       int            `gorm:"column:inviter_id;index"`
	DeletedAt       gorm.DeletedAt `gorm:"index"`
	Setting         string         `gorm:"column:setting"`
	Remark          string
	CreatedAt       int64 `gorm:"column:created_at"`
	LastLoginAt     int64 `gorm:"column:last_login_at"`
	Quota           int
	UsedQuota       int
	AffQuota        int
	AffHistoryQuota int `gorm:"column:aff_history"`
}

func (legacyLiteUser) TableName() string { return "users" }

type legacyLiteToken struct {
	Id             int `gorm:"primaryKey"`
	Key            string
	RemainQuota    int
	UnlimitedQuota bool
	UsedQuota      int
}

func (legacyLiteToken) TableName() string { return "tokens" }

type legacyLiteLog struct {
	Id    int `gorm:"primaryKey"`
	Quota int
}

func (legacyLiteLog) TableName() string { return "logs" }

type legacyLiteQuotaData struct {
	Id        int `gorm:"primaryKey"`
	TokenUsed int
	Count     int
	Quota     int
}

func (legacyLiteQuotaData) TableName() string { return "quota_data" }

type legacyLiteChannel struct {
	Id                 int `gorm:"primaryKey"`
	Key                string
	UsedQuota          int64
	Balance            float64
	BalanceUpdatedTime int64
}

func (legacyLiteChannel) TableName() string { return "channels" }

type legacyLiteOption struct {
	Key   string `gorm:"primaryKey"`
	Value string
}

func (legacyLiteOption) TableName() string { return "options" }

func TestMigrateLegacyLiteSchemaPreservesTokensAndCreatesBackup(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&legacyLiteUser{},
		&legacyLiteToken{},
		&legacyLiteLog{},
		&legacyLiteQuotaData{},
		&legacyLiteChannel{},
		&legacyLiteOption{},
	))
	require.NoError(t, db.Create(&legacyLiteUser{Id: 1, Username: "legacy-user", Password: "password", Quota: 100, UsedQuota: 99, AffQuota: 7, AffHistoryQuota: 8}).Error)
	require.NoError(t, db.Create(&legacyLiteToken{Id: 1, Key: "preserve-token", RemainQuota: 10, UnlimitedQuota: true, UsedQuota: 5}).Error)
	require.NoError(t, db.Create(&legacyLiteLog{Id: 1, Quota: 42}).Error)
	require.NoError(t, db.Create(&legacyLiteQuotaData{Id: 1, TokenUsed: 321, Count: 2, Quota: 42}).Error)
	require.NoError(t, db.Create(&legacyLiteChannel{Id: 1, Key: "legacy-channel-key", UsedQuota: 654, Balance: 12.34, BalanceUpdatedTime: 123456}).Error)
	for _, key := range legacyLiteOptionKeys {
		require.NoError(t, db.Create(&legacyLiteOption{Key: key, Value: "retired"}).Error)
	}
	for _, prefix := range legacyLiteOptionPrefixes {
		require.NoError(t, db.Create(&legacyLiteOption{Key: prefix + "retired", Value: "retired"}).Error)
	}
	require.NoError(t, db.Create(&legacyLiteOption{Key: "SystemName", Value: "New API Lite"}).Error)

	require.NoError(t, migrateLegacyLiteSchemaFor(db, dbPath))

	backups, err := filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
	backupInfo, err := os.Stat(backups[0])
	require.NoError(t, err)
	require.NotZero(t, backupInfo.Size())

	for table, columns := range legacyLiteColumns {
		for _, column := range columns {
			require.Falsef(t, db.Migrator().HasColumn(table, column), "%s.%s should be removed", table, column)
		}
	}
	require.False(t, db.Migrator().HasTable("quota_data"))
	require.True(t, db.Migrator().HasTable("usage_data"))
	require.True(t, db.Migrator().HasColumn("channels", "used_tokens"))

	var token struct{ Key string }
	require.NoError(t, db.Table("tokens").Where("id = ?", 1).First(&token).Error)
	require.Equal(t, "preserve-token", token.Key)
	var usage struct {
		TokenUsed int
		Count     int
	}
	require.NoError(t, db.Table("usage_data").Where("id = ?", 1).First(&usage).Error)
	require.Equal(t, 321, usage.TokenUsed)
	require.Equal(t, 2, usage.Count)
	var usedTokens int64
	require.NoError(t, db.Table("channels").Select("used_tokens").Where("id = ?", 1).Scan(&usedTokens).Error)
	require.Equal(t, int64(654), usedTokens)
	var optionCount int64
	for _, key := range legacyLiteOptionKeys {
		optionCount = 0
		require.NoErrorf(t, db.Table("options").Where("`key` = ?", key).Count(&optionCount).Error, "count option %s", key)
		require.Zerof(t, optionCount, "legacy option %s should be removed", key)
	}
	for _, prefix := range legacyLiteOptionPrefixes {
		optionCount = 0
		require.NoErrorf(t, db.Table("options").Where("`key` LIKE ?", prefix+"%").Count(&optionCount).Error, "count options with prefix %s", prefix)
		require.Zerof(t, optionCount, "legacy option prefix %s should be removed", prefix)
	}
	require.NoError(t, db.Table("options").Where("`key` = ?", "SystemName").Count(&optionCount).Error)
	require.Equal(t, int64(1), optionCount)

	require.NoError(t, migrateLegacyLiteSchemaFor(db, dbPath))
	backups, err = filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
}

func TestMigrateDBCompletesLegacyLiteSchemaMigration(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy-startup.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&legacyLiteUser{},
		&legacyLiteToken{},
		&legacyLiteLog{},
		&legacyLiteQuotaData{},
		&legacyLiteChannel{},
		&legacyLiteOption{},
	))
	require.NoError(t, db.Create(&legacyLiteUser{Id: 1, Username: "legacy-user", Password: "password", Quota: 100, UsedQuota: 99, AffQuota: 7, AffHistoryQuota: 8}).Error)
	require.NoError(t, db.Create(&legacyLiteToken{Id: 1, Key: "startup-preserve-token", RemainQuota: 10, UnlimitedQuota: true, UsedQuota: 5}).Error)
	require.NoError(t, db.Create(&legacyLiteLog{Id: 1, Quota: 42}).Error)
	require.NoError(t, db.Create(&legacyLiteQuotaData{Id: 1, TokenUsed: 321, Count: 2, Quota: 42}).Error)
	require.NoError(t, db.Create(&legacyLiteChannel{Id: 1, Key: "legacy-channel-key", UsedQuota: 654, Balance: 12.34, BalanceUpdatedTime: 123456}).Error)
	for _, key := range legacyLiteOptionKeys {
		require.NoError(t, db.Create(&legacyLiteOption{Key: key, Value: "retired"}).Error)
	}
	require.NoError(t, db.Create(&legacyLiteOption{Key: "SystemName", Value: "New API Lite"}).Error)

	originalDB, originalLogDB, originalSQLitePath := DB, LOG_DB, common.SQLitePath
	DB, LOG_DB, common.SQLitePath = db, db, dbPath
	t.Cleanup(func() {
		DB, LOG_DB, common.SQLitePath = originalDB, originalLogDB, originalSQLitePath
		closeDB(db)
	})

	require.NoError(t, migrateDB())
	backups, err := filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
	for table, columns := range legacyLiteColumns {
		for _, column := range columns {
			require.Falsef(t, db.Migrator().HasColumn(table, column), "%s.%s should be removed after full migration", table, column)
		}
	}
	require.True(t, db.Migrator().HasTable(&UsageData{}))
	require.True(t, db.Migrator().HasColumn(&Channel{}, "used_tokens"))
	require.True(t, db.Migrator().HasColumn(&User{}, "request_count"))
	require.True(t, db.Migrator().HasColumn(&Token{}, "model_limits"))
	var key string
	require.NoError(t, db.Table("tokens").Select("key").Where("id = ?", 1).Scan(&key).Error)
	require.Equal(t, "startup-preserve-token", key)
	var usedTokens int64
	require.NoError(t, db.Table("channels").Select("used_tokens").Where("id = ?", 1).Scan(&usedTokens).Error)
	require.Equal(t, int64(654), usedTokens)
	var tokenUsed, count int
	require.NoError(t, db.Table("usage_data").Select("token_used", "count").Where("id = ?", 1).Row().Scan(&tokenUsed, &count))
	require.Equal(t, 321, tokenUsed)
	require.Equal(t, 2, count)
	var optionCount int64
	for _, key := range legacyLiteOptionKeys {
		require.NoError(t, db.Table("options").Where("`key` = ?", key).Count(&optionCount).Error)
		require.Zero(t, optionCount)
	}
	require.NoError(t, db.Table("options").Where("`key` = ?", "SystemName").Count(&optionCount).Error)
	require.Equal(t, int64(1), optionCount)
}

// 20261207-03 回归：库里只有已删除设置的 option 行（无其他 legacy 结构）时，
// 启动迁移也要触发清理并先备份，活键保留。
func TestMigrateLegacyLiteSchemaCleansRemovedOptionKeysOnly(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "removed-options.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&legacyLiteOption{}))
	for _, key := range []string{
		"PasswordLoginEnabled", "HomePageContent", "HeaderNavModules",
		"legal.user_agreement", "UserUsableGroups",
	} {
		require.NoError(t, db.Create(&legacyLiteOption{Key: key, Value: "retired"}).Error)
	}
	require.NoError(t, db.Create(&legacyLiteOption{Key: "SystemName", Value: "New API Lite"}).Error)

	require.NoError(t, migrateLegacyLiteSchemaFor(db, dbPath))

	backups, err := filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
	var remaining []legacyLiteOption
	require.NoError(t, db.Find(&remaining).Error)
	require.Len(t, remaining, 1)
	require.Equal(t, "SystemName", remaining[0].Key)
}

func TestMigrateLegacyLiteSchemaSkipsBackupForCurrentSchema(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "current.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&legacyLiteOption{}))
	require.NoError(t, db.Create(&legacyLiteOption{Key: "SystemName", Value: "New API Lite"}).Error)

	require.NoError(t, migrateLegacyLiteSchemaFor(db, dbPath))
	backups, err := filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Empty(t, backups)
}

// 20261207-06 批四 fixture：批三前的三表形态（username 列 + 单列/复合索引）。
type legacyLiteLogUsername struct {
	Id        int `gorm:"primaryKey"`
	UserId    int `gorm:"index"`
	Content   string
	Username  string `gorm:"index;index:index_username_model_name,priority:2;default:''"`
	ModelName string `gorm:"index;index:index_username_model_name,priority:1;default:''"`
}

func (legacyLiteLogUsername) TableName() string { return "logs" }

type legacyLiteAuditLog struct {
	Id       int    `gorm:"primaryKey"`
	EventId  string `gorm:"type:varchar(64);uniqueIndex"`
	UserId   int    `gorm:"index"`
	Username string `gorm:"type:varchar(64);index"`
	Action   string `gorm:"type:varchar(128)"`
}

func (legacyLiteAuditLog) TableName() string { return "audit_logs" }

type legacyLiteUsageData struct {
	Id        int    `gorm:"primaryKey"`
	UserID    int    `gorm:"column:user_id;index"`
	Username  string `gorm:"index:idx_qdt_model_user_name,priority:2;size:64;default:''"`
	ModelName string `gorm:"index:idx_qdt_model_user_name,priority:1;size:64;default:''"`
	CreatedAt int64  `gorm:"bigint"`
	TokenUsed int    `gorm:"default:0"`
	Count     int    `gorm:"default:0"`
}

func (legacyLiteUsageData) TableName() string { return "usage_data" }

func liteSchemaIndexNames(t *testing.T, db *gorm.DB, table string) map[string]bool {
	t.Helper()
	var names []string
	require.NoError(t, db.Raw(
		"SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = ?", table,
	).Scan(&names).Error)
	result := make(map[string]bool, len(names))
	for _, name := range names {
		result[name] = true
	}
	return result
}

// 批四存量库：启动迁移备份（0600）后物理删三列及涉及 username 的索引
// （含异名索引，验证按列匹配而非写死名字），model_name 单列索引保留/重建，
// 历史行其余字段完好；二次启动幂等、不重复备份。
func TestMigrateDBDropsUsernameColumnsFromLogsAuditAndUsageData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "username-legacy.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&legacyLiteLogUsername{},
		&legacyLiteAuditLog{},
		&legacyLiteUsageData{},
	))
	// 不同版本可能建出的异名索引：迁移须按列匹配删除，不能假设名字。
	require.NoError(t, db.Exec("CREATE INDEX idx_custom_legacy_user ON logs (username, user_id)").Error)
	require.NoError(t, db.Create(&legacyLiteLogUsername{Id: 1, UserId: 1, Content: "keep-log", Username: "root", ModelName: "gpt-keep"}).Error)
	require.NoError(t, db.Create(&legacyLiteAuditLog{Id: 1, UserId: 1, Username: "root", Action: "keep-action"}).Error)
	require.NoError(t, db.Create(&legacyLiteUsageData{Id: 1, UserID: 1, Username: "root", ModelName: "gpt-keep", CreatedAt: 3600, TokenUsed: 321, Count: 2}).Error)

	originalDB, originalLogDB, originalSQLitePath := DB, LOG_DB, common.SQLitePath
	DB, LOG_DB, common.SQLitePath = db, db, dbPath
	t.Cleanup(func() {
		DB, LOG_DB, common.SQLitePath = originalDB, originalLogDB, originalSQLitePath
		closeDB(db)
	})

	require.NoError(t, migrateDB())

	backups, err := filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
	backupInfo, err := os.Stat(backups[0])
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), backupInfo.Mode().Perm())

	for _, table := range []string{"logs", "audit_logs", "usage_data"} {
		require.Falsef(t, db.Migrator().HasColumn(table, "username"), "%s.username should be removed", table)
	}
	logIndexes := liteSchemaIndexNames(t, db, "logs")
	require.False(t, logIndexes["idx_logs_username"])
	require.False(t, logIndexes["index_username_model_name"])
	require.False(t, logIndexes["idx_custom_legacy_user"])
	require.True(t, logIndexes["idx_logs_model_name"], "logs model_name single-column index should exist")
	auditIndexes := liteSchemaIndexNames(t, db, "audit_logs")
	require.False(t, auditIndexes["idx_audit_logs_username"])
	usageIndexes := liteSchemaIndexNames(t, db, "usage_data")
	require.False(t, usageIndexes["idx_qdt_model_user_name"])
	require.True(t, usageIndexes["idx_usage_data_model_name"], "usage_data model_name single-column index should be rebuilt")

	var logRow struct {
		UserId    int
		Content   string
		ModelName string
	}
	require.NoError(t, db.Table("logs").Where("id = ?", 1).First(&logRow).Error)
	require.Equal(t, 1, logRow.UserId)
	require.Equal(t, "keep-log", logRow.Content)
	require.Equal(t, "gpt-keep", logRow.ModelName)
	var auditRow struct {
		UserId int
		Action string
	}
	require.NoError(t, db.Table("audit_logs").Where("id = ?", 1).First(&auditRow).Error)
	require.Equal(t, 1, auditRow.UserId)
	require.Equal(t, "keep-action", auditRow.Action)
	var usageRow struct {
		UserID    int
		ModelName string
		TokenUsed int
		Count     int
	}
	require.NoError(t, db.Table("usage_data").Where("id = ?", 1).First(&usageRow).Error)
	require.Equal(t, 1, usageRow.UserID)
	require.Equal(t, "gpt-keep", usageRow.ModelName)
	require.Equal(t, 321, usageRow.TokenUsed)
	require.Equal(t, 2, usageRow.Count)

	// 二次启动幂等：不报错、不重复备份、列不被 AutoMigrate 加回。
	require.NoError(t, migrateDB())
	backups, err = filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
	for _, table := range []string{"logs", "audit_logs", "usage_data"} {
		require.Falsef(t, db.Migrator().HasColumn(table, "username"), "%s.username should stay removed", table)
	}
}

// 批四新装空库：直接无三列、无报错、不生成无谓备份。
func TestMigrateDBFreshInstallHasNoUsernameColumns(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "fresh.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)

	originalDB, originalLogDB, originalSQLitePath := DB, LOG_DB, common.SQLitePath
	DB, LOG_DB, common.SQLitePath = db, db, dbPath
	t.Cleanup(func() {
		DB, LOG_DB, common.SQLitePath = originalDB, originalLogDB, originalSQLitePath
		closeDB(db)
	})

	require.NoError(t, migrateDB())
	backups, err := filepath.Glob(dbPath + ".pre-lite-schema-*.bak")
	require.NoError(t, err)
	require.Empty(t, backups)
	for _, table := range []string{"logs", "audit_logs", "usage_data"} {
		require.Truef(t, db.Migrator().HasTable(table), "%s should exist", table)
		require.Falsef(t, db.Migrator().HasColumn(table, "username"), "%s.username should not exist on fresh install", table)
	}
	require.True(t, liteSchemaIndexNames(t, db, "logs")["idx_logs_model_name"])
	require.True(t, liteSchemaIndexNames(t, db, "usage_data")["idx_usage_data_model_name"])
}
