//go:build windows

package main

import "syscall"

func setupConsole() {
	// 콘솔 출력/입력을 UTF-8(65001)로 바꿔 한글이 깨지지 않게 합니다.
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	kernel32.NewProc("SetConsoleCP").Call(65001)
}
