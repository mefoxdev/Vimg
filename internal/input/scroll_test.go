package input

import (
	"math"
	"testing"
)

var testParams = ScrollParams{Base: 2, Accel: 2}

func TestGainGrowsSmoothlyAndIsCapped(t *testing.T) {
	if Gain(testParams, 0) != 2 {
		t.Fatal("slow gain is Base")
	}
	prev := 0.0
	for v := 0.0; v < 10000; v += 100 {
		g := Gain(testParams, v)
		if g < prev || g > 2*(1+2)+1e-9 {
			t.Fatalf("speed %v: gain %v (previous %v)", v, g, prev)
		}
		prev = g
	}
	if g := Gain(testParams, 1e9); math.Abs(g-6) > 1e-9 {
		t.Fatalf("cap %v", g)
	}
	if Gain(ScrollParams{Base: 1}, 5000) != 1 || Gain(testParams, math.NaN()) != 2 || Gain(testParams, -5) != 2 {
		t.Fatal("no acceleration / bad speeds")
	}
}

func TestDecayDoesNotDependOnTheFrameRate(t *testing.T) {
	a := 1000.0
	for i := 0; i < 60; i++ {
		a = Decay(a, 1.0/60)
	}
	b := 1000.0
	for i := 0; i < 30; i++ {
		b = Decay(b, 1.0/30)
	}
	if math.Abs(a-b) > 1e-6 || a >= 1000 || a <= 0 {
		t.Fatalf("%v %v", a, b)
	}
}

func TestVelocityUsesTheLastWindowOnly(t *testing.T) {
	var h []Sample
	// 10 px per frame for 20 frames, then a standstill: a release 0.2 s after
	// the last movement has no speed
	for i := 1; i <= 20; i++ {
		h = append(h, Sample{T: float64(i) / 60, Dt: 1.0 / 60, D: 10})
	}
	now := 20.0 / 60
	if v := Velocity(h, now, FlingWindow); math.Abs(v-600) > 1 {
		t.Fatalf("steady 600 px/s, got %v", v)
	}
	if v := Velocity(h, now+0.2, FlingWindow); v != 0 {
		t.Fatalf("the finger had stopped: %v", v)
	}
	// older fast movement does not count
	h = append([]Sample{{T: 0.01, Dt: 1.0 / 60, D: 5000}}, h...)
	if v := Velocity(h, now, FlingWindow); math.Abs(v-600) > 1 {
		t.Fatalf("old samples leaked: %v", v)
	}
	if Velocity(nil, 1, FlingWindow) != 0 {
		t.Fatal("empty")
	}
	// direction is kept
	for i := range h {
		h[i].D = -h[i].D
	}
	if Velocity(h, now, FlingWindow) > -599 {
		t.Fatal("sign")
	}
}

func drag(s *Scroller, perFrame float64, frames int, max float64, p ScrollParams) float64 {
	now := 0.0
	for i := 0; i < frames; i++ {
		now += 1.0 / 60
		s.Drag(perFrame, 1.0/60, now, max, p)
	}
	return now
}

func TestDragFollowsTheFingerTimesTheGain(t *testing.T) {
	var s Scroller
	s.Off = 500
	slow := ScrollParams{Base: 2}
	drag(&s, -3, 10, 1000, slow) // 180 px/s: finger moved left by 30
	if math.Abs(s.Off-560) > 1e-6 {
		t.Fatalf("content must move 2x: %v", s.Off)
	}
	// fast drags move further than slow ones
	var a, b Scroller
	a.Off, b.Off = 2000, 2000
	drag(&a, -5, 10, 5000, testParams)
	drag(&b, -50, 10, 5000, testParams)
	if (b.Off-2000)/500 <= (a.Off-2000)/50 {
		t.Fatalf("no acceleration: %v vs %v", a.Off, b.Off)
	}
}

func TestEdgesStopTheDragAndNothingLeaks(t *testing.T) {
	var s Scroller
	drag(&s, 40, 100, 300, testParams) // far past the start
	if s.Off != 0 {
		t.Fatalf("%v", s.Off)
	}
	drag(&s, -400, 100, 300, testParams) // far past the end
	if s.Off != 300 {
		t.Fatalf("%v", s.Off)
	}
	s.Release(10)
	if s.Moving() {
		t.Fatal("pushing at the edge must not start a fling")
	}
}

func TestFlingCoastsDecaysAndStops(t *testing.T) {
	var s Scroller
	now := drag(&s, -20, 12, 100000, ScrollParams{Base: 1}) // 1200 px/s towards larger offsets
	s.Release(now)
	if !s.Moving() {
		t.Fatal("no fling")
	}
	start := s.Off
	prev := s.vel
	frames := 0
	for s.Moving() && frames < 1000 {
		s.Tick(1.0/60, 100000)
		frames++
		if s.vel != 0 && s.vel > prev+1e-9 {
			t.Fatal("the speed must decay")
		}
		prev = s.vel
	}
	if s.Moving() || frames < 20 || frames > 400 || s.Off <= start+100 {
		t.Fatalf("coasted %d frames, %v px", frames, s.Off-start)
	}
}

func TestFlingStopsAtOnceAtTheEdge(t *testing.T) {
	var s Scroller
	s.Off = 100
	now := drag(&s, 20, 12, 1000, ScrollParams{Base: 1}) // towards 0
	s.Release(now)
	for i := 0; i < 300 && s.Moving(); i++ {
		s.Tick(1.0/60, 1000)
	}
	if s.Off != 0 || s.Moving() {
		t.Fatalf("off %v moving %v", s.Off, s.Moving())
	}
	s.Tick(1.0/60, 1000)
	if s.Off != 0 {
		t.Fatal("moved after the edge")
	}
}

func TestNewTouchStopsTheFlingAndReportsIt(t *testing.T) {
	var s Scroller
	now := drag(&s, -20, 12, 100000, ScrollParams{Base: 1})
	s.Release(now)
	if !s.Stop() || s.Moving() {
		t.Fatal("Stop must stop the fling and say it was moving")
	}
	if s.Stop() {
		t.Fatal("nothing was moving")
	}
}

func TestSetAndEnsureVisibleDoNotFightTheFling(t *testing.T) {
	var s Scroller
	now := drag(&s, -20, 12, 100000, ScrollParams{Base: 1})
	s.Release(now)
	s.Set(50, 1000)
	if s.Moving() || s.Off != 50 {
		t.Fatal("a jump must stop the coasting")
	}
	for i := 0; i < 30; i++ {
		s.Tick(1.0/60, 1000)
	}
	if s.Off != 50 {
		t.Fatalf("drifted after the jump: %v", s.Off)
	}
	s.Set(5000, 1000)
	if s.Off != 1000 {
		t.Fatal("Set must clamp")
	}
}

func TestSlowReleaseAndAStoppedFingerDoNotFling(t *testing.T) {
	var s Scroller
	now := drag(&s, -0.2, 10, 1000, ScrollParams{Base: 1}) // 12 px/s
	s.Release(now)
	if s.Moving() {
		t.Fatal("below the minimum speed")
	}
	now = drag(&s, -30, 10, 100000, ScrollParams{Base: 1})
	s.Release(now + 0.3) // held still for 0.3 s before lifting
	if s.Moving() {
		t.Fatal("a finger that stopped must not fling")
	}
}

func TestClampStopsCoastingWhenContentShrinks(t *testing.T) {
	var s Scroller
	s.Off = 500
	s.vel = 300
	s.Clamp(200)
	if s.Off != 200 || s.Moving() {
		t.Fatal("clamp")
	}
}
