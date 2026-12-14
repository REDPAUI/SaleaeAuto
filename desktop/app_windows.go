//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// Windows 纯 Go WebView2 壳：固定端口资源服务、IPC shim、窗口图标与 DPI 适配。

const ipcShim = `(function () {
  window.ipc = window.ipc || {};
  window.ipc.emit = function (name, args, cb) {
    var p = window.__ipc(JSON.stringify({ name: name, args: args || [] }));
    if (cb) {
      p.then(function (r) { cb(r); }, function (e) { cb({ ok: false, error: String(e) }); });
    }
    return p;
  };
  window.ipc.on = function () {};
  window.ipc.removeOn = function () {};
})();`

func main() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	setDPIAware := user32.NewProc("SetProcessDPIAware")
	_, _, _ = setDPIAware.Call()

	dataDir := serviceDataDir()
	_ = os.MkdirAll(dataDir, 0o755)

	url, closeServer, err := serveWebUI()
	if err != nil {
		fatal("启动内置页面服务失败: " + err.Error())
		return
	}
	defer closeServer()

	ensureShellIntegration()
	if _, err := serviceBinaryPath(); err != nil {
		desktopLogf("准备运行时 CLI 失败: %v", err)
	}
	go func() {
		if err := ensureService(); err != nil {
			desktopLogf("ensureService 失败: %v", err)
		}
	}()

	width, height := windowSize()
	wv := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		DataPath:  filepath.Join(dataDir, "WebView2"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "Saleae 自动抓波控制器",
			Width:  width,
			Height: height,
			Center: true,
		},
	})
	if wv == nil {
		fatal("WebView2 初始化失败。请确认已安装 Microsoft Edge WebView2 Runtime。")
		return
	}
	defer wv.Destroy()

	if hwnd := wv.Window(); hwnd != nil {
		setWindowIcon(uintptr(hwnd))
	}
	if err := wv.Bind("__ipc", handleWindowsIPC); err != nil {
		fatal("绑定 IPC 失败: " + err.Error())
		return
	}
	wv.Init(ipcShim)
	wv.Navigate(url)
	wv.Run()

	shutdownServices()
}

// windowSize converts the desired logical size to physical pixels and clamps
// it to the work area, keeping the desktop layout at any presentation scale.
func windowSize() (uint, uint) {
	const desiredW, desiredH = 1120.0, 680.0
	dpi := uintptr(96)
	user32 := windows.NewLazySystemDLL("user32.dll")
	if proc := user32.NewProc("GetDpiForSystem"); proc.Find() == nil {
		if v, _, _ := proc.Call(); v >= 96 {
			dpi = v
		}
	}
	scale := float64(dpi) / 96.0
	workW, workH := 1920.0, 1080.0
	if proc := user32.NewProc("SystemParametersInfoW"); proc.Find() == nil {
		var r struct{ Left, Top, Right, Bottom int32 }
		const spiGetWorkArea = 0x0030
		if ok, _, _ := proc.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0); ok != 0 && r.Right > r.Left && r.Bottom > r.Top {
			workW = float64(r.Right - r.Left)
			workH = float64(r.Bottom - r.Top)
		}
	}
	maxW := workW/scale - 24
	maxH := workH/scale - 48
	w := desiredW
	h := desiredH
	if w > maxW {
		w = maxW
	}
	if h > maxH {
		h = maxH
	}
	if w < 880 {
		w = 880
	}
	if h < 600 {
		h = 600
	}
	return uint(w * scale), uint(h * scale)
}

