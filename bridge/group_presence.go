package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/chenhg5/cc-connect/platform/qqbot"
)

type presenceEvent struct {
	kind string
	done chan struct{}
}
type presenceMonitor struct {
	events chan presenceEvent
	send   func(context.Context, bool) error
	grace  time.Duration
}

func newPresence(send func(context.Context, bool) error) *presenceMonitor {
	return &presenceMonitor{events: make(chan presenceEvent, 32), send: send, grace: time.Minute}
}

// Never wait for the HTTP API on the gateway read loop.
func (m *presenceMonitor) link(kind string) {
	select {
	case m.events <- presenceEvent{kind: kind}:
	default:
		slog.Warn("group presence queue full")
	}
}

// Sleep and shutdown have a hard upper bound even during DNS/token failures.
func (m *presenceMonitor) power(kind string) {
	if kind == "wake" {
		m.link(kind)
		return
	}
	done := make(chan struct{})
	timeout := time.NewTimer(2500 * time.Millisecond)
	defer timeout.Stop()
	select {
	case m.events <- presenceEvent{kind, done}:
	case <-timeout.C:
		return
	}
	select {
	case <-done:
	case <-timeout.C:
	}
}

func (m *presenceMonitor) notify(online bool) {
	stage := "offline"
	limit := 2 * time.Second
	if online {
		stage = "online"
		limit = 8 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	err := m.send(ctx, online)
	switch {
	case err == nil:
		slog.Info("group presence accepted", "stage", stage)
	case errors.Is(err, qqbot.ErrPresenceDisabled):
		slog.Info("group presence disabled", "stage", stage)
	default:
		slog.Warn("group presence unconfirmed", "stage", stage)
	}
}

// Serialize transitions. A short reconnect is silent. After a wake, wait
// for a confirmed gateway event before announcing service availability.
func (m *presenceMonitor) run() {
	var online, sleeping, waitingForWakeAck bool
	var timer *time.Timer
	var expired <-chan time.Time
	clear := func() {
		if timer != nil {
			timer.Stop()
		}
		timer = nil
		expired = nil
	}
	defer clear()
	change := func(next bool) {
		clear()
		if online == next {
			return
		}
		online = next
		m.notify(next)
	}
	for {
		select {
		case <-expired:
			change(false)
		case e := <-m.events:
			switch e.kind {
			case "ready":
				if !sleeping {
					waitingForWakeAck = false
					change(true)
				}
			case "ack":
				if waitingForWakeAck && !sleeping {
					waitingForWakeAck = false
					change(true)
				}
			case "lost":
				if online && timer == nil {
					timer = time.NewTimer(m.grace)
					expired = timer.C
				}
			case "sleep":
				sleeping = true
				waitingForWakeAck = false
				change(false)
			case "wake":
				if sleeping {
					sleeping = false
					waitingForWakeAck = true
				}
			case "stop":
				change(false)
				close(e.done)
				return
			}
			if e.done != nil {
				close(e.done)
			}
		}
	}
}
