//go:build linux

// solakaka-sm809pro is the Linux control application for the SOLAKAKA SM809
// Pro Tri-Mode mouse (Elan VID 04f3, Beken BK3633 firmware protocol).
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	webview "github.com/webview/webview_go"

	"solakaka-sm809pro/internal/app"
	"solakaka-sm809pro/internal/device"
	"solakaka-sm809pro/internal/gui"
	"solakaka-sm809pro/internal/platform"
	"solakaka-sm809pro/internal/store"
)

// version is overridden by the distribution build.
var version = "0.1.0"

func main() {
	os.Exit(run())
}

func run() int {
	if os.Geteuid() == 0 {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control refuses to run as root. Run it as your normal desktop user; install the bundled udev rule separately with sudo.")
		return 1
	}
	var (
		showVersion = flag.Bool("version", false, "print the application version")
		mockMode    = flag.Bool("mock", false, "use the explicit mock device (no hardware access)")
		diagnostics = flag.Bool("diagnostics", false, "print a JSON diagnostic report and exit")
		probeStatus = flag.Bool("probe-status", false, "perform one read-only status read (input report 4; feature report 5 only as a validated fallback) and print it as JSON")
		serveOnly   = flag.Bool("serve", false, "serve the UI on loopback without opening a native window")
		debugWeb    = flag.Bool("debug-webview", false, "enable WebKit developer extras")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), `SOLAKAKA SM809 Pro Control (Tri-Mode)

Usage:
  solakaka-sm809pro [flags]

Targets:
  wired USB       04f3:809e (captured and hardware-verified)
  2.4 GHz dongle  04f3:809f (same 809x protocol inferred; not hardware-tested)
  Bluetooth       04f3:809d (same 809x protocol inferred; not hardware-tested)
  Reference 04f3:026e/026f/026d are detected for diagnostics only; their
  different web-driver packet layout is not implemented for configuration.

The application runs as a normal desktop user. Install the bundled udev rule
once to allow access to the hidraw configuration nodes; never run it as root.

Flags:
`)
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return 0
	}
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments:", flag.Args())
		flag.Usage()
		return 2
	}

	// On X11/XWayland, WebKitGTK's DMABUF renderer can produce a blank surface
	// on some drivers. Only apply this fallback when Wayland is not active.
	x11Workaround := configureX11WebKitWorkaround()

	paths, err := platform.NewPaths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control:", err)
		return 1
	}
	if err := paths.Ensure(); err != nil {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control:", err)
		return 1
	}
	log, closeLog, logErr := platform.NewLogger(paths)
	if logErr != nil {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control: warning:", logErr)
	}
	if closeLog != nil {
		defer closeLog()
	}
	if x11Workaround {
		log.Info("X11 WebKit compatibility renderer enabled", "setting", "WEBKIT_DISABLE_DMABUF_RENDERER=1")
	}

	// The mock backend is used only when explicitly requested. The UI marks
	// every operation as demo and never presents mock results as hardware.
	useMock := *mockMode || os.Getenv("SM809PRO_MOCK") == "1" || os.Getenv("SM809_MOCK") == "1"
	var backend device.Backend = device.RealBackend{Log: log}
	if useMock {
		backend = &device.MockBackend{}
	}

	lockMode := !*diagnostics
	var lock *platform.InstanceLock
	if lockMode {
		lock, err = platform.AcquireInstanceLock(paths.LockFile)
		if err != nil {
			if errors.Is(err, platform.ErrAlreadyRunning) {
				fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control is already running.")
				return 0
			}
			fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control:", err)
			return 1
		}
		defer lock.Release()
	}

	st, err := store.Open(paths.StoreFile, paths.BackupDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control: cannot open profile store:", err)
		log.Error("cannot open profile store", "error", err)
		return 1
	}
	journal, err := store.OpenJournal(paths.JournalFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control: cannot open write journal:", err)
		log.Error("cannot open write journal", "error", err)
		return 1
	}
	selected := st.Snapshot().Settings.SelectedDevice
	mgr := device.NewManager(backend, log, selected)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The initial scan is read-only. It may open a verified command node and
	// read the status feature report, but it never writes configuration.
	if err := mgr.Rescan(ctx); err != nil {
		log.Warn("initial HID scan failed", "error", err)
	}

	// Explicit read-only diagnostic. It never sends report 6.
	if *probeStatus {
		status, raw, err := mgr.ReadStatus(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control:", err)
			return 1
		}
		view := mgr.View()
		out := map[string]any{
			"deviceId": mgr.SelectedFingerprint(),
			"mode":     modeLabel(view),
			"status":   status,
			"rawHex":   hex.EncodeToString(raw),
			"readOnly": true,
			"mock":     mgr.IsMock(),
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control:", err)
			return 1
		}
		return 0
	}

	server, err := app.NewServer(app.Options{
		Store: st, Journal: journal, Manager: mgr, Paths: paths, Version: version, Log: log,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control:", err)
		log.Error("cannot start local server", "error", err)
		return 1
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Close(shutdownCtx)
	}()

	if *diagnostics {
		report := server.Diagnostics()
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control:", err)
			return 1
		}
		return 0
	}

	server.Start()
	go mgr.Run(ctx, 2*time.Second)
	log.Info("SOLAKAKA SM809 Pro Control started", "version", version, "mock", useMock, "api", "loopback")
	baseURL := server.URL()
	if i := strings.IndexByte(baseURL, '?'); i >= 0 {
		baseURL = baseURL[:i]
	}
	log.Info("UI served", "url", baseURL)

	if *serveOnly {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control UI:", server.URL())
		fmt.Fprintln(os.Stderr, "Press Ctrl-C to stop.")
		<-ctx.Done()
		return 0
	}

	w := webview.New(*debugWeb)
	if w == nil {
		fmt.Fprintln(os.Stderr, "SOLAKAKA SM809 Pro Control: cannot create a native window. Ensure a Wayland or X11 desktop session is available, or use --serve.")
		return 1
	}
	defer w.Destroy()
	w.SetTitle("SOLAKAKA SM809 Pro Control")
	gui.SetIconName(w.Window(), "solakaka-sm809pro")
	w.SetSize(1280, 900, webview.HintNone)
	w.SetSize(1000, 640, webview.HintMin)
	if platform.NativeFileDialogs() {
		_ = w.Bind("smSaveText", func(title, suggestedName, content string) (bool, error) {
			return platform.SaveText(title, suggestedName, content)
		})
		_ = w.Bind("smOpenText", func(title string) (string, error) {
			return platform.OpenText(title)
		})
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			w.Dispatch(func() { w.Terminate() })
		case <-done:
		}
	}()
	gui.PresentLater(w.Window())
	w.Navigate(server.URL())
	w.Run()
	close(done)
	return 0
}

func modeLabel(view device.View) string {
	if view.Selected != nil {
		return view.Selected.ModeLabel
	}
	return ""
}

func configureX11WebKitWorkaround() bool {
	if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") != "" {
		return false
	}
	forceX11 := strings.EqualFold(os.Getenv("GDK_BACKEND"), "x11") ||
		strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "x11")
	waylandSocket := os.Getenv("WAYLAND_DISPLAY")
	waylandReady := false
	if waylandSocket != "" {
		path := waylandSocket
		if !filepath.IsAbs(path) {
			if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
				path = filepath.Join(runtime, waylandSocket)
			}
		}
		if _, err := os.Stat(path); err == nil {
			waylandReady = true
		}
	}
	if forceX11 || !waylandReady {
		_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
		return true
	}
	return false
}
