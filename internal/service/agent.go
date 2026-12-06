package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"admgo/internal/agent"
	"admgo/internal/config"
)

type AgentService struct {
	agent *agent.Manager
}

func NewAgentService(m *agent.Manager) *AgentService {
	return &AgentService{agent: m}
}

func (s *AgentService) StartAgentServer(clientID string) (agent.Info, error) {
	return s.agent.Start(clientID)
}

func (s *AgentService) CreateWorkspace(path, clientID string) (agent.Info, error) {
	return s.agent.CreateWorkspace(path, clientID)
}

func (s *AgentService) SwitchWorkspace(workspaceID string) error {
	return s.agent.SwitchWorkspace(workspaceID)
}

func (s *AgentService) StopAgentServer() error {
	s.agent.Stop("user_stop")
	return nil
}

func (s *AgentService) GetAgentServerStatus() agent.Status {
	return s.agent.Status()
}

func (s *AgentService) AgentHTTPRequest(method, path string, body any) (any, error) {
	return s.agent.HTTPRequest(method, path, body)
}

func (s *AgentService) AgentSubscribeEvents(workspaceID, clientID string) error {
	return s.agent.Subscribe(workspaceID, clientID)
}

func (s *AgentService) CheckAdmAgent() agent.AdmAgentInfo {
	return s.agent.CheckBinary()
}

func (s *AgentService) GetAdmAgentVersion() (*string, error) {
	return s.agent.Version()
}

func (s *AgentService) GetAgentWorkdir() (string, error) {
	return config.EnsureDefaultWorkdir()
}

func (s *AgentService) SetAgentWorkdir(workdir string) error {
	return config.SetAgentWorkdir(workdir)
}

func (s *AgentService) GetWorkdirs() ([]config.WorkDirEntry, error) {
	return config.GetWorkdirs()
}

func (s *AgentService) AddWorkdir(path string) ([]config.WorkDirEntry, error) {
	return config.AddWorkdir(path)
}

func (s *AgentService) RemoveWorkdir(path string) ([]config.WorkDirEntry, error) {
	return config.RemoveWorkdir(path)
}

func (s *AgentService) SetDefaultWorkdir(path string) ([]config.WorkDirEntry, error) {
	return config.SetDefaultWorkdir(path)
}

func (s *AgentService) ValidateWorkdirs() ([]string, error) {
	return config.ValidateWorkdirs()
}

func (s *AgentService) ReadProjectMemory(workspaceID string) (any, error) {
	dataDir, err := s.workspaceDataDir(workspaceID)
	if err != nil || dataDir == "" {
		return []any{}, nil
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "project_memory.json"))
	if err != nil {
		return []any{}, nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return []any{}, nil
	}
	return v, nil
}

