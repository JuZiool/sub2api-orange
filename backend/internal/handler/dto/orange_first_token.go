// Orange 特有：只有管理端单条用量查询返回传输信息，未采集时 detail 为 null。
package dto

import "github.com/Wei-Shaw/sub2api/internal/service"

type OrangeFirstTokenResponse struct {
	Detail *service.OrangeFirstTokenDetail `json:"detail"`
}
