package main

import (
	"os"
	"strings"
	"testing"

	"gioui.org/app"
	"gioui.org/io/event"
)

// v19 blank-window regression: app.FrameEvent and app.DestroyEvent
// both implement event.Event, so a generic `case event.Event` in the
// window loop swallows every event — nothing is drawn and close is
// never handled. The loop must dispatch Destroy/Frame explicitly and
// send platform events to default.
func TestWindowEventDispatchNotSwallowed(t *testing.T) {
	var _ event.Event = app.FrameEvent{}
	var _ event.Event = app.DestroyEvent{}

	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if strings.Contains(s, "case event.Event:") {
		t.Fatal("generic case event.Event in window loop swallows Frame/Destroy (v19 blank window)")
	}
	for _, want := range []string{"case app.DestroyEvent:", "case app.FrameEvent:", "default:", "handlePlatformEvent(e)"} {
		if !strings.Contains(s, want) {
			t.Fatalf("gui.go missing %q", want)
		}
	}
	frame := strings.Index(s, "case app.FrameEvent:")
	if frame < 0 || !strings.Contains(s[frame:], "default:") {
		t.Fatal("window loop must have default after FrameEvent case")
	}
}
