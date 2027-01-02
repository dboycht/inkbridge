package main

import (
	"context"
	"strings"
	"testing"
)

func TestADBCommandHidesConsole(t *testing.T) {
	cmd := adbCommand(context.Background(), "adb", "-s", "serial", "reverse", "--list")
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("adb must run without a console window: %+v", cmd.SysProcAttr)
	}
	if got := strings.Join(cmd.Args, " "); got != "adb -s serial reverse --list" {
		t.Fatalf("argv = %q", got)
	}
}
