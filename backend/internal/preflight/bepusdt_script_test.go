package preflight

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"
)

func TestScriptRunnerRunSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "echo ok")
	}))
	defer server.Close()

	runner := ScriptRunner{
		Enabled: true,
		URL:     server.URL,
		Timeout: 5 * time.Second,
	}

	if err := runner.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestScriptRunnerRunChecksumMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "echo ok")
	}))
	defer server.Close()

	runner := ScriptRunner{
		Enabled: true,
		URL:     server.URL,
		SHA256:  "deadbeef",
		Timeout: 5 * time.Second,
	}

	if err := runner.Run(context.Background()); err == nil {
		t.Fatal("Run() error = nil, want checksum mismatch")
	}
}

func TestScriptRunnerRunCommandFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "echo fail >&2\nexit 2")
	}))
	defer server.Close()

	runner := ScriptRunner{
		Enabled: true,
		URL:     server.URL,
		Timeout: 5 * time.Second,
		CommandFunc: func(ctx context.Context, name string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, name, args...)
		},
	}

	if err := runner.Run(context.Background()); err == nil {
		t.Fatal("Run() error = nil, want command failure")
	}
}
