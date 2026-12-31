package main

// Connection sound. The NotifySound option existed since v3 but nothing
// ever played a sound (Gio has no audio), so John heard nothing. Now a
// short chime WAV is generated and played through the platform player:
// Linux pw-play/paplay/aplay/ffplay/mpv, Windows winmm PlaySound.

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
)

// chimeWAV renders a two-note chime (rising = connected, falling =
// disconnected) as 16-bit mono WAV at 22050 Hz.
func chimeWAV(connected bool) []byte {
	return chimeWAVKind(map[bool]string{true: "connected", false: "disconnected"}[connected])
}
func chimeWAVKind(kind string) []byte {
	const rate = 22050
	notes := []float64{880, 1318.5} // A5 -> E6 rising = connected
	noteDur := 0.16
	switch kind {
	case "disconnected":
		notes = []float64{880, 587.3} // A5 -> D5 falling = user disconnect
	case "lost":
		// Unexpected loss: three low descending notes, longer,
		// unmistakably different from connect/user-disconnect.
		notes = []float64{587.3, 440, 293.7}
		noteDur = 0.22
	}
	total := int(rate * noteDur * float64(len(notes)))
	data := make([]byte, 0, 44+total*2)
	put := func(v any) {
		var b [8]byte
		switch x := v.(type) {
		case uint32:
			binary.LittleEndian.PutUint32(b[:4], x)
			data = append(data, b[:4]...)
		case uint16:
			binary.LittleEndian.PutUint16(b[:2], x)
			data = append(data, b[:2]...)
		}
	}
	data = append(data, "RIFF"...)
	put(uint32(36 + total*2))
	data = append(data, "WAVEfmt "...)
	put(uint32(16))
	put(uint16(1)) // PCM
	put(uint16(1)) // mono
	put(uint32(rate))
	put(uint32(rate * 2))
	put(uint16(2))
	put(uint16(16))
	data = append(data, "data"...)
	put(uint32(total * 2))
	for i := 0; i < total; i++ {
		note := int(float64(i) / (rate * noteDur))
		if note >= len(notes) {
			note = len(notes) - 1
		}
		t := float64(i) / rate
		// Envelope: quick attack, smooth decay per note.
		phase := math.Mod(t, noteDur) / noteDur
		env := math.Min(1, phase*12) * (1 - phase*0.75)
		v := math.Sin(2*math.Pi*notes[note]*t) * env * 0.55
		s := int16(v * 32767)
		data = append(data, byte(s), byte(s>>8))
	}
	return data
}

func chimePath(connected bool) (string, error) {
	return chimePathKind(map[bool]string{true: "connected", false: "disconnected"}[connected])
}
func chimePathKind(kind string) (string, error) {
	name := "chime-" + kind + ".wav"
	dir := configDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	wav := chimeWAVKind(kind)
	if st, err := os.Stat(path); err != nil || st.Size() != int64(len(wav)) {
		if err := os.WriteFile(path, wav, 0o600); err != nil {
			return "", err
		}
	}
	return path, nil
}

// playChime plays the connect/disconnect chime; failures are logged,
// never fatal.
func playChime(connected bool, logf func(string, ...any)) {
	playChimeKind(map[bool]string{true: "connected", false: "disconnected"}[connected], logf)
}

// playLostChime: distinct sound for unexpected connection loss.
func playLostChime(logf func(string, ...any)) { playChimeKind("lost", logf) }
func playChimeKind(kind string, logf func(string, ...any)) {
	path, err := chimePathKind(kind)
	if err != nil {
		logf("sound: %v", err)
		return
	}
	if err := platformPlaySound(path); err != nil {
		logf("sound: %v", err)
		return
	}
	logf("sound: %s chime played", kind)
}
