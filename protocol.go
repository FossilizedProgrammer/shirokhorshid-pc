package main

// Connection protocol page: exact Android ProtocolSelectionFragment +
// CustomTunnelProtocols (GPL-3.0). Presets Auto/Direct/CDN fronting/
// Conduit/Custom, collapsed advanced individual-protocol checkboxes in
// four families, group tick/clear, keep-at-least-one, custom list kept
// while a preset is chosen.

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
)

type protoFamily struct {
	titleKey  string
	protocols []string
}

var protoFamilies = []protoFamily{
	{"fam_direct", []string{"SSH", "OSSH", "TLS-OSSH", "QUIC-OSSH", "SHADOWSOCKS-OSSH", "UNFRONTED-MEEK-OSSH", "UNFRONTED-MEEK-HTTPS-OSSH", "UNFRONTED-MEEK-SESSION-TICKET-OSSH"}},
	{"fam_fronted", []string{"FRONTED-MEEK-OSSH", "FRONTED-MEEK-HTTP-OSSH", "FRONTED-MEEK-QUIC-OSSH"}},
	{"fam_cdn", []string{"FRONTED-MEEK-CDN-OSSH", "FRONTED-MEEK-CDN-HTTP-OSSH", "FRONTED-MEEK-CDN-QUIC-OSSH"}},
	{"fam_conduit", []string{"INPROXY-WEBRTC-SSH", "INPROXY-WEBRTC-OSSH", "INPROXY-WEBRTC-TLS-OSSH", "INPROXY-WEBRTC-QUIC-OSSH", "INPROXY-WEBRTC-SHADOWSOCKS-OSSH", "INPROXY-WEBRTC-UNFRONTED-MEEK-OSSH", "INPROXY-WEBRTC-UNFRONTED-MEEK-HTTPS-OSSH", "INPROXY-WEBRTC-UNFRONTED-MEEK-SESSION-TICKET-OSSH", "INPROXY-WEBRTC-FRONTED-MEEK-OSSH", "INPROXY-WEBRTC-FRONTED-MEEK-HTTP-OSSH", "INPROXY-WEBRTC-FRONTED-MEEK-QUIC-OSSH"}},
}

func allProtocols() []string {
	var out []string
	for _, f := range protoFamilies {
		out = append(out, f.protocols...)
	}
	return out
}

func isKnownProtocol(p string) bool {
	for _, q := range allProtocols() {
		if p == q {
			return true
		}
	}
	return false
}

// parseCustomProtocols mirrors CustomTunnelProtocols.parse: drop unknown
// and duplicates, catalog order.
func parseCustomProtocols(stored string) []string {
	want := map[string]bool{}
	for _, part := range strings.Split(stored, ",") {
		p := strings.TrimSpace(part)
		if p != "" && isKnownProtocol(p) {
			want[p] = true
		}
	}
	var out []string
	for _, p := range allProtocols() {
		if want[p] {
			out = append(out, p)
		}
	}
	return out
}

// protocolsFor mirrors CustomTunnelProtocols.protocolsFor (display list).
func protocolsFor(selection string, custom []string) []string {
	switch selection {
	case "direct":
		return parseCustomProtocols(strings.Join(presetDirect, ","))
	case "cdn_fronting":
		return parseCustomProtocols(strings.Join(presetCDNFronting, ","))
	case "conduit":
		return parseCustomProtocols(strings.Join(presetConduit, ","))
	case "custom":
		return append([]string(nil), custom...)
	default: // auto
		return allProtocols()
	}
}

func friendlyNameKey(p string) string {
	inproxy := strings.HasPrefix(p, "INPROXY-WEBRTC-")
	base := strings.TrimPrefix(p, "INPROXY-WEBRTC-")
	switch base {
	case "SSH":
		return "pn_ssh"
	case "OSSH":
		return "pn_ossh"
	case "TLS-OSSH":
		return "pn_tls"
	case "QUIC-OSSH":
		return "pn_quic"
	case "SHADOWSOCKS-OSSH":
		return "pn_ss"
	case "UNFRONTED-MEEK-OSSH":
		return "pn_web_http"
	case "UNFRONTED-MEEK-HTTPS-OSSH":
		return "pn_web_https"
	case "UNFRONTED-MEEK-SESSION-TICKET-OSSH":
		return "pn_web_ticket"
	case "FRONTED-MEEK-OSSH":
		if inproxy {
			return "pn_fronted_https"
		}
		return "pn_over_https"
	case "FRONTED-MEEK-HTTP-OSSH":
		if inproxy {
			return "pn_fronted_http"
		}
		return "pn_over_http"
	case "FRONTED-MEEK-QUIC-OSSH":
		if inproxy {
			return "pn_fronted_quic"
		}
		return "pn_over_quic"
	case "FRONTED-MEEK-CDN-OSSH":
		return "pn_over_https"
	case "FRONTED-MEEK-CDN-HTTP-OSSH":
		return "pn_over_http"
	case "FRONTED-MEEK-CDN-QUIC-OSSH":
		return "pn_over_quic"
	}
	return ""
}

