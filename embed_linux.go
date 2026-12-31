//go:build linux

package main

import _ "embed"

// Embedded engines make the app a single standalone binary: they are
// extracted to the config cache dir on first use (see extract.go).
//
//go:embed assets/bin/linux/psiphon-tunnel-core
var embeddedCore []byte

//go:embed assets/bin/linux/zeptun
var embeddedZeptun []byte

const (
	embeddedCoreName   = "psiphon-tunnel-core"
	embeddedZeptunName = "zeptun"
)

var embeddedExtra = map[string][]byte{}
