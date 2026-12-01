package httpapi

import (
	"encoding/json"
	"net/http"
)

// Тела запросов продукта заведомо короткие; ограничение не даёт одному запросу
// заставить сервер читать произвольный объём данных.
const maxRequestBodyBytes = 4 << 10

// decodeRequest читает из тела ровно одно значение JSON и только известные поля (D-02).
// Отказ уже отправлен клиенту: это `400` с перечнем допустимых полей из expected,
// без подробностей разбора. Второе значение в теле - тоже отказ: разбор остановился бы
// на первом, и остаток запроса ушёл бы в никуда незаметно для клиента.
func decodeRequest(w http.ResponseWriter, r *http.Request, target any, expected string) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil || decoder.More() {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "тело запроса не разобрано: "+expected)
		return false
	}
	return true
}