// effectiveSelection: Android shows empty custom as Auto.
func (u *UI) protoSelection() (string, []string) {
	sel := cycleState["protocol"]
	if sel == "" {
		sel = "auto"
	}
	custom := parseCustomProtocols(u.field("custom_protocols").editor.Text())
	if sel == "custom" && len(custom) == 0 {
		sel = "auto"
	}
	return sel, custom
}

func (u *UI) protoSave(sel string, custom []string) {
	cycleState["protocol"] = sel
	u.field("custom_protocols").editor.SetText(strings.Join(custom, ","))
	u.persist()
}

func (u *UI) protoChoose(value string) {
	sel, custom := u.protoSelection()
	if value == "custom" && len(custom) == 0 {
		custom = protocolsFor(sel, custom)
		u.protoExpanded = true
	}
	u.protoToast = ""
	u.protoSave(value, custom)
}

func (u *UI) protoToggle(protocols []string, checked bool) {
	sel, custom := u.protoSelection()
	chosen := map[string]bool{}
	for _, p := range protocolsFor(sel, custom) {
		chosen[p] = true
	}
	for _, p := range protocols {
		if checked {
			chosen[p] = true
		} else {
			delete(chosen, p)
		}
	}
	if len(chosen) == 0 {
		u.protoToast = tr(u.lang, "proto_keep_one")
		return
	}
	u.protoToast = ""
	var list []string
	for _, p := range allProtocols() {
		if chosen[p] {
			list = append(list, p)
		}
	}
	u.protoSave("custom", list)
}

func (u *UI) openProtocolPage(returnPage string) {
	u.protoReturn = returnPage
	u.page = "protocol"
	sel, _ := u.protoSelection()
	u.protoExpanded = sel == "custom"
	u.protoToast = ""
}

// markRow: radio (●/○) or checkbox (☑/☐) row like Android preference rows.
func (u *UI) markRow(id, title, summary string, checked, radio, indent, bold bool, action func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.rowBtn(id).Clicked(gtx) && action != nil {
			action()
		}
		return u.rowBtn(id).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			minY := 56
			if indent {
				minY = 40
			}
			gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(minY))
			start := unit.Dp(20)
			if indent {
				start = unit.Dp(36)
			}
			return layout.Inset{Left: start, Right: unit.Dp(20), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					mark, mc := "☐", colText2
					if radio {
						mark = "○"
					}
					if checked {
						mc = colGold
						if radio {
							mark = "●"
						} else {
							mark = "☑"
						}
					}
					titleSize := float32(16)
					if indent {
						titleSize = 15
					}
					return u.row(gtx, layout.Middle,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.label(gtx, titleSize, colFG, title)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if summary == "" {
										return layout.Dimensions{}
									}
									return u.label(gtx, 13, colText2, summary)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx,
								func(gtx layout.Context) layout.Dimensions {
									return u.label(gtx, 20, mc, mark)
								})
						}),
					)
				})
		})
	}
}

