package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xiaokuang95/nulo/sdk"
)

type desktopPrompt struct {
	ID             uint64
	DeliveryToken  string
	Text           string
	Prompt         string
	Attachments    []string
	Images         []sdk.ImageAttachment
	MessageDetails json.RawMessage `json:",omitempty"`
}

func newDeliveryToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("create delivery token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func ensureDeliveryToken(prompt *desktopPrompt) error {
	if prompt.DeliveryToken != "" {
		return nil
	}
	token, err := newDeliveryToken()
	if err != nil {
		return err
	}
	prompt.DeliveryToken = token
	return nil
}

func (h *desktopHost) startPrompts(a *app, s *session, e *sessionEngine) bool {
	h.mu.Lock()
	if h.closed || h.engines[e.id] != e || e.sending || (len(e.prompts) == 0 && e.inFlight == nil) {
		h.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.sending, e.promptCancel = true, cancel
	h.mu.Unlock()
	if s.pendingApproval() == nil {
		s.Status = "running"
	}
	go func() {
		defer cancel()
		h.runPrompts(ctx, a, s, e)
	}()
	return true
}

// One worker owns delivery, preserving order even before the SDK starts streaming.
func (h *desktopHost) runPrompts(ctx context.Context, a *app, s *session, e *sessionEngine) {
	stop := func() {
		h.mu.Lock()
		e.sending = false
		e.promptCancel = nil
		h.mu.Unlock()
	}
	for {
		h.mu.Lock()
		if h.closed || ctx.Err() != nil || h.engines[e.id] != e || e.queueSaving || (len(e.prompts) == 0 && e.inFlight == nil) {
			e.sending = false
			e.promptCancel = nil
			h.mu.Unlock()
			return
		}
		var prompt desktopPrompt
		if e.inFlight != nil {
			prompt = *e.inFlight
			if err := ensureDeliveryToken(&prompt); err != nil {
				e.sending = false
				e.promptCancel = nil
				h.mu.Unlock()
				h.onMain(func() {
					h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: err.Error()})
				})
				return
			}
			e.inFlight = &prompt
		} else {
			prompt = e.prompts[0]
			e.prompts = e.prompts[1:]
			if err := ensureDeliveryToken(&prompt); err != nil {
				e.prompts = append([]desktopPrompt{prompt}, e.prompts...)
				e.sending = false
				e.promptCancel = nil
				h.mu.Unlock()
				h.onMain(func() {
					h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: err.Error()})
				})
				return
			}
			e.inFlight = &prompt
		}
		h.mu.Unlock()

		var saveErr error
		h.onMain(func() { saveErr = h.saveSessionRecovery(a) })
		if saveErr != nil {
			h.onMain(func() {
				h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: "Queued message retained: " + saveErr.Error()})
				stop()
			})
			return
		}

		accepted, checkErr := e.sess.HasRecordedDelivery(prompt.DeliveryToken)
		if checkErr != nil {
			h.onMain(func() {
				h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: "Could not verify queued message history; retained for recovery: " + checkErr.Error()})
				stop()
			})
			return
		}
		var err error
		if !accepted {
			_ = h.captureCheckpoint(s, e.sess.LeafID())
			err = e.sess.Prompt(ctx, prompt.Prompt, sdk.PromptOptions{
				Images:         append([]sdk.ImageAttachment(nil), prompt.Images...),
				DeliveryToken:  prompt.DeliveryToken,
				MessageDetails: prompt.MessageDetails,
			})
			accepted, checkErr = e.sess.HasRecordedDelivery(prompt.DeliveryToken)
			if checkErr != nil {
				h.onMain(func() {
					h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: "Could not verify queued message history; retained for recovery: " + checkErr.Error()})
					stop()
				})
				return
			}
		}
		stopped := ctx.Err() != nil
		if !accepted {
			var recoveryErr error
			h.onMain(func() {
				h.mu.Lock()
				e.inFlight = nil
				e.prompts = append([]desktopPrompt{prompt}, e.prompts...)
				h.mu.Unlock()
				recoveryErr = h.saveSessionRecovery(a)
				result := "Message was not recorded and has been retained in the queue"
				if err != nil {
					result += ": " + err.Error()
				}
				if recoveryErr != nil {
					result += " (recovery save failed: " + recoveryErr.Error() + ")"
				}
				h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: result})
				stop()
			})
			return
		}

		var reconcileErr error
		h.onMain(func() {
			h.mu.Lock()
			e.inFlight = nil
			h.mu.Unlock()
			reconcileErr = h.saveSessionRecovery(a)
			if reconcileErr != nil {
				h.mu.Lock()
				copy := prompt
				e.inFlight = &copy
				h.mu.Unlock()
				h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: "Delivered message retained for recovery: " + reconcileErr.Error()})
				stop()
			}
		})
		if reconcileErr != nil {
			return
		}
		if err != nil && !stopped {
			h.dispatch(a, s, e, sdk.Event{Type: "host_error", Result: err.Error()})
		}
		if stopped || err != nil || lastStopReason(e.sess.Messages()) == sdk.StopError {
			stop()
			return
		}
	}
}

