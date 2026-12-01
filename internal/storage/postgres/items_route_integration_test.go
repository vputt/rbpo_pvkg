//go:build integration

package postgres_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

// TestStaffOnlyItemRegistration закрывает часть критерия SR-01 про регистрацию находки
// и часть SR-06 про служебные поля: проверка идёт через настоящий роутер и настоящую базу.
func TestStaffOnlyItemRegistration(t *testing.T) {
	pool := prepareDatabase(t)
	ctx := context.Background()
	staff := createTrainingStaff(t, pool)
	user := createTrainingUser(t, pool)
	router := productRouter(pool)

	staffToken := loginToken(t, pool, "demo-staff")
	userToken := loginToken(t, pool, "demo-user")

	t.Run("staff registers the card", func(t *testing.T) {
		response := protectedCall(router, "Bearer "+staffToken, itemRequestBody)
		if response.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
		}

		var status string
		var createdBy int64
		var storageLocation, privateMarks string
		err := pool.QueryRow(ctx, `SELECT status, created_by, storage_location, private_marks FROM items`).
			Scan(&status, &createdBy, &storageLocation, &privateMarks)
		if err != nil {
			t.Fatalf("read the stored card: %v", err)
		}
		if status != domain.StatusAvailable {
			t.Errorf("status = %q, want %q", status, domain.StatusAvailable)
		}
		if createdBy != staff.ID {
			t.Errorf("created_by = %d, want %d - сотрудника из сессии", createdBy, staff.ID)
		}
		if storageLocation == "" || privateMarks == "" {
			t.Error("закрытые сведения карточки должны сохраниться в базе")
		}
	})

	refusals := []struct {
		name  string
		token string
		body  string
		want  int
	}{
		{"обычный пользователь", userToken, itemRequestBody, http.StatusForbidden},
		{"без токена", "", itemRequestBody, http.StatusUnauthorized},
		{"неизвестное поле", staffToken, `{"category":"телефон","public_description":"о","found_place":"з","found_at":"2026-12-01T10:30:00Z","storage_location":"с","private_marks":"п","colour":"чёрный"}`, http.StatusBadRequest},
		{"состояние в теле", staffToken, `{"category":"телефон","public_description":"о","found_place":"з","found_at":"2026-12-01T10:30:00Z","storage_location":"с","private_marks":"п","status":"issued"}`, http.StatusBadRequest},
		{"автор в теле", staffToken, `{"category":"телефон","public_description":"о","found_place":"з","found_at":"2026-12-01T10:30:00Z","storage_location":"с","private_marks":"п","created_by":1}`, http.StatusBadRequest},
		{"пустая категория", staffToken, `{"category":"   ","public_description":"о","found_place":"з","found_at":"2026-12-01T10:30:00Z","storage_location":"с","private_marks":"п"}`, http.StatusBadRequest},
		{"время обнаружения в будущем", staffToken, `{"category":"телефон","public_description":"о","found_place":"з","found_at":"2099-01-01T00:00:00Z","storage_location":"с","private_marks":"п"}`, http.StatusBadRequest},
	}

	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			authorization := ""
			if refusal.token != "" {
				authorization = "Bearer " + refusal.token
			}
			response := protectedCall(router, authorization, refusal.body)
			if response.Code != refusal.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, refusal.want, response.Body.String())
			}
		})
	}

	// Ни один отказ не создал запись: в базе осталась единственная находка сотрудника.
	var stored int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM items`).Scan(&stored); err != nil {
		t.Fatalf("count the stored items: %v", err)
	}
	if stored != 1 {
		t.Fatalf("находок в базе %d, want 1", stored)
	}
	if user.ID == staff.ID {
		t.Fatal("учебные записи должны быть разными")
	}
}

func loginToken(t *testing.T, pool *pgxpool.Pool, login string) string {
	t.Helper()
	result, err := newAuthService(t, pool).Login(context.Background(), login, trainingPassword)
	if err != nil {
		t.Fatalf("login %s: %v", login, err)
	}
	return result.Token
}
