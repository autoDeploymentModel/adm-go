package logging

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"admgo/internal/config"
	"admgo/internal/platform"
)

type Level string

const (
	Debug Level = "debug"
	Info  Level = "info"
	Warn  Level = "warn"
	Error Level = "error"
)

type Entry struct {
	TS     string         `json:"ts"`
	TSMS   int64          `json:"ts_ms"`
	Level  Level          `json:"lvl"`
	Comp   string         `json:"comp"`
	Evt    string         `json:"evt"`
	Msg    string         `json:"msg"`
	Origin string         `json:"origin"`
	Trace  map[string]any `json:"trace,omitempty"`
	Attrs  map[string]any `json:"-"`
}

type Logger struct {
	mu           sync.Mutex
	file         *os.File
	path         string
	debugEnabled bool
}

var defaultLogger *Logger

func Path() string {
	if defaultLogger == nil {
		return ""
	}
	return defaultLogger.path
}

func Init() error {
	dir, err := config.DesktopLogDir()
	if err != nil {
		return err
	}
	return InitAt(filepath.Join(dir, "adm-desktop.jsonl"))
}

func InitAt(path string) error {
	l := &Logger{path: path}
	if err := l.open(); err != nil {
		return err
	}
	defaultLogger = l
	settings, err := config.LoadSettings()
	if err == nil {
		l.debugEnabled = settings.DebugLogging
	}
	return nil
}

func (l *Logger) open() error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return err
	}
	if st, err := os.Stat(l.path); err == nil && st.Size() > 20*1024*1024 {
		_ = os.Rename(l.path, l.path+".1")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	l.file = f
	return nil
}

func (l *Logger) SetDebugEnabled(enabled bool) {
	l.mu.Lock()
	l.debugEnabled = enabled
	l.mu.Unlock()
}

func (l *Logger) emit(level Level, comp, evt, msg string, attrs, trace map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	if level == Debug && !l.debugEnabled {
		return
	}
	now := time.Now()
	if attrs == nil {
		attrs = map[string]any{}
	}
	entry := map[string]any{
		"ts":     now.Format(time.RFC3339Nano),
		"ts_ms":  now.UnixMilli(),
		"lvl":    level,
		"comp":   comp,
		"evt":    evt,
		"msg":    msg,
		"origin": "desktop",
	}
	for k, v := range attrs {
		if _, exists := entry[k]; !exists {
			entry[k] = v
		}
	}
	if len(trace) > 0 {
		entry["trace"] = trace
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	_, _ = l.file.Write(append(raw, '\n'))
}

func Emit(level Level, comp, evt, msg string, attrs, trace map[string]any) {
	if defaultLogger == nil {
		return
	}
	defaultLogger.emit(level, comp, evt, msg, attrs, trace)
}

func Debugf(comp, evt, msg string, attrs map[string]any) {
	Emit(Debug, comp, evt, msg, attrs, nil)
}

func Infof(comp, evt, msg string, attrs map[string]any) {
	Emit(Info, comp, evt, msg, attrs, nil)
}

func Warnf(comp, evt, msg string, attrs map[string]any) {
	Emit(Warn, comp, evt, msg, attrs, nil)
}

func Errorf(comp, evt, msg string, attrs map[string]any) {
	Emit(Error, comp, evt, msg, attrs, nil)
}

func Flush() {
	if defaultLogger == nil {
		return
	}
	defaultLogger.mu.Lock()
	defer defaultLogger.mu.Unlock()
	if defaultLogger.file != nil {
		_ = defaultLogger.file.Sync()
	}
}

func SetDebugEnabled(enabled bool) {
	if defaultLogger != nil {
		defaultLogger.SetDebugEnabled(enabled)
	}
}

func DebugEnabled() bool {
	if defaultLogger == nil {
		return false
	}
	defaultLogger.mu.Lock()
	defer defaultLogger.mu.Unlock()
	return defaultLogger.debugEnabled
}

func DebugLog(line string) {
	Emit(Info, "ui", "raw.line", line, map[string]any{"origin": "ui"}, nil)
}

func DebugLogStructured(comp, evt, msg string, attrs map[string]any, trace map[string]any) {
	Emit(Info, comp, evt, msg, attrs, trace)
}

func DebugLogBatch(entries []map[string]any) {
	for _, e := range entries {
		level := Info
		if v, ok := e["lvl"].(string); ok {
			level = Level(v)
		}
		comp := fmt.Sprint(e["comp"])
		evt := fmt.Sprint(e["evt"])
		msg := fmt.Sprint(e["msg"])
		attrs := map[string]any{}
		for k, v := range e {
			switch k {
			case "lvl", "comp", "evt", "msg", "ts_ms", "ts", "doc", "origin", "ui_seq":
				continue
			default:
				attrs[k] = v
			}
		}
		Emit(level, comp, evt, msg, attrs, nil)
	}
}

func OpenDesktopLogDir() error {
	dir, err := config.DesktopLogDir()
	if err != nil {
		return err
	}
	return openDir(dir)
}

func OpenServerLogDir() error {
	dir, err := config.ServerLogDir()
	if err != nil {
		return err
	}
	return openDir(dir)
}

func ClearAllLogs() error {
	var paths []string
	if d, err := config.DesktopLogDir(); err == nil {
		paths = append(paths, filepath.Join(d, "adm-desktop.jsonl"))
	}
	if d, err := config.ServerLogDir(); err == nil {
		paths = append(paths, filepath.Join(d, "admAgent.jsonl"))
	}
	for _, p := range paths {
		_ = os.Truncate(p, 0)
		for i := 1; i <= 4; i++ {
			_ = os.Remove(fmt.Sprintf("%s.%d", p, i))
		}
	}
	return nil
}

func openDir(dir string) error {
	switch {
	case dir == "":
		return fmt.Errorf("日志目录为空")
	default:
		return platform.OpenPath(dir)
	}
}