func (h *desktopHost) promptState(s *session) ([]desktopPrompt, *desktopPrompt) {
	if s == nil {
		return nil, nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if e := h.engines[s.ID]; e != nil {
		queued := append([]desktopPrompt(nil), e.prompts...)
		var inFlight *desktopPrompt
		if e.inFlight != nil {
			prompt := *e.inFlight
			inFlight = &prompt
		}
		return queued, inFlight
	}
	queued := append([]desktopPrompt(nil), h.recoveredPrompts[s.ID]...)
	var inFlight *desktopPrompt
	if prompt := h.recoveredInFlight[s.ID]; prompt != nil {
		copy := *prompt
		inFlight = &copy
	}
	return queued, inFlight
}

func (h *desktopHost) queuedPrompts(s *session) []desktopPrompt {
	queued, inFlight := h.promptState(s)
	if inFlight == nil {
		return queued
	}
	h.mu.Lock()
	var e *sessionEngine
	if s != nil {
		e = h.engines[s.ID]
	}
	sending := e != nil && e.sending
	h.mu.Unlock()
	if sending {
		return queued
	}
	return append([]desktopPrompt{*inFlight}, queued...)
}

func (h *desktopHost) removeQueuedPrompt(s *session, id uint64) bool {
	if s == nil {
		return false
	}
	h.mu.Lock()
	e := h.engines[s.ID]
	prompts := h.recoveredPrompts[s.ID]
	if e != nil {
		prompts = e.prompts
	}
	original := append([]desktopPrompt(nil), prompts...)
	wasSending := e != nil && e.sending
	removed := false
	for index, prompt := range prompts {
		if prompt.ID == id {
			prompts = append(prompts[:index], prompts[index+1:]...)
			removed = true
			break
		}
	}
	if !removed {
		h.mu.Unlock()
		return false
	}
	if e != nil {
		e.prompts, e.queueSaving = prompts, true
	} else {
		h.recoveredPrompts[s.ID] = prompts
	}
	h.mu.Unlock()
	var err error
	if h.app != nil {
		err = h.saveSessionRecovery(h.app)
	}
	h.mu.Lock()
	if err != nil {
		if e != nil {
			e.prompts = original
		} else {
			h.recoveredPrompts[s.ID] = original
		}
	}
	if e != nil {
		e.queueSaving = false
	}
	h.mu.Unlock()
	if err != nil {
		h.app.pendingToast = "Queued message retained: " + err.Error()
	}
	if wasSending && h.app != nil {
		h.startPrompts(h.app, s, e)
	}
	return err == nil
}

func (a *app) promptQueue(c *ui.Context, s *session) {
	if a.host == nil {
		return
	}
	queue := a.host.queuedPrompts(s)
	if len(queue) == 0 {
		return
	}
	p := a.pal()
	ui.Column(c).FillWidth().Padding(8, 12).Gap(4).Background(p.surface2).
		BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "%d queued · sent after the current turn", len(queue)).FontSize(11).TextColor(p.text4).Grow(1)
			if s.Status != "running" && s.Status != "awaiting" && a.smallButton(c, "Resume queue").Clicked() {
				if e, err := a.host.ensureEngine(a, s); err != nil {
					a.pendingToast = "Resume queue: " + err.Error()
				} else if e != nil {
					a.host.startPrompts(a, s, e)
				}
			}
		})
		for _, item := range queue {
			prompt := item
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				text := strings.Join(strings.Fields(prompt.Text), " ")
				if len(prompt.Attachments) > 0 {
					text += fmt.Sprintf(" · %d attachments", len(prompt.Attachments))
				}
				ui.Text(c, text).FontSize(12).TextColor(p.text3).Grow(1).MinWidth(0).SingleLine()
				if a.smallButton(c, "Edit queued message").Disabled(a.draft != "" || len(a.attachments) > 0).Clicked() {
					if a.host.removeQueuedPrompt(s, prompt.ID) {
						a.draft, a.attachments = prompt.Text, append([]string(nil), prompt.Attachments...)
						a.focusComposer = true
						a.saveSessionRecovery()
					}
				}
				a.iconButton(c, "x", fmt.Sprintf("Remove queued message %d", prompt.ID), false, func() {
					a.host.removeQueuedPrompt(s, prompt.ID)
				})
			})
		}
	})
}
