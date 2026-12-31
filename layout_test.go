package main

import (
	"os"
	"strings"
	"testing"
)

// Home must fit toolbar+state+emblem+card+nav at every supported window
// size, with the emblem fully inside its flexible stage (v7 screenshot:
// card/button/nav invisible, emblem cut in half).
func TestHomeLayoutFitsWindowSizes(t *testing.T) {
	for _, win := range []struct{ w, h int }{
		{400, 800}, {360, 640}, {500, 900}, {800, 600}, {320, 560},
	} {
		stage := win.h - homeChromeDp
		if stage <= 0 {
			t.Errorf("%dx%d: rigid chrome %ddp leaves no emblem stage", win.w, win.h, homeChromeDp)
			continue
		}
		ew, eh := emblemFit(184, win.w, stage, 600, 536)
		if ew <= 0 || eh <= 0 || ew > win.w || eh > stage {
			t.Errorf("%dx%d: emblem %dx%d does not fit stage %dx%d", win.w, win.h, ew, eh, win.w, stage)
		}
		if win.h >= 640 && ew != 184 {
			t.Errorf("%dx%d: emblem shrunk to %d, want full 184dp", win.w, win.h, ew)
		}
	}
}

// Regression guard for the v7 root cause: the wash clip must be popped
// immediately, never deferred to the end of layout() where it clips
// everything below 320dp.
func TestWashClipNotDeferred(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "defer clip.") {
		t.Error("deferred clip in gui.go: wash clip would cover whole layout")
	}
}
