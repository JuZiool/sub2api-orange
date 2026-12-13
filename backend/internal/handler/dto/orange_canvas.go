// Orange 特有：画布目录不返回原始密钥、渠道配置或完整分组。
package dto

import "github.com/Wei-Shaw/sub2api/internal/service"

type OrangeCanvasKey struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Mask  string `json:"mask"`
	Issue string `json:"issue"`
}

func NewOrangeCanvasKey(key *service.APIKey) OrangeCanvasKey {
	mask := "••••"
	if len(key.Key) > 8 {
		mask += key.Key[len(key.Key)-4:]
	}
	return OrangeCanvasKey{ID: key.ID, Name: key.Name, Mask: mask, Issue: service.OrangeCanvasKeyIssue(key)}
}
