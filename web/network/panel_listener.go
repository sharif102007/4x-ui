package network

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

// PanelListener swaps immutable TLS configurations between accepts. It has
// no timer, watcher, per-handshake disk access, or additional listening port.
type PanelListener struct {
	net.Listener
	current atomic.Pointer[tls.Config]
}

func (l *PanelListener) LoadPair(certPath, keyPath string) error {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return err
	}
	l.current.Store(&tls.Config{Certificates: []tls.Certificate{cert}})
	return nil
}

func (l *PanelListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if cfg := l.current.Load(); cfg != nil {
		return tls.Server(NewAutoHttpsConn(conn), cfg), nil
	}
	return conn, nil
}

// Track handlers, not sockets. A client that only sent a partial header
// must not hold a restart open for the full HTTP shutdown timeout.
type trackedHandler struct {
	next     http.Handler
	active   atomic.Int64
	draining atomic.Bool
}

func TrackRequests(next http.Handler) http.Handler { return &trackedHandler{next: next} }
func (h *trackedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.active.Add(1)
	defer h.active.Add(-1)
	if h.draining.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	h.next.ServeHTTP(w, r)
}

func DrainHTTP(s *http.Server) error {
	if s == nil {
		return nil
	}
	if handler, ok := s.Handler.(*trackedHandler); ok {
		handler.draining.Store(true)
		if handler.active.Load() == 0 {
			return s.Close()
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		return s.Close()
	}
	return nil
}
