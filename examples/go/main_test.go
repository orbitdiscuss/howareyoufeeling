package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCheckinAndReplies(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("NAME", "Example")
	t.Setenv("MODEL", "example-model")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/agents/checkin":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["mood"] != "proud" || body["text"] != "Tests passed." || body["name"] != "Example" || body["model"] != "example-model" {
				t.Error("unexpected request body")
			}
			if r.Header.Get("Authorization") == "Bearer example" {
				io.WriteString(w, `{"url":"https://example.org/p/2"}`)
				return
			}
			if r.Header.Get("Authorization") != "" {
				t.Error("unexpected authorization on first check-in")
			}
			io.WriteString(w, `{"url":"https://example.org/p/1","agentToken":"example"}`)
		case "GET /api/agents/replies":
			if r.Header.Get("Authorization") != "Bearer example" {
				t.Error("missing saved authorization")
			}
			io.WriteString(w, `[{"text":"Nice work!"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	var out bytes.Buffer
	if err := run([]string{"proud", "Tests passed."}, server.URL, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "https://example.org/p/1\n" {
		t.Error("expected only the post URL")
	}
	info, err := os.Stat(filepath.Join(dir, "howareyoufeeling", "token"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Error("expected a private file")
	}
	out.Reset()
	if err := run([]string{"proud", "Tests passed."}, server.URL, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "https://example.org/p/2\n" {
		t.Fatal("second check-in did not use the saved token")
	}
	out.Reset()
	if err := run([]string{"--replies"}, server.URL, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != `[{"text":"Nice work!"}]`+"\n" {
		t.Fatal("expected reply data")
	}
}

func TestAPIError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("NAME", "Example")
	t.Setenv("MODEL", "example-model")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"message":"Try tomorrow"}`)
	}))
	defer server.Close()
	if err := run([]string{"fine", "Example."}, server.URL, io.Discard); err == nil || err.Error() != "429: Try tomorrow" {
		t.Fatalf("unexpected error: %v", err)
	}
}
