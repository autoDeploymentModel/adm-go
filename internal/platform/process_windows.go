//go:build windows

package platform

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

func configureHidden(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags = createNoWindow
}

func ConfigureHidden(cmd *exec.Cmd) { configureHidden(cmd) }

func KillProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	configureHidden(cmd)
	_ = cmd.Run()
}

func KillProcessByName(name string) {
	cmd := exec.Command("taskkill", "/IM", name, "/F")
	configureHidden(cmd)
	_ = cmd.Run()
}

func checkVCRedistWindows() bool {
	dirs := []string{`C:\Windows\System32`}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, exe[:len(exe)-len("\\"+filepathBase(exe))])
	}
	dlls := []string{"vcruntime140.dll", "vcruntime140_1.dll", "msvcp140.dll"}
	for _, dll := range dlls {
		found := false
		for _, dir := range dirs {
			if _, err := os.Stat(dir + `\` + dll); err == nil {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func filepathBase(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '\\' || p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}
