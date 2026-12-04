package aiproxylibrary

// ChannelName 与 constant.ChannelTypeNames[21]（"AIProxyLibrary"）对应，
// 全小写形式与仓库内其他渠道名保持一致（如 openrouter、sub2api）。
var ChannelName = "aiproxylibrary"

// ModelList 为空：知识库渠道无固定上游模型列表，模型由渠道配置决定，
// 与 newapi（模型动态获取）的做法一致。
var ModelList = []string{}
