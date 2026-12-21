package main

import (
	"bytes"
	"embed"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"admgo/internal/agent"
	"admgo/internal/config"
	"admgo/internal/logging"
	"admgo/internal/service"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func init() {
	_ = mime.AddExtensionType(".mjs", "text/javascript")
	_ = mime.AddExtensionType(".wasm", "application/wasm")
}

type bufferedResponse struct {
	header http.Header
	buf    bytes.Buffer
	status int
}

func (b *bufferedResponse) Header() http.Header {
	if b.header == nil {
		b.header = http.Header{}
	}
	return b.header
}

func (b *bufferedResponse) Write(p []byte) (int, error) { return b.buf.Write(p) }

func (b *bufferedResponse) WriteHeader(status int) { b.status = status }

func injectCompat(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			next.ServeHTTP(w, r)
			return
		}
		rec := &bufferedResponse{status: http.StatusOK}
		next.ServeHTTP(rec, r)
		body := rec.buf.String()
		const marker = `<script type="module">`
		const injected = `<script type="module" src="/tauri-compat.js"></script><script type="module">`
		if strings.Contains(body, marker) && !strings.Contains(body, "/tauri-compat.js") {
			body = strings.Replace(body, marker, injected, 1)
		}
		for k, values := range rec.header {
			for _, v := range values {
				w.Header().Add(k, v)
			}
		}
		w.Header().Set("Content-Length", "")
		w.WriteHeader(rec.status)
		_, _ = w.Write([]byte(body))
	})
}

func main() {
	config.Version = Version
	if err := logging.Init(); err != nil {
		slog.Error("init logging failed", "err", err)
	}
	logging.Infof("desktop.app", "desktop.app.start", "Desktop application started", map[string]any{
		"version": config.Version,
		"os":      "windows",
	})

	agentManager := agent.NewManager()
	// 后台预热 admAgent daemon：确保 server 常驻 + 租约 + 首次导入旧 config.json
	agentManager.WarmDaemon()
	systemSvc := service.NewSystemService(agentManager)
	settingsSvc := service.NewSettingsService()
	modelSvc := service.NewModelService()
	dockerSvc := service.NewDockerService()
	agentSvc := service.NewAgentService(agentManager)
	ilinkSvc := service.NewILinkService(agentManager)
	skillSvc := service.NewSkillService(agentManager)
	logSvc := service.NewLogService()
	updateSvc := service.NewUpdateService()
	attachmentSvc := service.NewAttachmentService()
	bridgeSvc := service.NewBridgeService(systemSvc, settingsSvc, modelSvc, dockerSvc, agentSvc, ilinkSvc, skillSvc, logSvc, updateSvc, attachmentSvc)

	var mainWindow *application.WebviewWindow

	opts := application.Options{
		Name:        config.AppName,
		Description: "ADM desktop application",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(systemSvc),
			application.NewService(settingsSvc),
			application.NewService(modelSvc),
			application.NewService(dockerSvc),
			application.NewService(agentSvc),
			application.NewService(ilinkSvc),
			application.NewService(skillSvc),
			application.NewService(logSvc),
			application.NewService(updateSvc),
			application.NewService(attachmentSvc),
			application.NewService(bridgeSvc),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: injectCompat,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: config.SingleInstance,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if mainWindow != nil {
					if mainWindow.IsMinimised() {
						mainWindow.UnMinimise()
					}
					mainWindow.Show()
					mainWindow.Focus()
				}
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: func() {
			agentManager.SetExiting(true)
			agentManager.Stop("app_exit")
			modelSvc.Shutdown()
			logging.Infof("desktop.app", "desktop.app.exit", "Desktop application exiting", map[string]any{"version": config.Version})
			logging.Flush()
		},
	}
	if os.Getenv("ADM_GO_DEBUG") == "1" {
		opts.LogLevel = slog.LevelDebug
		opts.Windows.AdditionalBrowserArgs = []string{"--remote-debugging-port=9222"}
	}
	app := application.New(opts)

	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           config.AppName,
		Width:           1440,
		Height:          800,
		MinWidth:        1440,
		MinHeight:       800,
		InitialPosition: application.WindowCentered,
		URL:             "/",
	})

	showMainWindow := func() {
		if mainWindow == nil {
			return
		}
		if mainWindow.IsMinimised() {
			mainWindow.UnMinimise()
		}
		mainWindow.Show()
		mainWindow.Focus()
	}

	menu := app.Menu.New()
	menu.Add("显示窗口").OnClick(func(*application.Context) { showMainWindow() })
	menu.Add("退出 ADM-Go").OnClick(func(*application.Context) {
		agentManager.SetExiting(true)
		agentManager.Stop("tray_quit")
		modelSvc.Shutdown()
		app.Quit()
	})
	tray := app.SystemTray.New()
	tray.SetIcon(appIcon)
	tray.SetTooltip("ADM")
	tray.SetMenu(menu)
	tray.OnClick(func() {
		if mainWindow == nil {
			return
		}
		if mainWindow.IsVisible() && !mainWindow.IsMinimised() {
			mainWindow.Hide()
			return
		}
		showMainWindow()
	})

	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if runtime.GOOS == "darwin" || !trayAvailable(tray) {
			return
		}
		e.Cancel()
		mainWindow.Hide()
	})

	if err := app.Run(); err != nil {
		logging.Errorf("desktop.app", "desktop.app.run_failed", "Application run failed", map[string]any{"err": err.Error()})
	}
}

func trayAvailable(t *application.SystemTray) bool {
	return t != nil
}
