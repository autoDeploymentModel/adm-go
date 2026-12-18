package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const (
	AppIdentifier   = "com.adm.admgo"
	AppName         = "ADM-GO"
	ProductName     = "ADM-Go"
	SingleInstance  = "com.adm.admgo"
	DefaultPort     = 5678
	DefaultCtxSize  = 25600
	MaxAttachmentMB = 20
)

// Version is populated from the root version.go at startup.
var Version string

type AgentProxyConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

type LaunchParams struct {
	CtxSize           *int     `json:"ctx_size"`
	Port              *uint16  `json:"port"`
	Host              *string  `json:"host"`
	MultiGPU          bool     `json:"multi_gpu"`
	SplitMode         *string  `json:"split_mode"`
	TensorSplit       *string  `json:"tensor_split"`
	MainGPU           *int     `json:"main_gpu"`
	Device            *string  `json:"device"`
	ExcludeIntegrated bool     `json:"exclude_integrated"`
	Reasoning         *string  `json:"reasoning"`
	Temperature       *float64 `json:"temperature"`
}

type WorkDirEntry struct {
	Path      string `json:"path"`
	IsDefault bool   `json:"is_default"`
}

type Settings struct {
	LaunchParams           LaunchParams     `json:"launch_params"`
	AgentWorkdir           string           `json:"agent_workdir"`
	AgentWorkdirs          []WorkDirEntry   `json:"agent_workdirs"`
	AgentDefaultProvider   string           `json:"agent_default_provider"`
	AgentThinkingEnabled   bool             `json:"agent_thinking_enabled"`
	AgentReasoningEffort   string           `json:"agent_reasoning_effort"`
	AgentTemperature       *float64         `json:"agent_temperature"`
	DebugLogging           bool             `json:"debug_logging"`
	Language               string           `json:"language"`
	AgentVisionModel       string           `json:"agent_vision_model"`
	AgentProxy             AgentProxyConfig `json:"agent_proxy"`
	AgentAllowAllTools     bool             `json:"agent_allow_all_tools"`
	AgentLSPEnabled        *bool            `json:"agent_lsp_enabled,omitempty"`
	AgentProjectMemorySync *bool            `json:"agent_project_memory_sync,omitempty"`
	AgentBrowserEnabled    *bool            `json:"agent_browser_enabled,omitempty"`
	AgentBrowserHeadless   *bool            `json:"agent_browser_headless,omitempty"`
	AgentLiveReasoning     *bool            `json:"agent_live_reasoning,omitempty"`
	AgentModelSyncPending  bool             `json:"agent_model_sync_pending"`
}

type SaveSettingsResult struct {
	AgentSyncError *string `json:"agent_sync_error"`
}

func DefaultSettings() Settings {
	return Settings{
		LaunchParams:         LaunchParams{},
		AgentWorkdirs:        []WorkDirEntry{},
		AgentThinkingEnabled: true,
		AgentProxy:           AgentProxyConfig{},
	}
}

var configWriteMu sync.Mutex

func exeDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}

func homeDir() (string, error) {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h, nil
	}
	return "", errors.New("无法确定用户主目录")
}

func localAppDataDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); v != "" {
		return v, nil
	}
	if v := strings.TrimSpace(os.Getenv("USERPROFILE")); v != "" {
		return filepath.Join(v, "AppData", "Local"), nil
	}
	return "", errors.New("无法确定本地应用数据目录（LOCALAPPDATA）")
}

// 安装目录可写性探测结果缓存：exe 所在目录在进程生命周期内不会变化。
var (
	installDirWritableOnce sync.Once
	installDirWritable     bool
)

// canWriteInstallDir 通过创建临时文件判断 exe 所在目录能否写入。
// 机器级安装（Program Files）与 MSIX 只读包下不可写，运行时数据必须换到用户目录，
// 否则 config.json / models / llamacpp 全部创建失败（llama.cpp 下载会直接报错）。
func canWriteInstallDir(exe string) bool {
	installDirWritableOnce.Do(func() {
		f, err := os.CreateTemp(exe, ".adm-go-write-*")
		if err != nil {
			return
		}
		name := f.Name()
		_ = f.Close()
		_ = os.Remove(name)
		installDirWritable = true
	})
	return installDirWritable
}

