package main

// v3 GUI: screen-by-screen match of the Android app
// (shirokhorshid-android, GPL-3.0): toolbar, Home (state, lion-and-sun
// emblem, server card, gold connect button), Statistics, Options
// (Servers / VPN / Proxy / More Options hierarchy), Logs, bottom nav.
// Colors/dimens/strings/icons/emblem taken from the Android repo.

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// home_colors.xml
var (
	colBG      = color.NRGBA{R: 0x11, G: 0x12, B: 0x14, A: 0xff}
	colS1      = color.NRGBA{R: 0x1b, G: 0x1d, B: 0x20, A: 0xff}
	colS2      = color.NRGBA{R: 0x25, G: 0x28, B: 0x2c, A: 0xff}
	colLine    = color.NRGBA{R: 0x2c, G: 0x2f, B: 0x34, A: 0xff}
	colFG      = color.NRGBA{R: 0xec, G: 0xeb, B: 0xe7, A: 0xff}
	colText2   = color.NRGBA{R: 0x9d, G: 0x9b, B: 0x96, A: 0xff}
	colText3   = color.NRGBA{R: 0x85, G: 0x83, B: 0x7e, A: 0xff}
	colGold    = color.NRGBA{R: 0xe3, G: 0xb2, B: 0x3c, A: 0xff}
	colGoldBg  = color.NRGBA{R: 0xe3, G: 0xb2, B: 0x3c, A: 0x29}
	colOnGold  = color.NRGBA{R: 0x2a, G: 0x1f, B: 0x05, A: 0xff}
	colGreen   = color.NRGBA{R: 0x6f, G: 0xd0, B: 0x8f, A: 0xff}
	colNavBg   = color.NRGBA{R: 0x16, G: 0x18, B: 0x1a, A: 0xff}
	colWashG   = color.NRGBA{R: 0x6f, G: 0xd0, B: 0x8f, A: 0x21}
	colWashAu  = color.NRGBA{R: 0xe3, G: 0xb2, B: 0x3c, A: 0x1a}
	colMuted   = colText2
	colDanger  = color.NRGBA{R: 0xe6, G: 0xc0, B: 0x7b, A: 0xff} // home_warn
	colCard    = colS1
	appVersion = "v33"
)

//go:embed assets/fonts/NotoSansArabic-Regular.ttf
var notoArabicRegular []byte

//go:embed assets/fonts/NotoSansArabic-Bold.ttf
var notoArabicBold []byte

// Noto Sans SC subset (OFL) covering the Chinese UI strings; the Go
// font already covers Cyrillic and Spanish. See assets/fonts/LICENSE.
//
//go:embed assets/fonts/NotoSansSC-Subset.otf
var notoSCSubset []byte

// Lion-and-sun emblem from the Android repo (GPL-3.0, drawable-xxxhdpi).
//
//go:embed assets/img/lion_and_sun.png
var emblemPNG []byte

var emblemImg image.Image

func init() {
	if img, _, err := image.Decode(bytes.NewReader(emblemPNG)); err == nil {
		emblemImg = img
	}
}

func makeTheme() *material.Theme {
	th := material.NewTheme()
	collection := gofont.Collection()
	for _, item := range []struct {
		data   []byte
		weight font.Weight
	}{{notoArabicRegular, font.Normal}, {notoArabicBold, font.Bold}} {
		if face, err := opentype.Parse(item.data); err == nil {
			collection = append(collection, font.FontFace{
				Font: font.Font{Typeface: "Noto Sans Arabic", Weight: item.weight},
				Face: face,
			})
		}
	}
	if face, err := opentype.Parse(notoSCSubset); err == nil {
		collection = append(collection, font.FontFace{
			Font: font.Font{Typeface: "Noto Sans SC", Weight: font.Normal},
			Face: face,
		})
	}
	th.Shaper = text.NewShaper(text.WithCollection(collection))
	th.Palette.Bg = colBG
	th.Palette.Fg = colFG
	th.Palette.ContrastBg = colGold
	th.Palette.ContrastFg = colOnGold
	return th
}

// ---- Android vector icons (pathData verbatim, 24dp viewport) ----
var iconPaths = map[string]string{
	"home_filled":  "M10 20v-6h4v6h5v-8h3L12 3 2 12h3v8z",
	"home":         "M12 5.69l5 4.5V18h-2v-6H9v6H7v-7.81l5-4.5M12 3L2 12h3v8h6v-6h2v6h6v-8h3L12 3z",
	"stats":        "M5 9.2h3V19H5V9.2zM10.6 5h2.8v14h-2.8V5zm5.6 8H19v6h-2.8v-6z",
	"options":      "M3 17v2h6v-2H3zM3 5v2h10V5H3zm10 16v-2h8v-2h-8v-2h-2v6h2zM7 9v2H3v2h4v2h2V9H7zm14 4v-2H11v2h10zm-6-4h2V7h4V5h-4V3h-2v6z",
	"logs":         "M19.5 3.5L18 2l-1.5 1.5L15 2l-1.5 1.5L12 2l-1.5 1.5L9 2 7.5 3.5 6 2v14H3v3c0 1.66 1.34 3 3 3h12c1.66 0 3-1.34 3-3V2l-1.5 1.5zM15 20H6c-0.55 0-1-0.45-1-1v-1h10v2zm4-1c0 0.55-0.45 1-1 1s-1-0.45-1-1v-3H8V5h11v14zM9 7h6v2H9zM16 7h2v2h-2zM9 10h6v2H9zM16 10h2v2h-2z",
	"lock":         "M18 8h-1V6c0-2.76-2.24-5-5-5S7 3.24 7 6v2H6c-1.1 0-2 0.9-2 2v10c0 1.1 0.9 2 2 2h12c1.1 0 2-0.9 2-2V10c0-1.1-0.9-2-2-2zM12 17c-1.1 0-2-0.9-2-2s0.9-2 2-2 2 0.9 2 2-0.9 2-2 2zM15.1 8H8.9V6c0-1.71 1.39-3.1 3.1-3.1 1.71 0 3.1 1.39 3.1 3.1v2z",
	"unlock":       "M12 17c1.1 0 2-0.9 2-2s-0.9-2-2-2-2 0.9-2 2 0.9 2 2 2zM18 8h-1V6c0-2.76-2.24-5-5-5S7 3.24 7 6h1.9c0-1.71 1.39-3.1 3.1-3.1 1.71 0 3.1 1.39 3.1 3.1v2H6c-1.1 0-2 0.9-2 2v10c0 1.1 0.9 2 2 2h12c1.1 0 2-0.9 2-2V10c0-1.1-0.9-2-2-2zM18 20H6V10h12v10z",
	"bolt":         "M11 21h-1l1-7H7.5c-0.58 0-0.57-0.32-0.38-0.66 0.19-0.34 0.05-0.08 0.07-0.12C8.48 10.94 10.42 7.54 13 3h1l-1 7h3.5c0.49 0 0.56 0.33 0.47 0.51l-0.07 0.15C12.96 17.55 11 21 11 21z",
	"chevron":      "M10 6L8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z",
	"chevron_left": "M14 6l1.41 1.41L10.83 12l4.58 4.59L14 18l-6-6z",
	"up":           "M4 12l1.41 1.41L11 7.83V20h2V7.83l5.58 5.59L20 12l-8-8-8 8z",
	"down":         "M20 12l-1.41-1.41L13 16.17V4h-2v12.17l-5.58-5.59L4 12l8 8 8-8z",
	"pin":          "M14 4v5c0 1.12.37 2.16 1 3H9c.65-.86 1-1.9 1-3V4h4m3-2H7c-.55 0-1 .45-1 1s.45 1 1 1h1v5c0 1.66-1.34 3-3 3v2h5.97v7l1 1 1-1v-7H19v-2c-1.66 0-3-1.34-3-3V4h1c.55 0 1-.45 1-1s-.45-1-1-1z",
	"avoid":        "M15 3H6c-.83 0-1.54.5-1.84 1.22l-3.02 7.05c-.09.23-.14.47-.14.73v2c0 1.1.9 2 2 2h6.31l-.95 4.57-.03.32c0 .41.17.79.44 1.06L9.83 23l6.59-6.59c.36-.36.58-.86.58-1.41V5c0-1.1-.9-2-2-2zm0 12-4.34 4.34L12 14H3v-2l3-7h9v10zm4-12h4v12h-4z",
}

