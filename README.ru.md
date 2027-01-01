# Shir o Khorshid — настольная версия (Linux + Windows) — v33

[English](README.md) · [فارسی](README.fa.md) · [中文](README.zh.md) · [Español](README.es.md)

Настольная версия Android-приложения
[Shir o Khorshid](https://github.com/shirokhorshid/shirokhorshid-android)
(неофициальный клиент Psiphon, GPL-3.0) на Go и Gio. Один автономный
бинарный файл для каждой ОС: ядро туннеля Psiphon
([shirokhorshid/psiphon-tunnel-core](https://github.com/shirokhorshid/psiphon-tunnel-core))
и [zeptun](https://github.com/Noisemux/zeptun) встроены в бинарный файл и
извлекаются в папку конфигурации при первом запуске. Отдельная установка не нужна.

Путь подключения: **ядро Psiphon → локальный SOCKS5 → zeptun (TUN) → VPN для всей системы**.
Второй режим, **только прокси**, открывает локальный прокси SOCKS5/HTTP без
изменения системных маршрутов и без прав администратора.

Интерфейс, настройки по умолчанию и поведение подключения повторяют
Android-приложение: подключение в один клик со значениями Android по
умолчанию, закрепление и история серверов, пресеты протокола подключения
(Авто / Прямое / Фронтинг CDN / Conduit / Пользовательский), режим Beast с
параллельными попытками, переход Conduit к публичным и отклонение прокси
цензурируемых стран. Язык интерфейса по умолчанию — английский; персидский,
русский, китайский и испанский выбираются в
Параметры → Дополнительные параметры → Язык.

## Что нового в v31

- Исправлен вышестоящий прокси: теперь принимаются `host:port`,
  `user:pass@host:port`, `host:port:user:pass` и URL
  `http://` / `socks5://` / `socks4a://` (без префикса — HTTP, как в
  эталонном Android-приложении). Учётные данные со спецсимволами
  кодируются автоматически, неверное значение сообщается до
  подключения, а в журнале виден только `scheme://host:port` без
  пароля.

## Запуск

```
# Linux (запускайте без sudo; пароль администратора для zeptun спросят при подключении)
./shir-o-khorshid-linux-amd64
# Windows: правая кнопка → Запуск от имени администратора (Wintun + маршруты)
shir-o-khorshid-windows-amd64.exe
```

Режимы без GUI для тестирования: `--version`, `--check` (недостающие
элементы ядра), `--print-core-config` (сгенерированная конфигурация ядра в JSON).
Настройки: `~/.config/shir-o-khorshid/settings.json` (Linux) /
`%APPDATA%\ShirOKhorshid\settings.json` (Windows), права 0600.
Журнал: `~/.config/shir-o-khorshid/shir-o-khorshid.log`
(Windows: `%APPDATA%\ShirOKhorshid\shir-o-khorshid.log`).

В Linux программа устанавливает свой desktop-файл и значок в
`~/.local/share`, чтобы панель задач/док в GNOME, MATE, KDE, XFCE и других
средах показывала значок программы — и в Wayland, и в X11. Если в среде нет
системного трея, программа просто работает без него.

## Обновления

При запуске программа проверяет последний релиз репозитория
[FossilizedProgrammer/shirokhorshid-pc](https://github.com/FossilizedProgrammer/shirokhorshid-pc)
на GitHub и уведомляет в приложении, если доступна новая версия; кнопка
«Скачать обновление» открывает страницу релиза. Ручная проверка — в
Параметры → Проверить обновления. Программа сама ничего не скачивает и не устанавливает.

## Сборка из исходников

Требуется Go 1.26+; в Linux для Gio:
`libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev gcc pkg-config`

```
sh scripts/fetch-engines.sh   # сборка ядра из исходников + официальный zeptun
sh scripts/build.sh           # dist/shir-o-khorshid-{linux,windows}-amd64
```

Или через GitHub Actions (`.github/workflows/build.yml`). В zip-архиве
релиза есть готовые бинарные файлы; исходники в архиве без `assets/bin`
(размер) — скрипт выше пересобирает/скачивает их.

## Лицензия

Этот проект — производное под **GPL-3.0** (см. LICENSE) на основе
Shir o Khorshid и Psiphon (оба GPL-3.0). zeptun — MIT; у wintun.dll своя
лицензия. Шрифты Noto Sans Arabic и Noto Sans SC (подмножество) — SIL Open
Font License 1.1.

## Протестировано / не протестировано

Протестировано: модульные тесты Go, сборки обоих бинарных файлов, GUI в
Linux под Xvfb, `--version` / `--check` и реальные подключения при сильной
фильтрации (с v23). Здесь не протестировано: запуск бинарного файла Windows
на настоящей машине с Windows (только кросс-компиляция и проверка PE).
