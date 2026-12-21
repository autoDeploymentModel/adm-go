package service

import "admgo/internal/logging"

type SettingsService struct{}

func NewSettingsService() *SettingsService {
	return &SettingsService{}
}

func (s *SettingsService) SetDebugLogging(enabled bool) error {
	logging.SetDebugEnabled(enabled)
	return nil
}
