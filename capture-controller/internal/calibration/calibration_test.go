package calibration

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const validCal = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<!DOCTYPE boost_serialization>
<boost_serialization signature="serialization::archive" version="19">
<DeviceCalibrationSet class_id="0" tracking_level="0" version="1">
  <mDeviceId class_id="2" tracking_level="0" version="16">
    <mDeviceId>4264409813968671024</mDeviceId>
    <mDeviceType>5</mDeviceType>
  </mDeviceId>
</DeviceCalibrationSet>
</boost_serialization>
`

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScanValidAndHexName(t *testing.T) {
	dir := t.TempDir()
	valid := write(t, dir, "4264409813968671024-1.cal", validCal)
	write(t, dir, "3b2e3a21ca4ad130.cal", validCal)
	report := Scan(dir)
	if len(report.Files) != 2 {
		t.Fatalf("files = %d, want 2", len(report.Files))
	}
	foundValid := false
	for _, f := range report.Files {
		if f.Path == valid {
			foundValid = f.Valid && f.DeviceID == "4264409813968671024"
		} else if f.Valid {
			t.Fatalf("hex-named file should be invalid: %+v", f)
		}
	}
	if !foundValid {
		t.Fatal("valid decimal file not recognized")
	}
}

func TestScanMismatchAndNonOfficial(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "123-1.cal", strings.Replace(validCal, "4264409813968671024", "124", 2))
	write(t, dir, "456-1.cal", "not a calibration file")
	report := Scan(dir)
	for _, f := range report.Files {
		if f.Valid {
			t.Fatalf("expected invalid file: %+v", f)
		}
	}
	if len(report.Warnings) == 0 {
		t.Fatal("expected warnings")
	}
}

func TestScanMissingDirectoryReportsWarning(t *testing.T) {
	report := Scan(filepath.Join(t.TempDir(), "missing"))
	if len(report.Warnings) == 0 {
		t.Fatal("不可访问的目录必须产生 warning，不能静默忽略")
	}
}

func TestDeployRenamesByContent(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	write(t, src, "3b2e3a21ca4ad130.cal", validCal)
	copied, err := Deploy(src, dst, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != 1 || filepath.Base(copied[0]) != "4264409813968671024-1.cal" {
		t.Fatalf("copied = %v", copied)
	}
}

func TestDefaultRootsNoGuessOnNonDarwin(t *testing.T) {
	if runtime.GOOS == "darwin" {
		roots := DefaultRoots()
		if len(roots) != 1 || !strings.Contains(roots[0], "LogicAutomation") {
			t.Fatalf("darwin roots = %v", roots)
		}
		return
	}
	if roots := DefaultRoots(); len(roots) != 0 {
		t.Fatalf("non-darwin roots should be empty, got %v", roots)
	}
}