// drawIcon renders an Android vector path scaled to size px, tinted.
func drawIcon(gtx layout.Context, name string, size int, tint color.NRGBA) layout.Dimensions {
	d := iconPaths[name]
	scale := float32(size) / 24
	var p clip.Path
	p.Begin(gtx.Ops)
	var cur, start, lastCtrl f32.Point
	var lastCmd byte
	num := func(s string) float32 { v, _ := strconv.ParseFloat(s, 32); return float32(v) }
	// tokenize
	var toks []string
	i := 0
	for i < len(d) {
		c := d[i]
		if c == ' ' || c == ',' {
			i++
			continue
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			toks = append(toks, string(c))
			i++
			continue
		}
		j := i
		if d[j] == '-' || d[j] == '+' {
			j++
		}
		for j < len(d) && ((d[j] >= '0' && d[j] <= '9') || d[j] == '.') {
			j++
		}
		toks = append(toks, d[i:j])
		i = j
	}
	idx := 0
	next := func() float32 { v := num(toks[idx]); idx++; return v }
	pt := func(rel bool) f32.Point {
		x, y := next(), next()
		if rel {
			return f32.Pt(cur.X+x, cur.Y+y)
		}
		return f32.Pt(x, y)
	}
	cmd := byte(0)
	for idx < len(toks) {
		if len(toks[idx]) == 1 && ((toks[idx][0] >= 'A' && toks[idx][0] <= 'Z') || (toks[idx][0] >= 'a' && toks[idx][0] <= 'z')) {
			cmd = toks[idx][0]
			idx++
			if cmd == 'Z' || cmd == 'z' {
				p.Close()
				cur = start
				continue
			}
		}
		rel := cmd >= 'a' && cmd <= 'z'
		switch cmd {
		case 'M', 'm':
			cur = pt(rel)
			start = cur
			p.MoveTo(f32.Pt(cur.X*scale, cur.Y*scale))
			if cmd == 'M' {
				cmd = 'L'
			} else {
				cmd = 'l'
			}
		case 'L', 'l':
			cur = pt(rel)
			p.LineTo(f32.Pt(cur.X*scale, cur.Y*scale))
		case 'H', 'h':
			x := next()
			if rel {
				cur.X += x
			} else {
				cur.X = x
			}
			p.LineTo(f32.Pt(cur.X*scale, cur.Y*scale))
		case 'V', 'v':
			y := next()
			if rel {
				cur.Y += y
			} else {
				cur.Y = y
			}
			p.LineTo(f32.Pt(cur.X*scale, cur.Y*scale))
		case 'S', 's':
			c1 := cur
			if lastCmd == 'C' || lastCmd == 'c' || lastCmd == 'S' || lastCmd == 's' {
				c1 = f32.Pt(2*cur.X-lastCtrl.X, 2*cur.Y-lastCtrl.Y)
			}
			c2, e := pt(rel), pt(rel)
			p.CubeTo(f32.Pt(c1.X*scale, c1.Y*scale), f32.Pt(c2.X*scale, c2.Y*scale), f32.Pt(e.X*scale, e.Y*scale))
			lastCtrl, cur = c2, e
		case 'C', 'c':
			c1, c2, e := pt(rel), pt(rel), pt(rel)
			lastCtrl = c2
			p.CubeTo(f32.Pt(c1.X*scale, c1.Y*scale), f32.Pt(c2.X*scale, c2.Y*scale), f32.Pt(e.X*scale, e.Y*scale))
			cur = e
		case 'Q', 'q':
			c1, e := pt(rel), pt(rel)
			p.QuadTo(f32.Pt(c1.X*scale, c1.Y*scale), f32.Pt(e.X*scale, e.Y*scale))
			cur = e
		default:
			idx = len(toks)
		}
		lastCmd = cmd
	}
	paint.FillShape(gtx.Ops, tint, clip.Outline{Path: p.End()}.Op())
	return layout.Dimensions{Size: image.Pt(size, size)}
}

// Directional chevrons mirror with layout direction (v30/v9, John):
// forward (into a subpage) points right in LTR languages and left in
// Persian RTL; back points the opposite way.
func forwardChevronName(lang string) string {
	if lang == "fa" {
		return "chevron_left"
	}
	return "chevron"
}
func backChevronName(lang string) string {
	if lang == "fa" {
		return "chevron"
	}
	return "chevron_left"
}
func (u *UI) drawForwardChevron(gtx layout.Context, size int, tint color.NRGBA) layout.Dimensions {
	return drawIcon(gtx, forwardChevronName(u.lang), size, tint)
}
func (u *UI) drawBackChevron(gtx layout.Context, size int, tint color.NRGBA) layout.Dimensions {
	return drawIcon(gtx, backChevronName(u.lang), size, tint)
}

func rrect(gtx layout.Context, size image.Point, radius int, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.RRect{Rect: image.Rectangle{Max: size}, SE: radius, SW: radius, NE: radius, NW: radius}.Op(gtx.Ops))
}

type fieldDef struct {
	key      string
	editor   widget.Editor
	password bool
	get      func(Settings) string
	set      func(*Settings, string)
}
type checkDef struct {
	key   string
	value widget.Bool
	get   func(Settings) bool
	set   func(*Settings, bool)
}

type UI struct {
	win        *app.Window
	th         *material.Theme
	engine     *Engine
	mu         sync.Mutex
	lang       string
	langChosen bool
	tab        int // 0 home 1 stats 2 options 3 logs (Android bottom nav order)
	page       string
	logs       []string
	status     EngineState
	notice     string
	fields     []*fieldDef
	checks     []*checkDef

	connectBtn, allServersBtn, changeBtn, clearBtn, copyBtn, saveLogBtn, backBtn, pinBtn, tryOtherBtn widget.Clickable
	saveLogMsg                                                                                        string
	navBtns                                                                                           [4]widget.Clickable
	rowBtns                                                                                           map[string]*widget.Clickable
	list, logList                                                                                     layout.List
	logSels                                                                                           []*widget.Selectable
	copyFlash                                                                                         bool

	// dialog state
	dlgKind       string // "", "edit", "list", "region", "about"
	dlgTitle      string
	dlgField      *fieldDef
	dlgEditor     widget.Editor
	dlgOpts       []dlgOpt
	dlgBtns       []widget.Clickable
	dlgOK         widget.Clickable
	dlgCancel     widget.Clickable
	statsRange    int // 0 = 5min 1 = 24h
	protoExpanded bool
	protoReturn   string
	protoToast    string
	updateMsg     string
	updateURL     string
	rangeBtns     [2]widget.Clickable
	beastSlider   widget.Float
	beastDragging bool
}
type dlgOpt struct {
	label string
	apply func()
}

func strField(key string, get func(Settings) string, set func(*Settings, string)) *fieldDef {
	return &fieldDef{key: key, get: get, set: set, editor: widget.Editor{SingleLine: true}}
}
func intField(key string, get func(Settings) int, set func(*Settings, int)) *fieldDef {
	return strField(key, func(s Settings) string { return strconv.Itoa(get(s)) },
		func(s *Settings, v string) { n, _ := strconv.Atoi(strings.TrimSpace(v)); set(s, n) })
}
func boolCheck(key string, get func(Settings) bool, set func(*Settings, bool)) *checkDef {
	return &checkDef{key: key, get: get, set: set}
}

