package ui

import (
	"testing"
	"time"
)

func TestBubbleTimerStartsOnReveal(t *testing.T) {
	fired := make(chan struct{}, 1)
	timer := newBubbleTimer(60*time.Millisecond, func() { fired <- struct{}{} })
	select {
	case <-fired:
		t.Fatal("timer fired before Start")
	case <-time.After(120 * time.Millisecond):
	}
	timer.Start()
	timer.Start()
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("timer did not fire after Start")
	}
}

func TestBubbleTimerPauseBeforeStartAndResume(t *testing.T) {
	fired := make(chan struct{}, 1)
	timer := newBubbleTimer(80*time.Millisecond, func() { fired <- struct{}{} })
	timer.Pause()
	timer.Start()
	select {
	case <-fired:
		t.Fatal("timer fired while paused")
	case <-time.After(160 * time.Millisecond):
	}
	timer.Resume()
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("timer did not fire after Resume")
	}
}
