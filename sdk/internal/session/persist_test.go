package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xiaokuang95/nulo/sdk/internal/ai"
)

func TestSelectedLeafSurvivesReopen(t *testing.T) {
	m := Create(t.TempDir(), t.TempDir())
	first, err := m.AppendMessage(ai.UserMessage("first", 1))
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.AppendMessage(ai.UserMessage("second", 2))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{first, "", second} {
		if err := m.SetLeaf(target); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(m.File())
		if err != nil {
			t.Fatal(err)
		}
		if reopened.LeafID() != target {
			t.Fatalf("reopened leaf = %q, want %q", reopened.LeafID(), target)
		}
		if len(reopened.Entries()) != 2 {
			t.Fatalf("navigation changed history: %+v", reopened.Entries())
		}
		m = reopened
	}
	if err := m.SetLeaf(first); err != nil {
		t.Fatal(err)
	}
	third, err := m.AppendMessage(ai.UserMessage("new branch", 3))
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(m.File())
	if err != nil {
		t.Fatal(err)
	}
	branch := reopened.Branch()
	if reopened.LeafID() != third || len(branch) != 2 || branch[0].ID != first || branch[1].ID != third {
		t.Fatalf("appended branch = %+v", branch)
	}
	if len(reopened.Entries()) != 3 {
		t.Fatal("discarded branch was lost")
	}
}

func TestSelectedLeafIgnoresInvalidRecords(t *testing.T) {
	m := Create(t.TempDir(), t.TempDir())
	first, err := m.AppendMessage(ai.UserMessage("first", 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.AppendMessage(ai.UserMessage("second", 2)); err != nil {
		t.Fatal(err)
	}
	if err := m.SetLeaf(first); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(m.File(), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("{\"type\":\"leaf\",\"leafId\":\"missing\"}\n{\"type\":\"leaf\"}\n{\"type\":\"leaf\",\"leafId\":null}\n{\"type\":\"leaf\",\"leafId\":1}\n{\"type\":\"leaf\"")
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("append invalid records: %v, %v", err, closeErr)
	}
	reopened, err := Open(m.File())
	if err != nil || reopened.LeafID() != first || len(reopened.Entries()) != 2 {
		t.Fatalf("invalid records changed selection/history: manager=%+v, err=%v", reopened, err)
	}
}

func TestSelectedLeafWriteFailureKeepsCurrentBranch(t *testing.T) {
	m := Create(t.TempDir(), t.TempDir())
	first, err := m.AppendMessage(ai.UserMessage("first", 1))
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.AppendMessage(ai.UserMessage("second", 2))
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(m.File())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(m.File(), m.File()+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(m.File(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.SetLeaf(first); err == nil {
		t.Fatal("selection must report a persistence failure")
	}
	if m.LeafID() != second {
		t.Fatal("failed persistence changed the current branch")
	}
	if err := os.Remove(m.File()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(m.File()+".saved", m.File()); err != nil {
		t.Fatal(err)
	}
	if err := m.SetLeaf("missing"); err == nil {
		t.Fatal("invalid target was accepted")
	}
	data, err := os.ReadFile(m.File())
	if err != nil || string(data) != string(original) {
		t.Fatalf("failed selection changed persisted history: %v", err)
	}
	if err := m.SetLeaf(first); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(m.File())
	if err != nil || reopened.LeafID() != first {
		t.Fatalf("retry did not persist the selected branch: %v", err)
	}
}

func TestPersistRewriteFailure(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := Create("/tmp/proj", blocker)
	_, err := m.AppendMessage(ai.UserMessage("hi", 1))
	if err == nil {
		t.Fatal("expected persist error")
	}
}

func TestHasDeliveryTokenReadsPersistedHistory(t *testing.T) {
	m := Create("/tmp/proj", t.TempDir())
	message := ai.UserMessage("delivered", 1)
	message.DeliveryToken = "delivery-1"
	if found, err := m.HasDeliveryToken("delivery-1"); err != nil || found {
		t.Fatalf("token before append = %v, %v", found, err)
	}
	if _, err := m.AppendMessage(message); err != nil {
		t.Fatal(err)
	}
	if found, err := m.HasDeliveryToken("delivery-1"); err != nil || !found {
		t.Fatalf("token after append = %v, %v", found, err)
	}
	reopened, err := Open(m.File())
	if err != nil {
		t.Fatal(err)
	}
	if found, err := reopened.HasDeliveryToken("delivery-1"); err != nil || !found {
		t.Fatalf("token after reopen = %v, %v", found, err)
	}
}

func TestHasDeliveryTokenReturnsReadErrors(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := Create("/tmp/proj", blocker)
	if found, err := m.HasDeliveryToken("delivery-1"); err == nil || found {
		t.Fatalf("history read failure = %v, %v; want error", found, err)
	}
}
func TestOpenSkipsBadLine(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")
	body := `{"type":"session","version":3,"id":"x","timestamp":"2024-01-01T00:00:00.000Z","cwd":"/t"}` + "\n" +
		"not-json\n" +
		`{"type":"message","id":"a1","parentId":null,"timestamp":"2024-01-01T00:00:01.000Z","message":{"role":"user","content":"hi","timestamp":1}}` + "\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Project().Messages; len(got) != 1 || got[0].ContentString() != "hi" {
		t.Fatalf("%+v", got)
	}
}