func newUI() *UI {
	s := loadSettings()
	u := &UI{th: makeTheme(), lang: s.Language, langChosen: s.LanguageChosen, rowBtns: map[string]*widget.Clickable{},
		list: layout.List{Axis: layout.Vertical}, logList: layout.List{Axis: layout.Vertical}}
	switch u.lang {
	case "en", "fa", "ru", "zh", "es":
	default:
		u.lang = "en"
	}
	switch os.Getenv("SOK_SCREEN") {
	case "stats":
		u.tab = 1
	case "options":
		u.tab = 2
	case "more":
		u.tab, u.page = 2, "more"
	case "servers":
		u.tab, u.page = 2, "servers"
	case "protocol":
		u.tab, u.page = 2, "protocol"
	case "logs":
		u.tab = 3
	}
	u.fields = []*fieldDef{
		strField("host", func(s Settings) string { return s.Host }, func(s *Settings, v string) { s.Host = v }),
		intField("port", func(s Settings) int { return s.Port }, func(s *Settings, v int) { s.Port = v }),
		strField("user", func(s Settings) string { return s.Username }, func(s *Settings, v string) { s.Username = v }),
		strField("password", func(s Settings) string { return s.Password }, func(s *Settings, v string) { s.Password = v }),
		intField("mtu", func(s Settings) int { return s.MTU }, func(s *Settings, v int) { s.MTU = v }),
		strField("region", func(s Settings) string { return s.Region }, func(s *Settings, v string) { s.Region = v }),
		strField("custom_protocols", func(s Settings) string { return s.CustomProtocols }, func(s *Settings, v string) { s.CustomProtocols = v }),
		intField("beast_workers", func(s Settings) int { return s.BeastWorkers }, func(s *Settings, v int) { s.BeastWorkers = v }),
		strField("compartment", func(s Settings) string { return s.CompartmentID }, func(s *Settings, v string) { s.CompartmentID = v }),
		intField("conduit_timeout", func(s Settings) int { return s.ConduitTimeoutSeconds }, func(s *Settings, v int) { s.ConduitTimeoutSeconds = v }),
		strField("geoip", func(s Settings) string { return s.GeoIPPath }, func(s *Settings, v string) { s.GeoIPPath = v }),
		strField("cdn_ips", func(s Settings) string { return s.CDNCustomIPs }, func(s *Settings, v string) { s.CDNCustomIPs = v }),
		strField("cdn_sni", func(s Settings) string { return s.CDNCustomSNI }, func(s *Settings, v string) { s.CDNCustomSNI = v }),
		intField("share_socks", func(s Settings) int { return s.ShareSocksPort }, func(s *Settings, v int) { s.ShareSocksPort = v }),
		intField("share_http", func(s Settings) int { return s.ShareHTTPPort }, func(s *Settings, v int) { s.ShareHTTPPort = v }),
		strField("share_user", func(s Settings) string { return s.ShareUsername }, func(s *Settings, v string) { s.ShareUsername = v }),
		strField("share_pass", func(s Settings) string { return s.SharePassword }, func(s *Settings, v string) { s.SharePassword = v }),
		strField("preferred", func(s Settings) string { return s.PreferredHashes }, func(s *Settings, v string) { s.PreferredHashes = v }),
		strField("avoided", func(s Settings) string { return s.AvoidedHashes }, func(s *Settings, v string) { s.AvoidedHashes = v }),
		strField("salt", func(s Settings) string { return s.PreferenceSalt }, func(s *Settings, v string) { s.PreferenceSalt = v }),
		strField("upstream", func(s Settings) string { return s.UpstreamProxyURL }, func(s *Settings, v string) { s.UpstreamProxyURL = v }),
		strField("sponsor", func(s Settings) string { return s.SponsorID }, func(s *Settings, v string) { s.SponsorID = v }),
		strField("channel", func(s Settings) string { return s.PropagationChannelID }, func(s *Settings, v string) { s.PropagationChannelID = v }),
		strField("remote_urls", func(s Settings) string { return s.RemoteServerListURLs }, func(s *Settings, v string) { s.RemoteServerListURLs = v }),
		strField("osl_urls", func(s Settings) string { return s.ObfuscatedServerListURLs }, func(s *Settings, v string) { s.ObfuscatedServerListURLs = v }),
		strField("remote_key", func(s Settings) string { return s.RemoteSigPublicKey }, func(s *Settings, v string) { s.RemoteSigPublicKey = v }),
		strField("entry_key", func(s Settings) string { return s.ServerEntrySigPublicKey }, func(s *Settings, v string) { s.ServerEntrySigPublicKey = v }),
		strField("exchange_key", func(s Settings) string { return s.ExchangeObfuscationKey }, func(s *Settings, v string) { s.ExchangeObfuscationKey = v }),
		strField("server_list_file", func(s Settings) string { return s.EmbeddedServerListFile }, func(s *Settings, v string) { s.EmbeddedServerListFile = v }),
		intField("local_socks", func(s Settings) int { return s.LocalSocksPort }, func(s *Settings, v int) { s.LocalSocksPort = v }),
		intField("local_http", func(s Settings) int { return s.LocalHTTPPort }, func(s *Settings, v int) { s.LocalHTTPPort = v }),
		strField("core_path", func(s Settings) string { return s.CorePath }, func(s *Settings, v string) { s.CorePath = v }),
		strField("zeptun_path", func(s Settings) string { return s.ZeptunPath }, func(s *Settings, v string) { s.ZeptunPath = v }),
		strField("verify_targets", func(s Settings) string { return s.VerifyTargets }, func(s *Settings, v string) { s.VerifyTargets = v }),
	}
	for _, f := range u.fields {
		f.editor.SetText(f.get(s))
		if f.key == "password" || f.key == "share_pass" {
			f.password = true
			f.editor.Mask = '•'
		}
	}
	u.checks = []*checkDef{
		boolCheck("remember", func(s Settings) bool { return s.Remember }, func(s *Settings, v bool) { s.Remember = v }),
		boolCheck("use_upstream", func(s Settings) bool { return s.UseUpstreamProxy }, func(s *Settings, v bool) { s.UseUpstreamProxy = v; s.UpstreamChosen = true }),
		boolCheck("dns", func(s Settings) bool { return s.DNSHijack }, func(s *Settings, v bool) { s.DNSHijack = v }),
		boolCheck("strict", func(s Settings) bool { return s.StrictRoute }, func(s *Settings, v bool) { s.StrictRoute = v }),
		boolCheck("lan", func(s Settings) bool { return s.ExcludeLAN }, func(s *Settings, v bool) { s.ExcludeLAN = v }),
		boolCheck("tray", func(s Settings) bool { return s.MinimizeTray }, func(s *Settings, v bool) { s.MinimizeTray = v }),
		boolCheck("beast", func(s Settings) bool { return s.BeastMode }, func(s *Settings, v bool) { s.BeastMode = v }),
		boolCheck("disable_timeouts", func(s Settings) bool { return s.DisableTimeouts }, func(s *Settings, v bool) { s.DisableTimeouts = v }),
		boolCheck("reject_censored", func(s Settings) bool { return s.RejectCensored }, func(s *Settings, v bool) { s.RejectCensored = v }),
		boolCheck("share_lan", func(s Settings) bool { return s.ShareLAN }, func(s *Settings, v bool) { s.ShareLAN = v }),
		boolCheck("pin_avoid", func(s Settings) bool { return s.ServerPinAvoid }, func(s *Settings, v bool) { s.ServerPinAvoid = v; s.PinAvoidChosen = true }),
		boolCheck("notify_sound", func(s Settings) bool { return s.NotifySound }, func(s *Settings, v bool) { s.NotifySound = v }),
		boolCheck("malaware", func(s Settings) bool { return s.MalAware }, func(s *Settings, v bool) { s.MalAware = v }),
		boolCheck("nfc", func(s Settings) bool { return s.NFCBump }, func(s *Settings, v bool) { s.NFCBump = v }),
		boolCheck("disable_verify", func(s Settings) bool { return s.DisableVerify }, func(s *Settings, v bool) { s.DisableVerify = v }),
	}
	for _, c := range u.checks {
		c.value.Value = c.get(s)
	}
	if cycleState["mode"] == "" {
		cycleState["mode"] = s.Mode
	}
	if cycleState["tunnel"] == "" {
		cycleState["tunnel"] = s.TunnelMode
		if cycleState["tunnel"] != "proxy" {
			cycleState["tunnel"] = "vpn"
		}
	}
	if cycleState["protocol"] == "" {
		cycleState["protocol"] = s.Protocol
	}
	if cycleState["conduit"] == "" {
		cycleState["conduit"] = s.ConduitMode
	}
	if cycleState["udp"] == "" {
		cycleState["udp"] = s.UDPMode
	}
	u.engine = NewEngine(u.addLog, func(st EngineState) {
		u.mu.Lock()
		u.status = st
		u.mu.Unlock()
		if u.win != nil {
			u.win.Invalidate()
		}
	}, func(err error) {
		// Connect failure: show it on Home (like Android) and stay open.
		msg := err.Error()
		if ue, ok := err.(*userError); ok {
			msg = tr(u.lang, ue.key)
		}
		u.mu.Lock()
		u.notice = msg
		u.mu.Unlock()
		if u.win != nil {
			u.win.Invalidate()
		}
	})
	u.engine.onServer = func() {
		if u.win != nil {
			u.win.Invalidate()
		}
	}
	u.engine.onNotice = func(key string) {
		u.mu.Lock()
		if key == "" {
			u.notice = ""
		} else {
			u.notice = tr(u.lang, key)
		}
		u.mu.Unlock()
		if u.win != nil {
			u.win.Invalidate()
		}
	}
	return u
}

var cycleState = map[string]string{}

func (u *UI) field(key string) *fieldDef {
	for _, f := range u.fields {
		if f.key == key {
			return f
		}
	}
	return nil
}
func (u *UI) check(key string) *checkDef {
	for _, c := range u.checks {
		if c.key == key {
			return c
		}
	}
	return nil
}
func (u *UI) rowBtn(id string) *widget.Clickable {
	if u.rowBtns[id] == nil {
		u.rowBtns[id] = &widget.Clickable{}
	}
	return u.rowBtns[id]
}

// logsText is the full log as copied to the clipboard / shown in file.
func logsText(logs []string) string { return strings.Join(logs, "\n") }

func (u *UI) addLog(line string) {
	fileLogf("%s", line)
	u.copyFlash = false
	u.mu.Lock()
	u.logs = append(u.logs, time.Now().Format("15:04:05")+" "+line)
	if len(u.logs) > 800 {
		u.logs = u.logs[len(u.logs)-800:]
	}
	u.mu.Unlock()
	if u.win != nil {
		u.win.Invalidate()
	}
}

func (u *UI) collect() Settings {
	s := loadSettings()
	for _, f := range u.fields {
		f.set(&s, f.editor.Text())
	}
	for _, c := range u.checks {
		c.set(&s, c.value.Value)
	}
	s.Language = u.lang
	s.LanguageChosen = u.langChosen
	if v := cycleState["mode"]; v != "" {
		s.Mode = v
	}
	if v := cycleState["tunnel"]; v != "" {
		s.TunnelMode = v
	}
	if v := cycleState["protocol"]; v != "" {
		s.Protocol = v
	}
	if v := cycleState["conduit"]; v != "" {
		s.ConduitMode = v
	}
	if v := cycleState["udp"]; v != "" {
		s.UDPMode = v
	}
	return s
}
func (u *UI) persist() { _ = saveSettings(u.collect()) }

// setTunnelMode persists VPN vs proxy-only; while connected it applies
// on the next connect (notice shown), never tearing down a live tunnel.
func (u *UI) setTunnelMode(m string) {
	cycleState["tunnel"] = m
	u.persist()
	if u.engine.State() != StateOff {
		u.notice = tr(u.lang, "tunnel_next_connect")
	}
}

// toggleConnect must never exit the app: v3 relaunched itself via pkexec
// and exited, so any pkexec failure made the window vanish on Connect.
// Now the GUI stays unprivileged; only zeptun is elevated (see engine.go)
// and failures are shown as a notice with the button re-enabled.
func (u *UI) toggleConnect() {
	defer func() {
		if r := recover(); r != nil {
			u.notice = tr(u.lang, "err_internal")
			u.addLog(fmt.Sprintf("connect panic recovered: %v", r))
		}
	}()
	if u.engine.State() != StateOff {
		u.mu.Lock()
		u.notice = "" // clear banner immediately on cancel/disconnect
		u.mu.Unlock()
		u.engine.Stop()
		return
	}
	s := u.collect()
	_ = saveSettings(s)
	if errs := s.validate(); len(errs) > 0 {
		u.notice = tr(u.lang, "err_invalid") + strings.Join(errs, ", ")
		return
	}
	u.notice = ""
	if err := u.engine.Start(s); err != nil {
		msg := err.Error()
		if ue, ok := err.(*userError); ok {
			msg = tr(u.lang, ue.key)
		}
		u.notice = msg
		u.addLog(err.Error())
	}
}