// admUserDataDir 返回 Windows 本地应用数据目录下的 ADM-Go 数据根（%LOCALAPPDATA%\ADM-Go）。
// 安装目录不可写时（机器级安装 / MSIX）运行时数据落到这里。
func admUserDataDir() (string, error) {
	base, err := localAppDataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, ProductName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// windowsRootDir 选择 Windows 运行时数据根目录：exe 目录可写时沿用便携/开发布局，
// 不可写时回退 ADM-Go 用户数据目录。
func windowsRootDir() (string, error) {
	exe, err := exeDir()
	if err != nil {
		return "", err
	}
	return pickWindowsRoot(exe, canWriteInstallDir(exe))
}

func pickWindowsRoot(exe string, writable bool) (string, error) {
	if writable {
		return exe, nil
	}
	return admUserDataDir()
}

func DataDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("ADM_GO_DATA_DIR")); v != "" {
		abs, err := filepath.Abs(v)
		if err != nil {
			return "", err
		}
		_ = os.MkdirAll(abs, 0o755)
		return abs, nil
	}
	if runtime.GOOS == "windows" {
		return windowsRootDir()
	}
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	var dir string
	if runtime.GOOS == "darwin" {
		dir = filepath.Join(home, "Library", "Application Support", AppIdentifier)
	} else {
		base := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
		if base == "" {
			base = filepath.Join(home, ".local", "share")
		}
		dir = filepath.Join(base, AppIdentifier)
	}
	_ = os.MkdirAll(dir, 0o755)
	return dir, nil
}

func BaseDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("ADM_GO_BASE_DIR")); v != "" {
		abs, err := filepath.Abs(v)
		if err != nil {
			return "", err
		}
		_ = os.MkdirAll(abs, 0o755)
		return abs, nil
	}
	if runtime.GOOS != "windows" {
		return DataDir()
	}
	exe, err := exeDir()
	if err != nil {
		return "", err
	}
	// 只读安装目录（Program Files 机器级安装 / MSIX）：模型与 llama.cpp 必须放到可写的
	// 用户目录（%LOCALAPPDATA%\ADM-Go），否则下载或解压会因 Access is denied 失败
	if !canWriteInstallDir(exe) {
		return admUserDataDir()
	}
	if st, err := os.Stat(filepath.Join(exe, "llamacpp")); err == nil && st.IsDir() {
		return exe, nil
	}
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for {
			if st, err := os.Stat(filepath.Join(dir, "llamacpp")); err == nil && st.IsDir() {
				return dir, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return exe, nil
}

func ConfigPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func ModelsDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("ADM_GO_MODELS_DIR")); v != "" {
		_ = os.MkdirAll(v, 0o755)
		return v, nil
	}
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "models")
	_ = os.MkdirAll(p, 0o755)
	return p, nil
}

func LlamaCppDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("ADM_GO_LLAMACPP_DIR")); v != "" {
		return v, nil
	}
	dir, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "llamacpp"), nil
}

func UpdatesDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		if base, e := BaseDir(); e == nil {
			return filepath.Join(base, "updates"), nil
		}
		return "", err
	}
	return filepath.Join(dir, "updates"), nil
}

func AttachmentsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "attachments")
	_ = os.MkdirAll(p, 0o755)
	return p, nil
}

func DesktopLogDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("ADM_LOG_DIR")); v != "" {
		_ = os.MkdirAll(v, 0o755)
		return v, nil
	}
	if runtime.GOOS == "windows" {
		base, err := localAppDataDir()
		if err != nil {
			return "", err
		}
		p := filepath.Join(base, "ADM", "logs")
		_ = os.MkdirAll(p, 0o755)
		return p, nil
	}
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "logs")
	_ = os.MkdirAll(p, 0o755)
	return p, nil
}

func ServerLogDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("ADMAGENT_LOG_DIR")); v != "" {
		return v, nil
	}
	if runtime.GOOS == "windows" {
		base, err := localAppDataDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "admAgent", "log"), nil
	}
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "admAgent"), nil
}

func AgentConfigDir() (string, error) {
	if runtime.GOOS == "windows" {
		base, err := localAppDataDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "admAgent"), nil
	}
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "admAgent"), nil
}

