package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaokuang95/nulo/sdk"
)

func TestBeforeSendFailureRetainsPromptAttachmentsAndRecovery(t *testing.T) {
	var requests atomic.Int32
	var imageReceived atomic.Bool
	const pixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	a, s, e, _ := newPromptQueueApp(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), pixel) {
			imageReceived.Store(true)
		}
		requests.Add(1)
		queueTestResponse(w, "received")
	})
	model := e.sess.Model()
	model.Input = []string{"text", "image"}
	if err := e.sess.SetModel(model); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(pixel)
	if err != nil {
		t.Fatal(err)
	}
	attachment := filepath.Join(s.CWD, "pixel.png")
	if err := os.WriteFile(attachment, data, 0o600); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var fail atomic.Bool
	fail.Store(true)
	e.sess.Plugins().AddHooks(sdk.Hooks{BeforeSend: func(_ context.Context, _ *sdk.Session, input *sdk.PromptInput) error {
		if fail.Load() {
			close(entered)
			<-release
			input.Images[0] = sdk.ImageAttachment{Data: "mutated by hook", MIMEType: "image/png"}
			return errors.New("before-send regression")
		}
		return nil
	}})
	a.draft, a.attachments = "keep my input", []string{attachment}
	a.send(a.draft)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("before-send hook did not run")
	}
	if a.draft != "" || len(a.attachments) != 0 {
		t.Fatal("test did not exercise cleared composer input")
	}
	if err := a.host.send(a, s, "next message", nil); err != nil {
		t.Fatal(err)
	}
	close(release)
	waitPromptQueueIdle(t, a.host, e)
	queue := a.host.queuedPrompts(s)
	if len(queue) != 2 || queue[0].ID != 1 || queue[0].Text != "keep my input" || queue[1].Text != "next message" || !reflect.DeepEqual(queue[0].Attachments, []string{attachment}) || len(queue[0].Images) != 1 || queue[0].Images[0].Data != pixel {
		t.Fatalf("failed input or attachments were lost: %+v", queue)
	}
	if requests.Load() != 0 || s.Status != "error" || !strings.Contains(threadText(s), "retained in the queue") {
		t.Fatalf("failure was not reported without provider delivery: calls=%d status=%s thread=%s", requests.Load(), s.Status, threadText(s))
	}
	var saved desktopSessionRecovery
	recovery, err := os.ReadFile(desktopSessionRecoveryPath(a.host.agentDir))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(recovery, &saved); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Sessions[s.ID].Prompts, queue) {
		t.Fatal("retained input was not durable before worker became idle")
	}
	fail.Store(false)
	if !a.host.startPrompts(a, s, e) {
		t.Fatal("failed input cannot be explicitly retried")
	}
	waitPromptQueueIdle(t, a.host, e)
	users := 0
	for _, message := range e.sess.Messages() {
		if message.Role == "user" {
			users++
		}
	}
	if requests.Load() != 2 || users != 2 || !imageReceived.Load() || len(a.host.queuedPrompts(s)) != 0 {
		t.Fatalf("retry duplicated or lost input: calls=%d users=%d image=%v queue=%+v", requests.Load(), users, imageReceived.Load(), a.host.queuedPrompts(s))
	}
}

func TestBeforeSendCancellationRetainsUnrecordedPrompt(t *testing.T) {
	a, s, e, _ := newPromptQueueApp(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("canceled unrecorded input reached provider")
		queueTestResponse(w, "unexpected")
	})
	entered := make(chan struct{})
	e.sess.Plugins().AddHooks(sdk.Hooks{BeforeSend: func(ctx context.Context, _ *sdk.Session, _ *sdk.PromptInput) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	}})
	if err := a.host.send(a, s, "cancel before acceptance", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("hook did not start")
	}
	a.host.abort(s)
	waitPromptQueueIdle(t, a.host, e)
	if queue := a.host.queuedPrompts(s); len(queue) != 1 || queue[0].Text != "cancel before acceptance" {
		t.Fatalf("canceled input disappeared: %+v", queue)
	}
}

func TestProviderFailureDoesNotRequeueRecordedPrompt(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var requests atomic.Int32
	a, s, e, _ := newPromptQueueApp(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		close(started)
		<-release
		http.Error(w, `{"error":{"message":"invalid request"}}`, http.StatusBadRequest)
	})
	if err := a.host.send(a, s, "already recorded", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("provider request did not start")
	}
	if err := a.host.send(a, s, "still queued", nil); err != nil {
		t.Fatal(err)
	}
	close(release)
	waitPromptQueueIdle(t, a.host, e)
	if queue := a.host.queuedPrompts(s); len(queue) != 1 || queue[0].Text != "still queued" {
		t.Fatalf("recorded input was duplicated: %+v", queue)
	}
	users := 0
	for _, message := range e.sess.Messages() {
		if message.Role == "user" {
			users++
		}
	}
	if requests.Load() != 1 || users != 1 || s.Status != "error" {
		t.Fatalf("provider failure: calls=%d users=%d status=%s", requests.Load(), users, s.Status)
	}
}

func TestBeforeSendFailureRetainsInputWhenRecoveryCannotBeSaved(t *testing.T) {
	a, s, e, _ := newPromptQueueApp(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("rejected input reached provider")
		queueTestResponse(w, "unexpected")
	})
	e.sess.Plugins().AddHooks(sdk.Hooks{BeforeSend: func(context.Context, *sdk.Session, *sdk.PromptInput) error {
		path := desktopSessionRecoveryPath(a.host.agentDir)
		if err := os.Remove(path); err != nil {
			return err
		}
		if err := os.Mkdir(path, 0o700); err != nil {
			return err
		}
		return errors.New("before-send regression")
	}})
	if err := a.host.send(a, s, "retain even if disk write fails", nil); err != nil {
		t.Fatal(err)
	}
	waitPromptQueueIdle(t, a.host, e)
	if queue := a.host.queuedPrompts(s); len(queue) != 1 || queue[0].Text != "retain even if disk write fails" {
		t.Fatalf("recovery error discarded input: %+v", queue)
	}
	if !strings.Contains(threadText(s), "recovery save failed") {
		t.Fatal("recovery failure was not reported")
	}
}
