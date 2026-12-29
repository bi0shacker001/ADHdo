package healthaudit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLedgerRejectsMissingAndInsecureFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access.jsonl")
	if _, err := Open(path); err == nil {
		t.Fatal("missing file accepted")
	}
	if err := os.WriteFile(path, nil, 0644); err != nil { // #nosec G306 -- Deliberately insecure synthetic fixture must be rejected.
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("world-readable file accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	link := path + ".link"
	if err := os.Symlink(path, link); err == nil {
		if _, err := Open(link); err == nil {
			t.Fatal("symlink accepted")
		}
	}
}

func TestLedgerDurableAppendAndSinkFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{200, 403} {
		if err := l.Append(Event{RequestID: "synthetic", Route: "/api/v2/tasks/:id", Method: "GET", Stage: "response_admitted", ActorID: 42, ObjectIDs: map[string]int64{"id": 12}, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	// Reopen after append; both durable events should be present.
	if _, err := Open(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two events, got %d", len(lines))
	}
	for i, line := range lines {
		var event Event
		if err = json.Unmarshal([]byte(line), &event); err != nil || event.ActorID != 42 || event.Status != []int{200, 403}[i] || event.Time.IsZero() {
			t.Fatalf("invalid event: %v", err)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(Event{Stage: "attempt"}); err == nil {
		t.Fatal("missing sink silently accepted")
	}
}