func (u *UI) protocolRows(header layout.Widget) []layout.Widget {
	L := func(k string) string { return tr(u.lang, k) }
	sel, custom := u.protoSelection()
	shown := map[string]bool{}
	for _, p := range protocolsFor(sel, custom) {
		shown[p] = true
	}
	rows := []layout.Widget{header, u.categoryRow(L("proto_how"))}
	presets := []struct{ v, name, sum string }{
		{"auto", "proto_auto", "proto_sum_auto"},
		{"direct", "proto_direct", "proto_sum_direct"},
		{"cdn_fronting", "proto_cdn", "proto_sum_cdn"},
		{"conduit", "proto_conduit", "proto_sum_conduit"},
	}
	for _, pr := range presets {
		pr := pr
		rows = append(rows, u.markRow("proto_"+pr.v, L(pr.name), L(pr.sum), sel == pr.v, true, false, false,
			func() { u.protoChoose(pr.v) }))
	}
	customSum := L("proto_sum_custom")
	if len(custom) == 1 {
		customSum = fmt.Sprintf(L("proto_sum_custom_one"), 1)
	} else if len(custom) > 1 {
		customSum = fmt.Sprintf(L("proto_sum_custom_many"), len(custom))
	}
	rows = append(rows, u.markRow("proto_custom", L("proto_custom"), customSum, sel == "custom", true, false, false,
		func() { u.protoChoose("custom") }))

	toggleTitle := L("proto_show")
	if u.protoExpanded {
		toggleTitle = L("proto_hide")
	}
	rows = append(rows, u.prefRow("proto_toggle", toggleTitle, L("proto_toggle_sum"), func() {
		u.protoExpanded = !u.protoExpanded
	}))
	if u.protoToast != "" {
		rows = append(rows, u.emptyRow(u.protoToast))
	}
	if !u.protoExpanded {
		return rows
	}
	note := L("proto_warning")
	if sel == "auto" {
		note = L("proto_auto_note")
	}
	rows = append(rows, u.emptyRow(note))
	for _, fam := range protoFamilies {
		fam := fam
		ticked := 0
		for _, p := range fam.protocols {
			if shown[p] {
				ticked++
			}
		}
		all := ticked == len(fam.protocols)
		rows = append(rows, u.markRow("fam_"+fam.titleKey, L(fam.titleKey),
			fmt.Sprintf(L("proto_group_count"), ticked, len(fam.protocols)), all, false, false, true,
			func() { u.protoToggle(fam.protocols, !all) }))
		for _, p := range fam.protocols {
			p := p
			name := p
			if k := friendlyNameKey(p); k != "" {
				name = L(k)
			}
			rows = append(rows, u.markRow("p_"+p, name, p, shown[p], false, true, false,
				func() { u.protoToggle([]string{p}, !shown[p]) }))
		}
	}
	return rows
}

