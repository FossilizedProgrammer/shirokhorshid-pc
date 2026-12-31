//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// soundPlayers in preference order: PipeWire, PulseAudio, ALSA, ffmpeg,
// mpv, SoX. KDE/Plasma ships PipeWire (pw-play) on current distros.
var soundPlayers = []struct {
	name string
	args func(path string) []string
}{
	{"pw-play", func(p string) []string { return []string{p} }},
	{"paplay", func(p string) []string { return []string{p} }},
	{"aplay", func(p string) []string { return []string{"-q", p} }},
	{"ffplay", func(p string) []string { return []string{"-nodisp", "-autoexit", "-loglevel", "quiet", p} }},
	{"mpv", func(p string) []string { return []string{"--no-video", "--really-quiet", p} }},
	{"play", func(p string) []string { return []string{"-q", p} }},
}

func platformPlaySound(path string) error {
	if override := os.Getenv("SHIR_SOUND_PLAYER"); override != "" {
		return runSoundPlayer(override, []string{path})
	}
	var tried []string
	for _, p := range soundPlayers {
		bin, err := exec.LookPath(p.name)
		if err != nil {
			continue
		}
		tried = append(tried, p.name)
		if err := runSoundPlayer(bin, p.args(path)); err == nil {
			return nil
		}
	}
	if len(tried) == 0 {
		return fmt.Errorf("no audio player found (tried pw-play, paplay, aplay, ffplay, mpv, play); install pipewire/pulseaudio/alsa-utils")
	}
	return fmt.Errorf("audio players failed: %s", strings.Join(tried, ", "))
}

func runSoundPlayer(bin string, args []string) error {
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v: %s", bin, err, strings.TrimSpace(string(out)))
	}
	return nil
}