func (s *AgentService) UpdateProjectMemory(workspaceID string, anchors []map[string]any) error {
	dataDir, err := s.workspaceDataDir(workspaceID)
	if err != nil {
		return err
	}
	if dataDir == "" {
		return fmt.Errorf("workspace data_dir 为空")
	}
	now := time.Now().Unix()
	seen := map[string]bool{}
	out := make([]map[string]any, 0, len(anchors))
	for _, item := range anchors {
		kind, _ := item["kind"].(string)
		if kind != "constraint" && kind != "decision" {
			continue
		}
		value, _ := item["value"].(string)
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key, _ := item["key"].(string)
		key = strings.TrimSpace(key)
		if key == "" {
			key = kind + ":" + value
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		o := map[string]any{"kind": kind, "key": key, "value": value}
		if why, _ := item["why"].(string); strings.TrimSpace(why) != "" {
			o["why"] = strings.TrimSpace(why)
		}
		if src, _ := item["source"].(string); strings.TrimSpace(src) != "" {
			o["source"] = strings.TrimSpace(src)
		}
		o["updated_at"] = now
		out = append(out, o)
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dataDir, "project_memory.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}

func (s *AgentService) workspaceDataDir(workspaceID string) (string, error) {
	if workspaceID == "" {
		return "", fmt.Errorf("workspace_id 为空")
	}
	v, err := s.agent.HTTPRequest(http.MethodGet, "/v1/workspaces/"+workspaceID, nil)
	if err != nil {
		return "", err
	}
	obj, _ := v.(map[string]any)
	if obj == nil {
		return "", fmt.Errorf("workspace 响应异常")
	}
	dir, _ := obj["data_dir"].(string)
	return dir, nil
}

func (s *AgentService) SetAgentModelSyncPending(pending bool) error {
	settings, err := config.LoadSettings()
	if err != nil {
		return err
	}
	settings.AgentModelSyncPending = pending
	_, err = config.SaveSettings(settings)
	return err
}

func (s *AgentService) AdoptAgentModelSettings(providerKey string, modelCfg map[string]any) error {
	settings, err := config.LoadSettings()
	if err != nil {
		return err
	}
	if providerKey != "" {
		settings.AgentDefaultProvider = providerKey
	}
	if reasoning, _ := modelCfg["reasoning_effort"].(string); reasoning != "" {
		settings.AgentReasoningEffort = reasoning
	}
	if temp, ok := modelCfg["temperature"].(float64); ok {
		settings.AgentTemperature = &temp
	}
	settings.AgentModelSyncPending = false
	_, err = config.SaveSettings(settings)
	return err
}

func (s *AgentService) AgentLspFixTargets() []any {
	return []any{}
}

func (s *AgentService) AgentLspFix(lspName string) (string, error) {
	return "", fmt.Errorf("LSP 修复请通过服务端 /v1/lsp/fix 执行")
}

func (s *AgentService) ExportDiagnostics(out string, includeSensitive bool, since string) (string, error) {
	return "", fmt.Errorf("诊断导出尚未移植")
}

// ===== 云端 Provider =====

func slugifyProvider(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			b.WriteRune(r)
			lastDash = r == '-'
		} else if !lastDash {
			b.WriteRune('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return "model"
	}
	return out
}

func (s *AgentService) ensureServer() error {
	return s.agent.EnsureServer()
}

func (s *AgentService) AddCloudProvider(input map[string]any) (map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	name, _ := input["name"].(string)
	key := slugifyProvider(name)
	modelID, _ := input["model_id"].(string)
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, fmt.Errorf("模型ID不能为空")
	}
	body := map[string]any{
		"name":            input["name"],
		"base_url":        input["base_url"],
		"api_key":         input["api_key"],
		"model_id":        modelID,
		"ctx_size":        input["context_window"],
		"supports_images": input["supports_images"],
		"can_reason":      input["can_reason"],
	}
	status, raw, err := s.agentHTTPStatus(http.MethodPut, "/v1/config/providers/"+key, body)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d %s", status, string(raw))
	}
	return map[string]any{"key": key, "success": true}, nil
}

func (s *AgentService) ListCloudProviders() ([]map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	list, err := s.agent.GetProviders()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		key, _ := item["key"].(string)
		if key == "" || key == "local" {
			continue
		}
		name, _ := item["name"].(string)
		baseURL, _ := item["base_url"].(string)
		apiKey, _ := item["api_key"].(string)
		ctxSize := numberValue(item["ctx_size"])
		modelID := ""
		supportsImages := false
		canReason := false
		if models, ok := item["models"].([]any); ok && len(models) > 0 {
			if m, ok := models[0].(map[string]any); ok {
				modelID, _ = m["id"].(string)
				ctxSize = numberValue(m["ctx_size"])
				supportsImages, _ = m["supports_images"].(bool)
				canReason, _ = m["can_reason"].(bool)
			}
		}
		out = append(out, map[string]any{
			"key":             key,
			"name":            name,
			"base_url":        baseURL,
			"api_key":         apiKey,
			"context_window":  ctxSize,
			"model_id":        modelID,
			"supports_images": supportsImages,
			"can_reason":      canReason,
		})
	}
	return out, nil
}

