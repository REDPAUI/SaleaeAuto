// Package calibration provides read-mostly helpers around the headless
// LogicAutomation calibration cache. Placing a file in the cache does not prove
// that the device is calibrated; only a capture against real hardware can
// confirm that.
package calibration

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// File describes a calibration cache entry.
type File struct {
	Path     string   `json:"path"`
	Size     int64    `json:"size"`
	Modified string   `json:"modified"`
	DeviceID string   `json:"device_id,omitempty"`
	Valid    bool     `json:"valid"`
	Warnings []string `json:"warnings,omitempty"`
}

// Report is the result of a cache scan.
type Report struct {
	Roots    []string `json:"roots"`
	Files    []File   `json:"files"`
	Warnings []string `json:"warnings,omitempty"`
}

var (
	calNamePattern  = regexp.MustCompile(`^([0-9]+)-1$`)
	deviceIDPattern = regexp.MustCompile(`<mDeviceId>\s*([0-9]+)\s*</mDeviceId>`)
)

// DefaultRoots returns only the documented/confirmed default calibration
// directory. Windows and Linux locations are intentionally not guessed.
func DefaultRoots() []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return nil
	}
	return []string{filepath.Join(home, "Library", "Application Support", "LogicAutomation", "calibration")}
}

// Scan walks the supplied directories for *.cal files. Missing directories are
// reported as warnings rather than errors.
func Scan(dirs ...string) Report {
	report := Report{}
	for _, rawDir := range dirs {
		dir := expandHome(rawDir)
		info, err := os.Stat(dir)
		if err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("目录 %q 不可访问: %v", dir, err))
			continue
		}
		if !info.IsDir() {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%q 不是目录", dir))
			continue
		}
		report.Roots = append(report.Roots, dir)
		// 遍历/读取错误统一在回调里记录为 warning，避免静默返回部分结果。
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf("读取 %q 失败: %v", path, err))
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ".cal") {
				return nil
			}
			fi, statErr := d.Info()
			if statErr != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf("%s: 读取文件信息失败: %v", path, statErr))
				return nil
			}
			deviceID, warnings := validateCalibrationFile(path)
			report.Files = append(report.Files, File{
				Path:     path,
				Size:     fi.Size(),
				Modified: fi.ModTime().Format(time.RFC3339),
				DeviceID: deviceID,
				Valid:    len(warnings) == 0,
				Warnings: warnings,
			})
			for _, w := range warnings {
				report.Warnings = append(report.Warnings, fmt.Sprintf("%s: %s", path, w))
			}
			return nil
		})
	}
	sort.Slice(report.Files, func(i, j int) bool { return report.Files[i].Path < report.Files[j].Path })
	if len(report.Roots) == 0 && len(report.Warnings) == 0 {
		if runtime.GOOS == "darwin" {
			report.Warnings = append(report.Warnings, "未找到 LogicAutomation 校准目录")
		} else {
			report.Warnings = append(report.Warnings, "当前平台没有已确认的默认校准目录，请用 --dir 指定实际目录")
		}
	}
	return report
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func validateCalibrationFile(path string) (string, []string) {
	var warnings []string
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	match := calNamePattern.FindStringSubmatch(base)
	filenameID := ""
	if len(match) != 2 {
		warnings = append(warnings, "文件名必须是 <十进制设备ID>-1.cal；十六进制设备 ID 需要先转成十进制")
	} else {
		filenameID = match[1]
	}
	contentID, contentWarnings := validateCalibrationContent(path)
	warnings = append(warnings, contentWarnings...)
	if filenameID != "" && contentID != "" && filenameID != contentID {
		warnings = append(warnings, fmt.Sprintf("文件名设备 ID %s 与内容 mDeviceId %s 不一致", filenameID, contentID))
	}
	return contentID, warnings
}

func validateCalibrationContent(path string) (string, []string) {
	var warnings []string
	data, err := os.ReadFile(path)
	if err != nil {
		return "", []string{"读取文件失败: " + err.Error()}
	}
	if !strings.Contains(string(data), "boost_serialization") || !strings.Contains(string(data), "DeviceCalibrationSet") {
		warnings = append(warnings, "内容不像官方原始 .cal（应为 boost XML DeviceCalibrationSet）；不要使用 Logic 2 GUI 缓存文件")
	}
	if !strings.Contains(string(data), "mDeviceType") {
		warnings = append(warnings, "缺少 mDeviceType，可能不是有效的官方校准文件")
	}
	contentID := ""
	if m := deviceIDPattern.FindSubmatch(data); len(m) == 2 {
		contentID = string(m[1])
	} else {
		warnings = append(warnings, "未找到 mDeviceId，可能不是有效的官方校准文件")
	}
	return contentID, warnings
}

// Deploy copies original downloaded .cal files into targetDir, renaming each to
// <decimal device ID>-1.cal. Invalid files are rejected. Existing files are
// backed up unless overwrite is false.
func Deploy(sourceDir, targetDir string, overwrite bool) ([]string, error) {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, fmt.Errorf("读取校准源目录 %q 失败: %w", sourceDir, err)
	}
	if err = os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建校准目标目录 %q 失败: %w", targetDir, err)
	}
	var copied []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".cal") {
			continue
		}
		src := filepath.Join(sourceDir, entry.Name())
		deviceID, warnings := validateCalibrationContent(src)
		if len(warnings) > 0 || deviceID == "" {
			if len(warnings) == 0 {
				warnings = []string{"无法确定设备 ID"}
			}
			return copied, fmt.Errorf("校准文件 %q 不符合要求: %s", src, strings.Join(warnings, "；"))
		}
		dst := filepath.Join(targetDir, deviceID+"-1.cal")
		if _, statErr := os.Stat(dst); statErr == nil {
			if !overwrite {
				continue
			}
			backup := dst + ".bak." + time.Now().Format("20060102_150405")
			if err = os.Rename(dst, backup); err != nil {
				return copied, fmt.Errorf("备份已有校准文件 %q 失败: %w", dst, err)
			}
		}
		if err = copyFile(src, dst); err != nil {
			return copied, fmt.Errorf("复制校准文件 %q 到 %q 失败: %w", src, dst, err)
		}
		copied = append(copied, dst)
	}
	return copied, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	// 先写临时文件再改名，复制失败时不留下半截目标文件。
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err = out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err = os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