func (u *UI) run() error {
	u.win = new(app.Window)
	// Phone-portrait default like Android; resizable, layout scales.
	u.win.Option(app.Title(tr(u.lang, "title")), app.Size(unit.Dp(400), unit.Dp(800)),
		app.MinSize(unit.Dp(320), unit.Dp(560)))
	go u.startTray()
	go func() {
		for range time.Tick(time.Second) {
			if u.win != nil {
				u.win.Invalidate()
			}
		}
	}()
	var ops op.Ops
	for {
		// NOTE: app.FrameEvent and app.DestroyEvent both implement
		// event.Event, so a generic `case event.Event` placed first
		// would swallow every event — no frame is ever drawn (blank
		// white window) and close is never handled (Gio then shows a
		// fresh default "gio" window). That was the v19 bug. Platform
		// events (X11ViewEvent for the taskbar icon) go in default.
		switch e := u.win.Event().(type) {
		case app.DestroyEvent:
			u.engine.Stop()
			u.persist()
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if u.lang == "fa" {
				gtx.Locale.Direction = system.RTL
			} else {
				gtx.Locale.Direction = system.LTR
			}
			u.layout(gtx)
			e.Frame(gtx.Ops)
		default:
			handlePlatformEvent(e)
		}
	}
}

// row lays children start-to-end; in Persian (RTL) start is the right,
// mirroring Android's RTL layout direction.
func (u *UI) row(gtx layout.Context, align layout.Alignment, children ...layout.FlexChild) layout.Dimensions {
	if u.lang == "fa" {
		for i, j := 0, len(children)-1; i < j; i, j = i+1, j-1 {
			children[i], children[j] = children[j], children[i]
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: align}.Layout(gtx, children...)
}

func (u *UI) label(gtx layout.Context, size float32, c color.NRGBA, s string) layout.Dimensions {
	lbl := material.Label(u.th, unit.Sp(size), s)
	lbl.Color = c
	return lbl.Layout(gtx)
}
func (u *UI) centerLabel(gtx layout.Context, size float32, c color.NRGBA, s string) layout.Dimensions {
	lbl := material.Label(u.th, unit.Sp(size), s)
	lbl.Color = c
	lbl.Alignment = text.Middle
	return lbl.Layout(gtx)
}

// navState is the navigation stack Escape/Back walks (Android back:
// dialog > subpage > tab > home). At Home, Android Back exits the
// app; on desktop Escape is a no-op there — quitting or minimizing
// unexpectedly would be harmful, the window controls/tray do that.
type navState struct {
	tab           int
	page          string
	protoReturn   string
	dlgKind       string
	protoExpanded bool
}

func (n navState) back() (navState, bool) {
	switch {
	case n.dlgKind != "":
		n.dlgKind = ""
	case n.page == "protocol" && n.protoExpanded:
		n.protoExpanded = false
	case n.page == "protocol" && n.protoReturn != "":
		n.page = n.protoReturn
		n.protoReturn = ""
	case n.page != "":
		n.page = ""
	case n.tab != 0:
		n.tab = 0
	default:
		return n, false // Home: no-op
	}
	return n, true
}

func (u *UI) handleEscape(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			n, changed := navState{u.tab, u.page, u.protoReturn, u.dlgKind, u.protoExpanded}.back()
			if changed {
				u.tab, u.page, u.protoReturn, u.dlgKind, u.protoExpanded = n.tab, n.page, n.protoReturn, n.dlgKind, n.protoExpanded
			}
		}
	}
}

func (u *UI) layout(gtx layout.Context) layout.Dimensions {
	u.handleEscape(gtx)
	paint.Fill(gtx.Ops, colBG)
	// State wash like Android main_wash: 320dp gradient on every tab
	// (v24: @dani70s asked for the connecting/connected color wash on
	// Stats, Options and Logs too, not only Home)
	// (bg_home_wash_*.xml, angle 270) fading from gold/green at the top
	// to home_clear (#00111214) at the bottom. v6 painted a flat block,
	// which showed as an ugly two-tone page with a hard edge.
	u.mu.Lock()
	status := u.status
	u.mu.Unlock()
	if status != StateOff {
		wash := colWashAu
		if status == StateOn {
			wash = colWashG
		}
		h := gtx.Dp(320)
		clear := colBG
		clear.A = 0
		// Pop the clip immediately: deferring it to the end of layout()
		// (v7 bug) clipped everything below 320dp — server card, connect
		// button and bottom nav vanished and the emblem was cut in half
		// at the wash edge as soon as Connect was pressed.
		stack := clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, h)}.Push(gtx.Ops)
		paint.LinearGradientOp{
			Stop1:  f32.Pt(0, 0),
			Color1: wash,
			Stop2:  f32.Pt(0, float32(h)),
			Color2: clear,
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		stack.Pop()
	}
	// clicks
	if u.connectBtn.Clicked(gtx) {
		u.toggleConnect()
	}
	if u.tryOtherBtn.Clicked(gtx) {
		u.engine.TryOtherServers()
	}
	for i := range u.navBtns {
		if u.navBtns[i].Clicked(gtx) {
			u.tab = i
			u.page = ""
		}
	}
	if u.backBtn.Clicked(gtx) {
		n, _ := navState{u.tab, u.page, u.protoReturn, u.dlgKind, u.protoExpanded}.back()
		u.tab, u.page, u.protoReturn, u.dlgKind, u.protoExpanded = n.tab, n.page, n.protoReturn, n.dlgKind, n.protoExpanded
	}
	if u.clearBtn.Clicked(gtx) {
		u.mu.Lock()
		u.logs = nil
		u.mu.Unlock()
		u.logSels = nil
		u.copyFlash = false
	}
	if u.copyBtn.Clicked(gtx) {
		u.mu.Lock()
		text := logsText(u.logs)
		u.mu.Unlock()
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(text))})
		u.copyFlash = true
	}
	if u.saveLogBtn.Clicked(gtx) {
		u.mu.Lock()
		text := savedLogText(u.logs)
		u.mu.Unlock()
		if path, err := saveLogToDownloads(text); err != nil {
			u.saveLogMsg = tr(u.lang, "log_save_failed")
			u.addLog("save log failed: " + err.Error())
		} else {
			u.saveLogMsg = tr(u.lang, "log_saved") + " " + path
			u.addLog("log saved to " + path)
		}
	}
	if u.allServersBtn.Clicked(gtx) || u.changeBtn.Clicked(gtx) {
		u.openRegionDialog()
	}
	if u.pinBtn.Clicked(gtx) {
		if code := u.engine.ConnectedServer().Code; code != "" {
			pin := !loadServerHistory("").IsPinned(code)
			if setPinned(code, pin) && pin {
				// Pinning only takes effect with pin/avoid on (Android
				// always-on); turn it on explicitly.
				if c := u.check("pin_avoid"); c != nil && !c.value.Value {
					c.value.Value = true
					u.persist()
				}
			}
		}
	}
	for i := range u.rangeBtns {
		if u.rangeBtns[i].Clicked(gtx) {
			u.statsRange = i
		}
	}
	u.handleDialogClicks(gtx)

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.layoutToolbar),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch u.tab {
			case 1:
				return u.layoutStats(gtx)
			case 2:
				return u.layoutOptions(gtx)
			case 3:
				return u.layoutLogs(gtx)
			default:
				return u.layoutHome(gtx)
			}
		}),
		layout.Rigid(u.layoutBottomNav),
	)
	if u.dlgKind != "" {
		u.layoutDialog(gtx)
	}
	return dims
}

func (u *UI) layoutToolbar(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(56)
	gtx.Constraints.Max.Y = gtx.Dp(56)
	return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return u.row(gtx, layout.Middle,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.label(gtx, 18, colFG, tr(u.lang, "title"))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.label(gtx, 13, colText3, appVersion)
				}),
			)
		})
}

func (u *UI) layoutBottomNav(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(80)
	gtx.Constraints.Max.Y = gtx.Dp(80)
	paint.FillShape(gtx.Ops, colNavBg, clip.Rect{Max: gtx.Constraints.Max}.Op())
	tabs := []struct{ icon, key string }{
		{"home", "tab_home"}, {"stats", "tab_stats"}, {"options", "tab_options"}, {"logs", "tab_logs"},
	}
	children := make([]layout.FlexChild, 4)
	for i, t := range tabs {
		i, t := i, t
		children[i] = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.navBtns[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w, h := gtx.Dp(64), gtx.Dp(32)
							gtx.Constraints.Min = image.Pt(w, h)
							gtx.Constraints.Max = image.Pt(w, h)
							if u.tab == i {
								rrect(gtx, image.Pt(w, h), h/2, colGoldBg)
							}
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								c := colText2
								if u.tab == i {
									c = colGold
								}
								icon := t.icon
								if u.tab == i && icon == "home" {
									icon = "home_filled"
								}
								return drawIcon(gtx, icon, gtx.Dp(24), c)
							})
						}),
						layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							c := colText2
							if u.tab == i {
								c = colFG
							}
							return u.centerLabel(gtx, 12, c, tr(u.lang, t.key))
						}),
					)
				})
			})
		})
	}
	return u.row(gtx, layout.Start, children...)
}

func fmtBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
func fmtDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
}