func init() {
	fa := map[string]string{
		"proto_how": "روش اتصال", "proto_auto": "خودکار (پیشنهادی)", "proto_direct": "اتصال مستقیم",
		"proto_cdn": "فرانتینگ CDN", "proto_conduit": "رله‌های Conduit", "proto_custom": "سفارشی",
		"proto_sum_auto":       "خودکار - برنامه بهترین پروتکل را انتخاب می‌کند، از جمله فرانتینگ CDN",
		"proto_sum_direct":     "مستقیم - پروتکل‌های مستقیم سرور و فرانتینگ CDN را امتحان می‌کند",
		"proto_sum_cdn":        "فرانتینگ CDN - فقط از فرانتینگ CDN استفاده می‌کند",
		"proto_sum_conduit":    "Conduit - اتصال از طریق رله‌های داوطلب (پروکسی‌های کشورهای سانسورشده مسدود هستند)",
		"proto_sum_custom":     "فقط پروتکل‌هایی که پایین تیک می‌زنید",
		"proto_sum_custom_one": "فقط %d پروتکل تیک‌خورده شما", "proto_sum_custom_many": "فقط %d پروتکل تیک‌خورده شما",
		"proto_show": "نمایش تک‌تک پروتکل‌ها (پیشرفته)", "proto_hide": "پنهان کردن تک‌تک پروتکل‌ها",
		"proto_toggle_sum":  "برای کاربران حرفه‌ای. تغییر هر تیک، حالت را به سفارشی می‌برد",
		"proto_auto_note":   "در حالت خودکار، برنامه از میان همه این‌ها انتخاب می‌کند. تیک هر کدام را بردارید تا فهرست خودتان را بسازید.",
		"proto_warning":     "فقط پروتکل‌های تیک‌خورده استفاده می‌شوند. اگر هیچ‌کدام در شبکه شما کار نکنند، برنامه وصل نمی‌شود. اگر رله‌های Conduit تیک خورده باشند، سرور ممکن است فهرست را تغییر دهد.",
		"proto_keep_one":    "دست‌کم یک پروتکل را تیک‌دار نگه دارید",
		"proto_group_count": "%d از %d تیک‌خورده",
		"fam_direct":        "مستقیم به سرور", "fam_fronted": "فرانتینگ دامنه", "fam_cdn": "فرانتینگ CDN", "fam_conduit": "رله‌های Conduit",
		"pn_ssh": "SSH ساده", "pn_ossh": "SSH مبهم‌شده", "pn_tls": "شبیه وب‌سایت (TLS)", "pn_quic": "QUIC (روی UDP)",
		"pn_ss": "شدوساکس", "pn_web_http": "تونل وب (HTTP)", "pn_web_https": "تونل وب (HTTPS)",
		"pn_web_ticket": "تونل وب (HTTPS، تیکت نشست)", "pn_over_https": "از طریق HTTPS", "pn_over_http": "از طریق HTTP",
		"pn_over_quic": "از طریق QUIC", "pn_fronted_https": "فرانتینگ دامنه (HTTPS)",
		"pn_fronted_http": "فرانتینگ دامنه (HTTP)", "pn_fronted_quic": "فرانتینگ دامنه (QUIC)",
		"cdn_desc":  "تنظیمات اختیاری و پیشرفته برای فرانتینگ CDN. این تنظیمات در حالت‌های خودکار، مستقیم و فرانتینگ CDN استفاده می‌شوند.",
		"cdn_ips_t": "ای‌پی‌های لبه CDN", "cdn_ips_s": "ای‌پی‌ها یا CIDRهای اضافی لبه CDN؛ با کاما، فاصله یا خط جدید جدا کنید. پیش از فهرست داخلی امتحان می‌شوند",
		"cdn_sni_t": "نام‌های میزبان SNI برای CDN", "cdn_sni_s": "نام‌های میزبان SNI اضافی؛ با کاما، فاصله یا خط جدید جدا کنید. حالت‌های بدون SNI هم امتحان می‌شوند",
		"conduit_desc": "نحوه اتصال برنامه از طریق رله‌های داوطلبانه (Conduit) را تنظیم کنید. Conduit‌ها توسط داوطلبان اجرا می‌شوند تا به کاربران در مناطق سانسورشده کمک کنند به اینترنت دسترسی پیدا کنند.",
		"conduit_sum":  "انتخاب کنید از طریق کدام Conduit‌ها متصل شوید",
		"conduit_auto": "خودکار (پیشنهادی)", "conduit_shiro": "Conduit‌های شیر و خورشید", "conduit_public": "Conduit‌های عمومی",
		"conduit_sum_auto":  "خودکار - ابتدا Conduit‌های شیر و خورشید را امتحان می‌کند، سپس در صورت عدم اتصال در مدت زمان تعیین شده، به Conduit‌های عمومی منتقل می‌شود",
		"conduit_sum_shiro": "فقط Conduit‌های اختصاصی شیر و خورشید", "conduit_sum_public": "فقط Conduit‌های عمومی",
		"conduit_timeout_t": "مهلت زمانی جایگزینی", "conduit_timeout_s": "مدت انتظار قبل از امتحان حالت بعدی (فقط در حالت خودکار)",
		"conduit_wait": "%s صبر کنید قبل از تغییر به حالت بعدی",
		"ct_2":         "۲ دقیقه", "ct_3": "۳ دقیقه (پیشنهادی)", "ct_5": "۵ دقیقه", "ct_10": "۱۰ دقیقه",
		"reject_sum":      "مسدود کردن ایستگاه‌های Conduit واقع در ایران، چین، روسیه و سایر کشورهای سانسورشده",
		"beast_on":        "اتصال تهاجمی: همه پروتکل‌ها را روی هر سرور امتحان می‌کند",
		"beast_off":       "اتصال عادی: پروتکل‌ها را به‌صورت تصادفی برای هر سرور انتخاب می‌کند",
		"beast_workers_t": "تلاش‌های هم‌زمان", "beast_workers_s": "تعداد تلاش‌های اتصال هم‌زمان. پیش‌فرض ۳۰.",
		"beast_high":      "زیاد: هنگام اتصال باتری و اینترنت بیشتری مصرف می‌کند.",
		"beast_very_high": "خیلی زیاد: ممکن است باتری را سریع خالی کند، مودم را از کار بیندازد یا اینترنت شما کند شود.",
	}
	en := map[string]string{
		"proto_how": "How to connect", "proto_auto": "Auto (Recommended)", "proto_direct": "Direct Connection",
		"proto_cdn": "CDN Fronting", "proto_conduit": "Conduit Relays", "proto_custom": "Custom",
		"proto_sum_auto":       "Auto - The app chooses the best protocol, including CDN fronting",
		"proto_sum_direct":     "Direct - Try direct server protocols and CDN fronting",
		"proto_sum_cdn":        "CDN Fronting - Use CDN fronting only",
		"proto_sum_conduit":    "Conduit - Connect via volunteer relays (censored country proxies are blocked)",
		"proto_sum_custom":     "Only the protocols you tick below",
		"proto_sum_custom_one": "Only your %d ticked protocol", "proto_sum_custom_many": "Only your %d ticked protocols",
		"proto_show": "Show individual protocols (advanced)", "proto_hide": "Hide individual protocols",
		"proto_toggle_sum":  "For experts. Changing any tick switches to Custom",
		"proto_auto_note":   "Auto lets the app choose among all of these. Untick any to make your own list.",
		"proto_warning":     "Only the ticked protocols are used. If none of them work on your network, the app will not connect. With Conduit relays ticked, the server may still adjust the list.",
		"proto_keep_one":    "Keep at least one protocol ticked",
		"proto_group_count": "%d of %d ticked",
		"fam_direct":        "Direct to server", "fam_fronted": "Domain fronted", "fam_cdn": "CDN fronted", "fam_conduit": "Conduit relays",
		"pn_ssh": "Plain SSH", "pn_ossh": "Obfuscated SSH", "pn_tls": "Looks like a website (TLS)", "pn_quic": "QUIC (over UDP)",
		"pn_ss": "Shadowsocks", "pn_web_http": "Web tunnel (HTTP)", "pn_web_https": "Web tunnel (HTTPS)",
		"pn_web_ticket": "Web tunnel (HTTPS, session ticket)", "pn_over_https": "Over HTTPS", "pn_over_http": "Over HTTP",
		"pn_over_quic": "Over QUIC", "pn_fronted_https": "Domain fronted (HTTPS)",
		"pn_fronted_http": "Domain fronted (HTTP)", "pn_fronted_quic": "Domain fronted (QUIC)",
		"cdn_desc":  "Optional expert overrides for CDN fronting. These settings are used in Auto, Direct, and CDN Fronting modes.",
		"cdn_ips_t": "CDN edge IPs", "cdn_ips_s": "Optional extra CDN edge IPs or CIDRs separated by commas, spaces, or new lines. Tried before the built-in list.",
		"cdn_sni_t": "CDN SNI hostnames", "cdn_sni_s": "Optional extra SNI hostnames separated by commas, spaces, or new lines. No-SNI variants are also tested.",
		"conduit_desc": "Configure how the app connects through volunteer relay conduits. Conduits are run by volunteers to help users in censored regions access the internet.",
		"conduit_sum":  "Choose which conduits to connect through",
		"conduit_auto": "Auto (Recommended)", "conduit_shiro": "Shir o Khorshid Conduits", "conduit_public": "Public Conduits",
		"conduit_sum_auto":  "Auto - First tries Shir o Khorshid conduits, then falls back to public conduits if no connection is made within the timeout period",
		"conduit_sum_shiro": "Dedicated Shir o Khorshid conduits only", "conduit_sum_public": "Public conduits only",
		"conduit_timeout_t": "Fallback Timeout", "conduit_timeout_s": "How long to wait before trying the next conduit mode (Auto mode only)",
		"conduit_wait": "Wait %s before falling back to the next mode",
		"ct_2":         "2 minutes", "ct_3": "3 minutes (Recommended)", "ct_5": "5 minutes", "ct_10": "10 minutes",
		"reject_sum":      "Block Conduit stations located in Iran, China, Russia, and other censored countries",
		"beast_on":        "Aggressive connection: tries all protocols on every server",
		"beast_off":       "Normal connection: randomly selects protocols per server",
		"beast_workers_t": "Parallel attempts", "beast_workers_s": "Connection attempts run at the same time. Default 30.",
		"beast_high":      "High: uses more battery and data while connecting.",
		"beast_very_high": "Very high: may drain battery, overload Wi-Fi routers or get your connection slowed down.",
	}
	for k, v := range fa {
		stringsTable["fa"][k] = v
	}
	for k, v := range en {
		stringsTable["en"][k] = v
	}
}
