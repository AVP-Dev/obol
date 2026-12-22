package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPTrustedProxy(t *testing.T) {
	req := func(remote, xri string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		r.RemoteAddr = remote
		if xri != "" {
			r.Header.Set("X-Real-IP", xri)
		}
		return r
	}

	t.Setenv("OBOL_TRUST_PRIVATE_PROXY", "")
	if got := clientIP(req("127.0.0.1:4321", "10.8.0.5")); got != "10.8.0.5" {
		t.Fatalf("expected loopback proxy X-Real-IP, got %q", got)
	}
	if got := clientIP(req("127.0.0.1:4321", "not-an-ip")); got != "127.0.0.1" {
		t.Fatalf("expected invalid X-Real-IP to be rejected, got %q", got)
	}
	if got := clientIP(req("172.18.0.2:4321", "10.8.0.5")); got != "172.18.0.2" {
		t.Fatalf("expected untrusted private proxy to ignore X-Real-IP, got %q", got)
	}

	t.Setenv("OBOL_TRUST_PRIVATE_PROXY", "true")
	if got := clientIP(req("172.18.0.2:4321", "10.8.0.5")); got != "10.8.0.5" {
		t.Fatalf("expected trusted private proxy X-Real-IP, got %q", got)
	}
	if got := clientIP(req("203.0.113.10:4321", "10.8.0.5")); got != "203.0.113.10" {
		t.Fatalf("expected public IP never to be trusted as proxy, got %q", got)
	}
}
