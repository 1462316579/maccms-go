//go:build windows

package cmd

import "syscall"

func setSockOpt(fd uintptr) error {
	_, _, err := syscall.Syscall6(
		syscall.WS2_32_DLL.MustProcAddr("setsockopt").Addr(),
		5,
		syscall.SOL_SOCKET,
		syscall.SO_REUSEADDR,
		1,
		0,
		0,
	)
	return err
}
