package trigger

import (
	"testing"
	"time"
)

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func TestTriggersOnDoubleCopyWithinWindow(t *testing.T) {
	var d Detector
	t0 := time.Now()
	if d.OnChange(t0, true) {
		t.Fatal("first copy must not trigger")
	}
	if !d.OnChange(t0.Add(ms(300)), true) {
		t.Fatal("second copy within window must trigger")
	}
}

func TestDoesNotTriggerWhenTooSlow(t *testing.T) {
	var d Detector
	t0 := time.Now()
	d.OnChange(t0, true)
	if d.OnChange(t0.Add(ms(600)), true) {
		t.Fatal("copies 600ms apart must not trigger")
	}
	// 第二次成為新起點
	if !d.OnChange(t0.Add(ms(700)), true) {
		t.Fatal("quick copy after a slow one must trigger")
	}
}

func TestBurstFromSingleCopyIsMerged(t *testing.T) {
	var d Detector
	t0 := time.Now()
	d.OnChange(t0, true)
	if d.OnChange(t0.Add(ms(20)), true) {
		t.Fatal("writes 20ms apart are one copy, must not trigger")
	}
	if d.OnChange(t0.Add(ms(45)), true) {
		t.Fatal("burst continues, must not trigger")
	}
	// burst 結束後真正的第二次複製
	if !d.OnChange(t0.Add(ms(250)), true) {
		t.Fatal("real second copy must trigger")
	}
}

func TestChangeWithoutModifierResets(t *testing.T) {
	var d Detector
	t0 := time.Now()
	d.OnChange(t0, true)
	d.OnChange(t0.Add(ms(100)), false) // 程式自行寫入剪貼簿
	if d.OnChange(t0.Add(ms(200)), true) {
		t.Fatal("sequence interrupted by programmatic write must not trigger")
	}
}

func TestProgrammaticWritesNeverTrigger(t *testing.T) {
	var d Detector
	t0 := time.Now()
	for i := 0; i < 5; i++ {
		if d.OnChange(t0.Add(ms(100*i)), false) {
			t.Fatal("writes without modifier must never trigger")
		}
	}
}

func TestThirdCopyStartsNewSequence(t *testing.T) {
	var d Detector
	t0 := time.Now()
	d.OnChange(t0, true)
	if !d.OnChange(t0.Add(ms(150)), true) {
		t.Fatal("expected trigger")
	}
	if d.OnChange(t0.Add(ms(300)), true) {
		t.Fatal("third copy must not re-trigger immediately")
	}
}