// countryNames maps egress region codes to display names (Android shows
// the country name, e.g. "Switzerland", next to the server code). Only
// common Psiphon egress regions; unknown codes display as-is — never
// invent a name the core did not report.
var countryNames = map[string][2]string{ // code: {en, fa}
	"US": {"United States", "ایالات متحده"}, "GB": {"United Kingdom", "بریتانیا"},
	"DE": {"Germany", "آلمان"}, "NL": {"Netherlands", "هلند"},
	"FR": {"France", "فرانسه"}, "CA": {"Canada", "کانادا"},
	"AU": {"Australia", "استرالیا"}, "JP": {"Japan", "ژاپن"},
	"SG": {"Singapore", "سنگاپور"}, "CH": {"Switzerland", "سوئیس"},
	"SE": {"Sweden", "سوئد"}, "NO": {"Norway", "نروژ"},
	"FI": {"Finland", "فنلاند"}, "AT": {"Austria", "اتریش"},
	"BE": {"Belgium", "بلژیک"}, "ES": {"Spain", "اسپانیا"},
	"IT": {"Italy", "ایتالیا"}, "PL": {"Poland", "لهستان"},
	"CZ": {"Czechia", "چک"}, "DK": {"Denmark", "دانمارک"},
	"IE": {"Ireland", "ایرلند"}, "PT": {"Portugal", "پرتغال"},
	"RO": {"Romania", "رومانی"}, "HU": {"Hungary", "مجارستان"},
	"BG": {"Bulgaria", "بلغارستان"}, "HR": {"Croatia", "کرواسی"},
	"SK": {"Slovakia", "اسلواکی"}, "SI": {"Slovenia", "اسلوونی"},
	"EE": {"Estonia", "استونی"}, "LV": {"Latvia", "لتونی"},
	"LT": {"Lithuania", "لیتوانی"}, "GR": {"Greece", "یونان"},
	"IS": {"Iceland", "ایسلند"}, "LU": {"Luxembourg", "لوکزامبورگ"},
	"NZ": {"New Zealand", "نیوزیلند"}, "KR": {"South Korea", "کره جنوبی"},
	"TW": {"Taiwan", "تایوان"}, "HK": {"Hong Kong", "هنگ‌کنگ"},
	"IN": {"India", "هند"}, "BR": {"Brazil", "برزیل"},
	"MX": {"Mexico", "مکزیک"}, "ZA": {"South Africa", "آفریقای جنوبی"},
	"IL": {"Israel", "اسرائیل"}, "AE": {"UAE", "امارات"},
	"TR": {"Turkey", "ترکیه"}, "UA": {"Ukraine", "اوکراین"},
	"MD": {"Moldova", "مولداوی"}, "RS": {"Serbia", "صربستان"},
	"AL": {"Albania", "آلبانی"}, "AM": {"Armenia", "ارمنستان"},
	"GE": {"Georgia", "گرجستان"}, "KZ": {"Kazakhstan", "قزاقستان"},
}

func countryName(lang, code string) string {
	if n, ok := countryNamesExtra[code]; ok {
		switch lang {
		case "ru":
			return n[0]
		case "zh":
			return n[1]
		case "es":
			return n[2]
		}
	}
	if n, ok := countryNames[code]; ok {
		if lang == "fa" {
			return n[1]
		}
		return n[0]
	}
	return code
}

// serverTitle is "Switzerland · CODE" style, from core-reported data.
func (u *UI) serverTitle(region, code string) string {
	name := countryName(u.lang, region)
	switch {
	case name != "" && code != "":
		return name + " · " + code
	case name != "":
		return name
	default:
		return code
	}
}

func fmtLastUsed(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).Format("2006-01-02 15:04")
}

var regionCodes = []string{"", "US", "GB", "DE", "NL", "FR", "CA", "AU", "JP", "SG", "CH", "SE", "NO", "FI", "AT", "BE", "ES", "IT", "PL", "CZ", "DK", "IE", "LU", "RO", "BG", "HR", "SK", "SI", "LT", "LV", "EE", "GR", "PT", "HU", "IS", "NZ", "KR", "TW", "HK", "IN", "BR", "MX", "ZA", "TR", "AE", "IL"}

// availableRegionCodes: core-reported regions (persisted) when known,
// else the built-in list. "" (best performance) always first.
func availableRegionCodes() []string {
	regs := loadAvailableRegions()
	if len(regs) == 0 {
		return regionCodes
	}
	out := []string{""}
	seen := map[string]bool{"": true}
	for _, r := range regs {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

func (u *UI) openRegionDialog() {
	u.dlgKind = "list"
	u.dlgTitle = tr(u.lang, "region_title")
	u.dlgOpts = nil
	for _, code := range availableRegionCodes() {
		code := code
		label := code
		if code == "" {
			label = tr(u.lang, "best_performance")
		}
		u.dlgOpts = append(u.dlgOpts, dlgOpt{label, func() {
			u.field("region").editor.SetText(code)
			u.persist()
		}})
	}
	u.dlgBtns = make([]widget.Clickable, len(u.dlgOpts))
}

// emblemFit returns the emblem size: wantW wide, shrunk proportionally
// to fit availW x availH. Pure layout math, unit-tested per window size.
func emblemFit(wantW, availW, availH, imgW, imgH int) (int, int) {
	w := wantW
	if w > availW {
		w = availW
	}
	h := w * imgH / imgW
	if h > availH {
		h = availH
		w = h * imgW / imgH
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return w, h
}

// homeChromeDp is the rigid vertical space on Home besides the emblem
// stage: toolbar 56 + state block ~81 + server card ~198 + nav 80.
const homeChromeDp = 56 + 81 + 198 + 80

func (u *UI) layoutHome(gtx layout.Context) layout.Dimensions {
	L := func(k string) string { return tr(u.lang, k) }
	u.mu.Lock()
	status, notice := u.status, u.notice
	u.mu.Unlock()
	stateKey, stateIcon := "state_off", "unlock"
	if status == StateStarting {
		stateKey, stateIcon = "state_connecting", "unlock"
	} else if status == StateOn {
		stateKey, stateIcon = "state_connected", "lock"
	}
	sent, received := u.engine.Stats()
	region := u.field("region").editor.Text()
	serverName, serverDetail := L("best_performance"), L("best_detail")
	if region != "" {
		serverName, serverDetail = countryName(u.lang, region), ""
	}
	// Connected: Android card names the actual server + protocol
	// (Connected through / Switzerland CODE / Protocol OSSH / pin).
	conn := u.engine.ConnectedServer()
	connectedServer := status != StateOff && conn.Code != ""
	if connectedServer {
		serverName = u.serverTitle(conn.Region, conn.Code)
		serverDetail = ""
	}
	if cycleState["tunnel"] == "proxy" && !connectedServer {
		serverDetail = "SOCKS5 127.0.0.1:" + u.field("local_socks").editor.Text() +
			" · HTTP 127.0.0.1:" + u.field("local_http").editor.Text()
	}
	cardLabel := L("card_connect_to")
	if status == StateStarting {
		cardLabel = L("card_connecting_to")
	} else if status == StateOn {
		cardLabel = L("card_connected_through")
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// state block: paddingTop 20, icon 26 + title 26sp centered
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(20), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.row(gtx, layout.Middle,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return drawIcon(gtx, stateIcon, gtx.Dp(26), colFG)
									}),
									layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										sc := colFG
										if status == StateStarting {
											sc = colGold
										} else if status == StateOn {
											sc = colGreen
										}
										return u.label(gtx, 26, sc, L(stateKey))
									}),
								)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if status == StateStarting {
								return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.centerLabel(gtx, 14, colText2, L("trying_servers"))
								})
							}
							if status == StateOn {
								return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.row(gtx, layout.Middle,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.label(gtx, 14, colFG, fmtDuration(u.engine.Uptime()))
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.label(gtx, 14, colText3, "  ·  ")
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return drawIcon(gtx, "up", gtx.Dp(16), colText3)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.label(gtx, 14, colFG, " "+fmtBytes(sent))
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.label(gtx, 14, colText3, "  ")
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return drawIcon(gtx, "down", gtx.Dp(16), colText3)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.label(gtx, 14, colFG, " "+fmtBytes(received))
										}),
									)
								})
							}
							if notice != "" {
								return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.centerLabel(gtx, 13, colDanger, notice)
								})
							}
							return layout.Dimensions{}
						}),
					)
				})
		}),
		// emblem stage: flexible; emblem 184dp centered, scaled down to
		// fit short windows so it is never clipped or overlaps the card.
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if emblemImg == nil {
					return layout.Dimensions{}
				}
				b := emblemImg.Bounds()
				w, h := emblemFit(gtx.Dp(184), gtx.Constraints.Max.X, gtx.Constraints.Max.Y, b.Dx(), b.Dy())
				alpha := float32(0.32)
				if status == StateStarting {
					alpha = 0.6
				} else if status == StateOn {
					alpha = 1
				}
				defer paint.PushOpacity(gtx.Ops, alpha).Pop()
				img := widget.Image{Src: paint.NewImageOp(emblemImg), Fit: widget.Contain}
				gtx.Constraints.Min = image.Pt(w, h)
				gtx.Constraints.Max = image.Pt(w, h)
				return img.Layout(gtx)
			})
		}),
		// server card: margin 12, radius 24, padding 12, minHeight 196
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(12)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							rrect(gtx, gtx.Constraints.Min, gtx.Dp(24), colS1)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(12), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
								func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Min.Y = gtx.Dp(36)
											return u.row(gtx, layout.Middle,
												layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
													return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														return u.label(gtx, 13, colText2, cardLabel)
													})
												}),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return u.allServersBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														return u.row(gtx, layout.Middle,
															layout.Rigid(func(gtx layout.Context) layout.Dimensions {
																return u.label(gtx, 14, colGold, L("all_servers"))
															}),
															layout.Rigid(func(gtx layout.Context) layout.Dimensions {
																return u.drawForwardChevron(gtx, gtx.Dp(18), colGold)
															}),
														)
													})
												}),
											)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Min.Y = gtx.Dp(48)
											return u.row(gtx, layout.Middle,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													w, h := gtx.Dp(36), gtx.Dp(28)
													gtx.Constraints.Min = image.Pt(w, h)
													gtx.Constraints.Max = image.Pt(w, h)
													rrect(gtx, image.Pt(w, h), gtx.Dp(8), colGoldBg)
													return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														return drawIcon(gtx, "bolt", gtx.Dp(18), colGold)
													})
												}),
												layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
												layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
													return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
														layout.Rigid(func(gtx layout.Context) layout.Dimensions {
															return u.label(gtx, 18, colFG, serverName)
														}),
														layout.Rigid(func(gtx layout.Context) layout.Dimensions {
															if serverDetail == "" {
																return layout.Dimensions{}
															}
															return u.label(gtx, 13, colText2, serverDetail)
														}),
													)
												}),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													if connectedServer {
														pinned := loadServerHistory("").IsPinned(conn.Code)
														return u.pinBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
															return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
																func(gtx layout.Context) layout.Dimensions {
																	c := colText2
																	if pinned {
																		c = colGold
																	}
																	return drawIcon(gtx, "pin", gtx.Dp(24), c)
																})
														})
													}
													return u.changeBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														return u.row(gtx, layout.Middle,
															layout.Rigid(func(gtx layout.Context) layout.Dimensions {
																return u.label(gtx, 14, colText2, L("change"))
															}),
															layout.Rigid(func(gtx layout.Context) layout.Dimensions {
																return u.drawForwardChevron(gtx, gtx.Dp(18), colText2)
															}),
														)
													})
												}),
											)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !connectedServer || conn.Protocol == "" {
												return layout.Dimensions{}
											}
											return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx,
												func(gtx layout.Context) layout.Dimensions {
													return u.row(gtx, layout.Middle,
														layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
															return u.label(gtx, 14, colText2, L("protocol_label"))
														}),
														layout.Rigid(func(gtx layout.Context) layout.Dimensions {
															return u.label(gtx, 14, colFG, conn.Protocol)
														}),
													)
												})
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if status != StateStarting {
												return layout.Spacer{Height: unit.Dp(12)}.Layout(gtx)
											}
											// progress track 4dp + fill
											return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(4), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx,
												func(gtx layout.Context) layout.Dimensions {
													w, h := gtx.Constraints.Max.X, gtx.Dp(4)
													rrect(gtx, image.Pt(w, h), h/2, colS2)
													frac := float32(time.Now().UnixMilli()%1600) / 1600
													rrect(gtx, image.Pt(int(float32(w)*frac), h), h/2, colGold)
													return layout.Dimensions{Size: image.Pt(w, h)}
												})
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											// connect button: 56dp, radius 28, gold
											label, bg, fg := L("connect"), colGold, colOnGold
											if status == StateStarting {
												label = L("cancel")
											} else if status == StateOn {
												label, bg, fg = L("disconnect"), colS2, colFG
											}
											gtx.Constraints.Min.Y = gtx.Dp(56)
											return u.connectBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												rrect(gtx, gtx.Constraints.Min, gtx.Dp(28), bg)
												return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
													return u.centerLabel(gtx, 16, fg, label)
												})
											})
										}),
										// v24: after connecting, offer trying other
										// servers (speed unsatisfactory). Each press
										// excludes the current server (and ones
										// already skipped this session) and the core
										// establishes to another server, ignoring
										// pinned priority for this action.
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if status == StateOff || !connectedServer {
												return layout.Dimensions{}
											}
											return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												gtx.Constraints.Min.Y = gtx.Dp(48)
												return u.tryOtherBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
													rrect(gtx, gtx.Constraints.Min, gtx.Dp(24), colGoldBg)
													return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														return u.centerLabel(gtx, 15, colGold, L("try_other_servers"))
													})
												})
											})
										}),
									)
								})
						})
				})
		}),
	)
}

