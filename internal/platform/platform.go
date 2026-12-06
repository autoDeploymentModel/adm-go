package platform

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

type GPUInfo struct {
	Name         string `json:"name"`
	TotalVRAM    uint64 `json:"total_vram"`
	UsedVRAM     uint64 `json:"used_vram"`
	IsIntegrated bool   `json:"is_integrated"`
}

type SystemInfo struct {
	TotalRAM         uint64    `json:"total_ram"`
	UsedRAM          uint64    `json:"used_ram"`
	TotalVRAM        uint64    `json:"total_vram"`
	UsedVRAM         uint64    `json:"used_vram"`
	HasGPU           bool      `json:"has_gpu"`
	CPUUsage         float32   `json:"cpu_usage"`
	CPUPhysicalCores int       `json:"cpu_physical_cores"`
	CPULogicalCores  int       `json:"cpu_logical_cores"`
	GPUs             []GPUInfo `json:"gpus"`
}

type GitRepoInfo struct {
	GitInstalled bool `json:"git_installed"`
	IsRepo       bool `json:"is_repo"`
}

func GetSystemInfo() (SystemInfo, error) {
	info := SystemInfo{GPUs: []GPUInfo{}}
	if vm, err := mem.VirtualMemory(); err == nil {
		info.TotalRAM = vm.Total
		info.UsedRAM = vm.Used
	}
	if p, err := cpu.Counts(true); err == nil {
		info.CPUPhysicalCores = p
	}
	if l, err := cpu.Counts(false); err == nil {
		info.CPULogicalCores = l
	}
	if percents, err := cpu.Percent(0, false); err == nil && len(percents) > 0 {
		info.CPUUsage = float32(percents[0])
	}
	gpus := DetectGPUs()
	info.GPUs = gpus
	for _, g := range gpus {
		info.TotalVRAM += g.TotalVRAM
		info.UsedVRAM += g.UsedVRAM
	}
	info.HasGPU = len(gpus) > 0
	return info, nil
}

func DetectGPUs() []GPUInfo {
	var out []GPUInfo
	if runtime.GOOS == "windows" {
		out = detectWindowsGPUs()
	} else if runtime.GOOS == "darwin" {
		out = detectMacGPUs()
	} else {
		out = detectLinuxGPUs()
	}
	if len(out) == 0 {
		out = detectNvidiaSMI()
	}
	return out
}

func detectNvidiaSMI() []GPUInfo {
	cmd := exec.Command("nvidia-smi", "--query-gpu=name,memory.total,memory.used", "--format=csv,noheader,nounits")
	configureHidden(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	var out []GPUInfo
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			continue
		}
		total, _ := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
		used, _ := strconv.ParseUint(strings.TrimSpace(parts[2]), 10, 64)
		out = append(out, GPUInfo{
			Name:      strings.TrimSpace(parts[0]),
			TotalVRAM: total * 1024 * 1024,
			UsedVRAM:  used * 1024 * 1024,
		})
	}
	return out
}

func detectWindowsGPUs() []GPUInfo {
	cmd := exec.Command("powershell", "-NoProfile", "-Command",
		"Get-CimInstance Win32_VideoController | Select-Object Name,AdapterRAM | ConvertTo-Csv -NoTypeInformation")
	configureHidden(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	var out []GPUInfo
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for i, line := range lines {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}
		name := strings.Trim(strings.TrimSpace(parts[0]), `"`)
		ram, _ := strconv.ParseUint(strings.Trim(strings.TrimSpace(parts[1]), `"`), 10, 64)
		if name == "" {
			continue
		}
		lower := strings.ToLower(name)
		integrated := strings.Contains(lower, "intel") || strings.Contains(lower, "radeon graphics") || strings.Contains(lower, "vega")
		out = append(out, GPUInfo{Name: name, TotalVRAM: ram, IsIntegrated: integrated})
	}
	return out
}

func detectMacGPUs() []GPUInfo {
	cmd := exec.Command("system_profiler", "SPDisplaysDataType")
	configureHidden(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	var out []GPUInfo
	var current *GPUInfo
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "Chipset Model:") {
			name := strings.TrimSpace(strings.TrimPrefix(line, "Chipset Model:"))
			current = &GPUInfo{Name: name}
			out = append(out, *current)
		}
	}
	return out
}

