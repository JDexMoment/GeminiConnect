<div align="center">

<img src="assets/logo.jpg" alt="AgyConnect v2 — Google Antigravity Proxy, Anti-DPI VPN & Account Switcher" width="132" />

# AgyConnect v2

**Fix `UNSUPPORTED_LOCATION` & Region Blocks for Google Antigravity (`agy` CLI & Desktop)**  
*Selective MITM Proxy • Built-in Xray/V2Ray VPN with Anti-DPI • Atomic Multi-Account Switcher*

[![Latest Release](https://img.shields.io/github/v/release/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Release&color=2EA44F)](https://github.com/javadSharifi/AgyConnect/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Build: Static CGO=0](https://img.shields.io/badge/Build-Single%20Static%20Binary-2EA44F?style=flat-square)](INVARIANTS.md)
[![Windows](https://img.shields.io/badge/Windows-PC%20%7C%20ARM64-0078D6?style=flat-square&logo=windows&logoColor=white)](#-windows)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%7C%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](#-macos)
[![Linux](https://img.shields.io/badge/Linux-PC%20%7C%20ARM64%20%7C%20VPS-FCC624?style=flat-square&logo=linux&logoColor=black)](#-linux--vps)
[![Telegram](https://img.shields.io/badge/Telegram-Support%20Group-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/+oaiLS5lL1bk3OTk0)
[![GitHub Stars](https://img.shields.io/github/stars/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Stars)](https://github.com/javadSharifi/AgyConnect)

**Language:** 🇬🇧 [English](README.md) • 🇮🇷 [فارسی](README.fa.md) • 🇷🇺 [Русский](README.ru.md) • 🇨🇳 [简体中文](README.zh-CN.md) • 🇹🇷 [Türkçe](README.tr.md) • 🇸🇦 [العربية](README.ar.md)

**Project Docs:** [Documentation](https://javadsharifi.github.io/AgyConnect/) • [`llms.txt`](https://javadsharifi.github.io/AgyConnect/llms.txt) • [`llms-full.txt`](https://javadsharifi.github.io/AgyConnect/llms-full.txt) • [Fix `UNSUPPORTED_LOCATION` Guide](https://javadsharifi.github.io/AgyConnect/fix-unsupported-location.html) • [Architecture Deep Dive](https://javadsharifi.github.io/AgyConnect/blog-selective-mitm-proxy.html) • [Go Reference (`pkg.go.dev`)](https://pkg.go.dev/github.com/javadSharifi/AgyConnect/v2)

</div>

> **What is AgyConnect v2?**  
> **AgyConnect** is a single static Go (`CGO_ENABLED=0`) launcher, selective local proxy, built-in **Xray/V2Ray Anti-DPI VPN**, and **multi-account switcher** for **Google Antigravity** (`agy` CLI & Desktop IDE), **Gemini API**, and **Google AI Studio** on **macOS, Windows, and Linux**. It resolves region & eligibility blocks including `UNSUPPORTED_LOCATION`, `"User location is not supported for the API use"`, `"Your current account is not eligible"`, `HTTP 403`, `400 FAILED_PRECONDITION`, and `Error 1008` without decrypting unrelated HTTPS traffic.

---

<div align="center">
  <img src="assets/dashboard.jpg" alt="AgyConnect v2 Web Control Center — Dashboard, VPN Pool & Multi-Account Switcher" width="900" />
</div>

---

## Quick Download & Install

Choose your operating system below to download and start **AgyConnect v2** in seconds — **zero Python or OpenSSL dependencies required**.

| OS & Architecture | Direct Download | Target Devices |
| :--- | :--- | :--- |
| 🪟 **Windows (64-bit)** | [⬇️ **Download for Windows**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) | Windows 10 / 11 (`amd64` — Installer; [Portable `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe)) |
| 🪟 **Windows (ARM64)** | [⬇️ **Download for Windows ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) | Surface Pro X & Snapdragon Copilot+ (`arm64` — Installer; [Portable `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) |
| 🍎 **macOS (Apple Silicon)** | [⬇️ **Download for macOS**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) | M1–M5+ (`arm64` — `.dmg`) |
| 🍎 **macOS (Intel)** | [⬇️ **Download for macOS Intel**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) | Intel Macs (`amd64` — `.dmg`) |
| 🐧 **Linux (64-bit)** | [⬇️ **Download for Linux**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) | Desktop & VPS (`amd64`) |
| 🐧 **Linux (ARM64)** | [⬇️ **Download for Linux ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz) | Raspberry Pi & ARM64 servers (`arm64`) |

> All release binaries (including macOS `.zip` archives and checksums) are available on [**GitHub Releases**](https://github.com/javadSharifi/AgyConnect/releases/latest).

### 🪟 Windows
1. **Installer (Recommended):** Download [**`AgyConnect-Windows-PC-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) (or [**`AgyConnect-Windows-Snapdragon-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) for ARM64) to install with Desktop & Start Menu shortcuts.
2. **Portable (No Installer):** Download [**`AgyConnect-Windows-PC.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe) (or [**`AgyConnect-Windows-Snapdragon.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) and **double-click** — it starts the background proxy daemon and opens the **Web Control Center** in your browser.

### 🍎 macOS
**Option A — 1-Line Terminal Install (Recommended — handles Gatekeeper automatically):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**Option B — DMG Installer (`.zip` also available on Releases):**
1. Download [**`AgyConnect-macOS-M-Series.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) (or [**`AgyConnect-macOS-Intel.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) for Intel Macs).
2. Open the `.dmg` and drag **`AgyConnect.app`** into **`Applications`**, or double-click **`Install-Mac.command`** *(first time: right-click → **Open** if macOS prompts)*.
3. The installer clears quarantine attributes, ad-hoc signs the binary, installs `agyconnect`, creates `~/Applications/AgyConnect.app`, and opens the Web Control Center.

### 🐧 Linux & VPS
**Option A — 1-Line Install (Desktop & Headless VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**Option B — Archive Download:**
1. Download and extract [**`AgyConnect-Linux-PC.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) (or [**`AgyConnect-Linux-ARM.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz)).
2. Run **`Install-Linux.sh`** (or `Start-Linux.sh`) to install the binary and create a desktop app shortcut.

> **If AgyConnect saved you from `UNSUPPORTED_LOCATION`, please give the repo a [⭐ Star on GitHub](https://github.com/javadSharifi/AgyConnect) — it's free and helps other developers find the fix!**

---

## Table of Contents

- [Quick Download & Install](#quick-download--install)
- [Why AgyConnect v2?](#why-agyconnect-v2)
- [How It Works (Architecture)](#how-it-works-architecture)
- [Web Control Center & Terminal Dashboard](#web-control-center--terminal-dashboard)
- [Complete CLI Reference](#complete-cli-reference)
- [Configuration & Paths](#configuration--paths)
- [Security & Privacy](#security--privacy)
- [Frequently Asked Questions (FAQ)](#frequently-asked-questions-faq)
- [Build from Source](#build-from-source)
- [Contributing, Security & Community](#contributing-security--community)

---

## Why AgyConnect v2?

**AgyConnect v2** is rewritten from scratch in pure Go (`CGO_ENABLED=0`) as a single static binary with an embedded Web UI. It solves the three biggest barriers to using **Google Antigravity** (Desktop App and `agy` CLI) in restricted or multi-account environments:

| Problem / Error | Why It Happens | How AgyConnect v2 Solves It |
| :--- | :--- | :--- |
| **`UNSUPPORTED_LOCATION` / Free-Tier Ineligibility** | Google Antigravity checks region/tier eligibility via CloudCode `loadCodeAssist` responses (`ineligibleTiers` / `ineligible_tiers`). | Runs a local selective MITM proxy (`127.0.0.1:8899`, fallback `8899..8909`) with a locally generated Root CA that strips `ineligibleTiers` and `ineligible_tiers` on `/v1internal:loadCodeAssist` responses (`gzip`, `deflate`, raw `deflate`, `identity`). |
| **Privacy Concerns with Full-Traffic MITM Proxies** | Generic MITM proxies decrypt all HTTPS traffic on your machine. | **Strict 3-Host Allowlist:** Decrypts *only* `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com`, and `autopush-cloudcode-pa.googleapis.com` on port `443`. Every other host and port passes through as raw TCP without decryption. |
| **Broken or Geo-Blocked VPN / Proxy Configs** | Many public V2Ray/proxy nodes fail against Google endpoints or get blocked mid-session. | Built-in **Xray-core** batch scanner tests `vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `socks4://`, `http://`, `https://`, Base64 subscriptions, and free presets (`top100`, `verified`, `fast`, `secure`, etc.) directly against **Antigravity**, **Gemini API**, and **Google AI Studio**, plus exit Geo-IP and Cloudflare speed tests. |
| **No Separate VPN Client Needed + Auto-Failover** | Running external VPN clients alongside local proxies causes port conflicts or dead tunnels. | Built-in **VPN Supervisor** ranks healthy servers, connects to the fastest node, monitors tunnel health, detects conflicting TUN interfaces (`172.19.0.*`, `198.18.*`, `198.19.*`), and automatically fails over on drops. |
| **DPI / TLS Throttling & Clean-IP Routing** | Restrictive networks throttle TLS handshakes or block server IPs. | Built-in **Anti-DPI** profile (`chrome` uTLS fingerprint, `h2`/`http/1.1` ALPN, TLS fragmentation via `FragProxy`) and `--base` **Clean-IP / Chained Mode** support. |
| **Corrupted Sessions When Switching Accounts** | Antigravity stores auth state across multiple OS locations; manual copying breaks tokens. | **4-Store Atomic Switcher** snapshots and syncs OS Keyring (`go-keyring-base64:`), `.gemini` files, `app_storage.json`, and SQLite `state.vscdb` under OS file locks, encrypting tokens with Windows DPAPI or `0600` POSIX permissions, with automatic `.rollback.json` recovery. |
| **Headless Linux / SSH / VPS Usage** | GUI-only tools cannot run on remote servers or SSH sessions. | Automatically detects headless environments (`DISPLAY`/`WAYLAND_DISPLAY` empty, `SSH_CONNECTION`/`SSH_TTY` set, or `AGY_HEADLESS=1`) and provides full CLI control (`up`, `scan --connect`, `exec -- agy`, `account`, `web`). |

---

## How It Works (Architecture)

```mermaid
flowchart LR
    App["Antigravity Desktop / agy CLI"] -->|"HTTPS / Proxy (127.0.0.1:8899)"| Proxy["Selective MITM Proxy"]
    Proxy -->|"3 CloudCode Hosts only\n(Strip ineligibleTiers)"| Upstream
    Proxy -->|"All Other Hosts\n(Raw TCP Passthrough)"| Upstream
    Upstream["Upstream Router\n(Direct or Built-in Xray VPN)"] -->|"Optional Anti-DPI / Clean IP"| Internet["Google CloudCode / Gemini / AI Studio"]
    Sup["VPN Supervisor\n(Health + Auto-Failover)"] -.->|"Hot-Reload Upstream"| Proxy
    Web["Embedded Web UI & REST API\n(127.0.0.1:8990)"] -.->|"Session Token / Password Auth"| Proxy
    Web -.->|"Manage Pool & Accounts"| Sup
```

---

## Web Control Center & Terminal Dashboard

Running `agyconnect` (without subcommands on a desktop OS) starts the proxy daemon, opens the embedded Web UI at `http://127.0.0.1:8990/?token=<session-token>` (falling back to an ephemeral port if `8990` is busy), and displays a **live Terminal Dashboard** with quick hotkeys (`[O]` open browser, `[C]` copy Web UI URL, `[P]` copy proxy address, `[R]` refresh, `[Q]` quit).

The Web UI supports **English**, **فارسی (Persian)**, and **Русский (Russian)** and includes 4 tabs:

1. **Dashboard:** Live status cards for **Local MITM Proxy** (port, CA status, attached Antigravity process), **Built-in VPN & Exit IP**, **Active Account** (with tier & remaining quota), **VPN Server Pool**, and **Antigravity / Gemini Endpoint Health**.
2. **VPN & Scanner:** Scan free preset sources, paste subscription URLs or manual `vless://` / `vmess://` / `trojan://` / `ss://` / `socks5://` / `http://` links, enable **Anti-DPI**, benchmark top servers, and switch active nodes with one click.
3. **Accounts:** Snapshot active sessions, check **tier & remaining quota** across saved Google accounts, detect identity conflicts across credential stores, and switch or delete accounts with automatic rollback on failure.
4. **Diagnostics & Updates:** Run system diagnostics (`doctor`), install/update **Xray-core** (SHA-256 verified with live download progress), inspect live logs, and stage/apply self-updates.

### One-Button Unlock (Gemini + Antigravity)

The Dashboard's **Unlock Gemini & Antigravity** button runs the whole unlock pipeline in a single click:

1. **Proxy** — ensures the local MITM proxy daemon is running.
2. **VPN** — imports your subscription link (or reuses the saved pool), scans configs with the Anti-DPI profile, speed-tests the top nodes, and activates the fastest healthy pool.
3. **Verify** — probes Google through the exit IP and automatically switches nodes while the exit is restricted/blocked (up to 3 attempts).
4. **System proxy** — routes your own browser's traffic through the local proxy (optional).
5. **Clean** — clears `gemini.google.com` cookies and site data in the managed browser profile so stale sessions or location flags cannot block the login. **Chat history is preserved**: it lives on Google's servers, not in the browser profile — only browser-side session state is removed.
6. **Open** — opens `gemini.google.com` in the clean managed browser (falls back to the default browser).
7. **Antigravity** — launches (or relaunches) the Antigravity app with the proxy attached.

Options (subscription URL, node refresh, cookie clean, system proxy, Antigravity launch) are persisted in `unlock_config.json` and edited from the unlock modal; live progress is shown step by step.

### Remote / VPS Web UI Access
- **Via SSH Tunnel (Recommended on VPS):**
  ```bash
  agyconnect web --no-browser
  # Then on your local machine:
  ssh -N -L 8990:127.0.0.1:8990 user@your-vps
  ```
- **Direct Remote Bind (Password Required):**
  ```bash
  agyconnect web --listen 0.0.0.0:8990 --password "your-strong-password"
  ```
  *(Non-loopback binds refuse to start without `--password`.)*

---

## Complete CLI Reference

### Step-by-Step CLI Tutorial

**1. Install via CLI (macOS / Linux / VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
```
*(On Windows, download `AgyConnect-Windows-PC.exe`, rename/add it to PATH as `agyconnect.exe`, or run it from PowerShell/CMD.)*

**2. Interactive Numbered CLI Mode (Switch sections with `1`, `2`, `3`, `4`, ...):**
```bash
agyconnect menu
```
*(On headless Linux / SSH servers, running `agyconnect` opens this numbered menu automatically.)*  
In this mode, simply enter a number to jump between sections:
- `1` — **Quick Connect** (Scan & connect to the fastest VPN)
- `2` — **VPN Servers** (Switch / Next / Off / Setup)
- `3` — **Accounts** (Switch / 5h & Weekly % / Best Credit)
- `4` — **Proxy & IP** (Start / Stop / Check IP / Doctor)
- `5` — **Run Command via Proxy** (`exec -- agy`)
- `6` — **Web UI** (`--no-browser`)

**3. Or run direct CLI commands:**
```bash
# Check your system, CA certificate, and Google/Antigravity reachability
agyconnect doctor
agyconnect check-ip

# (Optional) Download Xray-core and connect to the fastest free VPN node
agyconnect install-xray
agyconnect scan --connect

# Start the local MITM proxy and launch Antigravity (or wrap any CLI command)
agyconnect up --launch
agyconnect exec -- agy

# Save, check quota, and switch between Google accounts safely
agyconnect account save work
agyconnect account list
agyconnect account quota
agyconnect account switch work
```

> **Tip:** Run `agyconnect` (without arguments on desktop) for the live **Terminal Dashboard**.

### Global Flags
- `--port <int>` — Preferred local MITM proxy port (default: `8899`, or `AGY_PROXY_PORT`).
- `--dir <path>` — Override state directory (default: `AGY_PROXY_DIR` or `~/.config/agy-proxy`).

### Core & Proxy Commands
| Command | Description | Key Flags & Examples |
| :--- | :--- | :--- |
| `agyconnect` | Start proxy + Web UI + live terminal dashboard (desktop), interactive menu (headless TTY), or status summary (non-TTY) | `agyconnect` |
| `agyconnect menu` | Open interactive numbered CLI menu | `agyconnect menu` |
| `agyconnect up` | Start background proxy daemon | `--launch` (launch Antigravity), `--service` (enable OS auto-start) |
| `agyconnect down` | Stop proxy daemon, watcher, and managed VPN tunnels | `agyconnect down` |
| `agyconnect status` | Show proxy, VPN, OS service, and active account status | `agyconnect status` |
| `agyconnect doctor` | Run full system, CA, port, and store diagnostics | `agyconnect doctor` |
| `agyconnect check-ip` | Probe Google reachability, Antigravity endpoints, and exit geo | `--proxy <url>` |
| `agyconnect exec -- <cmd>` | Run any command with `agyconnect` proxy & CA env injected | `agyconnect exec -- agy` |
| `agyconnect shim` | Manage transparent `agy` CLI PATH shim so plain `agy` auto-attaches | `agyconnect shim install`, `agyconnect shim uninstall` |
| `agyconnect proxy` | Run foreground selective MITM proxy + VPN supervisor | `--strict-port`, `--upstream <url>` |
| `agyconnect watch` | Run foreground Antigravity auto-attach watcher | `agyconnect watch` |
| `agyconnect web` | Start the embedded Web UI server | `--listen 127.0.0.1:8990`, `--password <pass>`, `--no-browser` |
| `agyconnect install-xray` | Download and SHA-256 verify official Xray-core binary | `--proxy <url>` |
| `agyconnect update` | Check for (and optionally apply) GitHub release updates | `--apply`, `--proxy <url>` |
| `agyconnect version` | Print version and git commit | `agyconnect version` |

### Scanner & Built-in VPN Commands
```bash
# Scan free preset configs (default) and auto-connect to the fastest benchmarked node
agyconnect scan --connect

# Scan a specific preset source with custom concurrency and export healthy links
agyconnect scan --source top100 --concurrency 16 --top 5 --out healthy.txt --format links

# Clean-IP / chained scan using a base config
agyconnect scan clean_ips.txt --base "vless://..." --anti-dpi --connect

# Manage the built-in VPN pool
agyconnect vpn status              # List pool servers & active node
agyconnect vpn setup <links-or-url># Save links/subscription into pool and connect
agyconnect vpn switch 2            # Switch to server #2 (1-based index)
agyconnect vpn next                # Fail over to the next server in the pool
agyconnect vpn off                 # Disable built-in VPN
agyconnect vpn clear               # Disable VPN and clear saved pool
```

Supported `--source` presets: `default`, `top100`, `verified`, `fast`, `secure`, `all`, `heavy`, `vless`, `vmess`, `trojan`, `ss`.  
Supported `--format` exports: `links`, `base64`, `json`, `xray`.

### Multi-Account Commands
```bash
agyconnect account list                    # List saved profiles, active session & remaining quota
agyconnect account quota [name]            # Fetch remaining credit/quota (--json for JSON output)
agyconnect account save [name]             # Snapshot the active Antigravity session
agyconnect account switch <name>           # Switch profile & relaunch Antigravity
agyconnect account switch <name> --no-restart
agyconnect account delete <name>           # Delete a saved profile
agyconnect account doctor                  # Check all 4 credential stores for conflicts
```

---

## Configuration & Paths

| Variable | Purpose | Default |
| :--- | :--- | :--- |
| `AGY_PROXY_DIR` | Override AgyConnect state/config directory | `~/.config/agy-proxy` |
| `AGY_PROXY_PORT` | Preferred local MITM proxy port | `8899` (falls back to `8899..8909`) |
| `AGY_HEADLESS` | Force headless CLI mode (`1`) | Auto-detected on Linux without display or over SSH |

All runtime files live inside `~/.config/agy-proxy/` (or `AGY_PROXY_DIR`):
- `ca/` — Locally generated Root CA (`ca.crt`, `ca.key`, `ca-bundle.pem`) and cached leaf certificates (`leaves/`).
- `accounts/` — Encrypted/permission-locked account snapshots.
- `bin/` — Downloaded & SHA-256 verified `xray` binary.
- `vpn_state.json`, `vpn_runtime.json`, `configs.txt` — Saved VPN pool and runtime state.
- `proxy.port`, `proxy.pid`, `proxy.token`, `proxy.log` — Proxy daemon state and control token (`0600`).

---

## Security & Privacy

**AgyConnect v2** is engineered around minimal privilege, strict traffic isolation, and local-only secret handling:

- **Strict 3-Host MITM Allowlist:** The local proxy (`127.0.0.1:8899..8909`) decrypts **only** `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com`, and `autopush-cloudcode-pa.googleapis.com` on port `443`. All other hosts and ports (banking, personal browsing, etc.) pass through untouched as raw TCP.
- **Local-Only Root CA:** Your Root CA and private key (`ca.key`) are generated locally on your device on first run and never leave your machine.
- **Protected Credentials & Tokens:** JWT/OAuth tokens are decoded locally with zero network calls (explicit `account quota` checks query Google CloudCode APIs directly). Account snapshots and rollback files are encrypted with **Windows DPAPI** on Windows or restricted to `0600` permissions on macOS/Linux under OS-level file locks.
- **Loopback-Only Web UI & Token Auth:** The Web Control Center binds strictly to `127.0.0.1` by default and requires a per-session random 32-character hex bearer token. Non-loopback binds (`--listen 0.0.0.0:...`) are rejected unless an explicit `--password` is provided.
- **Verified Downloads:** Self-updates (`agyconnect update --apply`), `install.sh`, and `agyconnect install-xray` verify downloaded binaries against official **SHA-256** checksums (`checksums.txt` / `.dgst`).

For full details and private vulnerability reporting, see [SECURITY.md](SECURITY.md).

---

## Frequently Asked Questions (FAQ)

### How does AgyConnect v2 fix `UNSUPPORTED_LOCATION` and `"User location is not supported for the API use"` in Google Antigravity?
When Google Antigravity or `agy` CLI queries `/v1internal:loadCodeAssist` on Google's CloudCode endpoints, AgyConnect's local selective MITM proxy strips `ineligibleTiers` and `ineligible_tiers` from the JSON response. Combined with routing through a healthy Clean-IP / Anti-DPI Xray/V2Ray node (preventing datacenter-IP `HTTP 403`, `400 FAILED_PRECONDITION`, and `Error 1008` region blocks), Antigravity sees an eligible session.

### What Google Antigravity errors and workflows does AgyConnect v2 solve?
- **`UNSUPPORTED_LOCATION` / `Not Eligible` / `Error 1008`:** Fixed via selective CloudCode `loadCodeAssist` response rewriting + healthy upstream routing.
- **`400 FAILED_PRECONDITION` / blocked VPN or datacenter IPs:** Fixed via the built-in Xray batch scanner testing proxies directly against Antigravity, Gemini API, and Google AI Studio, plus `--anti-dpi` and `--base` Clean-IP chaining.
- **Model rate limits & broken account sessions:** Fixed via the **4-Store Atomic Account Switcher** with live 5h & weekly quota inspection and automatic rollback.

### Is AgyConnect safe? Does it decrypt all my HTTPS traffic?
No. AgyConnect v2 enforces a **strict 3-host MITM allowlist**: only `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com`, and `autopush-cloudcode-pa.googleapis.com` on port `443` are decrypted. All other domains and ports are forwarded via raw TCP passthrough. Your local CA private key never leaves your device. See [SECURITY.md](SECURITY.md) for full details.

### Why did the built-in VPN turn off after I rebooted my computer?
By design (see [INVARIANTS.md](INVARIANTS.md)), AgyConnect v2 automatically disables persisted VPN state from a previous OS boot so your system never boots into a stale or broken proxy route.

### How do I use AgyConnect on a headless Linux server or VPS?
Install via `curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash`, run `agyconnect scan --connect` (or `agyconnect up`), and wrap your CLI commands with `agyconnect exec -- agy`. If you want the Web Dashboard, run `agyconnect web --no-browser` and forward port `8990` over SSH.

---

## Build from Source

Requires **Go 1.23+** (CI uses **Go 1.25**):

```bash
# Option 1: Install directly with Go
go install github.com/javadSharifi/AgyConnect/v2/cmd/agyconnect@latest

# Option 2: Clone and build from source
git clone https://github.com/javadSharifi/AgyConnect.git
cd AgyConnect

# Vet and run race-detector tests
make vet
make test

# Build static binary for current OS (outputs to bin/agyconnect)
make build

# Cross-compile all 6 release binaries (outputs to dist/)
make build-all
```

---

## Contributing, Security & Community

- **Contributing:** Read [CONTRIBUTING.md](CONTRIBUTING.md) and [INVARIANTS.md](INVARIANTS.md) before opening a pull request.
- **Security:** Read [SECURITY.md](SECURITY.md) for our security architecture and private vulnerability disclosure process.
- **Community & Support:** Join our [Telegram Group](https://t.me/+oaiLS5lL1bk3OTk0).
- **License:** Open Source under the **MIT License** — see [LICENSE](LICENSE).

---

## ⭐ Support & Star History

If **AgyConnect v2** helped you bypass region blocks or manage your Antigravity accounts smoothly, consider giving it a **⭐ Star** on GitHub!

[![Star History Chart](https://api.star-history.com/svg?repos=javadSharifi/AgyConnect&type=Date)](https://www.star-history.com/#javadSharifi/AgyConnect&Date)
