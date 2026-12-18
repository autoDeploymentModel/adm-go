package service

import (
	"os"
	"strings"

	"admgo/internal/agent"
	"admgo/internal/config"
	"admgo/internal/logging"
)

type SettingsService struct {
	agent *agent.Manager
}

func NewSettingsService(m *agent.Manager) *SettingsService {
	return &SettingsService{agent: m}
}

func (s *SettingsService) LoadSettings() (config.Settings, error) {
	return config.LoadSettings()
}

func (s *SettingsService) SaveSettings(settings config.Settings) (config.SaveSettingsResult, error) {
	old, _ := config.LoadSettings()
	result, err := config.SaveSettings(settings)
	if err != nil {
		return result, err
	}
	changed := old.AgentVisionModel != settings.AgentVisionModel ||
		old.AgentProxy != settings.AgentProxy ||
		old.AgentAllowAllTools != settings.AgentAllowAllTools ||
		derefBool(old.AgentLSPEnabled, true) != derefBool(settings.AgentLSPEnabled, true) ||
		derefBool(old.AgentProjectMemorySync, true) != derefBool(settings.AgentProjectMemorySync, true) ||
		derefBool(old.AgentBrowserEnabled, false) != derefBool(settings.AgentBrowserEnabled, false) ||
		derefBool(old.AgentBrowserHeadless, true) != derefBool(settings.AgentBrowserHeadless, true)
	if changed {
		provider, model := "admAgent", "adm-models"
		vision := config.NormalizeVisionModel(settings.AgentVisionModel)
		if p, mo, ok := strings.Cut(vision, "/"); ok && p != "" && mo != "" {
			provider, model = p, mo
		}
		patch := map[string]any{
			"agent_vision_model": map[string]any{"provider": provider, "model": model},
			"agent_proxy":        settings.AgentProxy,
			"options": map[string]any{
				"bash_allow_all":      settings.AgentAllowAllTools,
				"auto_lsp":            derefBool(settings.AgentLSPEnabled, true),
				"project_memory_sync": derefBool(settings.AgentProjectMemorySync, true),
			},
		}
		if err := s.agent.ApplyDesktopConfig(patch); err != nil {
			msg := "Agent 服务未运行，已保存到本地，启动后自动同步"
			result.AgentSyncError = &msg
			logging.Warnf("desktop.config", "desktop.config.sync_skipped", "agent not running", map[string]any{"err": err.Error()})
		}
		if err := s.agent.ApplyBrowserConfig(map[string]any{
			"enabled":  derefBool(settings.AgentBrowserEnabled, false),
			"headless": derefBool(settings.AgentBrowserHeadless, true),
		}); err != nil {
			msg := "浏览器设置已保存到本地，服务启动后自动同步"
			result.AgentSyncError = &msg
			logging.Warnf("desktop.config", "desktop.browser.sync_failed", "sync browser config failed", map[string]any{"err": err.Error()})
		}
	}
	return result, nil
}

func (s *SettingsService) DeleteLlamaCpp() error {
	dir, err := config.LlamaCppDir()
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func (s *SettingsService) SetDebugLogging(enabled bool) error {
	settings, err := config.LoadSettings()
	if err != nil {
		return err
	}
	settings.DebugLogging = enabled
	if _, err := config.SaveSettings(settings); err != nil {
		return err
	}
	logging.SetDebugEnabled(enabled)
	return nil
}

func (s *SettingsService) GetAgentWorkdir() (string, error) {
	return config.EnsureDefaultWorkdir()
}

func (s *SettingsService) SetAgentWorkdir(workdir string) error {
	return config.SetAgentWorkdir(workdir)
}

func (s *SettingsService) GetWorkdirs() ([]config.WorkDirEntry, error) {
	return config.GetWorkdirs()
}

func (s *SettingsService) AddWorkdir(path string) ([]config.WorkDirEntry, error) {
	return config.AddWorkdir(path)
}

func (s *SettingsService) RemoveWorkdir(path string) ([]config.WorkDirEntry, error) {
	return config.RemoveWorkdir(path)
}

func (s *SettingsService) SetDefaultWorkdir(path string) ([]config.WorkDirEntry, error) {
	return config.SetDefaultWorkdir(path)
}

func (s *SettingsService) ValidateWorkdirs() ([]string, error) {
	return config.ValidateWorkdirs()
}

func derefBool(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}
