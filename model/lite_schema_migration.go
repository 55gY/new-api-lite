package model

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/55gY/new-api-lite/common"
	"gorm.io/gorm"
)

var legacyLiteOptionKeys = []string{
	"TaskEnabled",
	"DisplayInCurrencyEnabled",
	"Price",
	"USDExchangeRate",
	"QuotaForNewUser",
	"QuotaForInviter",
	"QuotaForInvitee",
	"QuotaRemindThreshold",
	"PreConsumedQuota",
	"QuotaPerUnit",
	"ModelRatio",
	"ModelPrice",
	"CacheRatio",
	"CreateCacheRatio",
	"GroupRatio",
	"GroupGroupRatio",
	"CompletionRatio",
	"ImageRatio",
	"AudioRatio",
	"AudioCompletionRatio",
	"ExposeRatioEnabled",
	"general_setting.quota_display_type",
	"general_setting.custom_currency_symbol",
	"general_setting.custom_currency_exchange_rate",
	// 20261207-03 批一残留设置全清：以下键的设置项已删除，存量行启动时清理，
	// 旧备份还原时按同一清单忽略（见 isLegacyLiteOptionKey）。
	"PasswordLoginEnabled",
	"EmailDomainRestrictionEnabled",
	"EmailAliasRestrictionEnabled",
	"EmailDomainWhitelist",
	"HomePageContent",
	"StreamCacheQueueLength",
	"StopOnSensitiveEnabled",
	"log_setting.user_export_enabled",
	"AutoGroups",
	"DefaultUseAutoGroup",
	"console_setting.announcements",
	"console_setting.announcements_enabled",
	"console_setting.faq",
	"console_setting.faq_enabled",
	"HeaderNavModules",
	"DefaultCollapseSidebar",
	"legal.user_agreement",
	"legal.privacy_policy",
	"UserUsableGroups",
}

// isLegacyLiteOptionKey 判断 option 键是否属于已删除设置：存量行启动清理、
// 旧备份还原忽略、UpdateOption 拒绝写入，三处共用同一清单，防删键复活。
func isLegacyLiteOptionKey(key string) bool {
	for _, legacyKey := range legacyLiteOptionKeys {
		if key == legacyKey {
			return true
		}
	}
	for _, prefix := range legacyLiteOptionPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

var legacyLiteOptionPrefixes = []string{
	"billing_setting.",
	"tool_price_setting.",
}

func migrateLegacyLiteSchema() error {
	return migrateLegacyLiteSchemaFor(DB, common.SQLitePath)
}

func migrateLegacyLiteSchemaFor(db *gorm.DB, sqlitePath string) error {
	if !hasLegacyLiteSchema(db) {
		return nil
	}
	if _, err := backupSQLiteBeforeLiteSchemaMigration(db, sqlitePath); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if tx.Migrator().HasTable("quota_data") && !tx.Migrator().HasTable("usage_data") {
			if err := tx.Migrator().RenameTable("quota_data", "usage_data"); err != nil {
				return err
			}
		}
		if err := renameColumnIfPresent(tx, "channels", "used_quota", "used_tokens"); err != nil {
			return err
		}
		for table, columns := range legacyLiteColumns {
			for _, column := range columns {
				if err := dropColumnIfPresent(tx, table, column); err != nil {
					return err
				}
			}
		}
		if tx.Migrator().HasTable("options") {
			if err := deleteLegacyLiteOptions(tx); err != nil {
				return err
			}
		}
		return nil
	})
}

var legacyLiteColumns = map[string][]string{
	"users":      {"quota", "used_quota", "aff_quota", "aff_history"},
	"tokens":     {"remain_quota", "unlimited_quota", "used_quota"},
	"logs":       {"quota", "username"},
	"quota_data": {"quota"},
	"usage_data": {"quota", "username"},
	"channels":   {"balance", "balance_updated_time"},
	// 20261207-06 批四：单用户部署下日志/审计/聚合不再带 username，
	// 三列物理删除（结构体字段同版移除，防 AutoMigrate 加回）。
	"audit_logs": {"username"},
}

func hasLegacyLiteSchema(db *gorm.DB) bool {
	if db.Migrator().HasTable("quota_data") {
		return true
	}
	if db.Migrator().HasTable("options") && hasLegacyLiteOptions(db) {
		return true
	}
	if db.Migrator().HasColumn("channels", "used_quota") {
		return true
	}
	for table, columns := range legacyLiteColumns {
		for _, column := range columns {
			if db.Migrator().HasColumn(table, column) {
				return true
			}
		}
	}
	return false
}

func hasLegacyLiteOptions(db *gorm.DB) bool {
	// 必须带 Model(&Option{})：无模型 Count 直接报错被吞，库里只有已删除
	// 设置的 option 行时迁移永不触发、存量行清不掉（20261207-03 回归实锤）。
	var count int64
	if db.Model(&Option{}).Where("`key` IN ?", legacyLiteOptionKeys).Count(&count).Error == nil && count > 0 {
		return true
	}
	for _, prefix := range legacyLiteOptionPrefixes {
		count = 0
		if db.Model(&Option{}).Where("`key` LIKE ?", prefix+"%").Count(&count).Error == nil && count > 0 {
			return true
		}
	}
	return false
}

