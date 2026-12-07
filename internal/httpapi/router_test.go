package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vputt/rbpo_pvkg/internal/service"
)

type pingFunc func(context.Context) error

func (f pingFunc) Ping(ctx context.Context) error {
	return f(ctx)
}

func TestReady(t *testing.T) {
	tests := []struct {
		name       string
		checker    ReadinessChecker
		wantStatus int
		wantBody   string
	}{
		{
			name: "database is available",
			checker: pingFunc(func(context.Context) error {
				return nil
			}),
			wantStatus: http.StatusOK,
			wantBody:   `{"status":"ready"}`,
		},
		{
			name: "database is unavailable",
			checker: pingFunc(func(context.Context) error {
				return errors.New("postgres://user:secret@db/internal_table")
			}),
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"unavailable"}`,
		},
		{
			name:       "checker is missing",
			checker:    nil,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"unavailable"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/ready", nil)
			response := httptest.NewRecorder()

			NewRouter(Dependencies{Readiness: tt.checker}).ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
			if body := response.Body.String(); body != tt.wantBody {
				t.Fatalf("body = %q, want %q", body, tt.wantBody)
			}
			if strings.Contains(response.Body.String(), "secret") {
				t.Fatal("response contains database error details")
			}
		})
	}
}

func TestEveryResponseCarriesProtectiveHeaders(t *testing.T) {
	router := NewRouter(Dependencies{
		Auth:      NewAuthHandlers(&authStub{result: service.LoginResult{Token: "VG9rZW4"}}),
		Items:     NewItemHandlers(&registrarStub{}),
		Identify:  staffIdentity(1),
		Readiness: pingFunc(func(context.Context) error { return nil }),
	})
	want := map[string]string{
		"Cache-Control":                "no-store",
		"X-Content-Type-Options":       "nosniff",
		"Cross-Origin-Resource-Policy": "same-origin",
	}

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		status int
	}{
		{"health", http.MethodGet, "/health", "", http.StatusOK},
		{"login with token", http.MethodPost, "/api/auth/login", `{"login":"demo-user","password":"right-password-0001"}`, http.StatusOK},
		{"protected route without token", http.MethodGet, "/api/items", "", http.StatusUnauthorized},
		{"unknown path", http.MethodGet, "/", "", http.StatusNotFound},
		{"wrong method", http.MethodGet, "/api/auth/login", "", http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d", response.Code, tc.status)
			}
			for name, value := range want {
				if got := response.Header().Get(name); got != value {
					t.Errorf("%s = %q, want %q", name, got, value)
				}
			}
		})
	}
}

func TestHealthDoesNotPingDatabase(t *testing.T) {
	pings := 0
	checker := pingFunc(func(context.Context) error {
		pings++
		return nil
	})
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	response := httptest.NewRecorder()

	NewRouter(Dependencies{Readiness: checker}).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if pings != 0 {
		t.Fatalf("database ping count = %d, want 0", pings)
	}
}
