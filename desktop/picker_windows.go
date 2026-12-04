//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type openFileNameW struct {
	StructSize      uint32
	Owner           uintptr
	Instance        uintptr
	Filter          *uint16
	CustomFilter    *uint16
	MaxCustomFilter uint32
	FilterIndex     uint32
	File            *uint16
	MaxFile         uint32
	FileTitle       *uint16
	MaxFileTitle    uint32
	InitialDir      *uint16
	Title           *uint16
	Flags           uint32
	FileOffset      uint16
	FileExtension   uint16
	DefExt          *uint16
	CustData        uintptr
	Hook            uintptr
	TemplateName    *uint16
	Reserved        unsafe.Pointer
	Reserved2       uint32
	FlagsEx         uint32
}

func pickExecutable() (string, error) {
	return pickWindowsFile(false, "", "选择 Headless server 可执行文件",
		"可执行文件 (*.exe)\x00*.exe\x00所有文件 (*.*)\x00*.*\x00\x00", "")
}

func pickYAMLPath(initial string) (string, error) {
	return pickWindowsFile(true, initial, "选择 YAML 配置文件位置",
		"YAML 配置 (*.yaml;*.yml)\x00*.yaml;*.yml\x00所有文件 (*.*)\x00*.*\x00\x00", "yaml")
}

func pickWindowsFile(save bool, initial, title, filter, defExt string) (string, error) {
	comdlg32 := windows.NewLazySystemDLL("comdlg32.dll")
	user32 := windows.NewLazySystemDLL("user32.dll")
	dialog := comdlg32.NewProc("GetOpenFileNameW")
	if save {
		dialog = comdlg32.NewProc("GetSaveFileNameW")
	}
	commDlgExtendedError := comdlg32.NewProc("CommDlgExtendedError")

	filterUTF16 := utf16.Encode([]rune(filter))
	titleUTF16, _ := windows.UTF16PtrFromString(title)
	var defExtUTF16 *uint16
	if defExt != "" {
		defExtUTF16, _ = windows.UTF16PtrFromString(defExt)
	}

	var file [32768]uint16
	var initialDir *uint16
	initialName := ""
	if initial != "" {
		info, statErr := os.Stat(initial)
		if (statErr == nil && info.IsDir()) || strings.HasSuffix(initial, string(os.PathSeparator)) || strings.HasSuffix(initial, "/") || strings.HasSuffix(initial, "\\") {
			initialDir, _ = windows.UTF16PtrFromString(initial)
			initialName = "config.yaml"
		} else {
			initialDir, _ = windows.UTF16PtrFromString(filepath.Dir(initial))
			initialName = filepath.Base(initial)
		}
	}
	if save && initialName == "" {
		initialName = "config.yaml"
	}
	if initialName != "" {
		encoded := utf16.Encode([]rune(initialName))
		if len(encoded) < len(file) {
			copy(file[:], encoded)
		}
	}
	var ofn openFileNameW
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	ofn.Filter = &filterUTF16[0]
	ofn.FilterIndex = 1
	ofn.File = &file[0]
	ofn.MaxFile = uint32(len(file))
	ofn.InitialDir = initialDir
	ofn.Title = titleUTF16
	ofn.DefExt = defExtUTF16
	if save {
		ofn.Flags = 0x00080000 | 0x00000002 | 0x00000800 | 0x00000008 // EXPLORER | OVERWRITEPROMPT | PATHMUSTEXIST | NOCHANGEDIR
	} else {
		ofn.Flags = 0x00080000 | 0x00001000 | 0x00000800 | 0x00000008 // EXPLORER | FILEMUSTEXIST | PATHMUSTEXIST | NOCHANGEDIR
	}
	if hwnd, _, _ := user32.NewProc("GetForegroundWindow").Call(); hwnd != 0 {
		ofn.Owner = hwnd
	}

	ok, _, _ := dialog.Call(uintptr(unsafe.Pointer(&ofn)))
	if ok == 0 {
		if code, _, _ := commDlgExtendedError.Call(); code != 0 {
			return "", fmt.Errorf("文件选择失败（错误码 0x%X）", code)
		}
		return "", nil
	}
	return windows.UTF16ToString(file[:]), nil
}
