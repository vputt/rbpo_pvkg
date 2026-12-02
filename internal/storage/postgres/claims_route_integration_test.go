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

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/service"
	"github.com/vputt/rbpo_pvkg/internal/storage/postgres"
)

func TestClaimSubmissionAndAccess(t *testing.T) {
	pool := prepareDatabase(t)
	ctx := context.Background()
	createTrainingStaff(t, pool)
	userA := createTrainingUser(t, pool)
	userB, err := service.NewUsers(postgres.NewUserStore(pool)).Create(ctx, "other-user", trainingPassword, domain.RoleUser)
	if err != nil {
		t.Fatalf("create second user: %v", err)
	}
	router := productRouter(pool)
	staffToken := loginToken(t, pool, "demo-staff")
	userAToken := loginToken(t, pool, "demo-user")
	userBToken := loginToken(t, pool, "other-user")
	itemID := registerItem(t, router, staffToken, itemRequestBody)

	refused := map[string]string{
		"status":   fmt.Sprintf(`{"item_id":%d,"ownership_marks":"царапина","loss_circumstances":"оставил в зале","status":"approved"}`, itemID),
		"user_id":  fmt.Sprintf(`{"item_id":%d,"ownership_marks":"царапина","loss_circumstances":"оставил в зале","user_id":%d}`, itemID, userB.ID),
		"decision": fmt.Sprintf(`{"item_id":%d,"ownership_marks":"царапина","loss_circumstances":"оставил в зале","decision":"approve"}`, itemID),
		"unknown":  fmt.Sprintf(`{"item_id":%d,"ownership_marks":"царапина","loss_circumstances":"оставил в зале","colour":"black"}`, itemID),
	}
	for name, body := range refused {
		t.Run("служебное поле "+name, func(t *testing.T) {
			response := claimPost(router, userAToken, body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", response.Code, response.Body.String())
			}
		})
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM claims`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("refused bodies created %d claims, err = %v", count, err)
	}

	claimA := createClaim(t, router, userAToken, itemID, "царапина-A", "оставил-A")
	var authorID int64
	var status string
	var decidedBy *int64
	if err := pool.QueryRow(ctx, `SELECT user_id, status, decided_by FROM claims WHERE id=$1`, claimA).Scan(&authorID, &status, &decidedBy); err != nil {
		t.Fatalf("read claim: %v", err)
	}
	if authorID != userA.ID || status != domain.ClaimPending || decidedBy != nil {
		t.Fatalf("stored author/status/decision = %d/%s/%v", authorID, status, decidedBy)
	}

	t.Run("повторное обращение того же пользователя", func(t *testing.T) {
		response := claimPost(router, userAToken, claimBody(itemID, "другой знак", "другие обстоятельства"))
		if response.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409: %s", response.Code, response.Body.String())
		}
	})
	claimB := createClaim(t, router, userBToken, itemID, "метка-B-секрет", "обстоятельства-B-секрет")

	reservedID := registerItem(t, router, staffToken, secondItemRequestBody)
	if _, err := pool.Exec(ctx, `UPDATE items SET status=$2 WHERE id=$1`, reservedID, domain.StatusReserved); err != nil {
		t.Fatal(err)
	}
	t.Run("обращение на зарезервированную находку", func(t *testing.T) {
		if code := claimPost(router, userAToken, claimBody(reservedID, "знак", "утрата")).Code; code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", code)
		}
	})

	t.Run("пользователь читает своё обращение без закрытых полей", func(t *testing.T) {
		response := claimGet(router, userAToken, fmt.Sprintf("/api/claims/%d", claimA))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", response.Code, response.Body.String())
		}
		assertNoPrivateData(t, response.Body.String())
		if !strings.Contains(response.Body.String(), "царапина-A") {
			t.Fatalf("own details missing: %s", response.Body.String())
		}
	})

	var foreignBody string
	t.Run("чужое обращение скрыто тем же 404", func(t *testing.T) {
		foreign := claimGet(router, userAToken, fmt.Sprintf("/api/claims/%d", claimB))
		missing := claimGet(router, userAToken, "/api/claims/999999")
		if foreign.Code != http.StatusNotFound || missing.Code != http.StatusNotFound || foreign.Body.String() != missing.Body.String() {
			t.Fatalf("foreign=%d %s, missing=%d %s", foreign.Code, foreign.Body.String(), missing.Code, missing.Body.String())
		}
		foreignBody = foreign.Body.String()
		for _, secret := range []string{"метка-B-секрет", "обстоятельства-B-секрет"} {
			if strings.Contains(foreignBody, secret) {
				t.Fatalf("foreign response leaked %q", secret)
			}
		}
	})

	t.Run("список пользователя содержит только свои обращения", func(t *testing.T) {
		response := claimGet(router, userAToken, "/api/claims")
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d", response.Code)
		}
		body := response.Body.String()
		if !strings.Contains(body, fmt.Sprintf(`"claim_id":%d`, claimA)) || strings.Contains(body, fmt.Sprintf(`"claim_id":%d`, claimB)) {
			t.Fatalf("wrong user list: %s", body)
		}
		assertNoPrivateData(t, body)
	})

	t.Run("сотрудник видит все обращения и полную находку", func(t *testing.T) {
		response := claimGet(router, staffToken, fmt.Sprintf("/api/claims?item_id=%d", itemID))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", response.Code, response.Body.String())
		}
		body := response.Body.String()
		for _, wanted := range []string{fmt.Sprintf(`"claim_id":%d`, claimA), fmt.Sprintf(`"claim_id":%d`, claimB), "storage_location", "private_marks", "сейф 7, полка 3"} {
			if !strings.Contains(body, wanted) {
				t.Errorf("staff list missing %q: %s", wanted, body)
			}
		}
	})

	t.Run("без токена", func(t *testing.T) {
		if code := claimGet(router, "", "/api/claims").Code; code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", code)
		}
	})
}

func claimBody(itemID int64, marks, loss string) string {
	body, _ := json.Marshal(map[string]any{"item_id": itemID, "ownership_marks": marks, "loss_circumstances": loss})
	return string(body)
}

func createClaim(t *testing.T, router http.Handler, token string, itemID int64, marks, loss string) int64 {
	t.Helper()
	response := claimPost(router, token, claimBody(itemID, marks, loss))
	if response.Code != http.StatusCreated {
		t.Fatalf("create claim: %d %s", response.Code, response.Body.String())
	}
	var result struct {
		ClaimID int64 `json:"claim_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.ClaimID
}

func claimPost(router http.Handler, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/claims", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func claimGet(router http.Handler, token, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
