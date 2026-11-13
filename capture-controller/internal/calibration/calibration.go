// Package calibration provides read-mostly helpers around Logic 2's own
// calibration cache. Copying files into the cache does not prove that a device
// is calibrated; only a capture against real hardware can confirm that.
package calibration

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// File describes a calibration cache entry.
type File struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

// Report is the result of a cache scan.
type Report struct {
	Roots    []string `json:"roots"`
	Files    []File   `json:"files"`
	Warnings []string `json:"warnings,omitempty"`
}

// DefaultRoots returns the best-known Logic 2 data directories for the host
// OS. These are candidate locations, not a documented API: confirm them on the
// target machine before relying on them.
func DefaultRoots() []string {
	home, _ := os.UserHomeDir()
	var roots []string
	switch runtime.GOOS {
	case "windows":
		for _, env := range []string{"APPDATA", "LOCALAPPDATA"} {
			if dir := os.Getenv(env); dir != "" {
				roots = append(roots, filepath.Join(dir, "Saleae", "Logic"))
				roots = append(roots, filepath.Join(dir, "Saleae"))
			}
		}
	case "darwin":
		if home != "" {
			roots = append(roots, filepath.Join(home, "Library", "Application Support", "Saleae", "Logic"))
			roots = append(roots, filepath.Join(home, "Library", "Application Support", "Saleae"))
		}
	default:
		if home != "" {
			roots = append(roots,
				filepath.Join(home, ".config", "Saleae", "Logic"),
				filepath.Join(home, ".local", "share", "Saleae", "Logic"),
			)
		}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

// Scan walks the supplied directories for *.cal files. Missing directories are
// reported as warnings rather than errors.
func Scan(dirs ...string) Report {
	report := Report{}
	for _, dir := range dirs {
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
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if strings.EqualFold(filepath.Ext(path), ".cal") {
				fi, statErr := d.Info()
				if statErr != nil {
					return nil
				}
				report.Files = append(report.Files, File{
					Path:     path,
					Size:     fi.Size(),
					Modified: fi.ModTime().Format(time.RFC3339),
				})
			}
			return nil
		})
	}
	sort.Slice(report.Files, func(i, j int) bool { return report.Files[i].Path < report.Files[j].Path })
	if len(report.Roots) == 0 && len(report.Warnings) == 0 {
		report.Warnings = append(report.Warnings, "未找到可访问的 Logic 2 数据目录")
	}
	return report
}

// Deploy copies .cal files from sourceDir into targetDir. Existing files are
// backed up as <name>.bak.<timestamp> unless overwrite is false, in which case
// they are left untouched. It returns the destination paths copied.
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
		dst := filepath.Join(targetDir, entry.Name())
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
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
