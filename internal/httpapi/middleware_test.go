package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/service"
)

const (
	unauthorizedBody = `{"error":{"code":"unauthorized","message":"требуется действующий токен сессии"}}`
	forbiddenBody    = `{"error":{"code":"forbidden","message":"операция доступна только сотруднику"}}`
	validItemBody    = `{"category":"телефон","public_description":"чёрный смартфон","found_place":"читальный зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7","private_marks":"гравировка ВМ-114"}`
)

type identifierStub struct {
	identity domain.Identity
	err      error
	calls    int
	gotToken string
}

func (i *identifierStub) Identify(ctx context.Context, token string) (domain.Identity, error) {
	i.calls++
	i.gotToken = token
	return i.identity, i.err
}

// registrarStub подменяет сценарий регистрации находки: защищённый маршрут продукта -
// это `POST /api/items`, поэтому проверки сессии и роли проверяются на нём, а не на
// отдельном тестовом обработчике.
type registrarStub struct {
	calls    int
	authorID int64
	received domain.Item
	err      error
	// Ответы на чтение задаются тестом; роль, с которой сценарий позвали, запоминается.
	catalog  []domain.Item
	card     domain.Item
	readRole string
	readErr  error
}

func (s *registrarStub) Register(ctx context.Context, item domain.Item, authorID int64) (domain.Item, error) {
	s.calls++
	s.authorID = authorID
	s.received = item
	if s.err != nil {
		return domain.Item{}, s.err
	}
	item.ID = 1
	item.Status = domain.StatusAvailable
	item.CreatedBy = authorID
	item.CreatedAt = time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)
	return item, nil
}

func (s *registrarStub) Catalog(ctx context.Context, role string) ([]domain.Item, error) {
	s.calls++
	s.readRole = role
	return s.catalog, s.readErr
}

func (s *registrarStub) Card(ctx context.Context, role string, id int64) (domain.Item, error) {
	s.calls++
	s.readRole = role
	if s.readErr != nil {
		return domain.Item{}, s.readErr
	}
	card := s.card
	card.ID = id
	return card, nil
}

func staffIdentity(userID int64) *identifierStub {
	return &identifierStub{identity: domain.Identity{UserID: userID, Role: domain.RoleStaff}}
}

func protectedRequest(t *testing.T, identifier Identifier, registrar ItemService, authorization, body string) *httptest.ResponseRecorder {
	t.Helper()
	router := NewRouter(Dependencies{
		Items:    NewItemHandlers(registrar),
		Identify: identifier,
	})
	request := httptest.NewRequest(http.MethodPost, "/api/items", strings.NewReader(body))
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestAuthenticatePutsServerIdentityIntoContext(t *testing.T) {
	identifier := staffIdentity(7)
	registrar := &registrarStub{}

	response := protectedRequest(t, identifier, registrar, "Bearer IQ8Wd-token", validItemBody)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	if identifier.gotToken != "IQ8Wd-token" {
		t.Fatalf("token passed to the session check = %q, want the one from the header", identifier.gotToken)
	}
	if registrar.authorID != 7 {
		t.Fatalf("author passed to the scenario = %d, want 7 from the session", registrar.authorID)
	}
	if !strings.Contains(response.Body.String(), `"created_by":7`) {
		t.Fatalf("body = %q, want the author from the session", response.Body.String())
	}
}

func TestAuthenticateAcceptsCaseInsensitiveScheme(t *testing.T) {
	if response := protectedRequest(t, staffIdentity(1), &registrarStub{}, "bearer IQ8Wd-token", validItemBody); response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: the scheme is case-insensitive", response.Code, http.StatusCreated)
	}
}

func TestAuthenticateRejectsUnusableHeader(t *testing.T) {
	headers := map[string]string{
		"missing":         "",
		"another scheme":  "Basic ZGVtbzpkZW1v",
		"scheme only":     "Bearer",
		"empty token":     "Bearer    ",
		"no scheme":       "IQ8Wd-token",
		"wrong separator": "Bearer=IQ8Wd-token",
	}

	for name, header := range headers {
		identifier := staffIdentity(1)
		registrar := &registrarStub{}
		response := protectedRequest(t, identifier, registrar, header, validItemBody)

		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want %d", name, response.Code, http.StatusUnauthorized)
		}
		if body := response.Body.String(); body != unauthorizedBody {
			t.Errorf("%s: body = %q, want %q", name, body, unauthorizedBody)
		}
		if identifier.calls != 0 {
			t.Errorf("%s: an unusable header must not reach the session check", name)
		}
		if registrar.calls != 0 {
			t.Errorf("%s: the protected scenario must not be reached", name)
		}
	}
}

