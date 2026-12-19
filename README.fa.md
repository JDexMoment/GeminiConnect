<div align="center">

<img src="assets/logo.jpg" alt="لوگوی AgyConnect v2 — رفع تحریم Google Antigravity و VPN داخلی" width="132" />

# AgyConnect v2

**رفع خطای `UNSUPPORTED_LOCATION` و تحریم Google Antigravity (`agy` CLI و دسکتاپ)**  
*پروکسی انتخابی هوشمند (Selective MITM) • VPN داخلی Xray/V2Ray با Anti-DPI • جابه‌جایی امن چند اکانت*

[![Latest Release](https://img.shields.io/github/v/release/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Release&color=2EA44F)](https://github.com/javadSharifi/AgyConnect/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Build: Static CGO=0](https://img.shields.io/badge/Build-Single%20Static%20Binary-2EA44F?style=flat-square)](INVARIANTS.md)
[![Windows](https://img.shields.io/badge/Windows-PC%20%7C%20ARM64-0078D6?style=flat-square&logo=windows&logoColor=white)](#-windows)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%7C%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](#-macos)
[![Linux](https://img.shields.io/badge/Linux-PC%20%7C%20ARM64%20%7C%20VPS-FCC624?style=flat-square&logo=linux&logoColor=black)](#-linux-و-vps)
[![Telegram](https://img.shields.io/badge/Telegram-Support%20Group-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/+oaiLS5lL1bk3OTk0)
[![GitHub Stars](https://img.shields.io/github/stars/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Stars)](https://github.com/javadSharifi/AgyConnect)

**زبان:** 🇬🇧 [English](README.md) • 🇮🇷 [فارسی](README.fa.md) • 🇷🇺 [Русский](README.ru.md) • 🇨🇳 [简体中文](README.zh-CN.md) • 🇹🇷 [Türkçe](README.tr.md) • 🇸🇦 [العربية](README.ar.md)

**مستندات پروژه:** [صفحه مستندات و `llms.txt`](https://javadsharifi.github.io/AgyConnect/) • [مرجع Go (`pkg.go.dev`)](https://pkg.go.dev/github.com/javadSharifi/AgyConnect/v2)

</div>

> **AgyConnect v2 چیست؟**  
> **AgyConnect** یک ابزار تک‌فایل با زبان Go (`CGO_ENABLED=0`) شامل لانچر، پروکسی محلی انتخابی، **VPN داخلی Xray/V2Ray با Anti-DPI** و **سوئیچر امن چند اکانت** برای **Google Antigravity** (نسخه دسکتاپ و `agy` CLI)، **Gemini API** و **Google AI Studio** روی **macOS، Windows و Linux** است. این ابزار خطاهای تحریم و محدودیت منطقه‌ای از جمله `UNSUPPORTED_LOCATION`، `"User location is not supported for the API use"`، `HTTP 403`، `400 FAILED_PRECONDITION` و `Error 1008` را بدون رمزگشایی سایر ترافیک‌های HTTPS شما برطرف می‌کند.

---

<div align="center">
  <img src="assets/dashboard.jpg" alt="نمای محیط پنل کنترل وب AgyConnect v2 — داشبورد، استخر VPN و مدیریت اکانت‌ها" width="900" />
</div>

---

## دانلود و نصب سریع

سیستم‌عامل خود را از جدول زیر انتخاب کنید و **AgyConnect v2** را در چند ثانیه اجرا کنید — **بدون نیاز به Python یا OpenSSL**.

| سیستم‌عامل و معماری | لینک دانلود مستقیم | دستگاه‌های پشتیبانی‌شده |
| :--- | :--- | :--- |
| 🪟 **Windows (64-bit)** | [⬇️ **دانلود برای ویندوز**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) | ویندوز ۱۰ و ۱۱ (`amd64` — نصاب Setup؛ [نسخه Portable](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe)) |
| 🪟 **Windows (ARM64)** | [⬇️ **دانلود برای ویندوز ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) | Surface Pro X و لپ‌تاپ‌های Snapdragon (`arm64` — نصاب Setup؛ [نسخه Portable](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) |
| 🍎 **macOS (Apple Silicon)** | [⬇️ **دانلود برای مک**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) | مک‌های سری M اپل سیلیکون (`arm64` — `.dmg`) |
| 🍎 **macOS (Intel)** | [⬇️ **دانلود برای مک اینتل**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) | مک‌های پردازنده اینتل (`amd64` — `.dmg`) |
| 🐧 **Linux (64-bit)** | [⬇️ **دانلود برای لینوکس**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) | دسکتاپ‌های لینوکس و سرورهای VPS (`amd64`) |
| 🐧 **Linux (ARM64)** | [⬇️ **دانلود برای لینوکس ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz) | رزبری‌پای و سرورهای لینوکس `arm64` |

> تمامی نسخه‌ها (از جمله آرشیوهای `.zip` مک و چک‌سام‌ها) در صفحه [**GitHub Releases**](https://github.com/javadSharifi/AgyConnect/releases/latest) در دسترس هستند.

### 🪟 Windows
1. **نسخه نصاب (Setup — پیشنهادی):** فایل [**`AgyConnect-Windows-PC-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) (یا [**`AgyConnect-Windows-Snapdragon-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) برای ARM64) را دانلود و نصب کنید تا میانبر دسکتاپ و منوی استارت ساخته شود.
2. **نسخه پرتابل (Portable — بدون نیاز به نصب):** فایل [**`AgyConnect-Windows-PC.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe) (یا [**`AgyConnect-Windows-Snapdragon.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) را دانلود و **دبل‌کلیک** کنید تا برنامه در پس‌زمینه اجرا شده و **پنل کنترل وب** باز شود.

### 🍎 macOS
**روش اول — نصب تک‌خطی در ترمینال (پیشنهادی — تنظیم خودکار Gatekeeper):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**روش دوم — فایل DMG (نسخه `.zip` هم در Releases موجود است):**
1. فایل [**`AgyConnect-macOS-M-Series.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) (یا [**`AgyConnect-macOS-Intel.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) برای مک اینتل) را دانلود کنید.
2. فایل `.dmg` را باز کرده و **`AgyConnect.app`** را به **`Applications`** بکشید، یا روی **`Install-Mac.command`** دبل‌کلیک کنید *(برای اولین بار در صورت نیاز: کلیک راست ← **Open**)*.
3. نصاب به‌صورت خودکار Quarantine را پاک کرده، برنامه را امضا و نصب می‌کند، میانبر `~/Applications/AgyConnect.app` را می‌سازد و پنل وب را باز می‌کند.

### 🐧 Linux و VPS
**روش اول — نصب تک‌خطی (دسکتاپ و سرورهای بدون رابط گرافیکی VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**روش دوم — دانلود آرشیو:**
1. فایل [**`AgyConnect-Linux-PC.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) (یا [**`AgyConnect-Linux-ARM.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz)) را دانلود و اکسترکت کنید.
2. اسکریپت **`Install-Linux.sh`** (یا `Start-Linux.sh`) را اجرا کنید.

> **اگر AgyConnect خطای `UNSUPPORTED_LOCATION` شما را برطرف کرد، با یک [⭐ ستاره در گیت‌هاب](https://github.com/javadSharifi/AgyConnect) از پروژه حمایت کنید تا بقیه هم راحت‌تر پیدایش کنند!**

---

## فهرست مطالب

- [دانلود و نصب سریع](#دانلود-و-نصب-سریع)
- [چرا AgyConnect v2؟](#چرا-agyconnect-v2)
- [نحوه عملکرد (معماری فنی)](#نحوه-عملکرد-معماری-فنی)
- [پنل کنترل وب و داشبورد ترمینال](#پنل-کنترل-وب-و-داشبورد-ترمینال)
- [مرجع کامل دستورات CLI](#مرجع-کامل-دستورات-cli)
- [تنظیمات و مسیرهای ذخیره](#تنظیمات-و-مسیرهای-ذخیره)
- [امنیت و حریم خصوصی](#امنیت-و-حریم-خصوصی)
- [سوالات متداول (FAQ)](#سوالات-متداول-faq)
- [ساخت از سورس (Build from Source)](#ساخت-از-سورس-build-from-source)
- [مشارکت، امنیت و پشتیبانی](#مشارکت-امنیت-و-پشتیبانی)

---

## چرا AgyConnect v2؟

**AgyConnect v2** به‌طور کامل از صفر با زبان Go (`CGO_ENABLED=0`) در قالب یک فایل اجرایی مستقل همراه با پنل وب داخلی بازنویسی شده است و سه مانع اصلی استفاده از **Google Antigravity** (نسخه دسکتاپ و `agy` CLI) را برطرف می‌کند:

| مشکل / خطا | علت وقوع | راه‌حل AgyConnect v2 |
| :--- | :--- | :--- |
| **خطای `UNSUPPORTED_LOCATION` و محدودیت پلن رایگان** | سرورهای CloudCode گوگل وضعیت تحریم را در پاسخ `/v1internal:loadCodeAssist` (`ineligibleTiers` / `ineligible_tiers`) برمی‌گردانند. | اجرای پروکسی محلی انتخابی (`127.0.0.1:8899` با fallback تا `8909`) همراه با Root CA محلی که فیلدهای `ineligibleTiers` و `ineligible_tiers` را حذف می‌کند (پشتیبانی از `gzip`، `deflate` و `identity`). |
| **نگرانی امنیتی از پروکسی‌های MITM عمومی** | پروکسی‌های معمولی کل ترافیک HTTPS سیستم شما را رمزگشایی می‌کنند. | **فقط ۳ دامنه مجاز (Strict Allowlist):** فقط دامنه‌های `daily-cloudcode-pa.googleapis.com`، `cloudcode-pa.googleapis.com` و `autopush-cloudcode-pa.googleapis.com` روی پورت `443` بازرسی می‌شوند. سایر ترافیک‌ها به‌صورت Raw TCP بدون رمزگشایی عبور می‌کنند. |
| **خراب یا فیلتر بودن کانفیگ‌های VPN / V2Ray** | بسیاری از سرورهای عمومی به سرویس‌های گوگل دسترسی ندارند یا وسط کار قطع می‌شوند. | اسکنر داخلی **Xray-core** لینک‌های `vless://`، `vmess://`، `trojan://`، `ss://`، `socks5://`، `http://`، سابسکریپشن Base64 و لیست‌های رایگان (`top100`، `verified`، `fast` و...) را مستقیم روی **Antigravity**، **Gemini API** و **Google AI Studio** تست می‌کند. |
| **نیاز به VPN مستقل + قطع و وصل شدن تونل** | اجرای کلاینت‌های VPN جداگانه باعث تداخل پورت یا قطعی بدون جایگزین می‌شود. | **سوپروایزر VPN داخلی** سریع‌ترین سرورها را رتبه‌بندی و متصل می‌کند، سلامت تونل و تداخل TUN (`172.19.0.*`، `198.18.*`، `198.19.*`) را پایش کرده و در صورت قطعی به‌صورت خودکار Failover انجام می‌دهد. |
| **اختلال DPI / TLS و نیاز به آی‌پی تمیز** | شبکه‌های محدودکننده هندشیک TLS را مختل می‌کنند یا آی‌پی سرور را می‌بندند. | پروفایل **Anti-DPI** (`chrome` uTLS + `h2`/`http/1.1` ALPN + تکه‌تکه کردن TLS با `FragProxy`) و حالت **Clean-IP / Chained** (`--base`). |
| **خراب شدن سشن هنگام تعویض اکانت گوگل** | اطلاعات اکانت Antigravity در چند بخش مختلف ذخیره می‌شود و کپی دستی باعث خطا می‌شود. | **سوئیچر اتمیک ۴ مخزن:** همگام‌سازی OS Keyring، فایل‌های `.gemini`، `app_storage.json` و دیتابیس SQLite `state.vscdb` با رمزنگاری DPAPI در ویندوز یا دسترسی `0600` و بازگشت خودکار (`.rollback.json`) در صورت بروز خطا. |
| **استفاده در سرورهای لینوکس بدون گرافیک (VPS / SSH)** | ابزارهای صرفاً گرافیکی روی سرور و SSH قابل اجرا نیستند. | تشخیص خودکار محیط Headless (یا با `AGY_HEADLESS=1`) و ارائه کنترل کامل از طریق خط فرمان (`up`، `scan --connect`، `exec -- agy`، `account`، `web`). |

---

## نحوه عملکرد (معماری فنی)

```mermaid
flowchart LR
    App["Antigravity Desktop / agy CLI"] -->|"HTTPS / Proxy (127.0.0.1:8899)"| Proxy["Selective MITM Proxy"]
    Proxy -->|"فقط ۳ دامنه CloudCode\n(حذف ineligibleTiers)"| Upstream
    Proxy -->|"سایر دامنه‌ها\n(عبور Raw TCP بدون تغییر)"| Upstream
    Upstream["Upstream Router\n(مستقیم یا Xray VPN داخلی)"] -->|"Anti-DPI / Clean IP اختیاری"| Internet["Google CloudCode / Gemini / AI Studio"]
    Sup["VPN Supervisor\n(پایش سلامت + Failover خودکار)"] -.->|"تغییر آنی مسیر"| Proxy
    Web["پنل وب داخلی و REST API\n(127.0.0.1:8990)"] -.->|"توکن نشست / رمز عبور"| Proxy
    Web -.->|"مدیریت سرورها و اکانت‌ها"| Sup
```

---

## پنل کنترل وب و داشبورد ترمینال

اجرای دستور `agyconnect` (بدون زیرفرمان در سیستم‌عامل‌های دسکتاپ) سرویس پروکسی را در پس‌زمینه بالا آورده، داشبورد وب را در آدرس `http://127.0.0.1:8990/?token=<session-token>` باز می‌کند و یک **داشبورد زنده در ترمینال** با کلیدهای میانبر سریع نمایش می‌دهد (`[O]` باز کردن مرورگر، `[C]` کپی آدرس پنل وب، `[P]` کپی آدرس پروکسی، `[R]` بروزرسانی، `[Q]` خروج).

پنل وب از ۳ زبان **English**، **فارسی** و **Русский** پشتیبانی می‌کند و شامل ۴ بخش است:

1. **داشبورد (Dashboard):** نمایش وضعیت زنده **پروکسی محلی MITM**، **VPN داخلی و IP خروجی**، **اکانت فعال** (همراه با پلن و سهمیه باقیمانده)، **استخر سرورهای VPN** و **سلامت دسترسی به Antigravity / Gemini**.
2. **VPN و اسکنر (VPN & Scanner):** اسکن لیست‌های رایگان، وارد کردن لینک سابسکریپشن یا کانفیگ‌های دستی (`vless://`، `vmess://`، `trojan://`، `ss://`، `socks5://`، `http://`)، فعال‌سازی **Anti-DPI**، بنچمارک و تعویض سرور با یک کلیک.
3. **مدیریت اکانت‌ها (Accounts):** ذخیره اسنپ‌شات از سشن فعال، مشاهده **پلن و اعتبار باقیمانده (Quota)** اکانت‌ها، بررسی تداخل بین مخازن احراز هویت و جابه‌جایی یا حذف اکانت‌ها با قابلیت Rollback خودکار.
4. **عیب‌یابی و آپدیت (Diagnostics & Updates):** اجرای `doctor`، نصب و آپدیت **Xray-core** (تاییدشده با SHA-256 همراه با نوار پیشرفت زنده)، مشاهده لاگ‌های زنده و آپدیت خودکار برنامه.

### دسترسی از راه دور به پنل وب (VPS)
- **از طریق تونل SSH (روش پیشنهادی):**
  ```bash
  agyconnect web --no-browser
  # سپس در سیستم شخصی خود اجرا کنید:
  ssh -N -L 8990:127.0.0.1:8990 user@your-vps
  ```
- **دسترسی مستقیم با رمز عبور:**
  ```bash
  agyconnect web --listen 0.0.0.0:8990 --password "your-strong-password"
  ```
  *(اتصال روی آدرس‌های غیرلوپ‌بک بدون `--password` مجاز نیست.)*

---

## مرجع کامل دستورات CLI

### آموزش گام‌به‌گام کار با CLI

**۱. نصب مستقیم از طریق CLI (در macOS / Linux / VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
```
*(در ویندوز فایل `AgyConnect-Windows-PC.exe` را دانلود کرده و از CMD/PowerShell یا با افزودن به `PATH` به‌عنوان `agyconnect` اجرا کنید.)*

**۲. حالت منوی تعاملی CLI (جابه‌جایی بین بخش‌ها با زدن `1`، `2`، `3`، `4`، ...):**
```bash
agyconnect menu
```
*(روی سرورهای لینوکس بدون رابط گرافیکی / SSH، اجرای `agyconnect` به‌صورت خودکار همین منو را باز می‌کند.)*  
در این حالت کافی است شمارهٔ بخش مورد نظر را وارد کنید:
- `1` — **Quick Connect** (اسکن و اتصال به سریع‌ترین VPN)
- `2` — **VPN Servers** (تغییر سرور / سرور بعدی / خاموش / تنظیم لینک)
- `3` — **Accounts** (سوییچ اکانت / مشاهدهٔ سهمیه ۵ ساعته و هفتگی / بهترین اکانت)
- `4` — **Proxy & IP** (شروع / توقف / بررسی IP / عیب‌یابی `doctor`)
- `5` — **Run Command via Proxy** (اجرای `exec -- agy`)
- `6` — **Web UI** (اجرای پنل وب بدون مرورگر `--no-browser`)

**۳. یا استفاده از دستورات مستقیم CLI:**
```bash
# بررسی سلامت سیستم، گواهی CA و وضعیت دسترسی به Google / Antigravity
agyconnect doctor
agyconnect check-ip

# (اختیاری) دانلود هسته Xray-core و اتصال خودکار به سریع‌ترین سرور رایگان
agyconnect install-xray
agyconnect scan --connect

# روشن کردن پروکسی محلی و اجرای Antigravity (یا اجرای مستقیم هر دستور CLI)
agyconnect up --launch
agyconnect exec -- agy

# ذخیره، بررسی سهمیه (Quota) و جابه‌جایی امن بین اکانت‌های گوگل
agyconnect account save work
agyconnect account list
agyconnect account quota
agyconnect account switch work
```

> **نکته:** اجرای `agyconnect` بدون آرگومان روی دسکتاپ **داشبورد زندهٔ ترمینال** را باز می‌کند.

### فلگ‌های عمومی
- `--port <int>` — پورت دلخواه برای پروکسی محلی MITM (پیش‌فرض: `8899` یا متغیر `AGY_PROXY_PORT`).
- `--dir <path>` — تغییر مسیر پوشه تنظیمات (پیش‌فرض: `AGY_PROXY_DIR` یا `~/.config/agy-proxy`).

### دستورات اصلی و پروکسی
| دستور | توضیح | مثال و فلگ‌های مهم |
| :--- | :--- | :--- |
| `agyconnect` | اجرای پروکسی + پنل وب + داشبورد ترمینال (دسکتاپ)، منوی تعاملی (Headless TTY) یا خلاصه وضعیت | `agyconnect` |
| `agyconnect menu` | باز کردن منوی شماره‌دار تعاملی در ترمینال | `agyconnect menu` |
| `agyconnect up` | اجرای سرویس پروکسی در پس‌زمینه | `--launch` (اجرای Antigravity)، `--service` (اجرای خودکار با بوت) |
| `agyconnect down` | توقف سرویس پروکسی، واچر و تونل‌های VPN | `agyconnect down` |
| `agyconnect status` | نمایش وضعیت پروکسی، VPN، سرویس سیستم‌عامل و اکانت فعال | `agyconnect status` |
| `agyconnect doctor` | بررسی سلامت کامل سیستم، گواهی CA، پورت‌ها و مخازن اکانت | `agyconnect doctor` |
| `agyconnect check-ip` | تست دسترسی به گوگل، اندپوینت‌های Antigravity و موقعیت IP خروجی | `--proxy <url>` |
| `agyconnect exec -- <cmd>` | اجرای هر دستور با تزریق خودکار متغیرهای پروکسی و CA | `agyconnect exec -- agy` |
| `agyconnect shim` | مدیریت شیم شفاف `agy` در `PATH` برای اتصال خودکار دستور `agy` بدون `exec` | `agyconnect shim install`، `agyconnect shim uninstall` |
| `agyconnect proxy` | اجرای پروکسی MITM + سوپروایزر VPN در پیش‌زمینه | `--strict-port`، `--upstream <url>` |
| `agyconnect watch` | پایش و اتصال خودکار به فرآیند Antigravity در پیش‌زمینه | `agyconnect watch` |
| `agyconnect web` | راه‌اندازی سرور پنل وب داخلی | `--listen 127.0.0.1:8990`، `--password <pass>`، `--no-browser` |
| `agyconnect install-xray` | دانلود و تایید امضای SHA-256 هسته رسمی Xray-core | `--proxy <url>` |
| `agyconnect update` | بررسی و نصب نسخه جدید از GitHub Releases | `--apply`، `--proxy <url>` |
| `agyconnect version` | نمایش نسخه و کامیت گیت | `agyconnect version` |

### دستورات اسکنر و VPN داخلی
```bash
# اسکن کانفیگ‌های رایگان و اتصال خودکار به سریع‌ترین سرور
agyconnect scan --connect

# اسکن از منبع مشخص با همزمانی دلخواه و خروجی گرفتن از لینک‌های سالم
agyconnect scan --source top100 --concurrency 16 --top 5 --out healthy.txt --format links

# تست آی‌پی تمیز (Clean-IP) روی یک کانفیگ پایه با فعال‌سازی Anti-DPI
agyconnect scan clean_ips.txt --base "vless://..." --anti-dpi --connect

# مدیریت استخر سرورهای VPN
agyconnect vpn status              # نمایش لیست سرورها و نود فعال
agyconnect vpn setup <links-or-url># ذخیره لینک‌ها یا سابسکریپشن و اتصال
agyconnect vpn switch 2            # تغییر به سرور شماره ۲
agyconnect vpn next                # پرش به سرور بعدی در لیست
agyconnect vpn off                 # خاموش کردن VPN داخلی
agyconnect vpn clear               # خاموش کردن VPN و پاک‌سازی لیست ذخیره شده
```

منابع پشتیبانی‌شده برای `--source`: `default`، `top100`، `verified`، `fast`، `secure`، `all`، `heavy`، `vless`، `vmess`، `trojan`، `ss`.  
فرمت‌های خروجی `--format`: `links`، `base64`، `json`، `xray`.

### دستورات مدیریت چند اکانت
```bash
agyconnect account list                    # لیست پروفایل‌ها، اکانت فعال و سهمیه باقیمانده
agyconnect account quota [name]            # دریافت سهمیه و اعتبار باقیمانده اکانت‌ها (--json برای خروجی JSON)
agyconnect account save [name]             # ذخیره وضعیت اکانت فعلی
agyconnect account switch <name>           # تعویض اکانت و راه‌اندازی مجدد Antigravity
agyconnect account switch <name> --no-restart
agyconnect account delete <name>           # حذف پروفایل ذخیره شده
agyconnect account doctor                  # بررسی سلامت ۴ مخزن احراز هویت
```

---

## تنظیمات و مسیرهای ذخیره

| متغیر محیطی | کاربرد | مقدار پیش‌فرض |
| :--- | :--- | :--- |
| `AGY_PROXY_DIR` | تغییر مسیر ذخیره فایل‌های AgyConnect | `~/.config/agy-proxy` |
| `AGY_PROXY_PORT` | پورت پیش‌فرض پروکسی محلی MITM | `8899` (تلاش خودکار تا `8909`) |
| `AGY_HEADLESS` | اجبار به اجرای حالت خط فرمان (`1`) | تشخیص خودکار در لینوکس بدون گرافیک یا SSH |

تمامی فایل‌های اجرایی و تنظیمات در مسیر `~/.config/agy-proxy/` (یا `AGY_PROXY_DIR`) نگهداری می‌شوند:
- `ca/` — گواهی Root CA محلی (`ca.crt`، `ca.key`، `ca-bundle.pem`) و گواهی‌های موقت (`leaves/`).
- `accounts/` — اسنپ‌شات‌های رمزنگاری‌شده اکانت‌ها.
- `bin/` — فایل اجرایی `xray` (تاییدشده با SHA-256).
- `vpn_state.json`، `vpn_runtime.json`، `configs.txt` — وضعیت و استخر سرورهای VPN.
- `proxy.port`، `proxy.pid`، `proxy.token`، `proxy.log` — وضعیت سرویس پروکسی و توکن کنترل (`0600`).

---

## امنیت و حریم خصوصی

**AgyConnect v2** بر پایه حداقل دسترسی، جداسازی دقیق ترافیک و نگهداری تمام‌محلی اطلاعات حساس طراحی شده است:

- **فهرست مجاز سخت‌گیرانه ۳ دامنه (Strict 3-Host Allowlist):** پروکسی محلی (`127.0.0.1:8899..8909`) **فقط** ترافیک دامنه‌های `daily-cloudcode-pa.googleapis.com`، `cloudcode-pa.googleapis.com` و `autopush-cloudcode-pa.googleapis.com` روی پورت `443` را بررسی می‌کند. سایر دامنه‌ها و پورت‌ها (بانکی، مرور روزمره و غیره) بدون رمزگشایی و به‌صورت Raw TCP عبور می‌کنند.
- **گواهی Root CA کاملاً محلی:** گواهی و کلید خصوصی (`ca.key`) در اولین اجرا فقط روی دستگاه خودتان ساخته می‌شود و هرگز از سیستم شما خارج نمی‌شود.
- **حفاظت از اکانت‌ها و توکن‌ها:** توکن‌های JWT/OAuth به‌صورت آفلاین و بدون تماس با سرور خارجی رمزگشایی می‌شوند (تنها در استعلام دستی سهمیه، مستقیماً به API رسمی گوگل متصل می‌شود). فایل‌های بکاپ و بازیابی اکانت‌ها در ویندوز با **Windows DPAPI** رمزنگاری می‌شوند و در مک/لینوکس با دسترسی `0600` و قفل فایل سیستم‌عامل محافظت می‌شوند.
- **پنل وب محدود به Loopback و احراز هویت با توکن:** پنل وب به‌صورت پیش‌فرض فقط روی `127.0.0.1` اجرا می‌شود و نیازمند توکن تصادفی ۳۲ کاراکتری (Bearer Token) در هر نشست است. اتصال روی آدرس‌های غیرمحلی (`--listen 0.0.0.0:...`) بدون تعیین `--password` مجاز نیست.
- **تایید اصالت دانلودها (SHA-256):** در آپدیت خودکار (`agyconnect update --apply`)، اسکریپت `install.sh` و دستور `agyconnect install-xray`، فایل‌های دانلودی با چک‌سام رسمی **SHA-256** (`checksums.txt` و `.dgst`) اعتبارسنجی می‌شوند.

برای جزئیات کامل و گزارش خصوصی آسیب‌پذیری‌ها، فایل [SECURITY.md](SECURITY.md) را مطالعه کنید.

---

## سوالات متداول (FAQ)

### AgyConnect v2 چطور خطاهای `UNSUPPORTED_LOCATION` و `"User location is not supported for the API use"` را در Google Antigravity رفع می‌کند؟
هنگامی که Google Antigravity یا `agy` CLI درخواست `/v1internal:loadCodeAssist` را به سرورهای CloudCode گوگل می‌فرستد، پروکسی انتخابی AgyConnect فیلدهای `ineligibleTiers` و `ineligible_tiers` را از پاسخ JSON حذف می‌کند. در ترکیب با مسیردهی از طریق نود سالم Clean-IP / Anti-DPI (که خطاهای `HTTP 403`، `400 FAILED_PRECONDITION` و `Error 1008` ناشی از آی‌پی دیتاسنتر را رفع می‌کند)، دسترسی بدون محدودیت برقرار می‌شود.

### AgyConnect v2 چه خطاها و مشکلاتی را در Google Antigravity حل می‌کند؟
- **خطای `UNSUPPORTED_LOCATION` / `Not Eligible` / `Error 1008`:** رفع با بازنویسی انتخابی پاسخ `loadCodeAssist` و مسیردهی سالم.
- **خطای `400 FAILED_PRECONDITION` / مسدود بودن آی‌پی VPN:** رفع با اسکنر دسته‌ای Xray روی Antigravity، Gemini API و AI Studio به همراه `--anti-dpi` و `--base` (Clean-IP).
- **محدودیت مصرف مدل‌ها و خراب شدن سشن اکانت‌ها:** رفع با **سوئیچر اتمیک ۴ مخزن** همراه با مشاهده سهمیه ۵ ساعته و هفتگی و بازگشت خودکار.

### آیا استفاده از AgyConnect امن است؟ آیا تمام ترافیک من رمزگشایی می‌شود؟
خیر. AgyConnect v2 تنها **۳ دامنه مجاز** (`daily-cloudcode-pa.googleapis.com`، `cloudcode-pa.googleapis.com` و `autopush-cloudcode-pa.googleapis.com`) روی پورت `443` را بررسی می‌کند. سایر ترافیک‌ها به‌صورت Raw TCP عبور می‌کنند و کلید خصوصی CA هرگز از سیستم شما خارج نمی‌شود. جزئیات بیشتر در [SECURITY.md](SECURITY.md) آمده است.

### چرا پس از ریستارت سیستم، VPN داخلی خاموش می‌شود؟
طبق قوانین طراحی ([INVARIANTS.md](INVARIANTS.md))، وضعیت VPN داخلی در بوت جدید سیستم‌عامل به‌صورت خودکار غیرفعال می‌شود تا سیستم با مسیر پروکسی قدیمی یا ازکارافتاده بالا نیاید.

### چطور روی سرور لینوکس (VPS) بدون محیط گرافیکی از برنامه استفاده کنم؟
با دستور `curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash` نصب کنید، `agyconnect scan --connect` (یا `agyconnect up`) را بزنید و دستورات خود را با `agyconnect exec -- agy` اجرا کنید. برای مشاهده پنل وب نیز `agyconnect web --no-browser` را اجرا و پورت `8990` را روی SSH فوروارد کنید.

---

## ساخت از سورس (Build from Source)

نیازمند **Go 1.23+** (در CI از **Go 1.25** استفاده می‌شود):

```bash
# روش ۱: نصب مستقیم با Go
go install github.com/javadSharifi/AgyConnect/v2/cmd/agyconnect@latest

# روش ۲: کلون و ساخت از سورس
git clone https://github.com/javadSharifi/AgyConnect.git
cd AgyConnect

# بررسی کد و اجرای تست‌ها
make vet
make test

# ساخت فایل اجرایی برای سیستم‌عامل فعلی (خروجی در bin/agyconnect)
make build

# ساخت باینری برای تمام ۶ پلتفرم (خروجی در dist/)
make build-all
```

---

## مشارکت، امنیت و پشتیبانی

- **مشارکت در توسعه:** پیش از ارسال Pull Request فایل‌های [CONTRIBUTING.md](CONTRIBUTING.md) و [INVARIANTS.md](INVARIANTS.md) را مطالعه کنید.
- **امنیت:** برای آشنایی با معماری امنیت و گزارش آسیب‌پذیری‌ها [SECURITY.md](SECURITY.md) را ببینید.
- **گروه پشتیبانی:** به [گروه تلگرام AgyConnect](https://t.me/+oaiLS5lL1bk3OTk0) بپیوندید.
- **لایسنس:** متن‌باز تحت **MIT License** — فایل [LICENSE](LICENSE) را ببینید.

---

## ⭐ حمایت و نمودار ستاره‌ها (Star History)

اگر **AgyConnect v2** برایتان مفید بود، با دادن یک **⭐ ستاره (Star)** در گیت‌هاب به رشد و ادامه توسعه پروژه کمک کنید!

[![Star History Chart](https://api.star-history.com/svg?repos=javadSharifi/AgyConnect&type=Date)](https://www.star-history.com/#javadSharifi/AgyConnect&Date)
