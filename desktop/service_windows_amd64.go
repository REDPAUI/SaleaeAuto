//go:build windows && amd64

package main

import _ "embed"

//go:embed assets/capture-controller-windows-amd64.exe
var embeddedController []byte

func embeddedControllerName() string { return "capture-controller.exe" }
