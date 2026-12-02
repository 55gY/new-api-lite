package controller

import (
	"net/http"
	"strings"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/model"
	"github.com/55gY/new-api-lite/service/gistbackup"
	"github.com/gin-gonic/gin"
)

// Gist 加密备份的设置页后端接口（Phase 3）。路由挂在 option 组下，
// 与现有配置备份接口同级鉴权 RootAuth（见 router/api-router.go）。
//
// 	GET  /api/option/config_backup/gist/status        状态查询
// 	POST /api/option/config_backup/gist/key/generate  生成密钥
// 	GET  /api/option/config_backup/gist/key/download  下载密钥
// 	POST /api/option/config_backup/gist/key/upload    上传密钥
// 	POST /api/option/config_backup/gist/pat            设置 PAT（只写）
// 	POST /api/option/config_backup/gist/backup         手动立即备份
// 	POST /api/option/config_backup/gist/restore        从 Gist 恢复
//
// PAT 只写不读：状态查询只返回是否已设置，任何接口都不回显 PAT。

// gistBackupFetcher / gistBackupRunner 是测试缝：默认走真实的 gistbackup
// 实现，测试可替换为 fake，避免真实调 GitHub。
var gistBackupFetcher = gistbackup.FetchBackup
var gistBackupRunner = gistbackup.BackupNow

// gistBackupStatusData 组装状态查询的返回数据。PAT 只返回是否已设置。
func gistBackupStatusData() (gin.H, error) {
	keyStatus, err := gistbackup.GetKeyStatus()
	if err != nil {
		return nil, err
	}
	return gin.H{
		"enabled":           gistbackup.Enabled(),
		"gist_id":           gistbackup.GistID(),
		"key_exists":        keyStatus.Exists,
		"key_public_key":    keyStatus.PublicKey,
		"key_fingerprint":   keyStatus.Fingerprint,
		"pat_configured":    gistbackup.PATConfigured(),
		"last_success_at":   gistbackup.GetOptionValue(model.GistBackupOptionLastSuccessAt),
		"last_content_hash": gistbackup.GetOptionValue(model.GistBackupOptionLastContentHash),
		"last_status":       gistbackup.GetOptionValue(model.GistBackupOptionLastStatus),
	}, nil
}

func GetGistBackupStatus(c *gin.Context) {
	data, err := gistBackupStatusData()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
}

func GenerateGistBackupKey(c *gin.Context) {
	id, err := gistbackup.GenerateKeyFile()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "密钥已生成，请立即下载并离机保存：密钥丢失后 gist 上的密文将永远无法解密",
		"data": gin.H{
			"public_key":  id.Recipient().String(),
			"fingerprint": gistbackup.PublicKeyFingerprint(id.Recipient().String()),
		},
	})
}

func DownloadGistBackupKey(c *gin.Context) {
	content, err := gistbackup.ReadKeyFileContent()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename="+gistbackup.KeyFileName)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", content)
}

type GistBackupKeyUploadRequest struct {
	Content string `json:"content"`
}

func UploadGistBackupKey(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request GistBackupKeyUploadRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "无效的密钥上传请求"})
		return
	}
	if strings.TrimSpace(request.Content) == "" {
		common.ApiErrorMsg(c, "密钥内容不能为空")
		return
	}
	if err := gistbackup.WriteKeyFile([]byte(request.Content)); err != nil {
		common.ApiError(c, err)
		return
	}
	keyStatus, err := gistbackup.GetKeyStatus()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "密钥已上传",
		"data": gin.H{
			"public_key":  keyStatus.PublicKey,
			"fingerprint": keyStatus.Fingerprint,
		},
	})
}

type GistBackupPATRequest struct {
	PAT string `json:"pat"`
}

func SetGistBackupPAT(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request GistBackupPATRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "无效的 PAT 请求"})
		return
	}
	if err := gistbackup.WritePAT(request.PAT); err != nil {
		common.ApiError(c, err)
		return
	}
	// 只返回“已设置”，绝不回显 PAT 本身。
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "PAT 已保存到服务器本地文件",
		"data": gin.H{
			"pat_configured": true,
		},
	})
}

func BackupGistNow(c *gin.Context) {
	if err := gistBackupRunner(c.Request.Context()); err != nil {
		common.ApiError(c, err)
		return
	}
	data, err := gistBackupStatusData()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "已备份到 Gist",
		"data":    data,
	})
}

type GistBackupRestoreRequest struct {
	ConfirmSensitive bool `json:"confirm_sensitive"`
	ConfirmChannels  bool `json:"confirm_channels"`
}

func RestoreGistBackup(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request GistBackupRestoreRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "无效的恢复请求"})
		return
	}
	fetched, err := gistBackupFetcher(c.Request.Context())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	// 复用现有还原的确认语义：按 gist 备份实际包含的类别检查，不绕过。
	if configBackupContainsSensitiveCategory(fetched.Backup.Categories) && !request.ConfirmSensitive {
		common.ApiErrorMsg(c, "还原敏感凭据前必须确认覆盖当前敏感配置")
		return
	}
	if configBackupContainsCategory(fetched.Backup.Categories, model.ConfigBackupCategoryChannels) && !request.ConfirmChannels {
		common.ApiErrorMsg(c, "还原渠道配置会替换全部渠道，必须确认后才能继续")
		return
	}
	result, err := model.RestoreConfigurationBackup(fetched.Backup, fetched.Backup.Categories)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "已从 Gist 恢复配置",
		"data": gin.H{
			"restore":           result,
			"created_at":        fetched.Backup.CreatedAt,
			"categories":        fetched.Backup.Categories,
			"content_hash":      fetched.ContentHash,
			"hash_matches_last": fetched.HashMatchesLast,
			"gist_commit":       fetched.CommitSHA,
		},
	})
}
