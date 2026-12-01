package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/service"
)

func userIdentity(userID int64) *identifierStub {
	return &identifierStub{identity: domain.Identity{UserID: userID, Role: domain.RoleUser}}
}

// Порядок проверок обязателен: роль отказывает до разбора тела. Если бы тело разбиралось
// первым, обычный пользователь получил бы `400` и узнал бы форму служебного запроса.
func TestRegisterChecksRoleBeforeParsingBody(t *testing.T) {
	bodies := map[string]string{
		"correct body":    validItemBody,
		"unparsable body": `{"category":`,
		"unknown field":   `{"category":"телефон","status":"issued"}`,
		"empty body":      ``,
	}

	for name, body := range bodies {
		registrar := &registrarStub{}
		response := protectedRequest(t, userIdentity(3), registrar, "Bearer IQ8Wd-token", body)

		if response.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want %d", name, response.Code, http.StatusForbidden)
		}
		if got := response.Body.String(); got != forbiddenBody {
			t.Errorf("%s: body = %q, want %q", name, got, forbiddenBody)
		}
		if registrar.calls != 0 {
			t.Errorf("%s: the scenario must not be reached by a user", name)
		}
	}
}

func TestRegisterRefusesServiceFieldsInBody(t *testing.T) {
	bodies := map[string]string{
		"status":     `{"category":"телефон","public_description":"описание","found_place":"зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7","private_marks":"гравировка","status":"issued"}`,
		"created_by": `{"category":"телефон","public_description":"описание","found_place":"зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7","private_marks":"гравировка","created_by":1}`,
		"item_id":    `{"category":"телефон","public_description":"описание","found_place":"зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7","private_marks":"гравировка","item_id":5}`,
	}

	for name, body := range bodies {
		registrar := &registrarStub{}
		response := protectedRequest(t, staffIdentity(9), registrar, "Bearer IQ8Wd-token", body)

		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want %d", name, response.Code, http.StatusBadRequest)
		}
		if !strings.Contains(response.Body.String(), `"code":"invalid_request"`) {
			t.Errorf("%s: body = %q, want code invalid_request", name, response.Body.String())
		}
		if registrar.calls != 0 {
			t.Errorf("%s: a refused body must not reach the scenario", name)
		}
	}
}

func TestRegisterTakesAuthorFromSessionAndAnswersWithFullCard(t *testing.T) {
	registrar := &registrarStub{}

	response := protectedRequest(t, staffIdentity(9), registrar, "Bearer IQ8Wd-token", validItemBody)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	if registrar.calls != 1 {
		t.Fatalf("scenario calls = %d, want 1", registrar.calls)
	}
	if registrar.received.Status != "" || registrar.received.CreatedBy != 0 {
		t.Errorf("status and author must not come from the body: %+v", registrar.received)
	}
	if registrar.authorID != 9 {
		t.Errorf("author = %d, want 9 from the session", registrar.authorID)
	}
	body := response.Body.String()
	for _, wanted := range []string{`"item_id":1`, `"status":"available"`, `"created_by":9`, "сейф 7", "гравировка ВМ-114"} {
		if !strings.Contains(body, wanted) {
			t.Errorf("body = %q, want %s: сотрудник получает полную карточку", body, wanted)
		}
	}
}

func TestRegisterReportsDomainRefusal(t *testing.T) {
	registrar := &registrarStub{err: fmt.Errorf("%w: категория не заполнена", service.ErrItemInvalid)}

	response := protectedRequest(t, staffIdentity(9), registrar, "Bearer IQ8Wd-token", validItemBody)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	body := response.Body.String()
	if !strings.Contains(body, `"code":"invalid_request"`) || !strings.Contains(body, "категория не заполнена") {
		t.Fatalf("body = %q, want the refusal reason", body)
	}
}

func TestRegisterHidesInternalError(t *testing.T) {
	registrar := &registrarStub{err: errors.New(`ERROR: relation "items" does not exist (SQLSTATE 42P01)`)}

	response := protectedRequest(t, staffIdentity(9), registrar, "Bearer IQ8Wd-token", validItemBody)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	body := response.Body.String()
	for _, forbidden := range []string{"items", "SQLSTATE", "relation"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("body = %q contains database details", body)
		}
	}
}
