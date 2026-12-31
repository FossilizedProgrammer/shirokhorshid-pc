package main

import "testing"

func TestChevronDirectionMirrorsRTL(t *testing.T) {
	if forwardChevronName("fa") != "chevron_left" || backChevronName("fa") != "chevron" {
		t.Fatal("Persian RTL: forward must point left, back right")
	}
	for _, lang := range []string{"en", "ru", "zh", "es"} {
		if forwardChevronName(lang) != "chevron" || backChevronName(lang) != "chevron_left" {
			t.Fatalf("%s LTR: forward must point right, back left", lang)
		}
	}
}
