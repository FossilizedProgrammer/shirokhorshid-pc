# شیر و خورشید — نسخه دسکتاپ (لینوکس + ویندوز) — v27

[English](README.md) · [Русский](README.ru.md) · [中文](README.zh.md) · [Español](README.es.md)

نسخه دسکتاپ برنامه اندرویدی
[شیر و خورشید](https://github.com/shirokhorshid/shirokhorshid-android)
(کلاینت غیررسمی سایفون، GPL-3.0) با Go و Gio. برای هر سیستم‌عامل یک باینری
مستقل؛ هسته سایفون
([shirokhorshid/psiphon-tunnel-core](https://github.com/shirokhorshid/psiphon-tunnel-core))
و [zeptun](https://github.com/Noisemux/zeptun) داخل خود باینری جاسازی شده‌اند
و در اولین اجرا به پوشه کانفیگ استخراج می‌شوند. نصب جداگانه لازم نیست.

مسیر اتصال: **هسته Psiphon ← SOCKS5 محلی ← zeptun (TUN) ← VPN سیستمی**.
حالت دوم، **فقط پروکسی**، پروکسی SOCKS5/HTTP محلی را بدون تغییر مسیرهای
سیستم و بدون دسترسی مدیر در دسترس می‌گذارد.

ظاهر، پیش‌فرض‌ها و نحوه اتصال مثل برنامه اندروید است: اتصال یک‌کلیکی با
مقادیر پیش‌فرض اندروید، پین و تاریخچه سرورها، پریست‌های پروتکل اتصال
(خودکار / مستقیم / فرانتینگ CDN / Conduit / سفارشی)، حالت Beast با تلاش‌های
هم‌زمان، بازگشت Conduit به عمومی و رد پروکسی‌های کشورهای سانسورشده.
زبان رابط کاربری به‌صورت پیش‌فرض انگلیسی است؛ فارسی، روسی، چینی و اسپانیایی
از «گزینه‌ها ← گزینه‌های بیشتر ← زبان» قابل انتخاب‌اند.

## تازه‌های نسخه ۲۶

- بسته فقط فایل‌های همین نسخه را دارد.
- README اصلی انگلیسی است و نسخه‌های جداگانه فارسی، روسی، چینی و اسپانیایی دارد.
- رابط برنامه حالا روسی، چینی و اسپانیایی را هم پشتیبانی می‌کند
  (علاوه بر انگلیسی و فارسی).

## اجرا

```
# لینوکس (بدون sudo اجرا کن؛ هنگام اتصال رمز مدیر برای zeptun خواسته می‌شود)
./shir-o-khorshid-linux-amd64
# ویندوز: راست‌کلیک ← Run as administrator (Wintun + مسیرها)
shir-o-khorshid-windows-amd64.exe
```

حالت‌های بدون GUI برای تست: `--version`، `--check` (موارد گمشده هسته)،
`--print-core-config` (کانفیگ JSON تولیدی).
تنظیمات: `~/.config/shir-o-khorshid/settings.json` (لینوکس) /
`%APPDATA%\ShirOKhorshid\settings.json` (ویندوز)، با دسترسی 0600.
لاگ: `~/.config/shir-o-khorshid/shir-o-khorshid.log`
(ویندوز: `%APPDATA%\ShirOKhorshid\shir-o-khorshid.log`).

در لینوکس برنامه فایل desktop و آیکونش را در `~/.local/share` نصب می‌کند تا
تسک‌بار/داک در گنوم، میت، KDE، XFCE و بقیه، هم در Wayland و هم X11، آیکون
برنامه را نشان دهد. اگر محیط دسکتاپ سینی سیستم نداشته باشد، برنامه بدون آن
کار می‌کند.

## به‌روزرسانی

برنامه هنگام شروع آخرین ریلیز مخزن
[FossilizedProgrammer/shirokhorshid-pc](https://github.com/FossilizedProgrammer/shirokhorshid-pc)
را در گیت‌هاب بررسی می‌کند و اگر نسخه جدیدی باشد داخل برنامه اطلاع می‌دهد؛
دکمه «دانلود به‌روزرسانی» صفحه ریلیز را باز می‌کند. بررسی دستی از
«گزینه‌ها ← بررسی به‌روزرسانی» ممکن است. برنامه خودش چیزی دانلود یا نصب نمی‌کند.

## ساخت از سورس

پیش‌نیاز: Go 1.26+؛ روی لینوکس برای Gio:
`libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev gcc pkg-config`

```
sh scripts/fetch-engines.sh   # ساخت هسته از سورس + دانلود zeptun رسمی
sh scripts/build.sh           # dist/shir-o-khorshid-{linux,windows}-amd64
```

یا با GitHub Actions (`.github/workflows/build.yml`). زیپ تحویلی شامل
باینری‌های آماده است؛ سورس داخل زیپ بدون `assets/bin` است (حجم) و اسکریپت
بالا آن‌ها را دوباره می‌سازد/می‌گیرد.

## مجوز

این پروژه مشتق **GPL-3.0** است (فایل LICENSE) — بر اساس شیر و خورشید و
سایفون (هر دو GPL-3.0). zeptun مجوز MIT دارد و wintun.dll مجوز خودش را.
فونت‌های Noto Sans Arabic و Noto Sans SC (زیرمجموعه) مجوز OFL-1.1 دارند.

## تست‌شده / تست‌نشده

تست‌شده: تست‌های واحد Go، بیلد هر دو باینری، اجرای GUI لینوکس زیر Xvfb،
`--version` و `--check` و اتصال واقعی روی فیلترینگ شدید (از نسخه ۲۳ به بعد).
تست‌نشده اینجا: اجرای باینری ویندوز روی ماشین واقعی ویندوز
(فقط کراس‌کامپایل و بررسی PE).
