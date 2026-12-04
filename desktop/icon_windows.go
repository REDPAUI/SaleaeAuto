//go:build windows

package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed assets/app.ico
var appIcon []byte

func extractIcon() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	sum := sha256.Sum256(appIcon)
	dir := filepath.Join(cache, "SaleaeCaptureController", "icons", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "app.ico")
	if st, err := os.Stat(path); err == nil && st.Size() == int64(len(appIcon)) {
		return path, nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, appIcon, 0o644); err != nil {
		return "", err
	}
	_ = os.Remove(path)
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

func setWindowIcon(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	path, err := extractIcon()
	if err != nil {
		return
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	loadImage := user32.NewProc("LoadImageW")
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	const (
		imageIcon      = 1
		lrLoadFromFile = 0x00000010
		wmSetIcon      = 0x0080
		iconSmall      = 0
		iconBig        = 1
	)
	small, _, _ := loadImage.Call(0, uintptr(unsafe.Pointer(ptr)), imageIcon, 32, 32, lrLoadFromFile)
	big, _, _ := loadImage.Call(0, uintptr(unsafe.Pointer(ptr)), imageIcon, 256, 256, lrLoadFromFile)
	if big == 0 {
		big, _, _ = loadImage.Call(0, uintptr(unsafe.Pointer(ptr)), imageIcon, 64, 64, lrLoadFromFile)
	}
	sendMessage := user32.NewProc("SendMessageW")
	if small != 0 {
		_, _, _ = sendMessage.Call(hwnd, wmSetIcon, iconSmall, small)
	}
	if big != 0 {
		_, _, _ = sendMessage.Call(hwnd, wmSetIcon, iconBig, big)
	}
}
