// Orange 特有：前端仅提交策略选择和版本，探测目标、凭据及测试结果均由后端决定。
package dto

type OrangeCompressionRequest struct {
	Endpoint string `json:"endpoint" binding:"required,oneof=responses chat messages"`
	Model    string `json:"model" binding:"max=256"`
	Mode     string `json:"mode" binding:"required,oneof=inherit off auto zstd gzip stream buffered"`
	Version  *int64 `json:"version" binding:"required,gte=0"`
}
