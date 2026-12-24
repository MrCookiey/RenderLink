//go:build !windows

package main

import "os/exec"

func hide(cmd *exec.Cmd) *exec.Cmd { return cmd }
