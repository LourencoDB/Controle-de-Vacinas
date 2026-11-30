//go:build linux

package main

import (
	"fmt"
	"os/exec"
)

func notify(s string)          { fmt.Println(s) }
func browser(url string) error { return exec.Command("xdg-open", url).Start() }
