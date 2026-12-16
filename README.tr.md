<div align="center">

<img src="assets/logo.jpg" alt="AgyConnect v2 — Google Antigravity Proxy, Anti-DPI VPN ve Hesap Değiştirici" width="132" />

# AgyConnect v2

**Google Antigravity (`agy` CLI ve Masaüstü) için `UNSUPPORTED_LOCATION` ve Bölge Engellerini Çözün**  
*Seçici MITM Proxy • Anti-DPI Destekli Dahili Xray/V2Ray VPN • Atomik Çoklu Hesap Değiştirici*

[![Latest Release](https://img.shields.io/github/v/release/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Release&color=2EA44F)](https://github.com/javadSharifi/AgyConnect/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Build: Static CGO=0](https://img.shields.io/badge/Build-Single%20Static%20Binary-2EA44F?style=flat-square)](INVARIANTS.md)
[![Windows](https://img.shields.io/badge/Windows-PC%20%7C%20ARM64-0078D6?style=flat-square&logo=windows&logoColor=white)](#-windows)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%7C%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](#-macos)
[![Linux](https://img.shields.io/badge/Linux-PC%20%7C%20ARM64%20%7C%20VPS-FCC624?style=flat-square&logo=linux&logoColor=black)](#-linux-ve-vps)
[![Telegram](https://img.shields.io/badge/Telegram-Support%20Group-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/+oaiLS5lL1bk3OTk0)
[![GitHub Stars](https://img.shields.io/github/stars/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Stars)](https://github.com/javadSharifi/AgyConnect)

**Dil:** 🇬🇧 [English](README.md) • 🇮🇷 [فارسی](README.fa.md) • 🇷🇺 [Русский](README.ru.md) • 🇨🇳 [简体中文](README.zh-CN.md) • 🇹🇷 [Türkçe](README.tr.md) • 🇸🇦 [العربية](README.ar.md)

**Belgeler:** [Proje Sitesi ve `llms.txt`](https://javadsharifi.github.io/AgyConnect/) • [Go Referansı (`pkg.go.dev`)](https://pkg.go.dev/github.com/javadSharifi/AgyConnect/v2)

</div>

> **AgyConnect v2 nedir?**  
> **AgyConnect**, **macOS, Windows ve Linux** için **Google Antigravity** (`agy` CLI ve Masaüstü), **Gemini API** ve **Google AI Studio** üzerinde `UNSUPPORTED_LOCATION`, `"User location is not supported for the API use"`, `HTTP 403`, `400 FAILED_PRECONDITION` ve `Error 1008` bölge kısıtlamalarını çözen; seçici MITM proxy, dahili **Xray/V2Ray Anti-DPI VPN** ve **4-depolu atomik hesap değiştirici** içeren tek ikili Go (`CGO_ENABLED=0`) aracıdır.

---

<div align="center">
  <img src="assets/dashboard.jpg" alt="AgyConnect v2 Web Kontrol Merkezi — Gösterge Paneli, VPN Havuzu ve Hesap Yönetimi" width="900" />
</div>

---

## Hızlı İndirme ve Kurulum

Aşağıdan işletim sisteminizi seçin ve **AgyConnect v2**'yi saniyeler içinde başlatın — **Python veya OpenSSL bağımlılığı gerektirmez**.

| İşletim Sistemi ve Mimari | Doğrudan İndirme | Hedef Cihazlar |
| :--- | :--- | :--- |
| 🪟 **Windows (64-bit)** | [⬇️ **Windows için İndir**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) | Windows 10 / 11 (`amd64` — Kurulum; [Portable `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe)) |
| 🪟 **Windows (ARM64)** | [⬇️ **Windows ARM64 için İndir**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) | Surface Pro X ve Snapdragon (`arm64` — Kurulum; [Portable `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) |
| 🍎 **macOS (Apple Silicon)** | [⬇️ **macOS için İndir**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) | Apple Silicon Mac'ler (`arm64` — `.dmg`) |
| 🍎 **macOS (Intel)** | [⬇️ **macOS Intel için İndir**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) | Intel işlemcili Mac'ler (`amd64` — `.dmg`) |
| 🐧 **Linux (64-bit)** | [⬇️ **Linux için İndir**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) | Masaüstü ve VPS (`amd64`) |
| 🐧 **Linux (ARM64)** | [⬇️ **Linux ARM64 için İndir**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz) | Raspberry Pi ve ARM64 sunucular (`arm64`) |

> Tüm sürümler (macOS `.zip` arşivleri dahil) [**GitHub Releases**](https://github.com/javadSharifi/AgyConnect/releases/latest) sayfasında mevcuttur.

### 🪟 Windows
1. **Kurulum (Setup — Önerilen):** Masaüstü ve Başlat Menüsü kısayolları için [**`AgyConnect-Windows-PC-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) (ARM64 için [**`AgyConnect-Windows-Snapdragon-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe)) dosyasını indirip kurun.
2. **Taşınabilir (Portable):** [**`AgyConnect-Windows-PC.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe) (veya [**`AgyConnect-Windows-Snapdragon.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) dosyasına **çift tıklayın** — arka plan proxy servisini başlatır ve tarayıcınızda **Web Kontrol Merkezi**ni açar.

### 🍎 macOS
**Seçenek A — Tek Satır Terminal Kurulumu (Önerilen — Gatekeeper'ı otomatik ayarlar):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**Seçenek B — DMG Kurulumu (`.zip` de Releases sayfasında mevcuttur):**
1. [**`AgyConnect-macOS-M-Series.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) (veya Intel için [**`AgyConnect-macOS-Intel.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg)) dosyasını indirin.
2. `.dmg` dosyasını açıp **`AgyConnect.app`** uygulamasını **`Applications`** klasörüne sürükleyin veya **`Install-Mac.command`** dosyasına çift tıklayın *(ilk seferde macOS sorarsa: sağ tık → **Aç**)*.
3. Kurulum karantina özniteliklerini temizler, ikili dosyayı imzalar, `agyconnect`'i kurar, `~/Applications/AgyConnect.app` kısayolunu oluşturur ve Web Kontrol Merkezi'ni açar.

### 🐧 Linux ve VPS
**Seçenek A — Tek Satır Kurulum (Masaüstü ve Başsız/Headless VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**Seçenek B — Arşiv İndirme:**
1. [**`AgyConnect-Linux-PC.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) (veya ARM64 için [**`AgyConnect-Linux-ARM.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz)) dosyasını indirip açın.
2. İkili dosyayı kurmak ve masaüstü kısayolu oluşturmak için **`Install-Linux.sh`** (veya `Start-Linux.sh`) betiğini çalıştırın.

> **AgyConnect `UNSUPPORTED_LOCATION` hatasını çözmenize yardımcı olduysa, GitHub'da [⭐ Yıldız (Star)](https://github.com/javadSharifi/AgyConnect) vererek projeyi destekleyebilirsiniz — tamamen ücretsizdir ve diğer geliştiricilerin de çözümü bulmasına yardımcı olur!**

---

## İçindekiler

- [Hızlı İndirme ve Kurulum](#hızlı-i̇ndirme-ve-kurulum)
- [Neden AgyConnect v2?](#neden-agyconnect-v2)
- [Nasıl Çalışır (Mimari)](#nasıl-çalışır-mimari)
- [Web Kontrol Merkezi ve Terminal Paneli](#web-kontrol-merkezi-ve-terminal-paneli)
- [Tam CLI Komut Referansı](#tam-cli-komut-referansı)
- [Yapılandırma ve Dizinler](#yapılandırma-ve-dizinler)
- [Güvenlik ve Gizlilik](#güvenlik-ve-gizlilik)
- [Sıkça Sorulan Sorular (SSS)](#sıkça-sorulan-sorular-sss)
- [Kaynaktan Derleme](#kaynaktan-derleme)
- [Katkıda Bulunma, Güvenlik ve Topluluk](#katkıda-bulunma-güvenlik-ve-topluluk)

---

## Neden AgyConnect v2?

**AgyConnect v2**, dahili Web arayüzüne sahip tek bir statik ikili dosya olarak saf Go (`CGO_ENABLED=0`) ile sıfırdan yeniden yazılmıştır. Kısıtlı ağlarda veya çoklu hesap ortamlarında **Google Antigravity** (Masaüstü Uygulaması ve `agy` CLI) kullanımının önündeki en büyük üç engeli çözer:

| Sorun / Hata | Neden Oluşur? | AgyConnect v2 Nasıl Çözer? |
| :--- | :--- | :--- |
| **`UNSUPPORTED_LOCATION` / Ücretsiz Plan Engeli** | Google Antigravity, CloudCode `loadCodeAssist` yanıtları (`ineligibleTiers` / `ineligible_tiers`) üzerinden bölge ve uygunluk kontrolü yapar. | Yerel olarak oluşturulan Kök CA ile seçici bir MITM proxy (`127.0.0.1:8899`, yedek `8899..8909`) çalıştırır ve `/v1internal:loadCodeAssist` yanıtlarındaki `ineligibleTiers` ve `ineligible_tiers` alanlarını temizler (`gzip`, `deflate`, `identity`). |
| **Tam Trafik MITM Proxy Gizlilik Endişeleri** | Genel MITM proxy'ler cihazınızdaki tüm HTTPS trafiğinin şifresini çözer. | **Katı 3 Alan Adı İzin Listesi:** Yalnızca `443` portundaki `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com` ve `autopush-cloudcode-pa.googleapis.com` adreslerinin şifresini çözer. Diğer tüm trafik ham TCP olarak şifre çözülmeden geçer. |
| **Bozuk veya Engellenmiş VPN / Proxy Sunucuları** | Birçok açık V2Ray/proxy düğümü Google uç noktalarına bağlanamaz veya oturum ortasında kesilir. | Dahili **Xray-core** toplu tarayıcısı; `vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`, Base64 aboneliklerini ve ücretsiz ön ayarları (`top100`, `verified`, `fast`, `secure` vb.) doğrudan **Antigravity**, **Gemini API** ve **Google AI Studio** üzerinde test eder, çıkış Geo-IP ve Cloudflare hız testi yapar. |
| **Ayrı VPN İstemcisi Gerekmez + Otomatik Yedekleme** | Harici VPN istemcilerini yerel proxy'lerle birlikte çalıştırmak port çakışmalarına yol açar. | Dahili **VPN Supervisor** sağlıklı sunucuları sıralar, en hızlı düğüme bağlanır, tünel sağlığını izler, çakışan TUN arayüzlerini (`172.19.0.*`, `198.18.*`, `198.19.*`) algılar ve kopmalarda otomatik olarak yedek düğüme geçer. |
| **DPI / TLS Kısıtlaması ve Clean-IP Yönlendirmesi** | Kısıtlayıcı ağlar TLS el sıkışmalarını yavaşlatır veya sunucu IP'lerini engeller. | Dahili **Anti-DPI** profili (`chrome` uTLS parmak izi, `h2`/`http/1.1` ALPN, `FragProxy` ile TLS parçalama) ve `--base` **Clean-IP / Zincirleme Mod** desteği sunar. |
| **Hesap Değiştirirken Bozulmuş Oturumlar** | Antigravity kimlik doğrulama durumunu birden fazla konumda saklar; elle kopyalamak belirteçleri bozar. | **4-Store Atomik Değiştirici**, işletim sistemi dosya kilitleri altında OS Keyring (`go-keyring-base64:`), `.gemini` dosyaları, `app_storage.json` ve SQLite `state.vscdb` depolarını yedekleyip senkronize eder ve hata durumunda `.rollback.json` ile otomatik geri alır. |
| **Başsız Linux / SSH / VPS Kullanımı** | Yalnızca GUI olan araçlar uzak sunucularda veya SSH oturumlarında çalışmaz. | Başsız ortamları otomatik algılar (`DISPLAY`/`WAYLAND_DISPLAY` boş, `SSH_CONNECTION`/`SSH_TTY` ayarlı veya `AGY_HEADLESS=1`) ve tam CLI kontrolü (`up`, `scan --connect`, `exec -- agy`, `account`, `web`) sağlar. |

---

## Nasıl Çalışır (Mimari)

```mermaid
flowchart LR
    App["Antigravity Desktop / agy CLI"] -->|"HTTPS / Proxy (127.0.0.1:8899)"| Proxy["Seçici MITM Proxy"]
    Proxy -->|"Yalnızca 3 CloudCode Alan Adı\n(ineligibleTiers temizlenir)"| Upstream
    Proxy -->|"Diğer Tüm Alan Adları\n(Ham TCP Geçişi)"| Upstream
    Upstream["Upstream Yönlendirici\n(Doğrudan veya Dahili Xray VPN)"] -->|"İsteğe Bağlı Anti-DPI / Clean IP"| Internet["Google CloudCode / Gemini / AI Studio"]
    Sup["VPN Supervisor\n(Sağlık + Otomatik Yedekleme)"] -.->|"Upstream Canlı Yenileme"| Proxy
    Web["Dahili Web UI & REST API\n(127.0.0.1:8990)"] -.->|"Oturum Token / Şifre Doğrulama"| Proxy
    Web -.->|"Havuz ve Hesap Yönetimi"| Sup
```

---

## Web Kontrol Merkezi ve Terminal Paneli

Masaüstü bir işletim sisteminde `agyconnect` komutunu (alt komut olmadan) çalıştırmak; proxy servisini başlatır, `http://127.0.0.1:8990/?token=<session-token>` adresinde dahili Web UI'yi açar (`8990` doluysa boş bir porta geçer) ve hızlı kısayollara sahip **canlı bir Terminal Paneli** (`[O]` tarayıcıyı aç, `[C]` Web UI URL'sini kopyala, `[P]` proxy adresini kopyala, `[R]` yenile, `[Q]` çıkış) gösterir.

Web arayüzü 4 sekmeden oluşur:

1. **Dashboard:** **Yerel MITM Proxy** (port, CA durumu, bağlı Antigravity işlemi), **Dahili VPN ve Çıkış IP**, **Aktif Hesap** (paket ve kalan kota ile), **VPN Sunucu Havuzu** ve **Antigravity / Gemini Uç Nokta Sağlığı** için canlı durum kartları.
2. **VPN & Scanner:** Ücretsiz ön ayar kaynaklarını tarayın, abonelik URL'lerini veya `vless://` / `vmess://` / `trojan://` / `ss://` / `socks5://` / `http://` bağlantılarını yapıştırın, **Anti-DPI**'yı etkinleştirin, en iyi sunucuları test edin ve tek tıkla geçiş yapın.
3. **Accounts:** Aktif oturumların anlık görüntüsünü alın, kayıtlı Google hesaplarındaki **paket ve kalan kotayı** kontrol edin, kimlik deposu çakışmalarını tespit edin ve hata durumunda otomatik geri alma ile hesap değiştirin veya silin.
4. **Diagnostics & Updates:** Sistem tanılamasını (`doctor`) çalıştırın, resmi **Xray-core**'u kurun/güncelleyin (canlı indirme ilerlemesiyle SHA-256 doğrulamalı), canlı günlükleri inceleyin ve güncellemeleri uygulayın.

### Uzaktan / VPS Web UI Erişimi
- **SSH Tüneli Üzerinden (VPS'te Önerilen):**
  ```bash
  agyconnect web --no-browser
  # Ardından yerel makinenizde:
  ssh -N -L 8990:127.0.0.1:8990 user@your-vps
  ```
- **Doğrudan Uzak Bağlantı (Şifre Zorunludur):**
  ```bash
  agyconnect web --listen 0.0.0.0:8990 --password "guclu-sifreniz"
  ```
  *(Loopback dışındaki adreslere `--password` olmadan bağlanmaya izin verilmez.)*

---

## Tam CLI Komut Referansı

### Adım Adım CLI Kullanım Rehberi

**1. CLI Üzerinden Kurulum (macOS / Linux / VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
```
*(Windows'ta `AgyConnect-Windows-PC.exe` dosyasını indirip PowerShell/CMD'den çalıştırabilir veya `PATH`'e ekleyebilirsiniz.)*

**2. Etkileşimli Numaralı CLI Modu (`1`, `2`, `3`, `4` ... ile bölümler arasında geçiş yapın):**
```bash
agyconnect menu
```
*(Başsız Linux / SSH sunucularında `agyconnect` komutu bu numaralı menüyü otomatik olarak açar.)*  
Bölümler arasında geçiş yapmak için sadece numara girin:
- `1` — **Quick Connect** (En hızlı VPN'i tara ve bağlan)
- `2` — **VPN Servers** (Değiştir / Sonraki / Kapat / Kurulum)
- `3` — **Accounts** (Hesap Değiştir / 5s & Haftalık % / En İyi Kota)
- `4` — **Proxy & IP** (Başlat / Durdur / IP Kontrolü / `doctor`)
- `5` — **Run Command via Proxy** (`exec -- agy` çalıştır)
- `6` — **Web UI** (`--no-browser`)

**3. Veya doğrudan CLI komutlarını çalıştırın:**
```bash
# Sisteminizi, CA sertifikasını ve Google / Antigravity erişimini kontrol edin
agyconnect doctor
agyconnect check-ip

# (İsteğe bağlı) Xray-core'u kurun ve en hızlı ücretsiz VPN düğümüne bağlanın
agyconnect install-xray
agyconnect scan --connect

# Yerel MITM proxy'yi başlatın ve Antigravity'yi açın (veya herhangi bir CLI komutunu sarın)
agyconnect up --launch
agyconnect exec -- agy

# Google hesaplarını güvenli şekilde kaydedin, kotayı kontrol edin ve değiştirin
agyconnect account save work
agyconnect account list
agyconnect account quota
agyconnect account switch work
```

> **İpucu:** Masaüstünde argümansız `agyconnect` çalıştırarak canlı **Terminal Paneli**'ni açabilirsiniz.

### Genel Bayraklar (Flags)
- `--port <int>` — Tercih edilen yerel MITM proxy portu (varsayılan: `8899` veya `AGY_PROXY_PORT`).
- `--dir <path>` — Durum dizinini geçersiz kıl (varsayılan: `AGY_PROXY_DIR` veya `~/.config/agy-proxy`).

### Temel ve Proxy Komutları
| Komut | Açıklama | Önemli Bayraklar ve Örnekler |
| :--- | :--- | :--- |
| `agyconnect` | Proxy + Web UI + canlı terminal paneli (masaüstü), etkileşimli menü (başsız TTY) veya durum özeti başlatır | `agyconnect` |
| `agyconnect menu` | Numaralı etkileşimli CLI menüsünü açar | `agyconnect menu` |
| `agyconnect up` | Arka plan proxy servisini başlatır | `--launch` (Antigravity'yi başlat), `--service` (otomatik başlatmayı aç) |
| `agyconnect down` | Proxy servisini, izleyiciyi ve yönetilen VPN tünellerini durdurur | `agyconnect down` |
| `agyconnect status` | Proxy, VPN, sistem servisi ve aktif hesap durumunu gösterir | `agyconnect status` |
| `agyconnect doctor` | Tam sistem, CA, port ve depo tanılaması çalıştırır | `agyconnect doctor` |
| `agyconnect check-ip` | Google erişilebilirliğini, Antigravity uç noktalarını ve çıkış bölgesini test eder | `--proxy <url>` |
| `agyconnect exec -- <cmd>` | Herhangi bir komutu `agyconnect` proxy ve CA ortam değişkenleriyle çalıştırır | `agyconnect exec -- agy` |
| `agyconnect proxy` | Ön planda seçici MITM proxy + VPN supervisor çalıştırır | `--strict-port`, `--upstream <url>` |
| `agyconnect watch` | Ön planda Antigravity otomatik bağlanma izleyicisini çalıştırır | `agyconnect watch` |
| `agyconnect web` | Dahili Web UI sunucusunu başlatır | `--listen 127.0.0.1:8990`, `--password <pass>`, `--no-browser` |
| `agyconnect install-xray` | Resmi Xray-core ikili dosyasını indirir ve SHA-256 ile doğrular | `--proxy <url>` |
| `agyconnect update` | GitHub Releases güncellemelerini kontrol eder (ve isteğe bağlı uygular) | `--apply`, `--proxy <url>` |
| `agyconnect version` | Sürüm ve git commit bilgisini yazdırır | `agyconnect version` |

### Tarayıcı ve Dahili VPN Komutları
```bash
# Varsayılan ücretsiz yapılandırmaları tara ve en hızlı düğüme otomatik bağlan
agyconnect scan --connect

# Belirli bir kaynağı özel eşzamanlılıkla tara ve sağlıklı bağlantıları dışa aktar
agyconnect scan --source top100 --concurrency 16 --top 5 --out healthy.txt --format links

# Temel bir yapılandırma kullanarak Clean-IP / zincirleme tarama
agyconnect scan clean_ips.txt --base "vless://..." --anti-dpi --connect

# Dahili VPN havuzunu yönet
agyconnect vpn status               # Havuz sunucularını ve aktif düğümü listele
agyconnect vpn setup <links-or-url> # Bağlantıları/aboneliği havuza kaydet ve bağlan
agyconnect vpn switch 2             # 2 numaralı sunucuya geç (1 tabanlı indeks)
agyconnect vpn next                 # Havuzdaki bir sonraki sunucuya geç
agyconnect vpn off                  # Dahili VPN'i kapat
agyconnect vpn clear                # VPN'i kapat ve kayıtlı havuzu temizle
```

Desteklenen `--source` ön ayarları: `default`, `top100`, `verified`, `fast`, `secure`, `all`, `heavy`, `vless`, `vmess`, `trojan`, `ss`.  
Desteklenen `--format` dışa aktarma biçimleri: `links`, `base64`, `json`, `xray`.

### Çoklu Hesap Komutları
```bash
agyconnect account list                    # Kayıtlı profilleri, aktif oturumu ve kalan kotayı listele
agyconnect account quota [name]            # Kalan krediyi/kotayı getir (JSON için --json)
agyconnect account save [name]             # Aktif Antigravity oturumunun anlık görüntüsünü kaydet
agyconnect account switch <name>           # Profili değiştir ve Antigravity'yi yeniden başlat
agyconnect account switch <name> --no-restart
agyconnect account delete <name>           # Kayıtlı profili sil
agyconnect account doctor                  # 4 kimlik bilgisi deposunda çakışma kontrolü yap
```

---

## Yapılandırma ve Dizinler

| Değişken | Amaç | Varsayılan |
| :--- | :--- | :--- |
| `AGY_PROXY_DIR` | AgyConnect durum/yapılandırma dizinini değiştir | `~/.config/agy-proxy` |
| `AGY_PROXY_PORT` | Tercih edilen yerel MITM proxy portu | `8899` (`8899..8909` aralığına düşer) |
| `AGY_HEADLESS` | Başsız CLI modunu zorla (`1`) | Ekransız Linux veya SSH üzerinde otomatik algılanır |

Tüm çalışma zamanı dosyaları `~/.config/agy-proxy/` (veya `AGY_PROXY_DIR`) içinde saklanır:
- `ca/` — Yerel olarak oluşturulan Kök CA (`ca.crt`, `ca.key`, `ca-bundle.pem`) ve önbelleğe alınmış yaprak sertifikalar (`leaves/`).
- `accounts/` — Şifrelenmiş/izin korumalı hesap anlık görüntüleri.
- `bin/` — İndirilmiş ve SHA-256 ile doğrulanmış `xray` ikili dosyası.
- `vpn_state.json`, `vpn_runtime.json`, `configs.txt` — Kayıtlı VPN havuzu ve çalışma zamanı durumu.
- `proxy.port`, `proxy.pid`, `proxy.token`, `proxy.log` — Proxy servis durumu ve kontrol belirteci (`0600`).

---

## Güvenlik ve Gizlilik

**AgyConnect v2**, en az ayrıcalık ilkesi, sıkı trafik izolasyonu ve yalnızca yerel sır yönetimi üzerine inşa edilmiştir:

- **Sıkı 3 Alan Adı MITM İzin Listesi:** Yerel proxy (`127.0.0.1:8899..8909`) **yalnızca** `443` portundaki `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com` ve `autopush-cloudcode-pa.googleapis.com` trafiğinin şifresini çözer. Diğer tüm alan adları ve portlar (bankacılık, kişisel gezinme vb.) şifre çözülmeden ham TCP olarak aktarılır.
- **Yalnızca Yerel Root CA:** Kök sertifikanız ve özel anahtarınız (`ca.key`) ilk çalıştırmada cihazınızda yerel olarak oluşturulur ve cihazınızdan asla çıkmaz.
- **Korunan Hesaplar ve Kimlik Bilgileri:** JWT/OAuth belirteçleri ağ çağrısı olmadan yerel olarak çözülür (açık kota kontrolleri doğrudan resmi Google CloudCode API'sini sorgular). Hesap anlık görüntüleri ve geri alma dosyaları Windows'ta **Windows DPAPI** ile şifrelenir veya macOS/Linux'ta işletim sistemi düzeyinde dosya kilitleriyle `0600` izinleriyle korunur.
- **Yalnızca Loopback Web Arayüzü ve Belirteç Doğrulaması:** Web Kontrol Merkezi varsayılan olarak yalnızca `127.0.0.1` adresine bağlanır ve oturum başına rastgele 32 karakterli hex bearer belirteci gerektirir. Açıkça `--password` belirtilmedikçe loopback dışı bağlantılar (`--listen 0.0.0.0:...`) reddedilir.
- **Doğrulanmış İndirmeler (SHA-256):** Otomatik güncellemeler (`agyconnect update --apply`), `install.sh` ve `agyconnect install-xray`, indirilen dosyaları resmi **SHA-256** sağlama toplamlarıyla (`checksums.txt` / `.dgst`) doğrular.

Tam ayrıntılar ve gizli güvenlik açığı bildirimi için [SECURITY.md](SECURITY.md) dosyasına bakın.

---

## Sıkça Sorulan Sorular (SSS)

### AgyConnect v2, Google Antigravity'deki `UNSUPPORTED_LOCATION` ve `"User location is not supported for the API use"` hatalarını nasıl düzeltir?
Antigravity veya `agy` CLI, Google'ın CloudCode uç noktalarındaki `/v1internal:loadCodeAssist` adresini sorguladığında, AgyConnect'in yerel seçici MITM proxy'si JSON yanıtından `ineligibleTiers` ve `ineligible_tiers` alanlarını kaldırır. Sağlıklı bir Clean-IP / Anti-DPI düğümü ile birleştiğinde `HTTP 403`, `400 FAILED_PRECONDITION` ve `Error 1008` engelleri aşılır.

### AgyConnect güvenli mi? Tüm HTTPS trafiğimin şifresini çözüyor mu?
Hayır. AgyConnect v2 **katı 3 alan adı MITM izin listesi** uygular: yalnızca `443` portundaki `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com` ve `autopush-cloudcode-pa.googleapis.com` adreslerinin şifresi çözülür. Diğer tüm alan adları ve portlar ham TCP geçişi ile iletilir. Yerel CA özel anahtarınız asla cihazınızdan ayrılmaz. Ayrıntılar için [SECURITY.md](SECURITY.md) dosyasına bakın.

### Bilgisayarımı yeniden başlattıktan sonra dahili VPN neden kapandı?
Tasarım gereği (bkz. [INVARIANTS.md](INVARIANTS.md)), AgyConnect v2 sisteminizin bozuk veya eski bir proxy rotasıyla açılmaması için önceki açılıştan kalan VPN durumunu otomatik olarak devre dışı bırakır.

### Başsız bir Linux sunucuda veya VPS'te AgyConnect'i nasıl kullanırım?
`curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash` ile kurun, `agyconnect scan --connect` (veya `agyconnect up`) çalıştırın ve CLI komutlarınızı `agyconnect exec -- agy` ile sarmalayın. Web Paneli için `agyconnect web --no-browser` çalıştırıp `8990` portunu SSH üzerinden yönlendirin.

---

## Kaynaktan Derleme

**Go 1.23+** gerektirir (CI **Go 1.25** kullanır):

```bash
# Go ile doğrudan kurulum
go install github.com/javadSharifi/AgyConnect/v2/cmd/agyconnect@latest

# Veya kaynaktan derleme
git clone https://github.com/javadSharifi/AgyConnect.git
cd AgyConnect

# Statik kontrol ve race-detector testlerini çalıştır
make vet
make test

# Mevcut işletim sistemi için statik ikili dosya derle (çıktı: bin/agyconnect)
make build

# Tüm 6 sürüm ikili dosyasını çapraz derle (çıktı: dist/)
make build-all
```

---

## Katkıda Bulunma, Güvenlik ve Topluluk

- **Katkıda Bulunma:** Pull request açmadan önce [CONTRIBUTING.md](CONTRIBUTING.md) ve [INVARIANTS.md](INVARIANTS.md) dosyalarını okuyun.
- **Güvenlik:** Güvenlik mimarimiz ve gizli güvenlik açığı bildirim süreci için [SECURITY.md](SECURITY.md) dosyasını okuyun.
- **Topluluk ve Destek:** [Telegram Grubumuza](https://t.me/+oaiLS5lL1bk3OTk0) katılın.
- **Lisans:** **MIT Lisansı** altında Açık Kaynak — bkz. [LICENSE](LICENSE).

---

## ⭐ Destek ve Yıldız Geçmişi (Star History)

**AgyConnect v2** bölge engellerini aşmanıza veya Antigravity hesaplarınızı sorunsuz yönetmenize yardımcı olduysa, GitHub'da **⭐ Star** vererek destek olabilirsiniz!

[![Star History Chart](https://api.star-history.com/svg?repos=javadSharifi/AgyConnect&type=Date)](https://www.star-history.com/#javadSharifi/AgyConnect&Date)