func (u *UI) layoutStats(gtx layout.Context) layout.Dimensions {
	L := func(k string) string { return tr(u.lang, k) }
	sent, received := u.engine.Stats()
	on := u.engine.State() == StateOn
	card := func(title string, body layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							rrect(gtx, gtx.Constraints.Min, gtx.Dp(24), colS1)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: unit.Dp(16), Bottom: unit.Dp(16), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx,
								func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.label(gtx, 13, colText2, title)
										}),
										layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
										layout.Rigid(body),
									)
								})
						})
				})
		}
	}
	rows := []layout.Widget{
		card(L("stats_duration"), func(gtx layout.Context) layout.Dimensions {
			v := "—"
			if on {
				v = fmtDuration(u.engine.Uptime())
			}
			return u.label(gtx, 26, colFG, v)
		}),
		card(L("stats_total"), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.label(gtx, 26, colFG, fmtBytes(sent+received))
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.row(gtx, layout.Start,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.label(gtx, 14, colText2, L("label_sent")+"  "+fmtBytes(sent))
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.label(gtx, 14, colText2, L("label_received")+"  "+fmtBytes(received))
						}),
					)
				}),
			)
		}),
		card(L("stats_traffic"), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					labels := []string{L("stats_5min"), L("stats_day")}
					children := make([]layout.FlexChild, 2)
					for i := range labels {
						i := i
						children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.rangeBtns[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									bg, fg := colS2, colText2
									if u.statsRange == i {
										bg, fg = colGoldBg, colGold
									}
									return layout.Background{}.Layout(gtx,
										func(gtx layout.Context) layout.Dimensions {
											rrect(gtx, gtx.Constraints.Min, gtx.Dp(16), bg)
											return layout.Dimensions{Size: gtx.Constraints.Min}
										},
										func(gtx layout.Context) layout.Dimensions {
											return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx,
												func(gtx layout.Context) layout.Dimensions {
													return u.centerLabel(gtx, 13, fg, labels[i])
												})
										})
								})
							})
						})
					}
					return u.row(gtx, layout.Start, children...)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					msg := L("stats_empty")
					if !on {
						msg = L("stats_offline")
					}
					return u.centerLabel(gtx, 14, colText2, msg)
				}),
			)
		}),
	}
	return u.list.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return rows[i](gtx)
	})
}

// ---- Options (Android settings hierarchy) ----

func (u *UI) prefRow(id, title, summary string, action func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.rowBtn(id).Clicked(gtx) && action != nil {
			action()
		}
		return u.rowBtn(id).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(56)
			return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.label(gtx, 16, colFG, title)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if summary == "" {
								return layout.Dimensions{}
							}
							return u.label(gtx, 14, colText2, summary)
						}),
					)
				})
		})
	}
}
func (u *UI) switchRow(c *checkDef, title, summary string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if c.value.Update(gtx) {
			u.persist()
		}
		gtx.Constraints.Min.Y = gtx.Dp(56)
		return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return u.row(gtx, layout.Middle,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.label(gtx, 16, colFG, title)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if summary == "" {
									return layout.Dimensions{}
								}
								return u.label(gtx, 14, colText2, summary)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sw := material.Switch(u.th, &c.value, "")
						sw.Color.Enabled = colGold
						return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, sw.Layout)
					}),
				)
			})
	}
}
func (u *UI) categoryRow(title string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Top: unit.Dp(18), Bottom: unit.Dp(6)}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return u.label(gtx, 13, colGold, title)
			})
	}
}
func (u *UI) editRow(f *fieldDef, title string) layout.Widget {
	summary := f.editor.Text()
	if f.password && summary != "" {
		summary = "••••••••"
	}
	if f.key == "upstream" && summary != "" {
		// Never show upstream credentials in the settings list
		// (screenshots/logs); scheme://host:port only.
		if _, redacted, err := normalizeUpstreamProxy(summary); err == nil {
			summary = redacted
		} else {
			summary = "••••••••"
		}
	}
	return u.prefRow("edit_"+f.key, title, summary, func() {
		u.dlgKind = "edit"
		u.dlgTitle = title
		u.dlgField = f
		u.dlgEditor = widget.Editor{SingleLine: true}
		u.dlgEditor.SetText(f.editor.Text())
		if f.password {
			u.dlgEditor.Mask = '•'
		}
	})
}
func (u *UI) listRow(id, title, summary string, opts []dlgOpt) layout.Widget {
	return u.prefRow(id, title, summary, func() {
		u.dlgKind = "list"
		u.dlgTitle = title
		u.dlgOpts = opts
		u.dlgBtns = make([]widget.Clickable, len(opts))
	})
}

// serverRow is one pinned/history server in Options > Servers: tap the
// row to reconnect to it next; pin icon pins/unpins. Summary shows the
// protocol it was used with and last successful connection.
func (u *UI) serverRow(e ServerEntryHx, nextCode string) layout.Widget {
	L := func(k string) string { return tr(u.lang, k) }
	title := u.serverTitle(e.Region, e.Code)
	var parts []string
	if e.Protocol != "" {
		parts = append(parts, L("protocol_label")+" "+e.Protocol)
	}
	if t := fmtLastUsed(e.LastUsed); t != "" {
		parts = append(parts, L("last_connected")+" "+t)
	}
	if e.Code == nextCode {
		parts = append([]string{"✓ " + L("next_connection")}, parts...)
	}
	summary := strings.Join(parts, " · ")
	pinned := e.State == "pinned"
	return func(gtx layout.Context) layout.Dimensions {
		if u.rowBtn("srv_" + e.Code).Clicked(gtx) {
			if nextCode == e.Code {
				setNextServer("")
			} else {
				setNextServer(e.Code)
				if c := u.check("pin_avoid"); c != nil && !c.value.Value {
					c.value.Value = true
					u.persist()
				}
			}
		}
		if u.rowBtn("pin_" + e.Code).Clicked(gtx) {
			setPinned(e.Code, !pinned)
			if !pinned {
				if c := u.check("pin_avoid"); c != nil && !c.value.Value {
					c.value.Value = true
					u.persist()
				}
			}
		}
		gtx.Constraints.Min.Y = gtx.Dp(56)
		return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(12), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return u.row(gtx, layout.Middle,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.rowBtn("srv_"+e.Code).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.label(gtx, 16, colFG, title)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if summary == "" {
										return layout.Dimensions{}
									}
									return u.label(gtx, 14, colText2, summary)
								}),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.rowBtn("pin_"+e.Code).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
								func(gtx layout.Context) layout.Dimensions {
									c := colText2
									if pinned {
										c = colGold
									}
									return drawIcon(gtx, "pin", gtx.Dp(24), c)
								})
						})
					}),
				)
			})
	}
}

