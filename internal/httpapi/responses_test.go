package httpapi

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"testing"
)

type failedResponseWriter struct {
	header http.Header
	status int
}

func (w *failedResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *failedResponseWriter) WriteHeader(status int) { w.status = status }

func (w *failedResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("simulated client disconnect")
}

func TestWriteJSONLogsResponseWriteFailure(t *testing.T) {
	oldOutput := log.Writer()
	var output strings.Builder
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(oldOutput) })

	writer := &failedResponseWriter{}
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})

	if writer.status != http.StatusOK {
		t.Fatalf("status=%d, want %d", writer.status, http.StatusOK)
	}
	if !strings.Contains(output.String(), "ошибка записи HTTP-ответа") {
		t.Fatalf("write failure was not logged: %q", output.String())
	}
}
