package main

import "github.com/Wei-Shaw/sub2api/internal/service"

// Orange 特有：沿用上游后台停止阶段的 sync.Once，避免旧进程在排空连接时继续调度。
func orangeBackgroundCleanup(detection *service.OrangeDowngradeTestService, redeem *service.RedeemService) func() error {
	stopReturns := redeem.StartOrangePacketReturns()
	return func() error {
		stopReturns()
		detection.Stop()
		return nil
	}
}
