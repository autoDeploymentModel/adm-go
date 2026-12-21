package service

import (
	"os"

	"admgo/internal/config"
	"admgo/internal/logging"
)

type SettingsService struct{}

func NewSettingsService() *SettingsService {
	return &SettingsService{}
}

func (s *SettingsService) DeleteLlamaCpp() error {
	dir, err := config.LlamaCppDir()
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// SetDebugLogging 本机执行器：只切换桌面日志级别，不再写本地配置（配置走 /v1/settings debug.logging）。
func (s *SettingsService) SetDebugLogging(enabled bool) error {
	logging.SetDebugEnabled(enabled)
	return nil
}