func TestAuthenticateRejectsUnknownAndExpiredSession(t *testing.T) {
	for name, err := range map[string]error{
		"unparsable token": service.ErrInvalidToken,
		"unknown session":  domain.ErrSessionNotFound,
	} {
		registrar := &registrarStub{}
		response := protectedRequest(t, &identifierStub{err: err}, registrar, "Bearer IQ8Wd-token", validItemBody)

		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want %d", name, response.Code, http.StatusUnauthorized)
		}
		if body := response.Body.String(); body != unauthorizedBody {
			t.Errorf("%s: body = %q, want %q", name, body, unauthorizedBody)
		}
		if registrar.calls != 0 {
			t.Errorf("%s: the protected scenario must not be reached", name)
		}
	}
}

func TestAuthenticateHidesInternalError(t *testing.T) {
	identifier := &identifierStub{err: errors.New(`ERROR: relation "sessions" does not exist (SQLSTATE 42P01)`)}
	registrar := &registrarStub{}

	response := protectedRequest(t, identifier, registrar, "Bearer IQ8Wd-token", validItemBody)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	body := response.Body.String()
	if strings.Contains(body, "sessions") || strings.Contains(body, "SQLSTATE") {
		t.Fatalf("body = %q, want no database details", body)
	}
	if registrar.calls != 0 {
		t.Fatal("the protected scenario must not be reached")
	}
}

// Защищённый маршрут без проверки сессии не регистрируется: забытая проверка
// не должна превращать маршрут в открытый.
func TestProtectedRouteIsAbsentWithoutSessionCheck(t *testing.T) {
	registrar := &registrarStub{}
	router := NewRouter(Dependencies{Items: NewItemHandlers(registrar)})

	request := httptest.NewRequest(http.MethodPost, "/api/items", strings.NewReader(validItemBody))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
	if registrar.calls != 0 {
		t.Fatal("the protected scenario must not be reachable without a session check")
	}
}

func TestOpenRoutesNeedNoToken(t *testing.T) {
	identifier := staffIdentity(1)
	router := NewRouter(Dependencies{
		Auth:      NewAuthHandlers(&authStub{err: service.ErrInvalidCredentials}),
		Items:     NewItemHandlers(&registrarStub{}),
		Identify:  identifier,
		Readiness: pingFunc(func(context.Context) error { return nil }),
	})

	cases := []struct {
		method string
		path   string
		body   string
		token  bool
		want   int
	}{
		{http.MethodGet, "/health", "", false, http.StatusOK},
		{http.MethodGet, "/ready", "", false, http.StatusOK},
		{http.MethodPost, "/api/auth/login", `{"login":"demo-user","password":"wrong-password-0001"}`, false, http.StatusUnauthorized},
		{http.MethodPost, "/api/items", validItemBody, false, http.StatusUnauthorized},
		{http.MethodPost, "/api/items", validItemBody, true, http.StatusCreated},
		{http.MethodGet, "/api/items", "", false, http.StatusUnauthorized},
		{http.MethodGet, "/api/items", "", true, http.StatusOK},
		{http.MethodGet, "/api/items/1", "", false, http.StatusUnauthorized},
		{http.MethodGet, "/api/items/1", "", true, http.StatusOK},
	}
	for _, testCase := range cases {
		request := httptest.NewRequest(testCase.method, testCase.path, strings.NewReader(testCase.body))
		if testCase.token {
			request.Header.Set("Authorization", "Bearer IQ8Wd-token")
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != testCase.want {
			t.Errorf("%s %s (token: %v): status = %d, want %d", testCase.method, testCase.path, testCase.token, response.Code, testCase.want)
		}
	}
	// Открытые маршруты сессию не проверяют: проверка сработала ровно три раза -
	// на трёх защищённых запросах с токеном.
	if identifier.calls != 3 {
		t.Fatalf("session check calls = %d, want 3", identifier.calls)
	}
}
