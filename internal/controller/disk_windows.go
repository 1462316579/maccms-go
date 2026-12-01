//go:build windows

package controller

import (
	"syscall"
	"unsafe"
)

// diskUsedPct 在 Windows 上通过 GetDiskFreeSpaceExW 读取磁盘使用率。
// mount 可以是盘符（如 C:\）或挂载路径。
func diskUsedPct(mount string) float64 {
	if mount == "" {
		return 0
	}
	root, err := syscall.UTF16PtrFromString(mount)
	if err != nil {
		return 0
	}
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")
	var freeBytesAvailable, totalBytes, totalFreeBytes uint64
	r, _, _ := proc.Call(
		uintptr(unsafe.Pointer(root)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFreeBytes)),
	)
	if r == 0 || totalBytes == 0 {
		return 0
	}
	used := totalBytes - totalFreeBytes
	pct := 100 * float64(used) / float64(totalBytes)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct
}
