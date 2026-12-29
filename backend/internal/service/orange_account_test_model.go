package service

// Orange 特有：智商检测与压缩探针使用账号测试的模型名。其他平台保持原有映射。
func orangeAccountTestModel(account *Account, requested string) string {
	if !account.IsOpenAI() {
		return account.GetMappedModel(requested)
	}
	// 取普通映射结果，透传时保留公开名。第二个返回值还包含网关协议转换。
	model, _ := resolveOpenAIForwardMappedModels(account, requested, false)
	return model
}
