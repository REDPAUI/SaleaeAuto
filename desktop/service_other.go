//go:build !windows

package main

import "os/exec"

var embeddedController []byte

func embeddedControllerName() string { return "capture-controller" }

func configureServiceProcess(cmd *exec.Cmd) {}
