package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPostsSlackStyleJSON(t *testing.T) {
	var ct, method string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ct, method = r.Header.Get("Content-Type"), r.Method
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
	}))
	defer srv.Close()
	if err := Send(context.Background(), srv.URL, `Backup "Photos" failed`); err != nil {
		t.Fatal(err)
	}
	if method != "POST" || ct != "application/json" || body["text"] != `[SyncAmp] Backup "Photos" failed` {
		t.Errorf("method=%s content-type=%s body=%v", method, ct, body)
	}
}

func TestEmptyURLDoesNothing(t *testing.T) {
	if err := Send(context.Background(), "", "x"); err != nil {
		t.Errorf("no webhook configured must not be an error: %v", err)
	}
}

func TestUnreachableWebhookReturnsAnErrorNotAPanic(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	if err := Send(context.Background(), url, "x"); err == nil {
		t.Error("a dead webhook should be reported to the caller")
	}
}
