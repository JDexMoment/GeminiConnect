<div align="center">

<img src="assets/logo.jpg" alt="AgyConnect v2 — وكيل Google Antigravity وVPN مضاد لـ DPI ومبدّل الحسابات" width="132" />

# AgyConnect v2

**حل خطأ `UNSUPPORTED_LOCATION` والحظر الجغرافي لـ Google Antigravity (`agy` CLI وسطح المكتب)**  
*وكيل MITM انتقائي • VPN مدمج Xray/V2Ray مع Anti-DPI • مبدّل حسابات ذري متعدد الحسابات*

[![Latest Release](https://img.shields.io/github/v/release/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Release&color=2EA44F)](https://github.com/javadSharifi/AgyConnect/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Build: Static CGO=0](https://img.shields.io/badge/Build-Single%20Static%20Binary-2EA44F?style=flat-square)](INVARIANTS.md)
[![Windows](https://img.shields.io/badge/Windows-PC%20%7C%20ARM64-0078D6?style=flat-square&logo=windows&logoColor=white)](#-windows)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%7C%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](#-macos)
[![Linux](https://img.shields.io/badge/Linux-PC%20%7C%20ARM64%20%7C%20VPS-FCC624?style=flat-square&logo=linux&logoColor=black)](#-linux-و-vps)
[![Telegram](https://img.shields.io/badge/Telegram-Support%20Group-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/+oaiLS5lL1bk3OTk0)
[![GitHub Stars](https://img.shields.io/github/stars/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Stars)](https://github.com/javadSharifi/AgyConnect)

**اللغة:** 🇬🇧 [English](README.md) • 🇮🇷 [فارسی](README.fa.md) • 🇷🇺 [Русский](README.ru.md) • 🇨🇳 [简体中文](README.zh-CN.md) • 🇹🇷 [Türkçe](README.tr.md) • 🇸🇦 [العربية](README.ar.md)

**التوثيق:** [صفحة التوثيق و `llms.txt`](https://javadsharifi.github.io/AgyConnect/) • [مرجع Go (`pkg.go.dev`)](https://pkg.go.dev/github.com/javadSharifi/AgyConnect/v2)

</div>

> **ما هو AgyConnect v2؟**  
> **AgyConnect** هو أداة Go أحادية الملف (`CGO_ENABLED=0`) تجمع بين مشغّل ووكيل محلي انتقائي و**VPN مدمج Xray/V2Ray مع Anti-DPI** و**مبدّل حسابات ذري** لـ **Google Antigravity** (`agy` CLI وسطح المكتب) و**Gemini API** و**Google AI Studio** على **macOS وWindows وLinux**. يعالج أخطاء الحظر الجغرافي مثل `UNSUPPORTED_LOCATION` و`"User location is not supported for the API use"` و`HTTP 403` و`400 FAILED_PRECONDITION` و`Error 1008` دون فك تشفير حركة HTTPS الأخرى.

---

<div align="center">
  <img src="assets/dashboard.jpg" alt="مركز التحكم الويب في AgyConnect v2 — لوحة المعلومات، مجمّع VPN وإدارة الحسابات" width="900" />
</div>

---

## التنزيل والتثبيت السريع

اختر نظام التشغيل الخاص بك أدناه لتنزيل **AgyConnect v2** وتشغيله في ثوانٍ — **دون الحاجة إلى Python أو OpenSSL**.

| نظام التشغيل والمعمارية | رابط التنزيل المباشر | الأجهزة المدعومة |
| :--- | :--- | :--- |
| 🪟 **Windows (64-bit)** | [⬇️ **تنزيل لنظام Windows**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) | Windows 10 / 11 (`amd64` — مثبّت Setup؛ [نسخة Portable](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe)) |
| 🪟 **Windows (ARM64)** | [⬇️ **تنزيل لنظام Windows ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) | أجهزة Surface Pro X وSnapdragon (`arm64` — مثبّت Setup؛ [نسخة Portable](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) |
| 🍎 **macOS (Apple Silicon)** | [⬇️ **تنزيل لنظام macOS**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) | أجهزة Mac بمعالجات Apple Silicon (`arm64` — `.dmg`) |
| 🍎 **macOS (Intel)** | [⬇️ **تنزيل لنظام macOS Intel**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) | أجهزة Mac بمعالجات Intel (`amd64` — `.dmg`) |
| 🐧 **Linux (64-bit)** | [⬇️ **تنزيل لنظام Linux**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) | أجهزة سطح المكتب والخوادم VPS (`amd64`) |
| 🐧 **Linux (ARM64)** | [⬇️ **تنزيل لنظام Linux ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz) | أجهزة Raspberry Pi وخوادم Linux `arm64` |

> جميع الإصدارات (بما في ذلك أرشيفات `.zip` لنظام macOS) متوفرة في صفحة [**GitHub Releases**](https://github.com/javadSharifi/AgyConnect/releases/latest).

### 🪟 Windows
1. **المثبّت (Setup — موصى به):** نزّل [**`AgyConnect-Windows-PC-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) (أو [**`AgyConnect-Windows-Snapdragon-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) لأجهزة ARM64) للتثبيت مع اختصارات سطح المكتب وقائمة ابدأ.
2. **النسخة المحمولة (Portable):** نزّل [**`AgyConnect-Windows-PC.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe) (أو [**`AgyConnect-Windows-Snapdragon.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) و**انقر نقرًا مزدوجًا** ليعمل الوكيل في الخلفية ويفتح **مركز التحكم الويب**.

### 🍎 macOS
**الخيار أ — التثبيت بسطر واحد في الطرفية (موصى به — يعالج Gatekeeper تلقائيًا):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**الخيار ب — مثبّت DMG (يتوفر `.zip` أيضًا في Releases):**
1. نزّل [**`AgyConnect-macOS-M-Series.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) (أو [**`AgyConnect-macOS-Intel.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) لأجهزة Intel).
2. افتح ملف `.dmg` واسحب **`AgyConnect.app`** إلى **`Applications`**، أو انقر نقرًا مزدوجًا على **`Install-Mac.command`** *(في المرة الأولى إذا طلب النظام: انقر بزر الفأرة الأيمن ← **فتح / Open**)*.
3. يزيل المثبّت قيود الحجر الصحي تلقائيًا، ويوقّع الملف، ويثبّت `agyconnect`، وينشئ اختصار `~/Applications/AgyConnect.app` ويفتح مركز التحكم الويب.

### 🐧 Linux و VPS
**الخيار أ — التثبيت بسطر واحد (سطح المكتب وخوادم VPS بدون واجهة):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**الخيار ب — تنزيل الأرشيف:**
1. نزّل وفك ضغط [**`AgyConnect-Linux-PC.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) (أو [**`AgyConnect-Linux-ARM.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz)).
2. شغّل **`Install-Linux.sh`** (أو `Start-Linux.sh`) لتثبيت البرنامج وإنشاء اختصار سطح المكتب.

> **إذا ساعدك AgyConnect في حل خطأ `UNSUPPORTED_LOCATION`، فادعمنا بوضع [⭐ نجمة (Star) على GitHub](https://github.com/javadSharifi/AgyConnect) — مجاناً تماماً ويساعد المطورين الآخرين في العثور على الحل!**

---

## جدول المحتويات

- [التنزيل والتثبيت السريع](#التنزيل-والتثبيت-السريع)
- [لماذا AgyConnect v2؟](#لماذا-agyconnect-v2)
- [كيف يعمل (المعمارية)](#كيف-يعمل-المعمارية)
- [مركز التحكم الويب ولوحة الطرفية](#مركز-التحكم-الويب-ولوحة-الطرفية)
- [مرجع أوامر CLI الكامل](#مرجع-أوامر-cli-الكامل)
- [الإعدادات والمسارات](#الإعدادات-والمسارات)
- [الأمان والخصوصية](#الأمان-والخصوصية)
- [الأسئلة الشائعة (FAQ)](#الأسئلة-الشائعة-faq)
- [البناء من المصدر](#البناء-من-المصدر)
- [المساهمة والأمان والمجتمع](#المساهمة-والأمان-والمجتمع)

---

## لماذا AgyConnect v2؟

تمت إعادة كتابة **AgyConnect v2** من الصفر بلغة Go النقية (`CGO_ENABLED=0`) كملف تنفيذي ثابت واحد مع واجهة ويب مدمجة. يحل أكبر ثلاثة عوائق أمام استخدام **Google Antigravity** (تطبيق سطح المكتب و `agy` CLI) في البيئات المقيدة أو متعددة الحسابات:

| المشكلة / الخطأ | سبب الحدوث | كيف يحلها AgyConnect v2 |
| :--- | :--- | :--- |
| **`UNSUPPORTED_LOCATION` / عدم أهلية الخطة المجانية** | يتحقق Google Antigravity من المنطقة والأهلية عبر استجابات CloudCode `loadCodeAssist` (`ineligibleTiers` / `ineligible_tiers`). | يشغّل وكيل MITM انتقائيًا محليًا (`127.0.0.1:8899`، والبديل `8899..8909`) مع شهادة Root CA محلية تقوم بإزالة `ineligibleTiers` و `ineligible_tiers` من استجابات `/v1internal:loadCodeAssist` (`gzip`، `deflate`، `identity`). |
| **مخاوف الخصوصية مع وكلاء MITM الكاملين** | تقوم وكلاء MITM العامة بفك تشفير جميع حركة مرور HTTPS على جهازك. | **قائمة سماح صارمة من 3 نطاقات:** يفك تشفير `daily-cloudcode-pa.googleapis.com` و `cloudcode-pa.googleapis.com` و `autopush-cloudcode-pa.googleapis.com` فقط على المنفذ `443`. جميع النطاقات والمنافذ الأخرى تمر كـ TCP خام دون فك تشفير. |
| **إعدادات VPN / بروكسي معطلة أو محجوبة** | تفشل العديد من عقد V2Ray العامة مع خوادم Google أو تتوقف أثناء الجلسة. | ماسح **Xray-core** المدمج يختبر `vless://` و `vmess://` و `trojan://` و `ss://` و `socks5://` و `http://` واشتراكات Base64 والمصادر المجانية (`top100`، `verified`، `fast`، `secure` إلخ) مباشرة ضد **Antigravity** و **Gemini API** و **Google AI Studio** مع فحص Geo-IP وسرعة Cloudflare. |
| **لا حاجة لعميل VPN منفصل + تبديل تلقائي عند الفشل** | تشغيل عملاء VPN خارجيين مع وكلاء محليين يسبب تعارض المنافذ أو انقطاع الأنفاق. | **VPN Supervisor** المدمج يرتب الخوادم السليمة، ويتصل بأسرع عقدة، ويراقب صحة النفق، ويكتشف واجهات TUN المتعارضة (`172.19.0.*`، `198.18.*`، `198.19.*`)، وينتقل تلقائيًا عند الانقطاع. |
| **تقييد DPI / TLS وتوجيه Clean-IP** | الشبكات المقيدة تبطئ مصافحة TLS أو تحظر عناوين IP للخوادم. | ملف **Anti-DPI** مدمج (بصمة `chrome` uTLS، `h2`/`http/1.1` ALPN، وتجزئة TLS عبر `FragProxy`) مع دعم وضع `--base` **Clean-IP / Chained**. |
| **تلف الجلسات عند تبديل الحسابات** | يخزن Antigravity حالة المصادقة في عدة مواقع؛ النسخ اليدوي يتلف الرموز. | **مبدّل 4-Store الذري** يأخذ لقطة ويزامن OS Keyring (`go-keyring-base64:`) وملفات `.gemini` و `app_storage.json` وقاعدة `state.vscdb` تحت أقفال نظام الملفات مع استرجاع تلقائي عبر `.rollback.json`. |
| **الاستخدام على Linux بدون واجهة / SSH / VPS** | الأدوات الرسومية فقط لا تعمل على الخوادم البعيدة أو جلسات SSH. | يكتشف تلقائيًا البيئات بدون واجهة (`DISPLAY`/`WAYLAND_DISPLAY` فارغة، أو `SSH_CONNECTION`/`SSH_TTY`، أو `AGY_HEADLESS=1`) ويوفر تحكم CLI كامل (`up`، `scan --connect`، `exec -- agy`، `account`، `web`). |

---

## كيف يعمل (المعمارية)

```mermaid
flowchart LR
    App["Antigravity Desktop / agy CLI"] -->|"HTTPS / Proxy (127.0.0.1:8899)"| Proxy["وكيل MITM انتقائي"]
    Proxy -->|"3 نطاقات CloudCode فقط\n(إزالة ineligibleTiers)"| Upstream
    Proxy -->|"جميع النطاقات الأخرى\n(تمرير TCP خام)"| Upstream
    Upstream["موجه Upstream\n(مباشر أو Xray VPN مدمج)"] -->|"Anti-DPI / Clean IP اختياري"| Internet["Google CloudCode / Gemini / AI Studio"]
    Sup["VPN Supervisor\n(مراقبة الصحة + تبديل تلقائي)"] -.->|"تحديث فوري لـ Upstream"| Proxy
    Web["واجهة الويب المدمجة و REST API\n(127.0.0.1:8990)"] -.->|"رمز الجلسة / كلمة المرور"| Proxy
    Web -.->|"إدارة المجمّع والحسابات"| Sup
```

---

## مركز التحكم الويب ولوحة الطرفية

تشغيل `agyconnect` (بدون أوامر فرعية على نظام سطح مكتب) يشغّل خدمة الوكيل في الخلفية، ويفتح واجهة الويب المدمجة على `http://127.0.0.1:8990/?token=<session-token>` (وينتقل لمنفذ متاح إذا كان `8990` مشغولًا)، ويعرض **لوحة طرفية حية** باختصارات سريعة (`[O]` فتح المتصفح، `[C]` نسخ رابط الويب، `[P]` نسخ عنوان الوكيل، `[R]` تحديث، `[Q]` خروج).

تحتوي واجهة الويب على 4 علامات تبويب:

1. **Dashboard:** بطاقات حالة حية لـ **وكيل MITM المحلي** (المنفذ، حالة CA، عملية Antigravity المرتبطة)، **VPN المدمج و IP الخروج**، **الحساب النشط** (مع الخطة والحصة المتبقية)، **مجمّع خوادم VPN**، و**صحة نقاط نهاية Antigravity / Gemini**.
2. **VPN & Scanner:** فحص المصادر المجانية، لصق روابط الاشتراك أو الروابط اليدوية (`vless://` / `vmess://` / `trojan://` / `ss://` / `socks5://` / `http://`)، تفعيل **Anti-DPI**، قياس سرعة أفضل الخوادم، والتبديل بنقرة واحدة.
3. **Accounts:** حفظ لقطات الجلسات النشطة، فحص **الخطة والحصة المتبقية** عبر حسابات Google المحفوظة، اكتشاف تعارضات الهوية عبر مخازن الاعتماد، والتبديل أو الحذف مع استرجاع تلقائي عند الفشل.
4. **Diagnostics & Updates:** تشغيل تشخيص النظام (`doctor`)، تثبيت/تحديث **Xray-core** الرسمي (مع التحقق عبر SHA-256 وشريط تقدم مباشر)، فحص السجلات الحية، وتطبيق التحديثات.

### الوصول إلى واجهة الويب عن بُعد / VPS
- **عبر نفق SSH (موصى به على VPS):**
  ```bash
  agyconnect web --no-browser
  # ثم على جهازك المحلي:
  ssh -N -L 8990:127.0.0.1:8990 user@your-vps
  ```
- **الربط المباشر عن بُعد (يتطلب كلمة مرور):**
  ```bash
  agyconnect web --listen 0.0.0.0:8990 --password "your-strong-password"
  ```
  *(يرفض التشغيل على عناوين غير محلية بدون `--password`.)*

---

## مرجع أوامر CLI الكامل

### دليل استخدام CLI خطوة بخطوة

**1. التثبيت عبر CLI (macOS / Linux / VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
```
*(على Windows، نزّل `AgyConnect-Windows-PC.exe` وشغّله من PowerShell/CMD أو أضفه إلى `PATH`.)*

**2. وضع CLI التفاعلي المرقم (التبديل بين الأقسام بالأرقام `1`، `2`، `3`، `4` ...):**
```bash
agyconnect menu
```
*(على خوادم Linux بدون واجهة / SSH، يفتح الأمر `agyconnect` هذه القائمة المرقمة تلقائيًا.)*  
ما عليك سوى إدخال الرقم للانتقال بين الأقسام:
- `1` — **Quick Connect** (فحص والاتصال بأسرع VPN)
- `2` — **VPN Servers** (تبديل / التالي / إيقاف / إعداد)
- `3` — **Accounts** (تبديل الحساب / حصة 5 ساعات والأسبوعية / أفضل رصيد)
- `4` — **Proxy & IP** (تشغيل / إيقاف / فحص IP / تشخيص `doctor`)
- `5` — **Run Command via Proxy** (تشغيل `exec -- agy`)
- `6` — **Web UI** (`--no-browser`)

**3. أو تشغيل أوامر CLI مباشرة:**
```bash
# فحص النظام وشهادة CA وإمكانية الوصول إلى Google / Antigravity
agyconnect doctor
agyconnect check-ip

# (اختياري) تثبيت Xray-core والاتصال تلقائيًا بأسرع عقدة VPN مجانية
agyconnect install-xray
agyconnect scan --connect

# تشغيل وكيل MITM المحلي وفتح Antigravity (أو تشغيل أي أمر CLI عبر الوكيل)
agyconnect up --launch
agyconnect exec -- agy

# حفظ حسابات Google وفحص الحصة المتبقية والتبديل بينها بأمان
agyconnect account save work
agyconnect account list
agyconnect account quota
agyconnect account switch work
```

> **تلميح:** شغّل `agyconnect` بدون وسائط على سطح المكتب لفتح **لوحة الطرفية الحية**.

### الخيارات العامة
- `--port <int>` — منفذ وكيل MITM المحلي المفضل (الافتراضي: `8899` أو `AGY_PROXY_PORT`).
- `--dir <path>` — تغيير مجلد الحالة (الافتراضي: `AGY_PROXY_DIR` أو `~/.config/agy-proxy`).

### الأوامر الأساسية والوكيل
| الأمر | الوصف | الخيارات والأمثلة |
| :--- | :--- | :--- |
| `agyconnect` | تشغيل الوكيل + واجهة الويب + لوحة الطرفية الحية (سطح المكتب)، أو القائمة التفاعلية (headless TTY) | `agyconnect` |
| `agyconnect menu` | فتح قائمة CLI التفاعلية المرقمة | `agyconnect menu` |
| `agyconnect up` | تشغيل خدمة الوكيل في الخلفية | `--launch` (تشغيل Antigravity)، `--service` (التشغيل التلقائي مع النظام) |
| `agyconnect down` | إيقاف خدمة الوكيل والمراقب وأنفاق VPN المُدارة | `agyconnect down` |
| `agyconnect status` | عرض حالة الوكيل وVPN وخدمة النظام والحساب النشط | `agyconnect status` |
| `agyconnect doctor` | تشغيل تشخيص شامل للنظام وCA والمنافذ والمخازن | `agyconnect doctor` |
| `agyconnect check-ip` | فحص الوصول إلى Google ونقاط نهاية Antigravity ومنطقة الخروج | `--proxy <url>` |
| `agyconnect exec -- <cmd>` | تشغيل أي أمر مع حقن متغيرات بيئة الوكيل وCA لـ `agyconnect` | `agyconnect exec -- agy` |
| `agyconnect proxy` | تشغيل وكيل MITM الانتقائي + مشرف VPN في المقدمة | `--strict-port`، `--upstream <url>` |
| `agyconnect watch` | تشغيل مراقب الارتباط التلقائي لـ Antigravity في المقدمة | `agyconnect watch` |
| `agyconnect web` | تشغيل خادم واجهة الويب المدمجة | `--listen 127.0.0.1:8990`، `--password <pass>`، `--no-browser` |
| `agyconnect install-xray` | تنزيل ملف Xray-core الرسمي والتحقق من SHA-256 | `--proxy <url>` |
| `agyconnect update` | التحقق من تحديثات GitHub Releases (وتطبيقها اختياريًا) | `--apply`، `--proxy <url>` |
| `agyconnect version` | طباعة رقم الإصدار ومعرف git commit | `agyconnect version` |

### أوامر الماسح وVPN المدمج
```bash
# فحص الإعدادات المجانية الافتراضية والاتصال تلقائيًا بأسرع عقدة
agyconnect scan --connect

# فحص مصدر محدد مع تحديد التوازي وتصدير الروابط السليمة
agyconnect scan --source top100 --concurrency 16 --top 5 --out healthy.txt --format links

# فحص Clean-IP / متسلسل باستخدام إعداد أساسي
agyconnect scan clean_ips.txt --base "vless://..." --anti-dpi --connect

# إدارة مجمّع VPN المدمج
agyconnect vpn status               # عرض خوادم المجمّع والعقدة النشطة
agyconnect vpn setup <links-or-url> # حفظ الروابط/الاشتراك في المجمّع والاتصال
agyconnect vpn switch 2             # التبديل إلى الخادم رقم 2
agyconnect vpn next                 # الانتقال إلى الخادم التالي في المجمّع
agyconnect vpn off                  # إيقاف VPN المدمج
agyconnect vpn clear                # إيقاف VPN ومسح المجمّع المحفوظ
```

المصادر المدعومة في `--source`: `default`، `top100`، `verified`، `fast`، `secure`، `all`، `heavy`، `vless`، `vmess`، `trojan`، `ss`.  
صيغ التصدير في `--format`: `links`، `base64`، `json`، `xray`.

### أوامر تعدد الحسابات
```bash
agyconnect account list                    # عرض الملفات المحفوظة والجلسة النشطة والحصة المتبقية
agyconnect account quota [name]            # جلب الرصيد/الحصة المتبقية (--json للإخراج بصيغة JSON)
agyconnect account save [name]             # حفظ لقطة من جلسة Antigravity النشطة
agyconnect account switch <name>           # تبديل الحساب وإعادة تشغيل Antigravity
agyconnect account switch <name> --no-restart
agyconnect account delete <name>           # حذف ملف محفوظ
agyconnect account doctor                  # فحص مخازن الاعتماد الأربعة بحثًا عن تعارضات
```

---

## الإعدادات والمسارات

| المتغير | الغرض | الافتراضي |
| :--- | :--- | :--- |
| `AGY_PROXY_DIR` | تغيير مجلد حالة/إعدادات AgyConnect | `~/.config/agy-proxy` |
| `AGY_PROXY_PORT` | منفذ وكيل MITM المحلي المفضل | `8899` (بديل `8899..8909`) |
| `AGY_HEADLESS` | إجبار وضع CLI بدون واجهة (`1`) | يُكتشف تلقائيًا على Linux بدون شاشة أو عبر SSH |

تُحفظ جميع ملفات التشغيل داخل `~/.config/agy-proxy/` (أو `AGY_PROXY_DIR`):
- `ca/` — شهادة Root CA المولدة محليًا (`ca.crt`، `ca.key`، `ca-bundle.pem`) والشهادات المؤقتة (`leaves/`).
- `accounts/` — لقطات الحسابات المشفرة/المحمية بالصلاحيات.
- `bin/` — ملف `xray` التنفيذي المتحقق منه عبر SHA-256.
- `vpn_state.json`، `vpn_runtime.json`، `configs.txt` — مجمّع VPN وحالة التشغيل المحفوظة.
- `proxy.port`، `proxy.pid`، `proxy.token`، `proxy.log` — حالة خدمة الوكيل ورمز التحكم (`0600`).

---

## الأمان والخصوصية

تم تصميم **AgyConnect v2** وفق مبدأ الحد الأدنى من الصلاحيات، وعزل حركة المرور بدقة، ومعالجة البيانات الحساسة محلياً فقط:

- **قائمة سماح صارمة لـ 3 نطاقات فقط (Strict 3-Host Allowlist):** يقوم البروكسي المحلي (`127.0.0.1:8899..8909`) بفك تشفير حركة المرور **فقط** للنطاقات `daily-cloudcode-pa.googleapis.com` و`cloudcode-pa.googleapis.com` و`autopush-cloudcode-pa.googleapis.com` على المنفذ `443`. أما جميع النطاقات والمنافذ الأخرى (المصرفية، التصفح الشخصي، إلخ) فتمر عبر TCP خام دون فك تشفير.
- **شهادة Root CA محلية بالكامل:** يتم إنشاء الشهادة والمفتاح الخاص (`ca.key`) محلياً على جهازك عند التشغيل الأول ولا يغادران جهازك أبداً.
- **حماية الحسابات وبيانات الاعتماد:** يتم فك ترميز رموز JWT/OAuth محلياً دون أي اتصالات شبكة (بينما تتصل فحوصات الحصة الصريحة مباشرة بواجهة Google CloudCode API الرسمية). يتم تشفير لقطات الحسابات وملفات التراجع باستخدام **Windows DPAPI** على Windows، أو تقييدها بصلاحيات `0600` على macOS/Linux مع أقفال ملفات على مستوى نظام التشغيل.
- **واجهة ويب مقيدة بالمحلي (Loopback) ومصادقة بالرمز:** ترتبط واجهة التحكم الويب افتراضياً بالعنوان `127.0.0.1` فقط وتتطلب رمز Bearer عشوائي من 32 محرفاً لكل جلسة. يتم رفض الربط غير المحلي (`--listen 0.0.0.0:...`) ما لم يتم تحديد `--password` صراحةً.
- **التحقق من سلامة التنزيلات (SHA-256):** تتحقق أوامر التحديث التلقائي (`agyconnect update --apply`) و`install.sh` و`agyconnect install-xray` من بصمات **SHA-256** الرسمية (`checksums.txt` / `.dgst`).

للمزيد من التفاصيل والإبلاغ الخاص عن الثغرات، راجع [SECURITY.md](SECURITY.md).

---

## الأسئلة الشائعة (FAQ)

### كيف يعالج AgyConnect v2 خطأ `UNSUPPORTED_LOCATION` و `"User location is not supported for the API use"` في Google Antigravity؟
عندما يستعلم Antigravity أو `agy` CLI عن `/v1internal:loadCodeAssist` على خوادم Google CloudCode، يقوم وكيل MITM الانتقائي المحلي بإزالة حقول `ineligibleTiers` و `ineligible_tiers` من استجابة JSON، ومع التوجيه عبر عقدة Clean-IP / Anti-DPI سليمة يتم تجاوز أخطاء `HTTP 403` و`400 FAILED_PRECONDITION` و`Error 1008` بنجاح.

### هل AgyConnect آمن؟ وهل يفك تشفير كل حركة مرور HTTPS الخاصة بي؟
لا. يفرض AgyConnect v2 **قائمة سماح صارمة من 3 نطاقات فقط**: يتم فك تشفير `daily-cloudcode-pa.googleapis.com` و `cloudcode-pa.googleapis.com` و `autopush-cloudcode-pa.googleapis.com` على المنفذ `443` فقط. جميع النطاقات والمنافذ الأخرى تمر عبر TCP خام. والمفتاح الخاص لشهادة CA المحلية لا يغادر جهازك أبدًا. راجع [SECURITY.md](SECURITY.md) للتفاصيل الكاملة.

### لماذا توقف VPN المدمج بعد إعادة تشغيل الكمبيوتر؟
حسب التصميم (راجع [INVARIANTS.md](INVARIANTS.md))، يعطّل AgyConnect v2 تلقائيًا حالة VPN المحفوظة من إقلاع سابق حتى لا يبدأ نظامك بمسار بروكسي قديم أو معطل.

### كيف أستخدم AgyConnect على خادم Linux بدون واجهة أو VPS؟
ثبّته عبر `curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash`، ثم شغّل `agyconnect scan --connect` (أو `agyconnect up`)، وشغّل أوامرك عبر `agyconnect exec -- agy`. للوصول إلى لوحة الويب، شغّل `agyconnect web --no-browser` وأعد توجيه المنفذ `8990` عبر SSH.

---

## البناء من المصدر

يتطلب **Go 1.23+** (يستخدم CI الإصدار **Go 1.25**):

```bash
# التثبيت المباشر عبر Go
go install github.com/javadSharifi/AgyConnect/v2/cmd/agyconnect@latest

# أو البناء من المصدر
git clone https://github.com/javadSharifi/AgyConnect.git
cd AgyConnect

# الفحص الساكن وتشغيل الاختبارات
make vet
make test

# بناء ملف ثنائي ثابت للنظام الحالي (المخرج في bin/agyconnect)
make build

# بناء جميع إصدارات المنصات الستة (المخرج في dist/)
make build-all
```

---

## المساهمة والأمان والمجتمع

- **المساهمة:** اقرأ [CONTRIBUTING.md](CONTRIBUTING.md) و [INVARIANTS.md](INVARIANTS.md) قبل فتح طلب سحب (Pull Request).
- **الأمان:** اقرأ [SECURITY.md](SECURITY.md) للاطلاع على البنية الأمنية وإجراءات الإبلاغ الخاص عن الثغرات.
- **المجتمع والدعم:** انضم إلى [مجموعة Telegram](https://t.me/+oaiLS5lL1bk3OTk0).
- **الترخيص:** مفتوح المصدر بموجب **رخصة MIT** — راجع [LICENSE](LICENSE).

---

## ⭐ الدعم وسجل النجوم (Star History)

إذا كان **AgyConnect v2** مفيداً لك في تجاوز الحظر الجغرافي أو إدارة حسابات Antigravity بسلاسة، يمكنك دعم المشروع عبر منحه **⭐ نجمة (Star)** على GitHub!

[![Star History Chart](https://api.star-history.com/svg?repos=javadSharifi/AgyConnect&type=Date)](https://www.star-history.com/#javadSharifi/AgyConnect&Date)
