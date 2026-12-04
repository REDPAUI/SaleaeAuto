//go:build windows && arm64

package main

import _ "embed"

//go:embed assets/capture-controller-windows-arm64.exe
var embeddedController []byte

func embeddedControllerName() string { return "capture-controller.exe" }
