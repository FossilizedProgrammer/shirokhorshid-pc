package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v25", "v24", true}, {"v24", "v24", false}, {"v23", "v24", false},
		{"25", "v24", true}, {"v1.2.3", "v1.2.2", true}, {"v1.10", "v1.9", true},
		{"v26-beta", "v25", true}, {"", "v25", false}, {"abc", "v25", false},
	}
	for _, c := range cases {
		if got := versionNewer(c.latest, c.current); got != c.want {
			t.Errorf("versionNewer(%q,%q)=%v want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestCheckForUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v26","name":"v26","html_url":"https://example.test/r/v26"}`))
	}))
	defer srv.Close()
	rel, found, err := checkForUpdate(context.Background(), srv.Client(), srv.URL, "v25")
	if err != nil || !found || rel.TagName != "v26" || rel.HTMLURL == "" {
		t.Fatalf("newer: %+v found=%v err=%v", rel, found, err)
	}
	_, found, err = checkForUpdate(context.Background(), srv.Client(), srv.URL, "v26")
	if err != nil || found {
		t.Fatalf("same: found=%v err=%v", found, err)
	}
}

func TestCheckForUpdateNoReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	_, found, err := checkForUpdate(context.Background(), srv.Client(), srv.URL, "v25")
	if err != nil || found {
		t.Fatalf("404: found=%v err=%v", found, err)
	}
}
