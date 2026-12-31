# v2 → v3: Android fidelity diff list

Closed in v3:
- Navigation: top tabs (connect/settings/logs) → Android bottom nav 80dp,
  4 tabs خانه/آمارها/گزینه‌ها/لاگ, 64×32 gold pill, 24dp icons, 12sp labels, RTL order.
- Toolbar 56dp: app name 18sp + version 13sp (was gold H5 + language button).
- Home: state icon (lock/unlock vector) + 26sp state text centered, meta
  (trying servers / duration · ↑sent · ↓received), lion-and-sun emblem
  184dp from Android repo, state wash top 320dp (gold connecting/green connected).
- Server card: radius 24, margin/padding 12, «اتصال به» + «همه سرورها ›»,
  bolt chip 36×28, «بهترین عملکرد» 18sp + detail, «تغییر ›» region sheet,
  progress track 4dp while connecting, connect button 56dp radius 28 gold
  («اتصال»/«لغو»/«قطع اتصال» neutral when connected). No SOCKS fields on home.
- Statistics tab (new): duration card, total/sent/received, traffic card with
  ۵ دقیقه/۲۴ ساعت chips and Android empty/offline texts; bytes from core
  BytesTransferred notices.
- Options: Android hierarchy سرورها/تنظیمات وی‌پی‌ان/تنظیمات پروکسی/
  گزینه های بیشتر/بررسی به‌روزرسانی/دانلود به‌روزرسانی with pushed subpages,
  back arrow, category headers gold 13sp, rows 56dp title16/summary14,
  gold switches, edit/list dialogs (radius 24), verbatim fa strings.
- More Options order/categories as Android: language, notifications,
  advanced (timeouts/Wi-Fi/MalAware/NFC/protocol/Beast), CDN fronting,
  Conduit, network sharing, appearance, information/about.
- Logs: «پاک کردن لاگ‌ها» action, 12sp rows.
- Window: phone portrait 400×800 default, resizable.
- Defaults = Android: Beast on/30 workers, protocol auto, conduit auto,
  reject censored on, region best, public Psiphon fallback identity so
  one-click connect works with zero settings (Shir values are private
  build secrets; replaceable in Settings).
- Icons: Android vector pathData verbatim; emblem PNG from repo (GPL-3.0).

Remaining unavoidable desktop differences:
- Window chrome/title bar of OS; tray icon instead of Android notification.
- Admin/root elevation prompt instead of Android VPN permission dialog.
- No NFC Bump / per-app routing / disguise launcher icon on desktop
  (rows present like Android, no-op).
- Stats traffic chart: totals/range chips present, no historical graph data yet.
- Shir o Khorshid private EmbeddedValues not public (GitHub secrets);
  public Psiphon fallback identity used until supplied. APK extraction
  not done — option for John to decide.
- Font Noto Sans Arabic bundled vs Android system sans-serif.