func agentExeName() string {
	if runtime.GOOS == "windows" {
		return "admAgent.exe"
	}
	return "admAgent"
}

func AgentBinaryPath() (string, error) {
	if v := strings.TrimSpace(os.Getenv("ADM_AGENT_PATH")); v != "" {
		return v, nil
	}
	candidates := []string{}
	if exe, err := exeDir(); err == nil {
		candidates = append(candidates, filepath.Join(exe, agentExeName()))
		if runtime.GOOS == "darwin" {
			candidates = append(candidates, filepath.Join(exe, "..", "Resources", agentExeName()))
		}
	}
	if runtime.GOOS == "linux" {
		if appdir := strings.TrimSpace(os.Getenv("APPDIR")); appdir != "" {
			candidates = append(candidates, filepath.Join(appdir, "usr", "bin", agentExeName()))
		}
		candidates = append(candidates, filepath.Join("/usr", "lib", "adm-go", agentExeName()))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "binaries", agentExeName()))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	if len(candidates) > 0 {
		return candidates[0], nil
	}
	return "", errors.New("未找到 admAgent 工具")
}

func FindLlamaServerInDir(dir string) (string, bool) {
	target := "llama-server"
	if runtime.GOOS == "windows" {
		target = "llama-server.exe"
	}
	var found string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() && d.Name() == target {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found, found != ""
}

func LlamaServerPath() (string, error) {
	dir, err := LlamaCppDir()
	if err != nil {
		return "", err
	}
	if p, ok := FindLlamaServerInDir(dir); ok {
		return p, nil
	}
	return "", errors.New("未找到 llama-server 在目录: " + dir)
}

func PlatformDefaultWorkdir() string {
	if runtime.GOOS == "windows" {
		if d, err := exeDir(); err == nil {
			return d
		}
	}
	if h, err := homeDir(); err == nil {
		return h
	}
	if d, err := exeDir(); err == nil {
		return d
	}
	return "."
}

func AgentProcessCwd() (string, error) {
	if runtime.GOOS == "windows" {
		if p, err := AgentBinaryPath(); err == nil {
			return filepath.Dir(p), nil
		}
		return exeDir()
	}
	return DataDir()
}

func NormalizeVisionModel(value string) string {
	switch strings.TrimSpace(value) {
	case "", "admAgent/admImage-model":
		return "admAgent/adm-models"
	default:
		return strings.TrimSpace(value)
	}
}

func LoadSettings() (Settings, error) {
	path, err := ConfigPath()
	if err != nil {
		return DefaultSettings(), err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultSettings(), nil
		}
		return DefaultSettings(), err
	}
	settings := DefaultSettings()
	if err := json.Unmarshal(raw, &settings); err != nil {
		return DefaultSettings(), err
	}
	settings.AgentVisionModel = NormalizeVisionModel(settings.AgentVisionModel)
	if settings.AgentWorkdirs == nil {
		settings.AgentWorkdirs = []WorkDirEntry{}
	}
	return settings, nil
}

func SaveSettings(settings Settings) (SaveSettingsResult, error) {
	settings.AgentVisionModel = NormalizeVisionModel(settings.AgentVisionModel)
	if settings.AgentWorkdirs == nil {
		settings.AgentWorkdirs = []WorkDirEntry{}
	}
	path, err := ConfigPath()
	if err != nil {
		return SaveSettingsResult{}, err
	}
	configWriteMu.Lock()
	defer configWriteMu.Unlock()
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return SaveSettingsResult{}, err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return SaveSettingsResult{}, err
	}
	if f, err := os.OpenFile(path, os.O_RDWR, 0o644); err == nil {
		_ = f.Sync()
		_ = f.Close()
	}
	return SaveSettingsResult{}, nil
}

func loadWorkdirs() ([]WorkDirEntry, error) {
	settings, err := LoadSettings()
	if err != nil {
		return nil, err
	}
	if len(settings.AgentWorkdirs) == 0 && strings.TrimSpace(settings.AgentWorkdir) != "" {
		migrated := []WorkDirEntry{{Path: settings.AgentWorkdir, IsDefault: true}}
		if err := saveWorkdirsInternal(migrated); err != nil {
			return nil, err
		}
		return migrated, nil
	}
	if settings.AgentWorkdirs == nil {
		return []WorkDirEntry{}, nil
	}
	return settings.AgentWorkdirs, nil
}

