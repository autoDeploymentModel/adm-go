package service

import "testing"

// save_settings 缺少 settings 参数时必须报错，而不是把零值 Settings 整份写盘
// （曾导致前端语言切换调用形状错误时清空 agent_workdirs）。
func TestInvokeSaveSettingsMissingSettings(t *testing.T) {
	b := &BridgeService{settings: &SettingsService{}}
	if _, err := b.Invoke("save_settings", map[string]any{"language": "en"}); err == nil {
		t.Fatal("expected error for missing settings argument")
	}
}
