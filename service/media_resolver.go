package service

import (
	"github.com/55gY/new-api-lite/service/relayconvert"
)

// InitMediaResolver 把 service 的文件数据解析函数接到 relayconvert 的
// media 解析器上（AdvancedCustom 转换里图片/文件 part 的解析入口）。
// 生产在 main.go 的 InitResources 里调用。
//
// 未接线时，relayconvert 里 ResolveBase64Data / DecodeBase64FileData 的
// 7 处调用都会报 "resolver is not configured"，AdvancedCustom 转换中任何
// 带图片/文件 part 的请求在生产恒失败（审计附录 C，第 35 项）。
// 两个函数签名与 MediaResolver 的字段逐一对应，直接传函数值即可。
func InitMediaResolver() {
	relayconvert.InitMediaResolver(GetBase64Data, DecodeBase64FileData)
}
