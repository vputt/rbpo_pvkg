//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

const secondItemRequestBody = `{"category":"зонт","public_description":"синий зонт-автомат","found_place":"гардероб","found_at":"2026-12-01T09:00:00Z","storage_location":"сейф 7, полка 3","private_marks":"гравировка ВМ-114"}`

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

// TestCatalogHidesPrivateDataFromUser закрывает часть критерия приёмки SR-05: в каталоге
// и в карточке находки обычный пользователь не получает ни места хранения, ни закрытых
// признаков - ни именами полей, ни значениями. Проверка идёт по сырому телу ответа.
func TestCatalogHidesPrivateDataFromUser(t *testing.T) {
	pool := prepareDatabase(t)
	ctx := context.Background()
	createTrainingStaff(t, pool)
	createTrainingUser(t, pool)
	router := productRouter(pool)

	staffToken := loginToken(t, pool, "demo-staff")
	userToken := loginToken(t, pool, "demo-user")

	availableID := registerItem(t, router, staffToken, itemRequestBody)
	reservedID := registerItem(t, router, staffToken, secondItemRequestBody)
	if _, err := pool.Exec(ctx, `UPDATE items SET status = $2 WHERE id = $1`, reservedID, domain.StatusReserved); err != nil {
		t.Fatalf("reserve the second card: %v", err)
	}

	t.Run("каталог пользователя без закрытых сведений", func(t *testing.T) {
		response := readCall(router, "Bearer "+userToken, "/api/items")
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
		}
		body := response.Body.String()
		assertNoPrivateData(t, body)
		if !strings.Contains(body, `"category":"телефон"`) {
			t.Fatalf("открытые поля должны остаться: %s", body)
		}
	})

	t.Run("зарезервированная находка в каталог пользователя не попадает", func(t *testing.T) {
		body := readCall(router, "Bearer "+userToken, "/api/items").Body.String()
		if strings.Contains(body, fmt.Sprintf(`"item_id":%d`, reservedID)) {
			t.Fatalf("каталог пользователя содержит зарезервированную находку: %s", body)
		}
		if !strings.Contains(body, fmt.Sprintf(`"item_id":%d`, availableID)) {
			t.Fatalf("доступная находка должна быть в каталоге: %s", body)
		}
	})

	t.Run("карточка пользователю без закрытых сведений", func(t *testing.T) {
		response := readCall(router, "Bearer "+userToken, fmt.Sprintf("/api/items/%d", availableID))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
		}
		assertNoPrivateData(t, response.Body.String())
	})

	t.Run("карточка недоступной находки пользователю - 404", func(t *testing.T) {
		response := readCall(router, "Bearer "+userToken, fmt.Sprintf("/api/items/%d", reservedID))
		if response.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
		}
	})

	t.Run("сотрудник видит все находки целиком", func(t *testing.T) {
		body := readCall(router, "Bearer "+staffToken, "/api/items").Body.String()
		for _, wanted := range []string{"storage_location", "private_marks", "сейф 7, полка 3", "гравировка ВМ-114", fmt.Sprintf(`"item_id":%d`, reservedID)} {
			if !strings.Contains(body, wanted) {
				t.Errorf("каталог сотрудника должен содержать %q: %s", wanted, body)
			}
		}

		card := readCall(router, "Bearer "+staffToken, fmt.Sprintf("/api/items/%d", reservedID))
		if card.Code != http.StatusOK {
			t.Fatalf("карточка зарезервированной находки сотруднику: status = %d, want %d", card.Code, http.StatusOK)
		}
		if !strings.Contains(card.Body.String(), "private_marks") {
			t.Fatalf("сотрудник должен видеть закрытые признаки: %s", card.Body.String())
		}
	})

	t.Run("без токена - 401", func(t *testing.T) {
		for _, path := range []string{"/api/items", fmt.Sprintf("/api/items/%d", availableID)} {
			if code := readCall(router, "", path).Code; code != http.StatusUnauthorized {
				t.Errorf("%s: status = %d, want %d", path, code, http.StatusUnauthorized)
			}
		}
	})

	t.Run("неизвестная находка - 404 обеим ролям", func(t *testing.T) {
		for _, token := range []string{userToken, staffToken} {
			if code := readCall(router, "Bearer "+token, "/api/items/100000").Code; code != http.StatusNotFound {
				t.Errorf("status = %d, want %d", code, http.StatusNotFound)
			}
		}
	})
}

func assertNoPrivateData(t *testing.T, body string) {
	t.Helper()
	for _, forbidden := range []string{"storage_location", "private_marks", "сейф 7, полка 3", "гравировка ВМ-114", "created_by"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("ответ пользователю содержит %q: %s", forbidden, body)
		}
	}
}

func registerItem(t *testing.T, router http.Handler, staffToken, body string) int64 {
	t.Helper()
	response := protectedCall(router, "Bearer "+staffToken, body)
	if response.Code != http.StatusCreated {
		t.Fatalf("register the card: status = %d, body %s", response.Code, response.Body.String())
	}
	var created struct {
		ItemID int64 `json:"item_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode the created card: %v", err)
	}
	return created.ItemID
}

func readCall(router http.Handler, authorization, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
