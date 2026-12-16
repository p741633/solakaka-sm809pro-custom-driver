package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"solakaka-sm809pro/internal/device"
	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/platform"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/store"
	"solakaka-sm809pro/web"
)

// Server is the loopback application API and static web server. The API is
// protected by a random token supplied to the embedded webview in its initial
// URL.
type Server struct {
	token   string
	url     string
	ln      net.Listener
	httpSrv *http.Server

	store   *store.Store
	journal *store.Journal
	manager *device.Manager
	paths   platform.Paths
	system  platform.SystemInfo
	log     *slog.Logger
	version string
	webFS   http.FileSystem
	kwin    *platform.KWin

	applyMu sync.Mutex
}

// Options configures the server. All fields except Version are required.
type Options struct {
	Store   *store.Store
	Journal *store.Journal
	Manager *device.Manager
	Paths   platform.Paths
	Version string
	Log     *slog.Logger
	// KWin may be supplied by tests. Production leaves it nil and uses the
	// KDE Plasma Wayland D-Bus integration.
	KWin *platform.KWin
	// System may be supplied by tests.
	System *platform.SystemInfo
}

// NewServer builds the server and binds a loopback listener.
func NewServer(opts Options) (*Server, error) {
	if opts.Store == nil || opts.Journal == nil || opts.Manager == nil {
		return nil, errors.New("app: store, journal and device manager are required")
	}
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("app: cannot generate API token: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}
	version := opts.Version
	if version == "" {
		version = "dev"
	}
	kwin := opts.KWin
	if kwin == nil {
		kwin = platform.NewKWin()
	}
	var system platform.SystemInfo
	if opts.System != nil {
		system = *opts.System
	} else {
		system = platform.CollectSystemInfo(opts.Paths, version)
	}
	token := hex.EncodeToString(tokenBytes)
	s := &Server{
		token:   token,
		url:     "http://" + ln.Addr().String() + "/?t=" + token,
		ln:      ln,
		store:   opts.Store,
		journal: opts.Journal,
		manager: opts.Manager,
		paths:   opts.Paths,
		system:  system,
		log:     log,
		version: version,
		webFS:   http.FS(web.Files),
		kwin:    kwin,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", s.handleAPI)
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := http.FileServer(s.webFS)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		h.ServeHTTP(w, r)
	}))
	s.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// A keys group can contain the two key packets, the macro erase and
		// up to 240 macro packets. The reference timing plus the firmware's
		// macro delay makes that take longer than one minute, so the local API
		// must allow the explicit apply request to finish.
		WriteTimeout: 6 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}
	return s, nil
}

// URL is the tokenized local page URL for the webview.
func (s *Server) URL() string { return s.url }

// Start begins serving.
func (s *Server) Start() {
	go func() {
		if err := s.httpSrv.Serve(s.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Error("local API server stopped", "error", err)
		}
	}()
}

// Close shuts down the server.
func (s *Server) Close(ctx context.Context) error {
	if s == nil || s.httpSrv == nil {
		return nil
	}
	err := s.httpSrv.Shutdown(ctx)
	if s.ln != nil {
		_ = s.ln.Close()
	}
	return err
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	token := r.Header.Get("X-Token")
	if token == "" {
		token = r.URL.Query().Get("t")
	}
	if token == "" || token != s.token {
		writeError(w, http.StatusForbidden, "forbidden", "invalid API token", nil)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	res, err := s.dispatch(r, path)
	if err != nil {
		status, code := classifyAPIError(err)
		message := err.Error()
		var se *statusError
		if errors.As(err, &se) {
			status = se.status
			code = se.code
			message = se.err.Error()
		}
		if status >= 500 {
			s.log.Error("API request failed", "path", path, "error", err)
		} else {
			s.log.Warn("API request rejected", "path", path, "error", err)
		}
		writeError(w, status, code, message, nil)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func classifyAPIError(err error) (int, string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound, "not-found"
	case errors.Is(err, store.ErrNameTaken):
		return http.StatusConflict, "name-taken"
	case errors.Is(err, store.ErrLast):
		return http.StatusConflict, "last-profile"
	case errors.Is(err, hidraw.ErrPermission):
		return http.StatusForbidden, "permission-denied"
	case errors.Is(err, hidraw.ErrDisconnected), errors.Is(err, hidraw.ErrNotFound):
		return http.StatusConflict, "device-disconnected"
	case errors.Is(err, hidraw.ErrBusy):
		return http.StatusConflict, "interface-busy"
	case errors.Is(err, sm809pro.ErrNoAck):
		return http.StatusBadGateway, "not-acknowledged"
	default:
		return http.StatusBadRequest, "request-failed"
	}
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

type statusError struct {
	status int
	code   string
	err    error
}

func (e *statusError) Error() string { return e.err.Error() }
func (e *statusError) Unwrap() error { return e.err }

func newStatusError(status int, code string, err error) error {
	return &statusError{status: status, code: code, err: err}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, message string, _ any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorResponse{Error: message, Code: code})
}

func decodeJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return errors.New("empty request")
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}