// listenWebUI prefers a stable loopback port so WebView2 keeps one origin
// across launches (localStorage would be lost on a random port). It falls back
// to a random port only when every preferred port is occupied.
func listenWebUI() (net.Listener, error) {
	for _, addr := range []string{"127.0.0.1:18765", "127.0.0.1:18766", "127.0.0.1:18767"} {
		if ln, err := net.Listen("tcp", addr); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func serveWebUI() (string, func(), error) {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		return "", nil, err
	}
	ln, err := listenWebUI()
	if err != nil {
		return "", nil, err
	}
	files := http.FileServer(http.FS(sub))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	return fmt.Sprintf("http://%s/index.html", ln.Addr().String()), func() { _ = srv.Close() }, nil
}

func handleWindowsIPC(payload string) any {
	var msg struct {
		Name string            `json:"name"`
		Args []json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal([]byte(payload), &msg); err != nil {
		return apiReply{Error: "无法解析 IPC 请求: " + err.Error()}
	}
	switch msg.Name {
	case "api":
		if len(msg.Args) == 0 {
			return apiReply{Error: "IPC 参数为空"}
		}
		call, err := parseAPICallRaw(msg.Args[0])
		if err != nil {
			return apiReply{Error: err.Error()}
		}
		return proxyAPICall(call)
	case "service.ensure":
		return serviceEnsureReply()
	case "pick.executable":
		return pickExecutableReply()
	case "headless.ensure":
		if len(msg.Args) == 0 {
			return map[string]any{"ok": false, "error": "缺少 Headless 启动参数"}
		}
		return headlessEnsureReply(msg.Args[0])
	case "headless.stop":
		return stopHeadlessReply()
	case "config.read", "config.write", "pick.yaml":
		if len(msg.Args) == 0 {
			return map[string]any{"ok": false, "error": "缺少参数"}
		}
		var req configFileRequest
		if err := json.Unmarshal(msg.Args[0], &req); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		switch msg.Name {
		case "config.read":
			return readConfigFileReply(req.Path, req.Mode)
		case "config.write":
			return writeConfigFileReply(req)
		default:
			return pickYAMLFileReply(req.Path)
		}
	case "config.default":
		mode := ""
		if len(msg.Args) > 0 {
			var req configFileRequest
			_ = json.Unmarshal(msg.Args[0], &req)
			mode = req.Mode
		}
		return map[string]any{"ok": true, "path": defaultConfigFilePath(mode)}
	case "multi.read":
		if len(msg.Args) == 0 {
			return map[string]any{"ok": false, "error": "缺少参数"}
		}
		var req multiReadRequest
		if err := json.Unmarshal(msg.Args[0], &req); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		return readMultiConfigReply(req.Path)
	case "multi.write":
		if len(msg.Args) == 0 {
			return map[string]any{"ok": false, "error": "缺少参数"}
		}
		var req multiWriteRequest
		if err := json.Unmarshal(msg.Args[0], &req); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		return writeMultiConfigReply(req)
	case "service.restart":
		if len(msg.Args) == 0 {
			return map[string]any{"ok": false, "error": "缺少参数"}
		}
		var req struct {
			Mode      string `json:"mode"`
			MultiPath string `json:"multi_path"`
			Force     bool   `json:"force"`
		}
		if err := json.Unmarshal(msg.Args[0], &req); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		return restartServiceReply(req.Mode, req.MultiPath, req.Force)
	case "app.info":
		return appInfoReply()
	case "log.write":
		if len(msg.Args) == 0 {
			return map[string]any{"ok": false, "error": "缺少日志参数"}
		}
		var req logRequest
		if err := json.Unmarshal(msg.Args[0], &req); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		handleLogRequest(req)
		return map[string]any{"ok": true}
	case "ping":
		return "pong"
	default:
		return map[string]any{"ok": false, "error": "未知 IPC 事件: " + msg.Name}
	}
}

func fatal(message string) {
	dir := serviceDataDir()
	_ = os.MkdirAll(dir, 0o755)
	if f, err := os.OpenFile(filepath.Join(dir, "launcher.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), message)
		_ = f.Close()
	}
	desktopLogf("fatal: %s", message)
	user32 := windows.NewLazySystemDLL("user32.dll")
	messageBox := user32.NewProc("MessageBoxW")
	title, _ := syscall.UTF16PtrFromString("Saleae 自动抓波控制器")
	text, _ := syscall.UTF16PtrFromString(message)
	const mbIconError = 0x00000010
	_, _, _ = messageBox.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), mbIconError)
}
