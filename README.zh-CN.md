<div align="center">

<img src="assets/logo.jpg" alt="AgyConnect v2 — Google Antigravity 代理、Anti-DPI VPN 与多账号切换器" width="132" />

# AgyConnect v2

**修复 Google Antigravity (`agy` CLI 与桌面端) 的 `UNSUPPORTED_LOCATION` 与地区限制**  
*选择性 MITM 代理 • 内置支持 Anti-DPI 的 Xray/V2Ray VPN • 原子级多账号切换器*

[![Latest Release](https://img.shields.io/github/v/release/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Release&color=2EA44F)](https://github.com/javadSharifi/AgyConnect/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Build: Static CGO=0](https://img.shields.io/badge/Build-Single%20Static%20Binary-2EA44F?style=flat-square)](INVARIANTS.md)
[![Windows](https://img.shields.io/badge/Windows-PC%20%7C%20ARM64-0078D6?style=flat-square&logo=windows&logoColor=white)](#-windows)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%7C%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](#-macos)
[![Linux](https://img.shields.io/badge/Linux-PC%20%7C%20ARM64%20%7C%20VPS-FCC624?style=flat-square&logo=linux&logoColor=black)](#-linux--vps)
[![Telegram](https://img.shields.io/badge/Telegram-Support%20Group-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/+oaiLS5lL1bk3OTk0)
[![GitHub Stars](https://img.shields.io/github/stars/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Stars)](https://github.com/javadSharifi/AgyConnect)

**语言:** 🇬🇧 [English](README.md) • 🇮🇷 [فارسی](README.fa.md) • 🇷🇺 [Русский](README.ru.md) • 🇨🇳 [简体中文](README.zh-CN.md) • 🇹🇷 [Türkçe](README.tr.md) • 🇸🇦 [العربية](README.ar.md)

**项目文档:** [文档主页与 `llms.txt`](https://javadsharifi.github.io/AgyConnect/) • [Go 参考 (`pkg.go.dev`)](https://pkg.go.dev/github.com/javadSharifi/AgyConnect/v2)

</div>

> **什么是 AgyConnect v2？**  
> **AgyConnect** 是一款基于 Go (`CGO_ENABLED=0`) 的单文件工具，支持 **macOS、Windows 与 Linux**，为 **Google Antigravity**（`agy` CLI 与桌面端）、**Gemini API** 及 **Google AI Studio** 提供选择性局部 MITM 代理、内置 **Xray/V2Ray Anti-DPI VPN** 与 **4 存储原子多账号切换器**，可解决 `UNSUPPORTED_LOCATION`、`"User location is not supported for the API use"`、`HTTP 403`、`400 FAILED_PRECONDITION` 与 `Error 1008` 等地区限制问题。

---

<div align="center">
  <img src="assets/dashboard.jpg" alt="AgyConnect v2 Web 控制中心 — 仪表盘、VPN 节点池与多账号切换" width="900" />
</div>

---

## 快速下载与安装

在下方选择您的操作系统，几秒钟内即可启动 **AgyConnect v2** — **无需安装 Python 或 OpenSSL**。

| 操作系统与架构 | 直接下载 | 适用设备 |
| :--- | :--- | :--- |
| 🪟 **Windows (64-bit)** | [⬇️ **下载 Windows 版**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) | Windows 10 / 11 (`amd64` — 安装包；[便携版 `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe)) |
| 🪟 **Windows (ARM64)** | [⬇️ **下载 Windows ARM64 版**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) | Surface Pro X 与 Snapdragon (`arm64` — 安装包；[便携版 `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) |
| 🍎 **macOS (Apple Silicon)** | [⬇️ **下载 macOS 版**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) | Apple Silicon Mac (`arm64` — `.dmg`) |
| 🍎 **macOS (Intel)** | [⬇️ **下载 macOS Intel 版**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) | Intel 处理器 Mac (`amd64` — `.dmg`) |
| 🐧 **Linux (64-bit)** | [⬇️ **下载 Linux 版**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) | 桌面端与 VPS (`amd64`) |
| 🐧 **Linux (ARM64)** | [⬇️ **下载 Linux ARM64 版**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz) | 树莓派与 ARM64 服务器 (`arm64`) |

> 所有版本（包括 macOS `.zip` 压缩包）均可在 [**GitHub Releases**](https://github.com/javadSharifi/AgyConnect/releases/latest) 页面获取。

### 🪟 Windows
1. **安装版（Setup — 推荐）：** 下载 [**`AgyConnect-Windows-PC-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe)（ARM64 请下载 [**`AgyConnect-Windows-Snapdragon-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe)）安装并创建桌面与开始菜单快捷方式。
2. **便携版（Portable）：** 下载 [**`AgyConnect-Windows-PC.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe)（或 [**`AgyConnect-Windows-Snapdragon.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)）并**双击运行**，程序将启动后台代理并自动打开 **Web 控制中心**。

### 🍎 macOS
**方式 A — 一键终端安装（推荐 — 自动处理 Gatekeeper 签名）：**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**方式 B — DMG 安装包（Releases 中也提供 `.zip`）：**
1. 下载 [**`AgyConnect-macOS-M-Series.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg)（Intel Mac 请下载 [**`AgyConnect-macOS-Intel.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg)）。
2. 打开 `.dmg` 并将 **`AgyConnect.app`** 拖入 **`Applications`**，或双击 **`Install-Mac.command`** *（首次运行如遇系统提示：右键点击 → **打开**）*。
3. 安装脚本会自动清除隔离属性、签名并安装 `agyconnect`，创建 `~/Applications/AgyConnect.app` 快捷方式并打开 Web 控制中心。

### 🐧 Linux & VPS
**方式 A — 一键安装（支持桌面端与无界面 VPS）：**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**方式 B — 下载压缩包：**
1. 下载并解压 [**`AgyConnect-Linux-PC.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz)（ARM64 请下载 [**`AgyConnect-Linux-ARM.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz)）。
2. 运行 **`Install-Linux.sh`**（或 `Start-Linux.sh`）安装程序并创建桌面快捷方式。

> **如果 AgyConnect 帮您解决了 `UNSUPPORTED_LOCATION` 错误，欢迎在 GitHub 上点个 [⭐ Star](https://github.com/javadSharifi/AgyConnect) 支持我们 — 这完全免费，也能让更多开发者更快找到解决方法！**

---

## 目录

- [快速下载与安装](#快速下载与安装)
- [为什么选择 AgyConnect v2？](#为什么选择-agyconnect-v2)
- [工作原理（架构）](#工作原理架构)
- [Web 控制中心与终端仪表盘](#web-控制中心与终端仪表盘)
- [完整 CLI 命令参考](#完整-cli-命令参考)
- [配置与文件路径](#配置与文件路径)
- [安全与隐私](#安全与隐私)
- [常见问题 (FAQ)](#常见问题-faq)
- [从源码构建](#从源码构建)
- [贡献、安全与社区](#贡献安全与社区)

---

## 为什么选择 AgyConnect v2？

**AgyConnect v2** 使用纯 Go (`CGO_ENABLED=0`) 从零重写为单个静态二进制文件，并内置 Web UI，彻底解决在受限网络或多账号环境下使用 **Google Antigravity**（桌面端与 `agy` CLI）的三大痛点：

| 问题 / 错误 | 原因 | AgyConnect v2 的解决方案 |
| :--- | :--- | :--- |
| **`UNSUPPORTED_LOCATION` / 免费版资格受限** | Google Antigravity 通过 CloudCode 的 `loadCodeAssist` 响应中的 `ineligibleTiers` / `ineligible_tiers` 检查地区和资格。 | 运行本地选择性 MITM 代理（`127.0.0.1:8899`，备选 `8899..8909`），使用本地生成的根证书自动剥离 `/v1internal:loadCodeAssist` 响应中的 `ineligibleTiers` 与 `ineligible_tiers`（支持 `gzip`、`deflate`、`identity`）。 |
| **全流量 MITM 代理的隐私担忧** | 普通 MITM 代理会解密设备上的所有 HTTPS 流量。 | **严格 3 域名白名单：** 仅解密 `443` 端口上的 `daily-cloudcode-pa.googleapis.com`、`cloudcode-pa.googleapis.com` 和 `autopush-cloudcode-pa.googleapis.com`。其他所有流量均直接以原始 TCP 透传，绝不解密。 |
| **VPN / 代理节点失效或被屏蔽** | 许多公共 V2Ray/代理节点无法连接 Google 接口或中途断连。 | 内置 **Xray-core** 批量测速器，直接针对 **Antigravity**、**Gemini API** 和 **Google AI Studio** 测试 `vless://`、`vmess://`、`trojan://`、`ss://`、`socks5://`、`http://`、Base64 订阅及免费预设源（`top100`、`verified`、`fast`、`secure` 等），并附带出口 Geo-IP 与 Cloudflare 测速。 |
| **无需第三方 VPN 客户端 + 自动故障转移** | 外部 VPN 客户端与本地代理共存容易导致端口冲突或断流。 | 内置 **VPN Supervisor** 自动对健康节点排序、连接最快节点、持续监控隧道健康度、检测冲突的 TUN 网卡（`172.19.0.*`、`198.18.*`、`198.19.*`），并在断线时自动切换备用节点。 |
| **DPI / TLS 限速与 Clean-IP 路由** | 受限网络会干扰 TLS 握手或封锁服务器 IP。 | 内置 **Anti-DPI** 配置（`chrome` uTLS 指纹、`h2`/`http/1.1` ALPN、`FragProxy` TLS 分片）以及 `--base` **Clean-IP / 链式代理**支持。 |
| **切换账号导致会话损坏** | Antigravity 将认证状态分散存储在系统多个位置，手动复制容易破坏令牌。 | **4-Store 原子切换器**在操作系统文件锁保护下同步系统 Keyring（`go-keyring-base64:`）、`.gemini` 文件、`app_storage.json` 与 SQLite `state.vscdb`，支持 Windows DPAPI / POSIX `0600` 权限保护及 `.rollback.json` 自动回滚。 |
| **无界面 Linux / SSH / VPS 使用** | 纯图形界面工具无法在远程服务器或 SSH 会话中运行。 | 自动检测无界面环境（`DISPLAY`/`WAYLAND_DISPLAY` 为空、存在 `SSH_CONNECTION`/`SSH_TTY` 或 `AGY_HEADLESS=1`），提供完整 CLI 控制（`up`、`scan --connect`、`exec -- agy`、`account`、`web`）。 |

---

## 工作原理（架构）

```mermaid
flowchart LR
    App["Antigravity Desktop / agy CLI"] -->|"HTTPS / Proxy (127.0.0.1:8899)"| Proxy["Selective MITM Proxy"]
    Proxy -->|"仅 3 个 CloudCode 域名\n(剥离 ineligibleTiers)"| Upstream
    Proxy -->|"所有其他域名\n(原始 TCP 透传)"| Upstream
    Upstream["上游路由\n(直连或内置 Xray VPN)"] -->|"可选 Anti-DPI / Clean IP"| Internet["Google CloudCode / Gemini / AI Studio"]
    Sup["VPN Supervisor\n(健康监控 + 自动故障转移)"] -.->|"热重载上游"| Proxy
    Web["内置 Web UI & REST API\n(127.0.0.1:8990)"] -.->|"Session Token / 密码认证"| Proxy
    Web -.->|"管理节点池与账号"| Sup
```

---

## Web 控制中心与终端仪表盘

在桌面系统上直接运行 `agyconnect`（不带子命令）会启动代理守护进程，在浏览器打开内置 Web UI `http://127.0.0.1:8990/?token=<session-token>`（若 `8990` 被占用则自动使用临时端口），并显示**实时终端仪表盘**，支持快捷键操作（`[O]` 打开浏览器、`[C]` 复制 Web UI 地址、`[P]` 复制代理地址、`[R]` 刷新、`[Q]` 退出）。

Web UI 包含 4 个核心标签页：

1. **Dashboard（仪表盘）：** 实时显示 **Local MITM Proxy**（端口、CA 状态、关联的 Antigravity 进程）、**Built-in VPN & Exit IP**、**当前活跃账号**（含套餐等级与剩余额度）、**VPN 节点池**及 **Antigravity / Gemini 接口连通性**。
2. **VPN & Scanner（VPN 与测速）：** 扫描免费预设源、粘贴订阅链接或手动输入 `vless://` / `vmess://` / `trojan://` / `ss://` / `socks5://` / `http://` 链接、开启 **Anti-DPI**、测速并一键切换节点。
3. **Accounts（多账号管理）：** 保存当前登录会话快照、查看各 Google 账号的**套餐等级与剩余额度**、检测多存储区身份冲突，并在切换或删除失败时自动回滚。
4. **Diagnostics & Updates（诊断与更新）：** 运行系统诊断（`doctor`）、下载/更新官方 **Xray-core**（SHA-256 校验并显示实时进度）、查看实时日志以及检查并应用版本更新。

### 远程 / VPS 访问 Web UI
- **通过 SSH 隧道（VPS 推荐）：**
  ```bash
  agyconnect web --no-browser
  # 然后在本地电脑执行：
  ssh -N -L 8990:127.0.0.1:8990 user@your-vps
  ```
- **直接远程绑定（必须设置密码）：**
  ```bash
  agyconnect web --listen 0.0.0.0:8990 --password "your-strong-password"
  ```
  *（非本地回环地址若未指定 `--password` 将拒绝启动。）*

---

## 完整 CLI 命令参考

### CLI 分步使用教程

**1. 通过 CLI 一键安装（macOS / Linux / VPS）：**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
```
*（Windows 用户请下载 `AgyConnect-Windows-PC.exe`，在 PowerShell/CMD 中运行或加入 `PATH`。）*

**2. 交互式编号 CLI 模式（输入 `1`、`2`、`3`、`4` ... 在各模块间切换）：**
```bash
agyconnect menu
```
*（在无界面 Linux / SSH 服务器上直接运行 `agyconnect` 会自动进入此编号菜单。）*  
只需输入对应数字即可切换功能模块：
- `1` — **Quick Connect**（测速并连接最快 VPN）
- `2` — **VPN Servers**（切换节点 / 下一个 / 关闭 / 导入配置）
- `3` — **Accounts**（切换账号 / 查看 5 小时与每周额度 / 最佳额度）
- `4` — **Proxy & IP**（启动 / 停止 / 检测 IP / 诊断 `doctor`）
- `5` — **Run Command via Proxy**（运行 `exec -- agy`）
- `6` — **Web UI**（无浏览器启动 `--no-browser`）

**3. 或直接使用 CLI 子命令：**
```bash
# 检查系统环境、CA 证书以及 Google / Antigravity 的连通性
agyconnect doctor
agyconnect check-ip

# （可选）安装 Xray-core 并自动连接最快的免费 VPN 节点
agyconnect install-xray
agyconnect scan --connect

# 启动本地 MITM 代理并运行 Antigravity（或直接代理任意 CLI 命令）
agyconnect up --launch
agyconnect exec -- agy

# 安全地保存、查询额度并切换 Google 账号
agyconnect account save work
agyconnect account list
agyconnect account quota
agyconnect account switch work
```

> **提示：** 在桌面端不带参数运行 `agyconnect` 可打开**实时终端仪表盘**。

### 全局参数
- `--port <int>` — 首选本地 MITM 代理端口（默认：`8899`，或环境变量 `AGY_PROXY_PORT`）。
- `--dir <path>` — 自定义状态目录（默认：`AGY_PROXY_DIR` 或 `~/.config/agy-proxy`）。

### 核心与代理命令
| 命令 | 说明 | 常用参数与示例 |
| :--- | :--- | :--- |
| `agyconnect` | 启动代理 + Web UI + 实时终端仪表盘（桌面端）、交互式菜单（无界面 TTY）或状态摘要 | `agyconnect` |
| `agyconnect menu` | 打开编号交互式 CLI 菜单 | `agyconnect menu` |
| `agyconnect up` | 在后台启动代理守护进程 | `--launch`（启动 Antigravity），`--service`（开启开机自启） |
| `agyconnect down` | 停止代理守护进程、监听器及托管 VPN 隧道 | `agyconnect down` |
| `agyconnect status` | 查看代理、VPN、系统服务及当前账号状态 | `agyconnect status` |
| `agyconnect doctor` | 运行完整系统、CA 证书、端口与存储诊断 | `agyconnect doctor` |
| `agyconnect check-ip` | 检测 Google 连通性、Antigravity 接口与出口地区 | `--proxy <url>` |
| `agyconnect exec -- <cmd>` | 在注入了 `agyconnect` 代理与 CA 环境变量的环境下运行任意命令 | `agyconnect exec -- agy` |
| `agyconnect proxy` | 在前台运行选择性 MITM 代理 + VPN Supervisor | `--strict-port`、`--upstream <url>` |
| `agyconnect watch` | 在前台运行 Antigravity 自动附加监听器 | `agyconnect watch` |
| `agyconnect web` | 启动内置 Web UI 服务器 | `--listen 127.0.0.1:8990`、`--password <pass>`、`--no-browser` |
| `agyconnect install-xray` | 下载并校验官方 Xray-core 二进制文件 (SHA-256) | `--proxy <url>` |
| `agyconnect update` | 检查（并可选应用）GitHub Releases 更新 | `--apply`、`--proxy <url>` |
| `agyconnect version` | 打印版本号与 Git 提交哈希 | `agyconnect version` |

### 测速与内置 VPN 命令
```bash
# 扫描默认免费预设节点并自动连接最快的节点
agyconnect scan --connect

# 扫描指定预设源、自定义并发数并导出可用链接
agyconnect scan --source top100 --concurrency 16 --top 5 --out healthy.txt --format links

# 使用基础配置进行 Clean-IP / 链式代理扫描
agyconnect scan clean_ips.txt --base "vless://..." --anti-dpi --connect

# 管理内置 VPN 节点池
agyconnect vpn status               # 列出节点池与当前活跃节点
agyconnect vpn setup <links-or-url> # 保存链接或订阅到节点池并连接
agyconnect vpn switch 2             # 切换到第 2 个节点（从 1 开始）
agyconnect vpn next                 # 切换到节点池中的下一个备用节点
agyconnect vpn off                  # 关闭内置 VPN
agyconnect vpn clear                # 关闭 VPN 并清空已保存的节点池
```

支持的 `--source` 预设：`default`、`top100`、`verified`、`fast`、`secure`、`all`、`heavy`、`vless`、`vmess`、`trojan`、`ss`。  
支持的 `--format` 导出格式：`links`、`base64`、`json`、`xray`。

### 多账号管理命令
```bash
agyconnect account list                    # 列出已保存账号、当前会话与剩余额度
agyconnect account quota [name]            # 获取剩余额度（--json 输出 JSON）
agyconnect account save [name]             # 保存当前活跃的 Antigravity 会话快照
agyconnect account switch <name>           # 切换账号并重启 Antigravity
agyconnect account switch <name> --no-restart
agyconnect account delete <name>           # 删除已保存的账号
agyconnect account doctor                  # 检查 4 个凭证存储区是否存在冲突
```

---

## 配置与文件路径

| 环境变量 | 用途 | 默认值 |
| :--- | :--- | :--- |
| `AGY_PROXY_DIR` | 自定义 AgyConnect 状态/配置目录 | `~/.config/agy-proxy` |
| `AGY_PROXY_PORT` | 首选本地 MITM 代理端口 | `8899`（备选 `8899..8909`） |
| `AGY_HEADLESS` | 强制开启无界面 CLI 模式 (`1`) | 在无显示器的 Linux 或 SSH 下自动检测 |

所有运行时文件均存储在 `~/.config/agy-proxy/`（或 `AGY_PROXY_DIR`）目录下：
- `ca/` — 本地生成的根证书（`ca.crt`、`ca.key`、`ca-bundle.pem`）及缓存的叶证书（`leaves/`）。
- `accounts/` — 加密或受权限保护的账号快照。
- `bin/` — 已下载并通过 SHA-256 校验的 `xray` 二进制文件。
- `vpn_state.json`、`vpn_runtime.json`、`configs.txt` — 已保存的 VPN 节点池与运行状态。
- `proxy.port`、`proxy.pid`、`proxy.token`、`proxy.log` — 代理守护进程状态与控制令牌（`0600` 权限）。

---

## 安全与隐私

**AgyConnect v2** 基于最小权限、严格流量隔离与仅限本地的密钥管理而设计：

- **严格的 3 域名 MITM 白名单：** 本地代理（`127.0.0.1:8899..8909`）**仅**解密 `443` 端口上的 `daily-cloudcode-pa.googleapis.com`、`cloudcode-pa.googleapis.com` 和 `autopush-cloudcode-pa.googleapis.com`。所有其他域名和端口（网银、个人浏览等）均以原始 TCP 透传，不进行解密。
- **仅限本地的 Root CA：** 根证书与私钥（`ca.key`）在首次运行时于您的设备本地生成，绝不会离开您的设备。
- **受保护的账号与凭据：** JWT/OAuth 令牌在本地离线解码，不产生外部网络请求（仅在显式查询配额时直接请求官方 Google CloudCode API）。账号快照和回滚文件在 Windows 上使用 **Windows DPAPI** 加密，在 macOS/Linux 上使用 `0600` 权限和系统级文件锁进行保护。
- **仅限 Loopback 的 Web 界面与令牌认证：** Web 控制中心默认仅绑定 `127.0.0.1`，并要求每次会话使用随机生成的 32 位十六进制 Bearer 令牌。除非显式提供 `--password`，否则拒绝非本地绑定（`--listen 0.0.0.0:...`）。
- **下载完整性校验（SHA-256）：** 自动更新（`agyconnect update --apply`）、`install.sh` 和 `agyconnect install-xray` 均会对照官方 **SHA-256** 校验和（`checksums.txt` / `.dgst`）验证下载文件。

完整安全架构及漏洞私密披露流程请参阅 [SECURITY.md](SECURITY.md)。

---

## 常见问题 (FAQ)

### AgyConnect v2 如何解决 Google Antigravity 的 `UNSUPPORTED_LOCATION` 与 `"User location is not supported for the API use"`？
当 Antigravity 或 `agy` CLI 请求 Google CloudCode 的 `/v1internal:loadCodeAssist` 接口时，AgyConnect 的本地选择性 MITM 代理会从 JSON 响应中移除 `ineligibleTiers` 和 `ineligible_tiers` 字段，并配合健康的 Clean-IP / Anti-DPI 代理节点转发流量，从而绕过 `HTTP 403`、`400 FAILED_PRECONDITION` 和 `Error 1008` 等地区限制。

### AgyConnect 安全吗？它会解密我所有的 HTTPS 流量吗？
不会。AgyConnect v2 强制执行**严格的 3 域名 MITM 白名单**：仅解密 `443` 端口上的 `daily-cloudcode-pa.googleapis.com`、`cloudcode-pa.googleapis.com` 和 `autopush-cloudcode-pa.googleapis.com`。所有其他域名和端口均通过原始 TCP 直接透传。本地根证书私钥永远不会离开您的设备。详情请参阅 [SECURITY.md](SECURITY.md)。

### 为什么电脑重启后内置 VPN 会自动关闭？
这是刻意的安全设计（详见 [INVARIANTS.md](INVARIANTS.md)）：AgyConnect v2 会在系统重启后自动禁用上一次遗留的 VPN 状态，防止您的系统在开机时进入失效或损坏的代理路由。

### 如何在无界面的 Linux 服务器或 VPS 上使用 AgyConnect？
执行 `curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash` 完成安装，运行 `agyconnect scan --connect`（或 `agyconnect up`），然后通过 `agyconnect exec -- agy` 运行 CLI 命令。如需使用 Web 仪表盘，请运行 `agyconnect web --no-browser` 并通过 SSH 转发 `8990` 端口。

---

## 从源码构建

需要 **Go 1.23+**（CI 使用 **Go 1.25**）：

```bash
# 使用 Go 直接安装
go install github.com/javadSharifi/AgyConnect/v2/cmd/agyconnect@latest

# 或从源码克隆构建
git clone https://github.com/javadSharifi/AgyConnect.git
cd AgyConnect

# 静态检查并运行带竞态检测的测试
make vet
make test

# 为当前系统构建静态二进制文件（输出至 bin/agyconnect）
make build

# 交叉编译全部 6 个平台的发布包（输出至 dist/）
make build-all
```

---

## 贡献、安全与社区

- **参与贡献：** 提交 Pull Request 前请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md) 和 [INVARIANTS.md](INVARIANTS.md)。
- **安全说明：** 有关安全架构和漏洞私密披露流程，请阅读 [SECURITY.md](SECURITY.md)。
- **社区与支持：** 加入我们的 [Telegram 交流群](https://t.me/+oaiLS5lL1bk3OTk0)。
- **开源协议：** 基于 **MIT License** 开源 — 详见 [LICENSE](LICENSE)。

---

## ⭐ 支持项目与 Star 趋势

如果 **AgyConnect v2** 帮您顺利解决了地区限制或更高效地管理 Antigravity 账号，欢迎在 GitHub 上为我们点亮 **⭐ Star**！

[![Star History Chart](https://api.star-history.com/svg?repos=javadSharifi/AgyConnect&type=Date)](https://www.star-history.com/#javadSharifi/AgyConnect&Date)
