// Orange 特有：个人接口仅返回本人的首字耗时和请求体大小。
package dto

import "github.com/Wei-Shaw/sub2api/internal/service"

type OrangeUserFirstTokenResponse struct {
	Detail *service.OrangeUserFirstToken `json:"detail"`
}
