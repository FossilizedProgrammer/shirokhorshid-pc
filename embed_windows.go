//go:build windows

package main

import _ "embed"

//go:embed assets/bin/windows/psiphon-tunnel-core.exe
var embeddedCore []byte

//go:embed assets/bin/windows/zeptun.exe
var embeddedZeptun []byte

//go:embed assets/bin/windows/wintun.dll
var embeddedWintun []byte

const (
	embeddedCoreName   = "psiphon-tunnel-core.exe"
	embeddedZeptunName = "zeptun.exe"
)

// Extra files extracted next to the engines (wintun.dll for zeptun).
var embeddedExtra = map[string][]byte{"wintun.dll": embeddedWintun}
