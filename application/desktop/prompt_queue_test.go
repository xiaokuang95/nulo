package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaokuang95/nulo/sdk"
)

func newPromptQueueApp(t *testing.T, handler http.HandlerFunc) (*app, *session, *sessionEngine, <-chan struct{}) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	agentDir := t.TempDir()
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	writeFile(t, filepath.Join(agentDir, "models.json"), `{"providers":{"local":{"api":"openai-completions","baseUrl":"`+server.URL+`","apiKey":"test","models":[{"id":"test","contextWindow":64000,"maxTokens":4096}]}}}`)
	writeFile(t, filepath.Join(agentDir, "settings.json"), `{"defaultProvider":"local","defaultModel":"test"}`)
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: agentDir, Trusted: true, Sync: true})
	t.Cleanup(a.closeHost)
	s := a.active()
	e := a.host.engine(s)
	settled := make(chan struct{}, 8)
	e.sess.Subscribe(func(ev sdk.Event) {
		if ev.Type == "agent_settled" {
			settled <- struct{}{}
		}
	})
	return a, s, e, settled
}

func queueTestResponse(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":%q}}]}\n\n", text)
	fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
}

func waitPromptQueueIdle(t *testing.T, h *desktopHost, e *sessionEngine) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		h.mu.Lock()
		idle := !e.sending
		h.mu.Unlock()
		if idle {
			return
		}
		select {
		case <-deadline:
			t.Fatal("prompt worker did not stop")
		case <-tick.C:
		}
	}
}

func TestPromptQueueDeliversInOrderAndRemovesMessages(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	requests := make(chan string, 4)
	var count atomic.Int32
	a, s, e, _ := newPromptQueueApp(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []sdk.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		text := ""
		for _, msg := range body.Messages {
			if msg.Role == "user" {
				text = msg.ContentString()
			}
		}
		requests <- text
		if count.Add(1) == 1 {
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		queueTestResponse(w, "reply to "+text)
	})
	if err := a.host.send(a, s, "first", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first request did not start")
	}
	for _, text := range []string{"remove me", "second", "third"} {
		if err := a.host.send(a, s, text, nil); err != nil {
			t.Fatal(err)
		}
	}
	queue := a.host.queuedPrompts(s)
	if len(queue) != 3 || !a.host.removeQueuedPrompt(s, queue[0].ID) || a.host.removeQueuedPrompt(s, queue[0].ID) {
		t.Fatalf("queue removal failed: %+v", queue)
	}
	close(release)
	waitPromptQueueIdle(t, a.host, e)
	for _, want := range []string{"first", "second", "third"} {
		select {
		case got := <-requests:
			if got != want {
				t.Fatalf("sent %q, want %q", got, want)
			}
		default:
			t.Fatalf("missing request %q", want)
		}
	}
	if count.Load() != 3 || len(a.host.queuedPrompts(s)) != 0 || s.Status != "done" {
		t.Fatalf("calls=%d, queue=%+v, status=%q", count.Load(), a.host.queuedPrompts(s), s.Status)
	}
	if !strings.Contains(threadText(s), "reply to third") || strings.Contains(threadText(s), "remove me") {
		t.Fatalf("transcript = %s", threadText(s))
	}
}

func TestStoppingTurnKeepsQueueForExplicitResume(t *testing.T) {
	started := make(chan struct{})
	var count atomic.Int32
	a, s, e, _ := newPromptQueueApp(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if count.Add(1) == 1 {
			close(started)
			<-r.Context().Done()
			return
		}
		queueTestResponse(w, "resumed response")
	})
	if err := a.host.send(a, s, "first", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first request did not start")
	}
	if err := a.host.send(a, s, "keep this", nil); err != nil {
		t.Fatal(err)
	}
	a.stopSession(s)
	waitPromptQueueIdle(t, a.host, e)
	queue := a.host.queuedPrompts(s)
	if len(queue) != 1 || queue[0].Text != "keep this" || count.Load() != 1 {
		t.Fatalf("stopped queue=%+v, provider calls=%d", queue, count.Load())
	}
	if !a.host.startPrompts(a, s, e) {
		t.Fatal("could not resume queued messages")
	}
	waitPromptQueueIdle(t, a.host, e)
	if count.Load() != 2 || !strings.Contains(threadText(s), "resumed response") {
		t.Fatalf("resume calls=%d, transcript=%s", count.Load(), threadText(s))
	}
}

func TestCanceledQueueWorkerDoesNotConsumePendingPrompt(t *testing.T) {
	h := newDesktopHost(hostOptions{Sync: true})
	e := &sessionEngine{id: "s1", sending: true, prompts: []desktopPrompt{{ID: 1, Text: "keep this"}}}
	h.engines[e.id] = e
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.runPrompts(ctx, &app{host: h}, &session{ID: e.id}, e)
	if e.sending || e.promptCancel != nil || len(e.prompts) != 1 {
		t.Fatalf("canceled worker consumed pending input: %+v", e)
	}
}
