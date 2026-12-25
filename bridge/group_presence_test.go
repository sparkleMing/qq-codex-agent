package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestPresenceTransitions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var sent []bool
		m := newPresence(func(ctx context.Context, on bool) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("unbounded notification")
			}
			sent = append(sent, on)
			return nil
		})
		go m.run()
		expect := func(want ...bool) {
			t.Helper()
			synctest.Wait()
			if !slices.Equal(sent, want) {
				t.Fatalf("got %v want %v", sent, want)
			}
		}
		m.link("ack")
		expect()
		m.link("ready")
		m.link("ready")
		m.link("ack")
		expect(true)
		m.link("lost")
		time.Sleep(59 * time.Second)
		m.link("ready")
		time.Sleep(time.Minute)
		expect(true)
		m.power("sleep")
		m.power("sleep")
		m.link("ready")
		m.link("ack")
		m.power("wake")
		expect(true, false)
		m.link("ack")
		m.link("ready")
		expect(true, false, true)
		m.link("lost")
		time.Sleep(61 * time.Second)
		expect(true, false, true, false)
		m.link("ready")
		m.power("stop")
		expect(true, false, true, false, true, false)
	})
}
func TestPresenceFailedSleepDoesNotBlock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		m := newPresence(func(ctx context.Context, on bool) error {
			calls++
			if !on {
				<-ctx.Done()
			}
			return errors.New("network unavailable")
		})
		go m.run()
		m.link("ready")
		synctest.Wait()
		start := time.Now()
		m.power("sleep")
		m.power("stop")
		synctest.Wait()
		if calls != 2 || time.Since(start) > 2500*time.Millisecond {
			t.Fatal("retried ambiguous request or delayed sleep")
		}
	})
}