func (u *UI) emptyRow(text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return u.label(gtx, 14, colText2, text)
			})
	}
}

func (u *UI) layoutOptions(gtx layout.Context) layout.Dimensions {
	L := func(k string) string { return tr(u.lang, k) }
	var rows []layout.Widget
	header := func(title string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(56)
			return u.row(gtx, layout.Middle,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.backBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(8)}.Layout(gtx,
							func(gtx layout.Context) layout.Dimensions {
								// back arrow mirrors with layout direction
								return u.drawBackChevron(gtx, gtx.Dp(24), colFG)
							})
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.label(gtx, 18, colFG, title)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
			)
		}
	}
	switch u.page {
	case "servers":
		hist := loadServerHistory("")
		rows = append(rows, header(L("servers_title")),
			u.categoryRow(L("pinned_servers")))
		if pinned := hist.PinnedEntries(); len(pinned) == 0 {
			rows = append(rows, u.emptyRow(L("no_pinned")))
		} else {
			for _, e := range pinned {
				rows = append(rows, u.serverRow(e, hist.NextCode))
			}
		}
		rows = append(rows, u.categoryRow(L("previous_servers")))
		if recent := hist.RecentEntries(); len(recent) == 0 {
			rows = append(rows, u.emptyRow(L("no_previous")))
		} else {
			for _, e := range recent {
				rows = append(rows, u.serverRow(e, hist.NextCode))
			}
		}
		rows = append(rows, u.emptyRow(L("choose_next_hint")),
			u.prefRow("srv_region", L("region_title"), u.field("region").editor.Text(), func() { u.openRegionDialog() }),
			u.prefRow("srv_protocol", L("protocol_title"), L("proto_"+map[string]string{"auto": "auto", "direct": "direct", "cdn_fronting": "cdn", "conduit": "conduit", "custom": "custom"}[cycleState["protocol"]]), func() { u.openProtocolPage("servers") }),
			u.switchRow(u.check("beast"), L("beast_title"), map[bool]string{true: L("beast_on"), false: L("beast_off")}[u.check("beast").value.Value]),
			func() layout.Widget {
				if u.check("beast").value.Value {
					return u.beastWorkersRow()
				}
				return u.emptyRow("")
			}(),
			u.switchRow(u.check("pin_avoid"), L("pin_avoid"), ""),
			u.editRow(u.field("preferred"), L("preferred")),
			u.editRow(u.field("avoided"), L("avoided")),
		)
	case "vpn":
		rows = append(rows, header(L("vpn_settings")),
			u.categoryRow(L("tunnel_mode")),
			u.listRow("vpn_tunnel", L("tunnel_mode"), L("tunnel_"+cycleState["tunnel"]), []dlgOpt{
				{L("tunnel_vpn"), func() { u.setTunnelMode("vpn") }},
				{L("tunnel_proxy"), func() { u.setTunnelMode("proxy") }},
			}),
			u.editRow(u.field("verify_targets"), L("verify_targets")),
			u.switchRow(u.check("disable_verify"), L("disable_verify"), ""),
			u.categoryRow(L("vpn_cat")),
			u.listRow("vpn_mode", L("mode"), cycleState["mode"], []dlgOpt{
				{L("mode_psiphon"), func() { cycleState["mode"] = "psiphon"; u.persist() }},
				{L("mode_external"), func() { cycleState["mode"] = "external_socks"; u.persist() }},
			}),
			u.editRow(u.field("mtu"), L("mtu")),
			u.switchRow(u.check("dns"), L("dns"), ""),
			u.switchRow(u.check("strict"), L("strict"), ""),
			u.switchRow(u.check("lan"), L("lan"), ""),
			u.switchRow(u.check("tray"), L("tray"), ""),
			u.editRow(u.field("local_socks"), L("local_socks")),
			u.editRow(u.field("local_http"), L("local_http")),
			u.categoryRow("EmbeddedValues"),
			u.editRow(u.field("sponsor"), L("sponsor")),
			u.editRow(u.field("channel"), L("channel")),
			u.editRow(u.field("remote_urls"), L("remote_urls")),
			u.editRow(u.field("osl_urls"), L("osl_urls")),
			u.editRow(u.field("remote_key"), L("remote_key")),
			u.editRow(u.field("entry_key"), L("entry_key")),
			u.editRow(u.field("exchange_key"), L("exchange_key")),
			u.editRow(u.field("server_list_file"), L("server_list_file")),
			u.editRow(u.field("core_path"), L("core_path")),
			u.editRow(u.field("zeptun_path"), L("zeptun_path")),
		)
	case "proxy":
		rows = append(rows, header(L("proxy_settings")),
			u.switchRow(u.check("use_upstream"), L("proxy_toggle"), ""),
			u.editRow(u.field("host"), L("host_addr")),
			u.editRow(u.field("port"), L("port")),
			u.editRow(u.field("user"), L("proxy_user")),
			u.editRow(u.field("password"), L("proxy_pass")),
			u.editRow(u.field("upstream"), L("upstream")),
		)
	case "more":
		rows = append(rows, header(L("more_options")),
			u.categoryRow(L("language_cat")),
			u.listRow("more_lang", L("language"), u.lang, []dlgOpt{
				{"English", func() { u.lang = "en"; u.langChosen = true; u.persist() }},
				{"فارسی", func() { u.lang = "fa"; u.langChosen = true; u.persist() }},
				{"Русский", func() { u.lang = "ru"; u.langChosen = true; u.persist() }},
				{"中文", func() { u.lang = "zh"; u.langChosen = true; u.persist() }},
				{"Español", func() { u.lang = "es"; u.langChosen = true; u.persist() }},
			}),
			u.categoryRow(L("notifications")),
			u.switchRow(u.check("notify_sound"), L("notify_sound"), L("notify_sound_sum")),
			u.categoryRow(L("advanced")),
			u.switchRow(u.check("disable_timeouts"), L("disable_timeouts"), ""),
			u.switchRow(u.check("malaware"), L("malaware"), ""),
			u.switchRow(u.check("nfc"), L("nfc"), ""),
			u.prefRow("more_protocol", L("protocol_title"), L("protocol_sum"), func() { u.openProtocolPage("more") }),
			u.switchRow(u.check("beast"), L("beast_title"), map[bool]string{true: L("beast_on"), false: L("beast_off")}[u.check("beast").value.Value]),
			func() layout.Widget {
				if u.check("beast").value.Value {
					return u.beastWorkersRow()
				}
				return u.emptyRow("")
			}(),
			u.categoryRow(L("cdn_cat")),
			u.emptyRow(L("cdn_desc")),
			u.prefRow("cdn_ips_row", L("cdn_ips_t"), cdnSummary(u.field("cdn_ips").editor.Text(), L("cdn_ips_s")), func() { u.openEdit(u.field("cdn_ips"), L("cdn_ips_t")) }),
			u.prefRow("cdn_sni_row", L("cdn_sni_t"), cdnSummary(u.field("cdn_sni").editor.Text(), L("cdn_sni_s")), func() { u.openEdit(u.field("cdn_sni"), L("cdn_sni_t")) }),
			u.categoryRow(L("conduit_cat")),
			u.emptyRow(L("conduit_desc")),
			u.listRow("more_conduit", L("conduit_title"), L("conduit_sum_"+map[string]string{"auto": "auto", "shirokhorshid": "shiro", "public": "public"}[cycleState["conduit"]]), []dlgOpt{
				{L("conduit_auto"), func() { cycleState["conduit"] = "auto"; u.persist() }},
				{L("conduit_shiro"), func() { cycleState["conduit"] = "shirokhorshid"; u.persist() }},
				{L("conduit_public"), func() { cycleState["conduit"] = "public"; u.persist() }},
			}),
			u.listRow("more_conduit_timeout", L("conduit_timeout_t"), conduitTimeoutSummary(u), []dlgOpt{
				{L("ct_2"), func() { u.field("conduit_timeout").editor.SetText("120"); u.persist() }},
				{L("ct_3"), func() { u.field("conduit_timeout").editor.SetText("180"); u.persist() }},
				{L("ct_5"), func() { u.field("conduit_timeout").editor.SetText("300"); u.persist() }},
				{L("ct_10"), func() { u.field("conduit_timeout").editor.SetText("600"); u.persist() }},
			}),
			u.switchRow(u.check("reject_censored"), L("reject_title"), L("reject_sum")),
			u.editRow(u.field("geoip"), L("geoip")),
			u.categoryRow(L("sharing_cat")),
			u.switchRow(u.check("share_lan"), L("share_title"), L("share_sum")),
			u.editRow(u.field("share_socks"), L("share_socks")),
			u.editRow(u.field("share_http"), L("share_http")),
			u.editRow(u.field("share_user"), L("share_user")),
			u.editRow(u.field("share_pass"), L("share_pass")),
			u.prefRow("more_reset_conn", L("reset_conn"), L("reset_conn_sum"), func() {
				if _, err := resetConnectionData(loadSettings()); err != nil {
					u.addLog(L("reset_conn") + ": " + err.Error())
				} else {
					u.addLog(L("reset_conn_done"))
				}
			}),
			u.categoryRow(L("information")),
			u.prefRow("more_about", L("about_title"), L("about_sum"), func() {
				u.dlgKind = "about"
				u.dlgTitle = L("about_title")
			}),
		)
	case "protocol":
		rows = append(rows, u.protocolRows(header(L("protocol_title")))...)
	default:
		rows = append(rows,
			u.prefRow("opt_servers", L("servers_title"), "", func() { u.page = "servers" }),
			u.prefRow("opt_vpn", L("vpn_settings"), "", func() { u.page = "vpn" }),
			u.prefRow("opt_proxy", L("proxy_settings"), "", func() { u.page = "proxy" }),
			u.prefRow("opt_more", L("more_options"), "", func() { u.page = "more" }),
			u.prefRow("opt_update_check", L("update_check"), appVersion, func() { u.runUpdateCheck(true) }),
			u.prefRow("opt_update_dl", L("update_download"), "", func() {
				_ = openURL("https://github.com/" + updateRepo + "/releases")
			}),
		)
	}
	// persist switch changes opportunistically
	return u.list.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return rows[i](gtx)
	})
}

