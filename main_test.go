package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebhooks(t *testing.T) {
	request := duelPosition()
	request.You.Health = 1
	request.Board.Food = []point{{2, 3}}
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	handler := newHandler()
	for _, check := range []struct {
		method, path string
		body         []byte
		status       int
		jsonKey      string
		jsonValue    string
	}{
		{http.MethodGet, "/", nil, http.StatusOK, "apiversion", "1"},
		{http.MethodPost, "/start", payload, http.StatusOK, "", ""},
		{http.MethodPost, "/move", payload, http.StatusOK, "move", "up"},
		{http.MethodPost, "/end", payload, http.StatusOK, "", ""},
		{http.MethodPost, "/move", []byte("{}"), http.StatusBadRequest, "", ""},
		{http.MethodPost, "/move", append(bytes.Clone(payload), []byte("{}")...), http.StatusBadRequest, "", ""},
		{http.MethodGet, "/missing", nil, http.StatusNotFound, "", ""},
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(check.method, check.path, bytes.NewReader(check.body)))
		if recorder.Code != check.status {
			t.Errorf("%s %s: status = %d, want %d", check.method, check.path, recorder.Code, check.status)
		}
		if check.jsonKey != "" {
			var result map[string]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Errorf("%s %s: invalid JSON: %v", check.method, check.path, err)
			} else if got := result[check.jsonKey]; got != check.jsonValue {
				t.Errorf("%s %s: %s = %q, want %q", check.method, check.path, check.jsonKey, got, check.jsonValue)
			}
		}
	}
}

func BenchmarkMoveWebhook(b *testing.B) {
	payload, err := json.Marshal(duelPosition())
	if err != nil {
		b.Fatal(err)
	}
	handler := newHandler()
	for b.Loop() {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/move", bytes.NewReader(payload)))
		if recorder.Code != http.StatusOK {
			b.Fatalf("move returned %d: %s", recorder.Code, recorder.Body.String())
		}
	}
}
