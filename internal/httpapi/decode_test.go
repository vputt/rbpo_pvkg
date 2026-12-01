package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const expectedFields = "ожидается только поле category"

var badRequestBody = `{"error":{"code":"invalid_request","message":"тело запроса не разобрано: ` + expectedFields + `"}}`

type categoryRequest struct {
	Category string `json:"category"`
}

func decodeBody(body string) (*httptest.ResponseRecorder, categoryRequest, bool) {
	var request categoryRequest
	var decoded bool
	response := httptest.NewRecorder()
	handler := func(w http.ResponseWriter, r *http.Request) {
		decoded = decodeRequest(w, r, &request, expectedFields)
	}
	handler(response, httptest.NewRequest(http.MethodPost, "/api/items", strings.NewReader(body)))
	return response, request, decoded
}

func TestDecodeRequestAcceptsExactlyOneKnownValue(t *testing.T) {
	bodies := map[string]string{
		"one value":            `{"category":"телефон"}`,
		"trailing newline":     "{\"category\":\"телефон\"}\n",
		"field absent in body": `{}`,
	}

	for name, body := range bodies {
		response, request, decoded := decodeBody(body)

		if !decoded {
			t.Errorf("%s: тело отклонено, ответ %d %s", name, response.Code, response.Body.String())
			continue
		}
		if response.Body.Len() != 0 {
			t.Errorf("%s: хелпер не должен писать ответ при успешном разборе: %s", name, response.Body.String())
		}
		if body != `{}` && request.Category != "телефон" {
			t.Errorf("%s: category = %q", name, request.Category)
		}
	}
}

func TestDecodeRequestRejectsBadBodies(t *testing.T) {
	bodies := map[string]string{
		"unknown field":       `{"category":"телефон","status":"issued"}`,
		"service field only":  `{"created_by":1}`,
		"second json value":   `{"category":"телефон"}{"category":"ключи"}`,
		"not closed":          `{"category":"телефон"`,
		"empty body":          ``,
		"not an object":       `"телефон"`,
		"wrong field type":    `{"category":42}`,
		"over the size limit": `{"category":"` + strings.Repeat("я", maxRequestBodyBytes) + `"}`,
	}

	for name, body := range bodies {
		response, _, decoded := decodeBody(body)

		if decoded {
			t.Errorf("%s: тело принято, а должно быть отклонено", name)
			continue
		}
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want %d", name, response.Code, http.StatusBadRequest)
		}
		if got := response.Body.String(); got != badRequestBody {
			t.Errorf("%s: body = %q, want %q", name, got, badRequestBody)
		}
	}
}

// Текст ошибки разбора остаётся на сервере: в ответ не уходят ни позиция в теле,
// ни имя неизвестного поля, ни имя типа, в который шёл разбор.
func TestDecodeRequestKeepsParserDetailsOnTheServer(t *testing.T) {
	response, _, _ := decodeBody(`{"category":"телефон","storage_location":"сейф 7"}`)

	body := response.Body.String()
	for _, forbidden := range []string{"storage_location", "сейф 7", "categoryRequest", "json", "offset"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("ответ содержит %q: %s", forbidden, body)
		}
	}
}
