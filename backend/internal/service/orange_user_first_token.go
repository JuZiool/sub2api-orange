// Orange 特有：个人用量只读取耗时，不加载账号、传输和压缩诊断。
package service

import (
	"context"
	"errors"
	"time"
)

type OrangeUserFirstToken struct {
	FirstTokenMS int  `json:"first_token_ms"`
	PrepareMS    *int `json:"prepare_ms"`
	ConnectionMS *int `json:"connection_ms"`
	WriteMS      *int `json:"write_ms"`
	HeadersMS    *int `json:"headers_ms"`
	OutputMS     *int `json:"output_ms"`
}

type orangeUserFirstTokenReader interface {
	GetOrangeUserFirstToken(ctx context.Context, userID, usageID int64) (*OrangeUserFirstToken, error)
}

func (s *UsageService) OrangeUserFirstToken(ctx context.Context, userID, usageID int64) (*OrangeUserFirstToken, error) {
	reader, ok := s.usageRepo.(orangeUserFirstTokenReader)
	if !ok {
		return nil, errors.New("user first token repository unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return reader.GetOrangeUserFirstToken(ctx, userID, usageID)
}
