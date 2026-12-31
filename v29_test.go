package main

import "testing"

func TestLostChimeDistinct(t *testing.T) {
	if string(chimeWAVKind("lost")) == string(chimeWAVKind("connected")) || string(chimeWAVKind("lost")) == string(chimeWAVKind("disconnected")) {
		t.Fatal("lost chime not distinct")
	}
	if len(chimeWAVKind("lost")) <= len(chimeWAVKind("connected")) {
		t.Fatal("lost chime should be longer")
	}
}
func TestUnexpectedLossSoundFlag(t *testing.T) {
	e := NewEngine(func(string) {}, func(EngineState) {}, func(error) {})
	e.notifySnd = true
	e.verified = true
	e.tunnelCount = 1
	e.setTunnelCount(0)
	if !e.lostSndPlayed {
		t.Fatal("lost sound not triggered")
	}
	e2 := NewEngine(func(string) {}, func(EngineState) {}, func(error) {})
	e2.notifySnd = true
	e2.verified = true
	e2.tunnelCount = 1
	e2.userStop = true
	e2.setTunnelCount(0)
	if e2.lostSndPlayed {
		t.Fatal("lost sound on user stop")
	}
}
