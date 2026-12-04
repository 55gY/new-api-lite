package relayconvert

import (
	relaymedia "github.com/55gY/new-api-lite/service/relayconvert/internal/media"
	"github.com/55gY/new-api-lite/types"
	"github.com/gin-gonic/gin"
)

// InitMediaResolver 把文件数据解析函数接到 relayconvert 的 media 解析器上。
//
// internal/media 包只允许 service/relayconvert/ 树下的包 import，service 包
// 不能直接调 media.SetMediaResolver，所以接线入口放在本包：调用方
// （service.InitMediaResolver）把 service.GetBase64Data /
// DecodeBase64FileData 以函数值传进来。
//
// 未接线时，relayconvert 里 ResolveBase64Data / DecodeBase64FileData 的
// 7 处调用都会报 "resolver is not configured"，AdvancedCustom 转换中任何
// 带图片/文件 part 的请求在生产恒失败（审计附录 C，第 35 项）。
func InitMediaResolver(
	getBase64Data func(c *gin.Context, source types.FileSource, reason ...string) (string, string, error),
	decodeBase64FileData func(base64String string) (string, string, error),
) {
	relaymedia.SetMediaResolver(relaymedia.MediaResolver{
		GetBase64Data:        getBase64Data,
		DecodeBase64FileData: decodeBase64FileData,
	})
}
