// Orange 特有：个人接口仅返回本人的首字分段时间。
package dto

import "github.com/Wei-Shaw/sub2api/internal/service"

type OrangeUserFirstTokenResponse struct {
	Detail *service.OrangeUserFirstToken `json:"detail"`
}
