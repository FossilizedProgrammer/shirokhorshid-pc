//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	winmm        = syscall.NewLazyDLL("winmm.dll")
	procPlaySndW = winmm.NewProc("PlaySoundW")
)

const (
	sndFilename  = 0x00020000
	sndAsync     = 0x00000001
	sndNoDefault = 0x00000002
)

// platformPlaySound plays the WAV via winmm PlaySound (async).
func platformPlaySound(path string) error {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, callErr := procPlaySndW.Call(
		uintptr(unsafe.Pointer(p)), 0,
		uintptr(sndFilename|sndAsync|sndNoDefault))
	if r == 0 {
		return fmt.Errorf("PlaySound failed: %v", callErr)
	}
	return nil
}
