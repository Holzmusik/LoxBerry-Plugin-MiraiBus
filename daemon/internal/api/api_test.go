package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"miraibus/internal/bus"
)

func TestAuthAndInactivePort(t *testing.T) {
	s := New("127.0.0.1:0", "geheim-geheim-geheim-geheim-geheim", bus.NewRegistry(), nil)
	h := s.srv.Handler

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("ohne Token: %d", rec.Code)
	}

	req := httptest.NewRequest("GET", "/status", nil)
	req.Header.Set("X-MiraiBus-Token", "falsch")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("falsches Token: %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/status", nil)
	req.Header.Set("X-MiraiBus-Token", "geheim-geheim-geheim-geheim-geheim")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ports":[]`) {
		t.Errorf("Status: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest("POST", "/diag/read", strings.NewReader(`{"port":"rs485-1","slave":1,"table":"holding","address":0,"count":1}`))
	req.Header.Set("X-MiraiBus-Token", "geheim-geheim-geheim-geheim-geheim")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "nicht aktiv") {
		t.Errorf("inaktiver Port: %s", rec.Body.String())
	}
}
