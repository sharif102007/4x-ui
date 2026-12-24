package network

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLiveCertificate(t *testing.T) {
	test := httptest.NewTLSServer(http.NotFoundHandler())
	defer test.Close()
	sample := test.TLS.Certificates[0]
	der, err := x509.MarshalPKCS8PrivateKey(sample.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	key, cert := filepath.Join(root, "key.pem"), filepath.Join(root, "cert.pem")
	for name, block := range map[string]*pem.Block{key: {Type: "PRIVATE KEY", Bytes: der}, cert: {Type: "CERTIFICATE", Bytes: sample.Certificate[0]}} {
		if err := os.WriteFile(name, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := httptest.NewUnstartedServer(http.NotFoundHandler())
	listener := &PanelListener{Listener: s.Listener}
	s.Listener = listener
	s.Start()
	defer s.Close()
	r, err := http.Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if err := listener.LoadPair(cert, key); err != nil {
		t.Fatal(err)
	}
	cfg := listener.current.Load()
	if err := listener.LoadPair(cert, cert); err == nil || cfg != listener.current.Load() {
		t.Fatal("invalid key replaced the active certificate")
	}
	roots := x509.NewCertPool()
	roots.AddCert(test.Certificate())
	conn, err := tls.Dial("tcp", listener.Addr().String(), &tls.Config{RootCAs: roots})
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestPartialHeaderDoesNotHoldShutdown(t *testing.T) {
	started := make(chan struct{})
	s := httptest.NewUnstartedServer(TrackRequests(http.NotFoundHandler()))
	s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			close(started)
		}
	}
	s.Start()
	defer s.Close()
	conn, err := net.DialTimeout("tcp", s.Listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err = conn.Write([]byte("GET / HTTP/1.1\r\nHost: local\r\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("accept timed out")
	}
	begin := time.Now()
	if err = DrainHTTP(s.Config); err != nil {
		t.Fatal(err)
	}
	if time.Since(begin) >= time.Second {
		t.Fatal("shutdown waited for an incomplete header")
	}
}
