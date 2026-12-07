package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

const readinessTimeout = 2 * time.Second

type ReadinessChecker interface {
	Ping(context.Context) error
}

// Dependencies - то, что роутер раздаёт по маршрутам. Защищённые маршруты оборачиваются
// проверкой сессии здесь, а не у обработчиков: иначе её легко забыть у нового маршрута.
// Без Identify защищённые маршруты не регистрируются вовсе - открытыми они не становятся.
type Dependencies struct {
	Auth      *AuthHandlers
	Items     *ItemHandlers
	Claims    *ClaimHandlers
	Identify  Identifier
	Readiness ReadinessChecker
}

func NewRouter(deps Dependencies) http.Handler {
	router := http.NewServeMux()
	router.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeBody(w, []byte("{\"status\":\"ok\"}"))
	})
	router.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if deps.Readiness == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			writeBody(w, []byte("{\"status\":\"unavailable\"}"))
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()
		if err := deps.Readiness.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			writeBody(w, []byte("{\"status\":\"unavailable\"}"))
			return
		}

		writeBody(w, []byte("{\"status\":\"ready\"}"))
	})
	if deps.Auth != nil && deps.Auth.Login != nil {
		router.HandleFunc("POST /api/auth/login", deps.Auth.Login)
	}
	if deps.Items != nil && deps.Identify != nil {
		authenticated := Authenticate(deps.Identify)
		staffOnly := RequireRole(domain.RoleStaff)
		router.Handle("POST /api/items", authenticated(staffOnly(http.HandlerFunc(deps.Items.Create))))
		router.Handle("GET /api/items", authenticated(http.HandlerFunc(deps.Items.List)))
		router.Handle("GET /api/items/{id}", authenticated(http.HandlerFunc(deps.Items.Card)))
	}
	if deps.Claims != nil && deps.Identify != nil {
		authenticated := Authenticate(deps.Identify)
		router.Handle("POST /api/claims", authenticated(http.HandlerFunc(deps.Claims.Create)))
		router.Handle("GET /api/claims", authenticated(http.HandlerFunc(deps.Claims.List)))
		router.Handle("GET /api/claims/{id}", authenticated(http.HandlerFunc(deps.Claims.Card)))
		if deps.Claims.hasDecisions() {
			staffOnly := RequireRole(domain.RoleStaff)
			router.Handle("POST /api/claims/{id}/approve", authenticated(staffOnly(http.HandlerFunc(deps.Claims.Approve))))
			router.Handle("POST /api/claims/{id}/reject", authenticated(staffOnly(http.HandlerFunc(deps.Claims.Reject))))
			router.Handle("POST /api/claims/{id}/issue", authenticated(staffOnly(http.HandlerFunc(deps.Claims.Issue))))
		}
	}
	return withResponseHeaders(router)
}

// withResponseHeaders ставит заголовки всем ответам, включая 404 и 405 самого ServeMux:
// ответы с токеном сессии и личными данными не сохраняются в кешах, браузер не угадывает
// тип содержимого и не отдаёт ответ страницам других источников.
func withResponseHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