func detectLinuxGPUs() []GPUInfo {
	cmd := exec.Command("sh", "-c", "lspci 2>/dev/null | grep -Ei 'vga|3d|display'")
	configureHidden(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	var out []GPUInfo
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if idx := strings.Index(line, ": "); idx >= 0 {
			line = line[idx+2:]
		}
		lower := strings.ToLower(line)
		integrated := strings.Contains(lower, "intel") || strings.Contains(lower, "integrated")
		out = append(out, GPUInfo{Name: line, IsIntegrated: integrated})
	}
	return out
}

func GetHwinfo(kind string) (map[string]any, error) {
	switch kind {
	case "cpu":
		model := ""
		if infos, err := cpu.Info(); err == nil && len(infos) > 0 {
			model = infos[0].ModelName
		}
		threads, _ := cpu.Counts(false)
		return map[string]any{"model": model, "threads": threads}, nil
	case "ram":
		if vm, err := mem.VirtualMemory(); err == nil {
			return map[string]any{"sizeMb": vm.Total / 1024 / 1024}, nil
		}
		return map[string]any{}, nil
	case "gpu":
		gpus := DetectGPUs()
		if len(gpus) > 0 {
			return map[string]any{"model": gpus[0].Name, "vramMb": gpus[0].TotalVRAM / 1024 / 1024}, nil
		}
		return map[string]any{}, nil
	case "os":
		name := runtime.GOOS
		version := ""
		if h, err := host.Info(); err == nil {
			name = h.Platform
			version = h.PlatformVersion
		}
		return map[string]any{"name": name, "version": version}, nil
	default:
		return map[string]any{}, nil
	}
}

func IsDirectory(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func CheckGitRepo(path string) GitRepoInfo {
	cmd := exec.Command("git", "-C", path, "rev-parse", "--is-inside-work-tree")
	configureHidden(cmd)
	raw, err := cmd.Output()
	if err != nil {
		if _, ok := err.(*exec.Error); ok {
			return GitRepoInfo{GitInstalled: false, IsRepo: false}
		}
		if strings.Contains(err.Error(), "executable file not found") {
			return GitRepoInfo{GitInstalled: false, IsRepo: false}
		}
		return GitRepoInfo{GitInstalled: true, IsRepo: false}
	}
	return GitRepoInfo{GitInstalled: true, IsRepo: strings.TrimSpace(string(raw)) == "true"}
}

func CheckVCRedist() bool {
	if runtime.GOOS != "windows" {
		return true
	}
	return checkVCRedistWindows()
}

func CheckLlamaCppRuntime() *string {
	if runtime.GOOS != "linux" {
		return nil
	}
	if !vulkanLoaderPresent() {
		msg := "未检测到 Vulkan 运行库（libvulkan.so.1）：Linux 版 llama.cpp 只有 Vulkan 构建，缺它只能用 CPU 推理。请安装 libvulkan1（Debian/Ubuntu）或 vulkan-loader（Fedora/Arch）"
		return &msg
	}
	if !vulkanICDPresent() {
		msg := "已装 Vulkan 运行库，但未找到显卡 Vulkan 驱动（/usr/share/vulkan/icd.d 下无 ICD）：请安装对应显卡驱动（NVIDIA 为 nvidia-driver，AMD/Intel 为 mesa-vulkan-drivers）"
		return &msg
	}
	return nil
}

func vulkanLoaderPresent() bool {
	if out, err := exec.Command("ldconfig", "-p").Output(); err == nil && strings.Contains(string(out), "libvulkan.so.1") {
		return true
	}
	candidates := []string{
		"/usr/lib/x86_64-linux-gnu/libvulkan.so.1",
		"/usr/lib/aarch64-linux-gnu/libvulkan.so.1",
		"/usr/lib64/libvulkan.so.1",
		"/usr/lib/libvulkan.so.1",
		"/usr/local/lib/libvulkan.so.1",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return true
		}
	}
	return false
}

func vulkanICDPresent() bool {
	dirs := []string{"/usr/share/vulkan/icd.d", "/usr/local/share/vulkan/icd.d", "/etc/vulkan/icd.d"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local/share/vulkan/icd.d"))
	}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				return true
			}
		}
	}
	return false
}

func FormatBytes(bytes uint64) string {
	const k = 1024
	sizes := []string{"B", "KB", "MB", "GB", "TB"}
	if bytes < k {
		return fmt.Sprintf("%d B", bytes)
	}
	v := float64(bytes)
	i := 0
	for v >= k && i < len(sizes)-1 {
		v /= k
		i++
	}
	return fmt.Sprintf("%.1f %s", v, sizes[i])
}