func saveWorkdirsInternal(dirs []WorkDirEntry) error {
	settings, err := LoadSettings()
	if err != nil {
		return err
	}
	settings.AgentWorkdirs = dirs
	defaultPath := ""
	for _, d := range dirs {
		if d.IsDefault {
			defaultPath = d.Path
			break
		}
	}
	if defaultPath == "" && len(dirs) > 0 {
		defaultPath = dirs[0].Path
	}
	settings.AgentWorkdir = defaultPath
	_, err = SaveSettings(settings)
	return err
}

func EnsureDefaultWorkdir() (string, error) {
	settings, err := LoadSettings()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(settings.AgentWorkdir) != "" {
		return settings.AgentWorkdir, nil
	}
	dirs, err := loadWorkdirs()
	if err != nil {
		return "", err
	}
	if len(dirs) > 0 {
		def := dirs[0].Path
		for _, d := range dirs {
			if d.IsDefault {
				def = d.Path
				break
			}
		}
		settings.AgentWorkdir = def
		if _, err := SaveSettings(settings); err != nil {
			return "", err
		}
		return def, nil
	}
	def := PlatformDefaultWorkdir()
	if err := saveWorkdirsInternal([]WorkDirEntry{{Path: def, IsDefault: true}}); err != nil {
		return "", err
	}
	return def, nil
}

func SetAgentWorkdir(workdir string) error {
	settings, err := LoadSettings()
	if err != nil {
		return err
	}
	settings.AgentWorkdir = strings.TrimSpace(workdir)
	_, err = SaveSettings(settings)
	return err
}

func GetWorkdirs() ([]WorkDirEntry, error) {
	if _, err := EnsureDefaultWorkdir(); err != nil {
		return nil, err
	}
	return loadWorkdirs()
}

func AddWorkdir(path string) ([]WorkDirEntry, error) {
	dirs, err := loadWorkdirs()
	if err != nil {
		return nil, err
	}
	path = strings.TrimSpace(path)
	for _, d := range dirs {
		if d.Path == path {
			return dirs, nil
		}
	}
	dirs = append(dirs, WorkDirEntry{Path: path, IsDefault: len(dirs) == 0})
	if err := saveWorkdirsInternal(dirs); err != nil {
		return nil, err
	}
	return dirs, nil
}

func RemoveWorkdir(path string) ([]WorkDirEntry, error) {
	dirs, err := loadWorkdirs()
	if err != nil {
		return nil, err
	}
	path = strings.TrimSpace(path)
	removedDefault := false
	out := dirs[:0]
	for _, d := range dirs {
		if d.Path == path {
			removedDefault = removedDefault || d.IsDefault
			continue
		}
		out = append(out, d)
	}
	if removedDefault && len(out) > 0 {
		out[0].IsDefault = true
	}
	if err := saveWorkdirsInternal(out); err != nil {
		return nil, err
	}
	return out, nil
}

func SetDefaultWorkdir(path string) ([]WorkDirEntry, error) {
	dirs, err := loadWorkdirs()
	if err != nil {
		return nil, err
	}
	path = strings.TrimSpace(path)
	for i := range dirs {
		dirs[i].IsDefault = dirs[i].Path == path
	}
	if err := saveWorkdirsInternal(dirs); err != nil {
		return nil, err
	}
	return dirs, nil
}

func ValidateWorkdirs() ([]string, error) {
	dirs, err := loadWorkdirs()
	if err != nil {
		return nil, err
	}
	removed := []string{}
	removedDefault := false
	out := dirs[:0]
	for _, d := range dirs {
		st, err := os.Stat(d.Path)
		if err != nil || !st.IsDir() {
			removed = append(removed, d.Path)
			removedDefault = removedDefault || d.IsDefault
			continue
		}
		out = append(out, d)
	}
	if removedDefault && len(out) > 0 {
		out[0].IsDefault = true
	}
	if len(removed) > 0 {
		if err := saveWorkdirsInternal(out); err != nil {
			return nil, err
		}
	}
	return removed, nil
}
