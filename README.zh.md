# Shir o Khorshid — 桌面版 (Linux + Windows) — v33

[English](README.md) · [فارسی](README.fa.md) · [Русский](README.ru.md) · [Español](README.es.md)

[Shir o Khorshid](https://github.com/shirokhorshid/shirokhorshid-android)
Android 应用（非官方 Psiphon 客户端，GPL-3.0）的 Go + Gio 桌面版。
每个操作系统一个独立二进制文件：Psiphon 隧道核心
([shirokhorshid/psiphon-tunnel-core](https://github.com/shirokhorshid/psiphon-tunnel-core))
和 [zeptun](https://github.com/Noisemux/zeptun) 都嵌入在二进制文件中，
首次运行时提取到配置文件夹。无需单独安装。

连接路径：**Psiphon 核心 → 本地 SOCKS5 → zeptun (TUN) → 全系统 VPN**。
第二种模式**仅代理**提供本地 SOCKS5/HTTP 代理，不更改系统路由，
也不需要管理员权限。

界面、默认值和连接行为与 Android 应用一致：使用 Android 默认值一键连接、
服务器置顶与历史记录、连接协议预设（自动 / 直接 / CDN 前置 / Conduit / 自定义）、
带并行尝试的 Beast 模式、Conduit 回退，以及拒绝审查国家的代理。
界面语言默认为英语；波斯语、俄语、中文和西班牙语可在
选项 → 更多选项 → 语言 中选择。

## v31 新内容

- 修复上游代理：现在接受 `host:port`、`user:pass@host:port`、
  `host:port:user:pass` 以及 `http://` / `socks5://` / `socks4a://`
  URL（无前缀表示 HTTP，与参考 Android 应用一致）。含特殊字符的
  凭据会自动百分号编码，无效值会在连接前报告而不再静默失效，
  日志中只显示不含凭据的 `scheme://host:port`。

## 运行

```
# Linux（不要用 sudo 运行；连接时会询问 zeptun 的管理员密码）
./shir-o-khorshid-linux-amd64
# Windows：右键 → 以管理员身份运行 (Wintun + 路由)
shir-o-khorshid-windows-amd64.exe
```

用于测试的无 GUI 模式：`--version`、`--check`（核心缺失项）、
`--print-core-config`（生成的核心配置 JSON）。
设置：`~/.config/shir-o-khorshid/settings.json` (Linux) /
`%APPDATA%\ShirOKhorshid\settings.json` (Windows)，权限 0600。
日志：`~/.config/shir-o-khorshid/shir-o-khorshid.log`
(Windows: `%APPDATA%\ShirOKhorshid\shir-o-khorshid.log`)。

在 Linux 上，应用会把 desktop 文件和图标安装到 `~/.local/share`，
使 GNOME、MATE、KDE、XFCE 等环境的任务栏/程序坞在 Wayland 和 X11 下
都能显示应用图标。如果桌面环境没有系统托盘，应用也能正常工作。

## 更新

启动时应用会检查 GitHub 上
[FossilizedProgrammer/shirokhorshid-pc](https://github.com/FossilizedProgrammer/shirokhorshid-pc)
的最新发布，如有新版本会在应用内通知；“下载更新”按钮会打开发布页面。
手动检查在 选项 → 检查更新。应用本身不会下载或安装任何东西。

## 从源码构建

需要 Go 1.26+；Linux 上 Gio 需要：
`libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev gcc pkg-config`

```
sh scripts/fetch-engines.sh   # 从源码构建核心 + 获取官方 zeptun
sh scripts/build.sh           # dist/shir-o-khorshid-{linux,windows}-amd64
```

也可以使用 GitHub Actions (`.github/workflows/build.yml`)。发布 zip
包含现成的二进制文件；zip 内的源码不含 `assets/bin`（体积原因），
上面的脚本会重新构建/获取它们。

## 许可证

本项目是基于 Shir o Khorshid 和 Psiphon（均为 GPL-3.0）的
**GPL-3.0** 衍生作品（见 LICENSE）。zeptun 为 MIT 许可证；
wintun.dll 有其自己的许可证。Noto Sans Arabic 和 Noto Sans SC（子集）
字体采用 SIL Open Font License 1.1。

## 已测试 / 未测试

已测试：Go 单元测试、两个二进制文件的构建、Xvfb 下的 Linux GUI、
`--version` / `--check`，以及在强过滤网络上的真实连接（v23 起）。
此处未测试：在真实 Windows 机器上运行 Windows 二进制文件
（仅交叉编译并检查了 PE）。
