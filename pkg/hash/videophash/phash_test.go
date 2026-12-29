package videophash

import (
	"context"
	"errors"
	"image"
	"strings"
	"sync"
	"testing"
	"time"
)

type call struct {
	t        float64
	slowSeek bool
}

// fakeScreenshots records every screenshot call. fail decides whether a call
// fails; block makes a call wait until its context is done.
type fakeScreenshots struct {
	mu    sync.Mutex
	calls []call
	fail  func(c call) bool
	block func(c call) bool
}

func (f *fakeScreenshots) screenshot(ctx context.Context, t float64, slowSeek bool) (image.Image, error) {
	c := call{t: t, slowSeek: slowSeek}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()

	if f.block != nil && f.block(c) {
		<-ctx.Done()
		return nil, errors.New("signal: killed")
	}
	if f.fail != nil && f.fail(c) {
		return nil, errors.New("exit status 69")
	}
	return image.NewGray(image.Rect(0, 0, 4, 4)), nil
}

func newTestGenerator(f *fakeScreenshots, timeout time.Duration) spriteGenerator {
	return spriteGenerator{
		screenshot: f.screenshot,
		timeout:    func(float64, bool) time.Duration { return timeout },
	}
}

const testDuration = 1000.0

// position returns the seek position of screenshot i for testDuration.
func position(i int) float64 {
	return 0.05*testDuration + float64(i)*(0.9*testDuration/float64(columns*rows))
}

func countSlow(calls []call) int {
	n := 0
	for _, c := range calls {
		if c.slowSeek {
			n++
		}
	}
	return n
}

func TestGenerateSprite_AllFastSeek(t *testing.T) {
	f := &fakeScreenshots{}
	g := newTestGenerator(f, time.Second)

	if _, err := g.generateSprite(context.Background(), "video.mp4", testDuration); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(f.calls) != columns*rows {
		t.Errorf("got %d calls, want %d", len(f.calls), columns*rows)
	}
	if n := countSlow(f.calls); n != 0 {
		t.Errorf("got %d accurate seeks, want 0", n)
	}
}

func TestGenerateSprite_FallbackOnlyForFailedScreenshot(t *testing.T) {
	failAt := position(18)
	f := &fakeScreenshots{
		fail: func(c call) bool { return !c.slowSeek && c.t == failAt },
	}
	g := newTestGenerator(f, time.Second)

	if _, err := g.generateSprite(context.Background(), "video.mp4", testDuration); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(f.calls) != columns*rows+1 {
		t.Fatalf("got %d calls, want %d", len(f.calls), columns*rows+1)
	}
	if n := countSlow(f.calls); n != 1 {
		t.Errorf("got %d accurate seeks, want 1", n)
	}
	retry := f.calls[19]
	if !retry.slowSeek || retry.t != failAt {
		t.Errorf("call after failure = %+v, want accurate seek at %.3f", retry, failAt)
	}
	for _, c := range f.calls[20:] {
		if c.slowSeek {
			t.Errorf("screenshot at %.3f used accurate seek, want fast seek after successful retry", c.t)
		}
	}
}

func TestGenerateSprite_FailsWhenAccurateSeekFails(t *testing.T) {
	failAt := position(3)
	f := &fakeScreenshots{
		fail: func(c call) bool { return c.t == failAt },
	}
	g := newTestGenerator(f, time.Second)

	_, err := g.generateSprite(context.Background(), "video.mp4", testDuration)
	if err == nil {
		t.Fatal("expected error")
	}
	if len(f.calls) != 5 {
		t.Errorf("got %d calls, want 5 (stop after failed retry)", len(f.calls))
	}
}

func TestGenerateSprite_FastSeekTimeoutFallsBackToAccurateSeek(t *testing.T) {
	hangAt := position(2)
	f := &fakeScreenshots{
		block: func(c call) bool { return !c.slowSeek && c.t == hangAt },
	}
	g := newTestGenerator(f, 20*time.Millisecond)

	if _, err := g.generateSprite(context.Background(), "video.mp4", testDuration); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := countSlow(f.calls); n != 1 {
		t.Errorf("got %d accurate seeks, want 1", n)
	}
}

func TestGenerateSprite_AccurateSeekTimeoutFails(t *testing.T) {
	hangAt := position(2)
	f := &fakeScreenshots{
		block: func(c call) bool { return c.t == hangAt },
	}
	g := newTestGenerator(f, 20*time.Millisecond)

	_, err := g.generateSprite(context.Background(), "video.mp4", testDuration)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("error %q does not mention the timeout", err)
	}
}

func TestGenerateSprite_CancelStopsImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	hangAt := position(1)
	f := &fakeScreenshots{
		block: func(c call) bool {
			if c.t == hangAt {
				cancel()
				return true
			}
			return false
		},
	}
	g := newTestGenerator(f, time.Hour)

	_, err := g.generateSprite(ctx, "video.mp4", testDuration)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got error %v, want context.Canceled", err)
	}
	if len(f.calls) != 2 {
		t.Errorf("got %d calls, want 2 (no retry after cancel)", len(f.calls))
	}
}

func TestScreenshotTimeout(t *testing.T) {
	tests := []struct {
		t        float64
		slowSeek bool
		want     time.Duration
	}{
		{t: 3375, slowSeek: false, want: 60 * time.Second},
		{t: 0, slowSeek: true, want: 60 * time.Second},
		{t: 2577, slowSeek: true, want: 60*time.Second + 1288500*time.Millisecond},
	}
	for _, tt := range tests {
		if got := screenshotTimeout(tt.t, tt.slowSeek); got != tt.want {
			t.Errorf("screenshotTimeout(%v, %v) = %v, want %v", tt.t, tt.slowSeek, got, tt.want)
		}
	}
}
