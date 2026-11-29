//go:build !linux && !darwin && !windows

package controller

// diskUsedPct 在未提供平台实现的系统上返回 0，避免监控 cron 编译失败。
func diskUsedPct(mount string) float64 {
	return 0
}
