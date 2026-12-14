//go:build windows

// Command windows-launcher is the single-file Windows entry point. It embeds
// both the x64 and ARM64 application payloads, selects the native one and
// starts it. The payload contains the WebView2 host and controller service.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed payloads.zip
var payloads []byte

func main() {
	arch := nativeArch()
	name := "SaleaeCaptureController-" + arch + ".exe"
	payload, err := extractPayload(name)
	if err != nil {
		fatal("解压应用失败: " + err.Error())
		return
	}
	cmd := exec.Command(payload, os.Args[1:]...)
	cmd.Dir = filepath.Dir(payload)
	if exe, err := os.Executable(); err == nil {
		cmd.Env = append(os.Environ(), "SALAE_APP_DIR="+filepath.Dir(exe))
	}
	if err := cmd.Start(); err != nil {
		fatal("启动应用失败: " + err.Error())
		return
	}
	_ = cmd.Process.Release()
}

func nativeArch() string {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	proc := kernel32.NewProc("IsWow64Process2")
	if proc.Find() == nil {
		var processMachine, nativeMachine uint16
		h, _ := windows.GetCurrentProcess()
		if ok, _, _ := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&processMachine)), uintptr(unsafe.Pointer(&nativeMachine))); ok != 0 {
			if nativeMachine == 0xAA64 {
				return "arm64"
			}
			if nativeMachine != 0 {
				return "amd64"
			}
		}
	}
	if os.Getenv("PROCESSOR_ARCHITEW6432") == "ARM64" || os.Getenv("PROCESSOR_ARCHITECTURE") == "ARM64" {
		return "arm64"
	}
	if runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "amd64"
}

func extractPayload(name string) (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	sum := sha256.Sum256(payloads)
	dir := filepath.Join(base, "SaleaeCaptureController", "payload", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(payloads), int64(len(payloads)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if filepath.Base(f.Name) != name {
			continue
		}
		dest := filepath.Join(dir, name)
		if st, err := os.Stat(dest); err == nil && st.Size() == int64(f.UncompressedSize64) {
			return dest, nil
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		tmp := dest + ".tmp"
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			rc.Close()
			return "", err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		_ = os.Remove(dest)
		if err := os.Rename(tmp, dest); err != nil {
			return "", err
		}
		return dest, nil
	}
	return "", fmt.Errorf("内嵌应用中缺少 %s", name)
}

func fatal(message string) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	messageBox := user32.NewProc("MessageBoxW")
	title, _ := syscall.UTF16PtrFromString("Saleae 自动抓波控制器")
	text, _ := syscall.UTF16PtrFromString(message)
	const mbIconError = 0x00000010
	_, _, _ = messageBox.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), mbIconError)
}