func deleteLegacyLiteOptions(db *gorm.DB) error {
	if err := db.Where("`key` IN ?", legacyLiteOptionKeys).Delete(&Option{}).Error; err != nil {
		return err
	}
	for _, prefix := range legacyLiteOptionPrefixes {
		if err := db.Where("`key` LIKE ?", prefix+"%").Delete(&Option{}).Error; err != nil {
			return err
		}
	}
	return nil
}

func renameColumnIfPresent(db *gorm.DB, table, oldName, newName string) error {
	if !isLegacyLiteIdentifier(table) || !isLegacyLiteIdentifier(oldName) || !isLegacyLiteIdentifier(newName) {
		return fmt.Errorf("invalid legacy Lite migration identifier")
	}
	if !db.Migrator().HasTable(table) || !db.Migrator().HasColumn(table, oldName) {
		return nil
	}
	if db.Migrator().HasColumn(table, newName) {
		return dropColumnIfPresent(db, table, oldName)
	}
	return db.Exec(fmt.Sprintf("ALTER TABLE `%s` RENAME COLUMN `%s` TO `%s`", table, oldName, newName)).Error
}

func dropColumnIfPresent(db *gorm.DB, table, column string) error {
	if !isLegacyLiteIdentifier(table) || !isLegacyLiteIdentifier(column) {
		return fmt.Errorf("invalid legacy Lite migration identifier")
	}
	if !db.Migrator().HasTable(table) || !db.Migrator().HasColumn(table, column) {
		return nil
	}
	// SQLite 不允许直接 DROP 带索引的列，先删涉及该列的索引。
	if err := dropIndexesOnColumn(db, table, column); err != nil {
		return err
	}
	return db.Exec(fmt.Sprintf("ALTER TABLE `%s` DROP COLUMN `%s`", table, column)).Error
}

// dropIndexesOnColumn 删除表上所有涉及指定列的显式索引（单列与复合）。
// 索引名不写死：查 sqlite_master 实际清单，再用 PRAGMA index_info 按列匹配，
// 容忍不同版本建出的索引名差异；sql 为 NULL 的自动索引（UNIQUE/PK 约束）
// 不可 DROP 且不在此列，跳过。无匹配索引时为空操作（新装/已删场景）。
func dropIndexesOnColumn(db *gorm.DB, table, column string) error {
	var indexNames []string
	if err := db.Raw(
		"SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL",
		table,
	).Scan(&indexNames).Error; err != nil {
		return err
	}
	for _, indexName := range indexNames {
		quoted := "`" + strings.ReplaceAll(indexName, "`", "``") + "`"
		var indexColumns []struct{ Name string }
		if err := db.Raw("PRAGMA index_info(" + quoted + ")").Scan(&indexColumns).Error; err != nil {
			return err
		}
		for _, indexColumn := range indexColumns {
			if indexColumn.Name != column {
				continue
			}
			if err := db.Exec("DROP INDEX IF EXISTS " + quoted).Error; err != nil {
				return err
			}
			break
		}
	}
	return nil
}

func isLegacyLiteIdentifier(identifier string) bool {
	for _, allowed := range []string{
		"users", "tokens", "logs", "quota_data", "usage_data", "channels", "audit_logs",
		"quota", "used_quota", "aff_quota", "aff_history", "remain_quota", "unlimited_quota", "used_tokens",
		"balance", "balance_updated_time", "username",
	} {
		if identifier == allowed {
			return true
		}
	}
	return false
}

func backupSQLiteBeforeLiteSchemaMigration(db *gorm.DB, sqlitePath string) (string, error) {
	if strings.HasPrefix(sqlitePath, "file:") || strings.HasPrefix(sqlitePath, ":memory:") {
		return "", nil
	}
	path := strings.SplitN(sqlitePath, "?", 2)[0]
	if path == "" || path == ":memory:" {
		return "", nil
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("stat SQLite database for legacy schema backup: %w", err)
	}
	if err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)").Error; err != nil {
		return "", fmt.Errorf("checkpoint SQLite database before backup: %w", err)
	}

	backupPath := fmt.Sprintf("%s.pre-lite-schema-%s.bak", path, time.Now().UTC().Format("20060102T150405Z"))
	source, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer source.Close()
	destination, err := os.OpenFile(filepath.Clean(backupPath), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer destination.Close()
	if _, err = io.Copy(destination, source); err != nil {
		return "", err
	}
	if err = destination.Sync(); err != nil {
		return "", err
	}
	common.SysLog("created SQLite pre-lite-schema backup: " + backupPath)
	return backupPath, nil
}
