package gistbackup

import (
	"path/filepath"
	"strings"

	"github.com/55gY/new-api-lite/common"
)

// databaseDir 从数据库路径派生数据目录：读 common.SQLitePath，去掉 "?"
// 后的 DSN 参数，取文件所在目录。不写死绝对路径，SQLITE_PATH 环境变量
// 覆盖后的路径同样适用。密钥文件、PAT 文件、本地副本目录都从这里派生。
func databaseDir() string {
	dsn := common.SQLitePath
	if i := strings.Index(dsn, "?"); i >= 0 {
		dsn = dsn[:i]
	}
	return filepath.Dir(dsn)
}
