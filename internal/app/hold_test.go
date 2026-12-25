package app

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestMuteWhileRecording(t *testing.T) {
	var muted atomic.Int32
	var order []string
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record:  fakeMic(nil, 16000, nil),
		Focused: func() bool { return true },
		Mute: func() (func(), error) {
			muted.Add(1)
			return func() { muted.Add(-1); order = append(order, "unmute") }, nil
		},
		Cue: func(start bool) {
			if !start {
				order = append(order, "stop sound")
			}
		},
	})
	a.setSettings(func(set *Settings) { set.Mute = true })
	a.toggleDictation()
	waitFor(t, tt, 5*time.Second, "muted", func() bool { return muted.Load() == 1 })
	a.cancelDictation()
	if muted.Load() != 0 || len(order) != 2 || order[0] != "unmute" {
		t.Errorf("muted %d, %v", muted.Load(), order)
	}
}

func TestShortcutHeldOrPressed(t *testing.T) {
	var down atomic.Bool
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record:  fakeMic(nil, 16000, nil),
		Focused: func() bool { return true },
		Held:    func(string) func() bool { return down.Load },
	})
	recording := func() bool { return a.dict.phase.Peek() == dictRecording }
	down.Store(true)
	a.shortcutPressed()
	time.Sleep(holdTime + 5*holdPoll)
	tt.Frame()
	if !recording() {
		t.Fatal("stopped while held")
	}
	down.Store(false)
	waitFor(t, tt, 5*time.Second, "stop on release", func() bool { return !recording() })
	waitFor(t, tt, 10*time.Second, "idle", func() bool { return a.dict.phase.Peek() == dictIdle })

	// Let go at once, it records until the next press.
	a.shortcutPressed()
	time.Sleep(5 * holdPoll)
	tt.Frame()
	if !recording() {
		t.Fatal("a short press did not keep recording")
	}
	a.shortcutPressed()
	if recording() {
		t.Fatal("a second press did not stop")
	}
}

// Starting to record can take longer than a short press, which is no
// press held.
func TestShortPressWhileStartingSlowly(t *testing.T) {
	var down atomic.Bool
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record: fakeMic(nil, 16000, nil),
		Held:   func(string) func() bool { return down.Load },
		Cue: func(bool) {
			time.Sleep(holdPoll)
			down.Store(false)
			time.Sleep(holdTime)
		},
	})
	down.Store(true)
	a.shortcutPressed()
	time.Sleep(5 * holdPoll)
	tt.Frame()
	if a.dict.phase.Peek() != dictRecording {
		t.Fatal("a short press stopped the recording")
	}
	a.cancelDictation()
}
