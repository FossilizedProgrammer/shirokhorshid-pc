//go:build linux

package main

/*
#cgo LDFLAGS: -lX11-xcb -lX11
#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <stdlib.h>

// setNetWMIcon sets _NET_WM_ICON (array of CARDINAL: width, height,
// then ARGB pixels per size) — the property MATE/XFCE/KDE taskbars
// read for the window icon. Gio never sets it, so X11 taskbars fell
// back to a generic placeholder even with a matching .desktop file.
static void setNetWMIcon(void *display, unsigned long window,
                         unsigned long *data, long count) {
	Display *dpy = (Display *)display;
	Atom prop = XInternAtom(dpy, "_NET_WM_ICON", False);
	Atom cardinal = XInternAtom(dpy, "CARDINAL", False);
	XChangeProperty(dpy, (Window)window, prop, cardinal, 32,
	                PropModeReplace, (unsigned char *)data, count);
	XFlush(dpy);
}
*/
import "C"

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"unsafe"

	"gioui.org/app"
	"golang.org/x/image/draw"
)

//go:embed assets/img/app_icon.png
var appIcon512 []byte

// netWMIconData builds the _NET_WM_ICON payload: for each size,
// width, height, then width*height ARGB cardinals.
func netWMIconData(sizes []int) []uint64 {
	src, err := png.Decode(bytes.NewReader(appIcon512))
	if err != nil {
		return nil
	}
	var data []uint64
	for _, size := range sizes {
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		data = append(data, uint64(size), uint64(size))
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				r, g, b, a := dst.At(x, y).RGBA()
				data = append(data, uint64(a>>8)<<24|uint64(r>>8)<<16|uint64(g>>8)<<8|uint64(b>>8))
			}
		}
	}
	return data
}

// setWindowIconX11 is called on app.X11ViewEvent (valid display+window).
func setWindowIconX11(display unsafe.Pointer, window uintptr) {
	if display == nil || window == 0 {
		return
	}
	data := netWMIconData([]int{16, 24, 32, 48, 64, 128, 256})
	if len(data) == 0 {
		return
	}
	// XChangeProperty format=32 expects long-sized elements.
	longs := make([]C.ulong, len(data))
	for i, v := range data {
		longs[i] = C.ulong(v)
	}
	C.setNetWMIcon(display, C.ulong(window), &longs[0], C.long(len(longs)))
}

// handlePlatformEvent sets the X11 taskbar icon when Gio hands us
// the native window (MATE panel reads _NET_WM_ICON, not the
// .desktop file, for running windows).
func handlePlatformEvent(e any) {
	if ev, ok := e.(app.X11ViewEvent); ok && ev.Valid() {
		setWindowIconX11(ev.Display, ev.Window)
	}
}
