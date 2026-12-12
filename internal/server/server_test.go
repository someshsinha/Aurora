package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerEndpoints(t *testing.T) {
	srv, err := NewServer()
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}

	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Test GET /
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET / returned %d; want 200", w.Code)
	}

	// Test GET /api/state
	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/state returned %d; want 200", w.Code)
	}

	var state StateResponse
	if err := json.NewDecoder(w.Body).Decode(&state); err != nil {
		t.Fatalf("failed to decode state: %v", err)
	}
	if state.ActiveVersion != "v1" || state.ActivationEpoch != 1 {
		t.Fatalf("unexpected state: %+v", state)
	}

	// Test POST /api/propose
	proposeBody, _ := json.Marshal(map[string]string{
		"deployment_id": "dep-v2",
		"new_version":   "v2",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/propose", bytes.NewReader(proposeBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/propose returned %d; want 200", w.Code)
	}

	// Test POST /api/request/admit
	admitBody, _ := json.Marshal(map[string]string{
		"request_id": "REQ-001",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/request/admit", bytes.NewReader(admitBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/request/admit returned %d; want 200", w.Code)
	}
}
