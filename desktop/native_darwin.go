//go:build darwin

package main

import (
	"os"
	"path/filepath"
)

// prepareNativeLib locates libenergy.dylib in the .app bundle. The dylib is
// shipped beside the executable (Contents/MacOS) or under Contents/Frameworks.
func prepareNativeLib() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	base := filepath.Dir(exe)
	for _, p := range []string{
		filepath.Join(base, "libenergy.dylib"),
		filepath.Join(base, "..", "Frameworks", "libenergy.dylib"),
		filepath.Join(base, "..", "Resources", "libenergy.dylib"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
