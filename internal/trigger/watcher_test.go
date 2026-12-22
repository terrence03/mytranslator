package trigger

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeSource struct {
	mu  sync.Mutex
	seq uint32
	mod bool
}

func (f *fakeSource) Seq() uint32        { f.mu.Lock(); defer f.mu.Unlock(); return f.seq }
func (f *fakeSource) ModifierDown() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.mod }
func (f *fakeSource) copy(n uint32) {
	f.mu.Lock()
	f.seq += n
	f.mu.Unlock()
}
func (f *fakeSource) setMod(v bool) { f.mu.Lock(); f.mod = v; f.mu.Unlock() }

func runWatch(t *testing.T, src *fakeSource, script func()) int32 {
	t.Helper()
	var fired atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		Watch(ctx, src, func() bool { return true }, nil, func() { fired.Add(1) })
		close(done)
	}()
	time.Sleep(2 * PollInterval)
	script()
	time.Sleep(4 * PollInterval)
	cancel()
	<-done
	time.Sleep(10 * time.Millisecond) // 讓 go onTrigger() 跑完
	return fired.Load()
}

func TestWatchCtrlCC(t *testing.T) {
	src := &fakeSource{}
	n := runWatch(t, src, func() {
		src.setMod(true)
		time.Sleep(2 * PollInterval)
		src.copy(1)
		time.Sleep(150 * time.Millisecond)
		src.copy(1)
		time.Sleep(2 * PollInterval)
		src.setMod(false)
	})
	if n != 1 {
		t.Fatalf("want 1 trigger, got %d", n)
	}
}

func TestWatchSingleCopyWithMultiIncrement(t *testing.T) {
	src := &fakeSource{}
	n := runWatch(t, src, func() {
		src.setMod(true)
		time.Sleep(2 * PollInterval)
		src.copy(3) // 一次複製寫入多種格式
		time.Sleep(2 * PollInterval)
		src.setMod(false)
	})
	if n != 0 {
		t.Fatalf("single copy must not trigger, got %d", n)
	}
}

func TestWatchProgrammaticWrites(t *testing.T) {
	src := &fakeSource{}
	n := runWatch(t, src, func() {
		src.copy(1)
		time.Sleep(150 * time.Millisecond)
		src.copy(1)
	})
	if n != 0 {
		t.Fatalf("writes without Ctrl must not trigger, got %d", n)
	}
}

func TestWatchDisabledThenEnabled(t *testing.T) {
	src := &fakeSource{mod: true}
	var enabled atomic.Bool
	var fired atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Watch(ctx, src, enabled.Load, nil, func() { fired.Add(1) })
	double := func() {
		src.copy(1)
		time.Sleep(150 * time.Millisecond)
		src.copy(1)
		time.Sleep(4 * PollInterval)
	}
	double()
	enabled.Store(true)
	time.Sleep(DisabledInterval + 4*PollInterval)
	if n := fired.Load(); n != 0 {
		t.Fatalf("triggered while disabled: %d", n)
	}
	double()
	if n := fired.Load(); n != 1 {
		t.Fatalf("want 1 trigger after enabling, got %d", n)
	}
}
