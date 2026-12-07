//go:build integration

package postgres_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/httpapi"
	"github.com/vputt/rbpo_pvkg/internal/service"
	"github.com/vputt/rbpo_pvkg/internal/storage/postgres"
)

const itemRequestBody = `{"category":"телефон","public_description":"чёрный смартфон","found_place":"читальный зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7, полка 3","private_marks":"гравировка ВМ-114"}`

// TestRequestIdentityComesFromTheServer закрывает критерий приёмки SR-07 целиком на
// настоящем защищённом маршруте `POST /api/items`: запрос идёт через настоящий роутер
// с проверкой сессии и роли, настоящий сценарий и настоящую базу. Личность видна по
// предметному следствию - по тому, разрешена ли операция и кто записан автором находки.
func TestRequestIdentityComesFromTheServer(t *testing.T) {
	pool := prepareDatabase(t)
	ctx := context.Background()
	user := createTrainingUser(t, pool)

	login, err := newAuthService(t, pool).Login(ctx, "demo-user", trainingPassword)
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	router := productRouter(pool)

	t.Run("no token", func(t *testing.T) {
		if code := protectedCall(router, "", itemRequestBody).Code; code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", code, http.StatusUnauthorized)
		}
	})

	t.Run("arbitrary string as token", func(t *testing.T) {
		if code := protectedCall(router, "Bearer not-a-real-token", itemRequestBody).Code; code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", code, http.StatusUnauthorized)
		}
	})

	t.Run("role from the database decides, not the request", func(t *testing.T) {
		// Роль учебной записи - user, маршрут только для staff.
		if code := protectedCall(router, "Bearer "+login.Token, itemRequestBody).Code; code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", code, http.StatusForbidden)
		}
	})

	t.Run("identity planted into the request changes nothing", func(t *testing.T) {
		body := `{"user_id":999,"role":"staff","category":"телефон"}`
		if code := protectedCall(router, "Bearer "+login.Token, body).Code; code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d: роль проверяется до разбора тела", code, http.StatusForbidden)
		}
	})

	t.Run("role change is seen by the next request", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE users SET role = $2 WHERE id = $1`, user.ID, domain.RoleStaff); err != nil {
			t.Fatalf("change the role: %v", err)
		}
		response := protectedCall(router, "Bearer "+login.Token, itemRequestBody)
		if response.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d with the same token right after the change: %s", response.Code, http.StatusCreated, response.Body.String())
		}

		var createdBy int64
		if err := pool.QueryRow(ctx, `SELECT created_by FROM items`).Scan(&createdBy); err != nil {
			t.Fatalf("read the stored author: %v", err)
		}
		if createdBy != user.ID {
			t.Fatalf("created_by = %d, want %d: автор берётся из сессии, а не из запроса", createdBy, user.ID)
		}
	})

	t.Run("service fields in the body are refused", func(t *testing.T) {
		body := `{"category":"телефон","public_description":"описание","found_place":"зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф","private_marks":"знак","created_by":999}`
		if code := protectedCall(router, "Bearer "+login.Token, body).Code; code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", code, http.StatusBadRequest)
		}
	})

	t.Run("role revocation is seen by the next request", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE users SET role = $2 WHERE id = $1`, user.ID, domain.RoleUser); err != nil {
			t.Fatalf("revoke the role: %v", err)
		}
		if code := protectedCall(router, "Bearer "+login.Token, itemRequestBody).Code; code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d with the same token right after the revocation", code, http.StatusForbidden)
		}
	})

	t.Run("expired session", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE sessions SET expires_at = CURRENT_TIMESTAMP - interval '1 second'`); err != nil {
			t.Fatalf("expire the session: %v", err)
		}
		if code := protectedCall(router, "Bearer "+login.Token, itemRequestBody).Code; code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", code, http.StatusUnauthorized)
		}
	})

	var stored int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM items`).Scan(&stored); err != nil {
		t.Fatalf("count the stored items: %v", err)
	}
	if stored != 1 {
		t.Fatalf("находок в базе %d, want 1: записать её мог только один разрешённый запрос", stored)
	}
}

func productRouter(pool *pgxpool.Pool) http.Handler {
	return httpapi.NewRouter(httpapi.Dependencies{
		Items: httpapi.NewItemHandlers(service.NewItems(postgres.NewItemStore(pool))),
		Claims: httpapi.NewClaimHandlers(
			service.NewClaims(postgres.NewClaimStore(pool)),
			service.NewDecisions(postgres.NewTransactionRunner(pool)),
		),
		Identify: service.NewSessions(postgres.NewSessionStore(pool)),
	})
}

// В запрос намеренно подставлены user_id и role: по SR-07 они не должны ни на что влиять.
func protectedCall(router http.Handler, authorization, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/items?user_id=999&role=staff", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