func (u *UI) openEdit(f *fieldDef, title string) {
	u.dlgKind = "edit"
	u.dlgTitle = title
	u.dlgField = f
	u.dlgEditor = widget.Editor{SingleLine: true}
	u.dlgEditor.SetText(f.editor.Text())
}
func cdnSummary(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
func conduitTimeoutSummary(u *UI) string {
	L := func(k string) string { return tr(u.lang, k) }
	label := map[string]string{"120": L("ct_2"), "180": L("ct_3"), "300": L("ct_5"), "600": L("ct_10")}[u.field("conduit_timeout").editor.Text()]
	if label == "" {
		return L("conduit_timeout_s")
	}
	return fmt.Sprintf(L("conduit_wait"), label)
}

func (u *UI) layoutLogs(gtx layout.Context) layout.Dimensions {
	L := func(k string) string { return tr(u.lang, k) }
	u.mu.Lock()
	logs := append([]string(nil), u.logs...)
	u.mu.Unlock()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(40)
			return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return u.row(gtx, layout.Start,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.copyBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
									func(gtx layout.Context) layout.Dimensions {
										key := "copy_logs"
										if u.copyFlash {
											key = "logs_copied"
										}
										return u.label(gtx, 14, colGold, L(key))
									})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.saveLogBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
									func(gtx layout.Context) layout.Dimensions {
										return u.label(gtx, 14, colGold, L("save_log"))
									})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.clearBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
									func(gtx layout.Context) layout.Dimensions {
										return u.label(gtx, 14, colGold, L("clear_logs"))
									})
							})
						}),
					)
				})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.saveLogMsg == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Bottom: unit.Dp(4)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return u.label(gtx, 13, colText2, u.saveLogMsg)
				})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(logs) == 0 {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.centerLabel(gtx, 14, colText2, "—")
				})
			}
			u.logList.Position.First = len(logs) - 1
			return layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					for len(u.logSels) < len(logs) {
						u.logSels = append(u.logSels, &widget.Selectable{})
					}
					return u.logList.Layout(gtx, len(logs), func(gtx layout.Context, i int) layout.Dimensions {
						return layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx,
							func(gtx layout.Context) layout.Dimensions {
								lbl := material.Label(u.th, unit.Sp(12), logs[i])
								lbl.Color = colText2
								lbl.State = u.logSels[i]
								return lbl.Layout(gtx)
							})
					})
				})
		}),
	)
}

// ---- dialogs (Android AlertDialog / bottom-sheet style) ----
func (u *UI) handleDialogClicks(gtx layout.Context) {
	if u.dlgKind == "" {
		return
	}
	if u.dlgCancel.Clicked(gtx) {
		u.dlgKind = ""
		return
	}
	if u.dlgKind == "edit" && u.dlgOK.Clicked(gtx) {
		text := u.dlgEditor.Text()
		if u.dlgField.key == "beast_workers" {
			n, _ := strconv.Atoi(strings.TrimSpace(text))
			text = strconv.Itoa(clampBeastWorkers(n))
			u.beastDragging = false
		}
		u.dlgField.editor.SetText(text)
		u.persist()
		u.dlgKind = ""
		return
	}
	if u.dlgKind == "about" && u.dlgOK.Clicked(gtx) {
		u.dlgKind = ""
		return
	}
	if u.dlgKind == "update" && u.dlgOK.Clicked(gtx) {
		if u.updateURL != "" {
			_ = openURL(u.updateURL)
		}
		u.dlgKind = ""
		return
	}
	for i := range u.dlgBtns {
		if i < len(u.dlgOpts) && u.dlgBtns[i].Clicked(gtx) {
			u.dlgOpts[i].apply()
			u.dlgKind = ""
			return
		}
	}
}

func (u *UI) layoutDialog(gtx layout.Context) layout.Dimensions {
	L := func(k string) string { return tr(u.lang, k) }
	paint.FillShape(gtx.Ops, color.NRGBA{A: 0x99}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X - gtx.Dp(48)
		if w > gtx.Dp(400) {
			w = gtx.Dp(400)
		}
		gtx.Constraints.Min.X = w
		gtx.Constraints.Max.X = w
		gtx.Constraints.Max.Y = gtx.Constraints.Max.Y - gtx.Dp(96)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				rrect(gtx, gtx.Constraints.Min, gtx.Dp(24), colS1)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(20), Bottom: unit.Dp(12), Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						children := []layout.FlexChild{
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.label(gtx, 18, colFG, u.dlgTitle)
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
						}
						switch u.dlgKind {
						case "edit":
							children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								hint := ""
								if u.dlgField != nil && u.dlgField.key == "upstream" {
									hint = "1.2.3.4:8080"
								}
								ed := material.Editor(u.th, &u.dlgEditor, hint)
								ed.Color = colFG
								return layout.Background{}.Layout(gtx,
									func(gtx layout.Context) layout.Dimensions {
										rrect(gtx, gtx.Constraints.Min, gtx.Dp(12), colS2)
										return layout.Dimensions{Size: gtx.Constraints.Min}
									},
									func(gtx layout.Context) layout.Dimensions {
										return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, ed.Layout)
									})
							}))
							if u.dlgField != nil && u.dlgField.key == "upstream" {
								children = append(children,
									layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.label(gtx, 12, colText2, L("upstream_hint"))
									}),
								)
							}
						case "update":
							children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.label(gtx, 14, colText2, u.updateMsg)
							}))
						case "about":
							children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.label(gtx, 14, colText2, L("about_sum")+"\n\nGPL-3.0 · Psiphon · zeptun (MIT)")
							}))
						case "list":
							opts := u.dlgOpts
							children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								var list layout.List
								list.Axis = layout.Vertical
								if gtx.Constraints.Max.Y > gtx.Dp(420) {
									gtx.Constraints.Max.Y = gtx.Dp(420)
								}
								return list.Layout(gtx, len(opts), func(gtx layout.Context, i int) layout.Dimensions {
									return u.dlgBtns[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints.Min.Y = gtx.Dp(48)
										return layout.Inset{Left: unit.Dp(4), Top: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx,
											func(gtx layout.Context) layout.Dimensions {
												return u.label(gtx, 16, colFG, opts[i].label)
											})
									})
								})
							}))
						}
						children = append(children,
							layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.row(gtx, layout.Start,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if u.dlgKind == "list" {
											return layout.Dimensions{}
										}
										return u.dlgCancel.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
												func(gtx layout.Context) layout.Dimensions {
													return u.label(gtx, 14, colGold, L("cancel"))
												})
										})
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										label := L("ok")
										if u.dlgKind == "update" && u.updateURL != "" {
											label = L("update_download")
										}
										if u.dlgKind == "list" {
											label = L("cancel")
											return u.dlgCancel.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
													func(gtx layout.Context) layout.Dimensions {
														return u.label(gtx, 14, colGold, label)
													})
											})
										}
										return u.dlgOK.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
												func(gtx layout.Context) layout.Dimensions {
													return u.label(gtx, 14, colGold, label)
												})
										})
									}),
								)
							}),
						)
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
					})
			})
	})
}

func (u *UI) startTray() {
	defer func() {
		if r := recover(); r != nil {
			u.addLog(fmt.Sprintf("systray disabled (recovered): %v", r))
		}
	}()
	if !trayAvailable() {
		// No StatusNotifier watcher (e.g. some KDE setups): tray is
		// optional, never fatal.
		u.addLog("system tray unavailable; continuing without tray")
		return
	}
	systray.Run(func() {
		systray.SetIcon(trayIconPNG())
		systray.SetTitle(tr(u.lang, "title"))
		systray.SetTooltip(tr(u.lang, "title"))
		show := systray.AddMenuItem(tr(u.lang, "show"), "")
		toggle := systray.AddMenuItem(tr(u.lang, "connect")+"/"+tr(u.lang, "disconnect"), "")
		systray.AddSeparator()
		quit := systray.AddMenuItem(tr(u.lang, "quit"), "")
		go func() {
			for {
				select {
				case <-show.ClickedCh:
					if u.win != nil {
						u.win.Perform(system.ActionRaise)
					}
				case <-toggle.ClickedCh:
					u.toggleConnect()
				case <-quit.ClickedCh:
					u.engine.Stop()
					systray.Quit()
					os.Exit(0)
				}
			}
		}()
	}, func() {})
}