func (s *AgentService) UpdateCloudProvider(key string, input map[string]any) (map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	modelID, _ := input["model_id"].(string)
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, fmt.Errorf("模型ID不能为空")
	}
	body := map[string]any{
		"name":            input["name"],
		"base_url":        input["base_url"],
		"api_key":         input["api_key"],
		"model_id":        modelID,
		"ctx_size":        input["context_window"],
		"supports_images": input["supports_images"],
		"can_reason":      input["can_reason"],
	}
	status, raw, err := s.agentHTTPStatus(http.MethodPut, "/v1/config/providers/"+key, body)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d %s", status, string(raw))
	}
	return map[string]any{"key": key, "success": true}, nil
}

func (s *AgentService) DeleteCloudProvider(key string) (map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	status, raw, err := s.agentHTTPStatus(http.MethodDelete, "/v1/config/providers/"+key, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d %s", status, string(raw))
	}
	return map[string]any{"key": key, "success": true}, nil
}

func (s *AgentService) ProbeModelsEndpoint(baseURL, apiKey string) ([]string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("Base URL 不能为空")
	}
	req, err := http.NewRequest(http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求模型列表失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var raw any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("响应不是 OpenAI 兼容的模型列表")
	}
	items, _ := raw.([]any)
	if obj, isObj := raw.(map[string]any); isObj {
		items, _ = obj["data"].([]any)
	}
	if items == nil {
		return nil, fmt.Errorf("响应不是 OpenAI 兼容的模型列表")
	}
	out := []string{}
	for _, item := range items {
		switch v := item.(type) {
		case string:
			if v != "" {
				out = append(out, v)
			}
		case map[string]any:
			if id, _ := v["id"].(string); id != "" {
				out = append(out, id)
			}
		}
	}
	return out, nil
}

// ===== MCP =====

func (s *AgentService) ListMcpServers() ([]map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	status, raw, err := s.agentHTTPStatus(http.MethodGet, "/v1/config/mcp", nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d", status)
	}
	var arr []map[string]any
	if json.Unmarshal(raw, &arr) != nil {
		return []map[string]any{}, nil
	}
	return arr, nil
}

func (s *AgentService) AddMcpServer(input map[string]any) (map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	return s.putMcp(input, "")
}

func (s *AgentService) UpdateMcpServer(originalName string, input map[string]any) (map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	return s.putMcp(input, originalName)
}

func (s *AgentService) putMcp(input map[string]any, originalName string) (map[string]any, error) {
	body := map[string]any{
		"original_name": originalName,
		"name":          input["name"],
		"type":          input["type"],
		"command":       input["command"],
		"args":          input["args"],
		"env":           input["env"],
		"url":           input["url"],
		"headers":       input["headers"],
		"timeout":       input["timeout"],
		"disabled":      input["disabled"],
	}
	status, raw, err := s.agentHTTPStatus(http.MethodPut, "/v1/config/mcp", body)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d %s", status, string(raw))
	}
	return map[string]any{"name": input["name"], "success": true}, nil
}

func (s *AgentService) DeleteMcpServer(name string) (map[string]any, error) {
	if err := s.ensureServer(); err != nil {
		return nil, err
	}
	status, raw, err := s.agentHTTPStatus(http.MethodPost, "/v1/config/mcp/remove", map[string]any{"name": name})
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d %s", status, string(raw))
	}
	return map[string]any{"name": name, "success": true}, nil
}

func (s *AgentService) agentHTTPStatus(method, path string, body any) (int, []byte, error) {
	return s.agent.RawRequest(method, path, body, 15*time.Second)
}

func numberValue(v any) uint64 {
	switch n := v.(type) {
	case float64:
		return uint64(n)
	case int:
		return uint64(n)
	case json.Number:
		u, _ := n.Int64()
		return uint64(u)
	case string:
		var u uint64
		_, _ = fmt.Sscanf(strings.TrimSpace(n), "%d", &u)
		return u
	default:
		return 0
	}
}
