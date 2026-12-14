package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPythonBridgeDeadlineAfterValidOutput(t *testing.T) {
	root := t.TempDir()
	python := filepath.Join(root, "fake-python")
	script := `#!/bin/sh
set -eu
cat > /dev/null
printf '{"run_ids":[]}'
printf 'ready' > started
exec sleep 30
`
	if err := os.WriteFile(python, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	bridge := PythonBridge{Python: python, Root: root}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	result, err := bridge.Call(ctx, "list_approval_runs", map[string]string{"workflow_id": "test-workflow"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
	if !strings.Contains(err.Error(), "list_approval_runs") {
		t.Fatalf("error does not identify the action: %v", err)
	}
	if result != nil {
		t.Fatal("returned output from a process that did not exit successfully")
	}
	if _, err := os.Stat(filepath.Join(root, "started")); err != nil {
		t.Fatalf("process did not emit its response before the deadline: %v", err)
	}
}

func TestPythonBridgeCancelledContext(t *testing.T) {
	root := t.TempDir()
	python := filepath.Join(root, "fake-python")
	script := `#!/bin/sh
printf '{"stopped":true}'
`
	if err := os.WriteFile(python, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	bridge := PythonBridge{Python: python, Root: root}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := bridge.Call(ctx, "stop_approval", map[string]string{"workflow_id": "test-workflow"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if !strings.Contains(err.Error(), "stop_approval") {
		t.Fatalf("error does not identify the action: %v", err)
	}
	if result != nil {
		t.Fatal("returned output for a cancelled call")
	}
}

func TestPythonBridgeFailureHidesPrivateOutput(t *testing.T) {
	root := t.TempDir()
	python := filepath.Join(root, "fake-python")
	t.Setenv("SEFIR_BRIDGE_TEST_SECRET", "private-test-credential")
	script := `#!/bin/sh
cat >&2
printf '%s\n' "private stderr details" "$SEFIR_BRIDGE_TEST_SECRET" >&2
printf '{"private":"private response"}'
exit 1
`
	if err := os.WriteFile(python, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	bridge := PythonBridge{Python: python, Root: root}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := bridge.Call(ctx, "list_approval_runs", map[string]string{"workflow_id": "private-payload"})
	if err == nil || err.Error() != "agent list_approval_runs failed" {
		t.Fatalf("expected a safe error identifying the action, got %v", err)
	}
	if errors.Unwrap(err) != nil {
		t.Fatal("process error containing private stderr was exposed through unwrapping")
	}
	if result != nil {
		t.Fatal("returned private output from a failed process")
	}
}

func TestCompanyResearchProcessUsesSavedAIConfiguration(t *testing.T) {
	configuration := aiConfigFixture(t)
	for _, provider := range []struct {
		id    string
		model string
	}{
		{"cohere", "cohere-test-model"},
		{"anthropic", "anthropic-test-model"},
		{"openai", "openai-test-model"},
		{"openrouter", "vendor/router-test-model"},
	} {
		name := strings.ToUpper(provider.id)
		t.Setenv(name+"_API_KEY", "environment-"+provider.id+"-test-key")
		t.Setenv("SEFIR_"+name+"_MODEL", "environment-test-model")
		if err := configuration.UpdateProvider(provider.id, "saved-"+provider.id+"-test-key", provider.model); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SEFIR_DEFAULT_PROVIDER", "cohere")
	t.Setenv("PYTHON_DOTENV_DISABLED", "0")
	if err := configuration.SetDefault("openrouter"); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	python := filepath.Join(root, "fake-python")
	script := `#!/bin/sh
set -eu
[ "$#" -eq 2 ]
[ "$1" = "-m" ]
[ "$2" = "sefir_agent.web_bridge" ]
[ "$COHERE_API_KEY" = "saved-cohere-test-key" ]
[ "$ANTHROPIC_API_KEY" = "saved-anthropic-test-key" ]
[ "$OPENAI_API_KEY" = "saved-openai-test-key" ]
[ "$OPENROUTER_API_KEY" = "saved-openrouter-test-key" ]
[ "$SEFIR_COHERE_MODEL" = "cohere-test-model" ]
[ "$SEFIR_ANTHROPIC_MODEL" = "anthropic-test-model" ]
[ "$SEFIR_OPENAI_MODEL" = "openai-test-model" ]
[ "$SEFIR_OPENROUTER_MODEL" = "vendor/router-test-model" ]
[ "$SEFIR_DEFAULT_PROVIDER" = "openrouter" ]
[ "$PYTHON_DOTENV_DISABLED" = "1" ]
cat > request.json
printf '{"findings":[]}'
`
	if err := os.WriteFile(python, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	bridge := PythonBridge{Python: python, Root: root, AI: configuration}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	payload := map[string]string{
		"company_name": "Example Tools",
		"website_url":  "https://company.example/about",
		"page_text":    "We build developer tools.\nİstanbul is our home.",
		"provider":     "openrouter",
	}
	result, err := bridge.Call(ctx, "research_company", payload)
	if err != nil {
		t.Fatal(err)
	}
	if string(result) != `{"findings":[]}` {
		t.Fatal("research response was not returned unchanged")
	}
	input, err := os.ReadFile(filepath.Join(root, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var request struct {
		Action  string            `json:"action"`
		Payload map[string]string `json:"payload"`
	}
	if err := json.Unmarshal(input, &request); err != nil {
		t.Fatal(err)
	}
	if request.Action != "research_company" || !reflect.DeepEqual(request.Payload, payload) {
		t.Fatal("research action or payload changed before reaching the subprocess")
	}
}
