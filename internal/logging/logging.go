package logging

import (
	"crypto/rand"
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

const (
	// logFileMaxBytes mirrors the Tauri desktop writer and the logging
	// contract: 20 MB active file plus a fixed number of rotated backups.
	logFileMaxBytes = 20 * 1024 * 1024
	logMaxBackups   = 3
)

type Logger struct {
	mu           sync.Mutex
	file         *os.File
	path         string
	debugEnabled bool
	maxBytes     int64
	boot         string
	pid          int
	seq          uint64
	size         int64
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
	l, err := newLogger(path, logFileMaxBytes)
	if err != nil {
		return err
	}
	defaultLogger = l
	settings, err := config.LoadSettings()
	if err == nil {
		l.debugEnabled = settings.DebugLogging
	}
	return nil
}

func newLogger(path string, maxBytes int64) (*Logger, error) {
	l := &Logger{path: path, maxBytes: maxBytes, boot: newBootID(), pid: os.Getpid()}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

// newBootID generates the schema-required uuid for this process' log boot.
func newBootID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("00000000-0000-4000-8000-%012x", time.Now().UnixNano()&0xffffffffffff)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (l *Logger) threshold() int64 {
	if l.maxBytes > 0 {
		return l.maxBytes
	}
	return logFileMaxBytes
}

func (l *Logger) open() error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return err
	}
	if st, err := os.Stat(l.path); err == nil && st.Size() >= l.threshold() {
		l.rotateLocked()
		if l.file != nil {
			return nil
		}
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	l.file = f
	if st, err := f.Stat(); err == nil {
		l.size = st.Size()
	}
	return nil
}

// rotateLocked closes the active file, shifts path->.1/.1->.2/... keeping
// logMaxBackups backups and opens a fresh active file. The caller must hold
// l.mu (or be the sole owner during open). Rotation runs on every write that
// crosses the threshold: the previous implementation only checked at process
// start, so a long-running desktop process grew adm-desktop.jsonl without
// bound (observed 22 MB+ and still growing).
func (l *Logger) rotateLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	for i := logMaxBackups; i >= 1; i-- {
		dst := fmt.Sprintf("%s.%d", l.path, i)
		src := l.path
		if i > 1 {
			src = fmt.Sprintf("%s.%d", l.path, i-1)
		}
		if _, err := os.Stat(src); err != nil {
			continue
		}
		_ = os.Remove(dst)
		if err := os.Rename(src, dst); err != nil {
			continue
		}
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	l.file = f
	l.size = 0
}

func (l *Logger) SetDebugEnabled(enabled bool) {
	l.mu.Lock()
	l.debugEnabled = enabled
	l.mu.Unlock()
}

// ensureOpen makes sure the active log file is open. A runtime rotation can
// fail after closing the old handle (disk full, permissions, antivirus); the
// logger retries on the next write instead of silently dropping every later
// entry. Caller must hold l.mu.
func (l *Logger) ensureOpen() bool {
	if l.file != nil {
		return true
	}
	if err := l.open(); err != nil {
		return false
	}
	return l.file != nil
}

func (l *Logger) emit(level Level, comp, evt, msg string, attrs, trace map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if level == Debug && !l.debugEnabled {
		return
	}
	if !l.ensureOpen() {
		return
	}
	now := time.Now()
	if attrs == nil {
		attrs = map[string]any{}
	}
	entry := map[string]any{
		"v":      1,
		"ts":     now.Format(time.RFC3339Nano),
		"ts_ms":  now.UnixMilli(),
		"lvl":    level,
		"comp":   comp,
		"evt":    evt,
		"msg":    msg,
		"proc":   "adm-desktop",
		"pid":    l.pid,
		"boot":   l.boot,
		"origin": "desktop",
	}
	for k, v := range attrs {
		switch k {
		case "v", "ts", "ts_ms", "lvl", "comp", "evt", "msg", "proc", "pid", "boot", "seq":
			continue
		}
		if _, exists := entry[k]; !exists {
			entry[k] = v
		}
	}
	// UI batches carry origin=ui (and doc, which DebugLogBatch forwards);
	// preserve the sender's origin instead of the hard-coded desktop default.
	if o, ok := attrs["origin"].(string); ok && o != "" {
		entry["origin"] = o
	}
	l.seq++
	entry["seq"] = l.seq
	if len(trace) > 0 {
		entry["trace"] = trace
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	line := append(raw, '\n')
	if l.size > 0 && l.size+int64(len(line)) > l.threshold() {
		l.rotateLocked()
		if !l.ensureOpen() {
			return
		}
	}
	n, _ := l.file.Write(line)
	l.size += int64(n)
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
		// JS logger (src/views/agent/log.js) sends nested attrs/trace plus
		// origin/doc/ui_seq at the top level. Flatten them into the schema v1
		// event instead of nesting an "attrs" object inside attrs.
		if m, ok := e["attrs"].(map[string]any); ok {
			for k, v := range m {
				attrs[k] = v
			}
		}
		for _, key := range []string{"origin", "doc"} {
			if v, ok := e[key]; ok {
				attrs[key] = v
			}
		}
		if v, ok := e["ui_seq"]; ok {
			attrs["ui_seq"] = v
		}
		var trace map[string]any
		if m, ok := e["trace"].(map[string]any); ok && len(m) > 0 {
			trace = m
		}
		Emit(level, comp, evt, msg, attrs, trace)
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
