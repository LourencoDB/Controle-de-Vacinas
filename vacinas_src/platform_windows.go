//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"unsafe"
)

func notify(s string) {
	u, _ := syscall.UTF16PtrFromString(s)
	t, _ := syscall.UTF16PtrFromString("Controle Vacinal")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(u)), uintptr(unsafe.Pointer(t)), 0x10)
}
func browser(url string) error {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}
