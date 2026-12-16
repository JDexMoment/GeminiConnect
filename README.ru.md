<div align="center">

<img src="assets/logo.jpg" alt="Логотип AgyConnect v2 — прокси и VPN для Google Antigravity" width="132" />

# AgyConnect v2

**Исправление ошибки `UNSUPPORTED_LOCATION` и региональных блокировок для Google Antigravity (`agy` CLI и Desktop)**  
*Выборочный MITM-прокси • Встроенный Xray/V2Ray VPN с Anti-DPI • Атомарное переключение аккаунтов*

[![Latest Release](https://img.shields.io/github/v/release/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Release&color=2EA44F)](https://github.com/javadSharifi/AgyConnect/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Build: Static CGO=0](https://img.shields.io/badge/Build-Single%20Static%20Binary-2EA44F?style=flat-square)](INVARIANTS.md)
[![Windows](https://img.shields.io/badge/Windows-PC%20%7C%20ARM64-0078D6?style=flat-square&logo=windows&logoColor=white)](#-windows)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%7C%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](#-macos)
[![Linux](https://img.shields.io/badge/Linux-PC%20%7C%20ARM64%20%7C%20VPS-FCC624?style=flat-square&logo=linux&logoColor=black)](#-linux-и-vps)
[![Telegram](https://img.shields.io/badge/Telegram-Support%20Group-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/+oaiLS5lL1bk3OTk0)
[![GitHub Stars](https://img.shields.io/github/stars/javadSharifi/AgyConnect?style=flat-square&logo=github&label=Stars)](https://github.com/javadSharifi/AgyConnect)

**Язык:** 🇬🇧 [English](README.md) • 🇮🇷 [فارسی](README.fa.md) • 🇷🇺 [Русский](README.ru.md) • 🇨🇳 [简体中文](README.zh-CN.md) • 🇹🇷 [Türkçe](README.tr.md) • 🇸🇦 [العربية](README.ar.md)

**Документация:** [Сайт проекта и `llms.txt`](https://javadsharifi.github.io/AgyConnect/) • [Справочник Go (`pkg.go.dev`)](https://pkg.go.dev/github.com/javadSharifi/AgyConnect/v2)

</div>

> **Что такое AgyConnect v2?**  
> **AgyConnect** — это единый статический бинарник на Go (`CGO_ENABLED=0`) с выборочным локальным прокси, встроенным **Xray/V2Ray VPN с Anti-DPI** и **атомарным переключателем аккаунтов** для **Google Antigravity** (`agy` CLI и Desktop), **Gemini API** и **Google AI Studio** на **macOS, Windows и Linux**. Решает ошибки региональных ограничений `UNSUPPORTED_LOCATION`, `"User location is not supported for the API use"`, `HTTP 403`, `400 FAILED_PRECONDITION` и `Error 1008` без расшифровки остального HTTPS-трафика.

---

<div align="center">
  <img src="assets/dashboard.jpg" alt="Интерфейс веб-панели управления AgyConnect v2 — Дашборд, пул VPN и переключение аккаунтов" width="900" />
</div>

---

## Быстрая загрузка и установка

Выберите вашу операционную систему и запустите **AgyConnect v2** за несколько секунд — **без зависимостей от Python или OpenSSL**.

| ОС и архитектура | Прямая ссылка на скачивание | Поддерживаемые устройства |
| :--- | :--- | :--- |
| 🪟 **Windows (64-bit)** | [⬇️ **Скачать для Windows**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) | Windows 10 / 11 (`amd64` — Установщик; [Portable `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe)) |
| 🪟 **Windows (ARM64)** | [⬇️ **Скачать для Windows ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) | Surface Pro X и Snapdragon (`arm64` — Установщик; [Portable `.exe`](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) |
| 🍎 **macOS (Apple Silicon)** | [⬇️ **Скачать для macOS**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) | Mac на Apple Silicon (`arm64` — `.dmg`) |
| 🍎 **macOS (Intel)** | [⬇️ **Скачать для macOS Intel**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) | Mac на процессорах Intel (`amd64` — `.dmg`) |
| 🐧 **Linux (64-bit)** | [⬇️ **Скачать для Linux**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) | Десктопы и VPS (`amd64`) |
| 🐧 **Linux (ARM64)** | [⬇️ **Скачать для Linux ARM64**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz) | Raspberry Pi и серверы `arm64` |

> Все сборки (включая `.zip`-архивы для macOS) доступны на странице [**GitHub Releases**](https://github.com/javadSharifi/AgyConnect/releases/latest).

### 🪟 Windows
1. **Установщик (Setup — рекомендуется):** Скачайте [**`AgyConnect-Windows-PC-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC-Setup.exe) (или [**`AgyConnect-Windows-Snapdragon-Setup.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon-Setup.exe) для ARM64) для установки с ярлыками на рабочем столе и в меню «Пуск».
2. **Портативная версия (Portable):** Скачайте [**`AgyConnect-Windows-PC.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-PC.exe) (или [**`AgyConnect-Windows-Snapdragon.exe`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Windows-Snapdragon.exe)) и **дважды кликните** — программа запустит фоновый прокси-демон и откроет **веб-панель управления**.

### 🍎 macOS
**Вариант A — Установка одной командой в терминале (рекомендуется — автоматически настраивает Gatekeeper):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**Вариант B — Образ DMG (`.zip` также доступен в Releases):**
1. Скачайте [**`AgyConnect-macOS-M-Series.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-M-Series.dmg) (или [**`AgyConnect-macOS-Intel.dmg`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-macOS-Intel.dmg) для Intel).
2. Откройте `.dmg` и перетащите **`AgyConnect.app`** в **`Applications`**, либо дважды кликните **`Install-Mac.command`** *(при первом запуске при необходимости: правый клик → **Открыть**)*.
3. Установщик снимет атрибуты карантина, подпишет бинарный файл, установит `agyconnect`, создаст `~/Applications/AgyConnect.app` и откроет веб-панель.

### 🐧 Linux и VPS
**Вариант A — Установка одной командой (Desktop и Headless VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
agyconnect
```

**Вариант B — Скачивание архива:**
1. Скачайте и распакуйте [**`AgyConnect-Linux-PC.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-PC.tar.gz) (или [**`AgyConnect-Linux-ARM.tar.gz`**](https://github.com/javadSharifi/AgyConnect/releases/latest/download/AgyConnect-Linux-ARM.tar.gz)).
2. Запустите **`Install-Linux.sh`** (или `Start-Linux.sh`) для установки бинарного файла и создания ярлыка приложения.

> **Если AgyConnect помог вам обойти ошибку `UNSUPPORTED_LOCATION`, поддержите репозиторий [⭐ звездой (Star) на GitHub](https://github.com/javadSharifi/AgyConnect) — это бесплатно и помогает другим разработчикам найти решение!**

---

## Содержание

- [Быстрая загрузка и установка](#быстрая-загрузка-и-установка)
- [Зачем нужен AgyConnect v2?](#зачем-нужен-agyconnect-v2)
- [Принцип работы (Архитектура)](#принцип-работы-архитектура)
- [Веб-панель управления и терминальный дашборд](#веб-панель-управления-и-терминальный-дашборд)
- [Полный справочник CLI](#полный-справочник-cli)
- [Конфигурация и пути](#конфигурация-и-пути)
- [Безопасность и конфиденциальность](#безопасность-и-конфиденциальность)
- [Часто задаваемые вопросы (FAQ)](#часто-задаваемые-вопросы-faq)
- [Сборка из исходного кода](#сборка-из-исходного-кода)
- [Участие, безопасность и сообщество](#участие-безопасность-и-сообщество)

---

## Зачем нужен AgyConnect v2?

**AgyConnect v2** полностью переписан с нуля на чистом Go (`CGO_ENABLED=0`) в виде единого статического бинарного файла со встроенным веб-интерфейсом. Он решает три главные проблемы при работе с **Google Antigravity** (Desktop и `agy` CLI):

| Проблема / Ошибка | Причина | Решение в AgyConnect v2 |
| :--- | :--- | :--- |
| **`UNSUPPORTED_LOCATION` и ограничения тарифа** | Google Antigravity проверяет регион и доступность через CloudCode `loadCodeAssist` (`ineligibleTiers` / `ineligible_tiers`). | Локальный выборочный MITM-прокси (`127.0.0.1:8899`, резерв `8899..8909`) с локальным Root CA удаляет поля `ineligibleTiers` и `ineligible_tiers` из ответов `/v1internal:loadCodeAssist` (`gzip`, `deflate`, `identity`). |
| **Вопросы приватности при использовании MITM** | Обычные MITM-прокси расшифровывают весь HTTPS-трафик на устройстве. | **Строгий белый список из 3 хостов:** расшифровываются *только* `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com` и `autopush-cloudcode-pa.googleapis.com` на порту `443`. Весь остальной трафик проходит напрямую через Raw TCP без расшифровки. |
| **Нерабочие или заблокированные VPN/прокси** | Многие публичные V2Ray-узлы не работают с сервисами Google или блокируются. | Встроенный сканер **Xray-core** проверяет `vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `socks4://`, `http://`, `https://`, подписки Base64 и пресеты (`top100`, `verified`, `fast`, `secure` и др.) напрямую на **Antigravity**, **Gemini API** и **Google AI Studio**. |
| **Конфликты портов и обрывы внешнего VPN** | Внешние VPN-клиенты часто конфликтуют с локальными прокси или зависают. | Встроенный **VPN Supervisor** ранжирует быстрые узлы, отслеживает состояние туннеля и конфликты TUN (`172.19.0.*`, `198.18.*`, `198.19.*`), автоматически переключаясь на рабочий сервер при сбое. |
| **DPI / блокировка TLS и Clean-IP** | Ограничительные сети замедляют TLS-рукопожатие или блокируют IP-адреса серверов. | Профиль **Anti-DPI** (отпечаток `chrome` uTLS, ALPN `h2`/`http/1.1`, TLS-фрагментация через `FragProxy`) и режим **Clean-IP / Chained** (`--base`). |
| **Сбой сессий при смене аккаунта Google** | Antigravity хранит авторизацию в нескольких местах ОС; ручное копирование ломает токены. | **Атомарный переключатель 4 хранилищ** синхронизирует OS Keyring, файлы `.gemini`, `app_storage.json` и SQLite `state.vscdb` под блокировками файлов с шифрованием DPAPI / правами `0600` и откатом (`.rollback.json`) при ошибке. |
| **Использование на Linux-серверах (VPS / SSH)** | GUI-утилиты не работают на удаленных серверах без экрана. | Автоматически определяет headless-среду (`DISPLAY`/`WAYLAND_DISPLAY` пусты, `SSH_CONNECTION`/`SSH_TTY` заданы или `AGY_HEADLESS=1`) и предоставляет полный CLI (`up`, `scan --connect`, `exec -- agy`, `account`, `web`). |

---

## Принцип работы (Архитектура)

```mermaid
flowchart LR
    App["Antigravity Desktop / agy CLI"] -->|"HTTPS / Proxy (127.0.0.1:8899)"| Proxy["Выборочный MITM-прокси"]
    Proxy -->|"Только 3 хоста CloudCode\n(удаление ineligibleTiers)"| Upstream
    Proxy -->|"Все остальные хосты\n(Raw TCP без расшифровки)"| Upstream
    Upstream["Upstream-роутер\n(напрямую или Xray VPN)"] -->|"Опционально Anti-DPI / Clean IP"| Internet["Google CloudCode / Gemini / AI Studio"]
    Sup["VPN Supervisor\n(мониторинг + авто-failover)"] -.->|"Горячее переключение"| Proxy
    Web["Встроенный Web UI и REST API\n(127.0.0.1:8990)"] -.->|"Токен сессии / пароль"| Proxy
    Web -.->|"Управление пулом и аккаунтами"| Sup
```

---

## Веб-панель управления и терминальный дашборд

Запуск `agyconnect` (без подкоманд на десктопных ОС) стартует фоновый прокси-демон, открывает встроенный веб-интерфейс по адресу `http://127.0.0.1:8990/?token=<session-token>` (или на свободном порту, если `8990` занят) и выводит **живой терминальный дашборд** с горячими клавишами (`[O]` открыть браузер, `[C]` скопировать URL Web UI, `[P]` скопировать адрес прокси, `[R]` обновить, `[Q]` выйти).

Веб-интерфейс поддерживает **English**, **فارسی** и **Русский** языки и включает 4 вкладки:

1. **Dashboard:** Статус **локального MITM-прокси**, **встроенного VPN и Exit IP**, **активного аккаунта** (с тарифом и остатком квоты), **пула VPN-серверов** и **доступности Antigravity / Gemini**.
2. **VPN & Scanner:** Сканирование бесплатных пресетов, вставка ссылок подписок или конфигов (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`), включение **Anti-DPI**, бенчмарк и переключение узлов в один клик.
3. **Accounts:** Снимки активных сессий, проверка **тарифа и остатка квоты (Quota)** по сохраненным аккаунтам, проверка конфликтов в хранилищах данных и безопасное переключение или удаление аккаунтов Google с откатом при ошибке.
4. **Diagnostics & Updates:** Диагностика системы (`doctor`), установка/обновление **Xray-core** (с проверкой SHA-256 и прогрессом загрузки), просмотр логов и самообновление приложения.

### Удаленный доступ к веб-панели (VPS)
- **Через SSH-туннель (рекомендуется на VPS):**
  ```bash
  agyconnect web --no-browser
  # На локальной машине:
  ssh -N -L 8990:127.0.0.1:8990 user@your-vps
  ```
- **Прямой биндинг с паролем:**
  ```bash
  agyconnect web --listen 0.0.0.0:8990 --password "your-strong-password"
  ```
  *(Запуск на не-loopback адресах без `--password` заблокирован.)*

---

## Полный справочник CLI

### Пошаговое руководство по работе с CLI

**1. Установка через CLI (macOS / Linux / VPS):**
```bash
curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash
```
*(В Windows скачайте `AgyConnect-Windows-PC.exe` и запускайте из PowerShell/CMD или добавьте в `PATH`.)*

**2. Интерактивный нумерованный режим CLI (переключение разделов клавишами `1`, `2`, `3`, `4`, ...):**
```bash
agyconnect menu
```
*(На headless-серверах Linux / SSH команда `agyconnect` открывает это меню автоматически.)*  
Просто введите цифру для перехода к нужному разделу:
- `1` — **Quick Connect** (сканирование и подключение к самому быстрому VPN)
- `2` — **VPN Servers** (переключение / следующий / выключение / настройка)
- `3` — **Accounts** (переключение / квота 5ч и недельная / лучший баланс)
- `4` — **Proxy & IP** (старт / стоп / проверка IP / диагностика `doctor`)
- `5` — **Run Command via Proxy** (запуск `exec -- agy`)
- `6` — **Web UI** (`--no-browser`)

**3. Или прямые команды CLI:**
```bash
# Проверьте систему, сертификат CA и доступность Google / Antigravity
agyconnect doctor
agyconnect check-ip

# (Опционально) Установите Xray-core и подключитесь к самому быстрому бесплатному узлу
agyconnect install-xray
agyconnect scan --connect

# Запустите локальный MITM-прокси и откройте Antigravity (или оберните любую CLI-команду)
agyconnect up --launch
agyconnect exec -- agy

# Сохраняйте, проверяйте квоту и безопасно переключайте Google-аккаунты
agyconnect account save work
agyconnect account list
agyconnect account quota
agyconnect account switch work
```

> **Совет:** Запустите `agyconnect` без аргументов на десктопе для **живого терминального дашборда**.

### Глобальные флаги
- `--port <int>` — Предпочитаемый порт локального MITM-прокси (по умолчанию: `8899` или `AGY_PROXY_PORT`).
- `--dir <path>` — Переопределить каталог состояния (по умолчанию: `AGY_PROXY_DIR` или `~/.config/agy-proxy`).

### Основные команды и прокси
| Команда | Описание | Флаги и примеры |
| :--- | :--- | :--- |
| `agyconnect` | Запустить прокси + Web UI + терминальный дашборд (Desktop), интерактивное меню (Headless TTY) или статус | `agyconnect` |
| `agyconnect menu` | Открыть интерактивное нумерованное меню в терминале | `agyconnect menu` |
| `agyconnect up` | Запустить фоновый прокси-демон | `--launch` (запуск Antigravity), `--service` (автозапуск) |
| `agyconnect down` | Остановить прокси, watcher и управляемые VPN-туннели | `agyconnect down` |
| `agyconnect status` | Показать статус прокси, VPN, службы ОС и аккаунта | `agyconnect status` |
| `agyconnect doctor` | Полная диагностика системы, CA, портов и хранилищ | `agyconnect doctor` |
| `agyconnect check-ip` | Проверка доступности Google, Antigravity и геолокации IP | `--proxy <url>` |
| `agyconnect exec -- <cmd>` | Запустить команду с переменными прокси и CA | `agyconnect exec -- agy` |
| `agyconnect proxy` | Запустить MITM-прокси и VPN-супервайзер на переднем плане | `--strict-port`, `--upstream <url>` |
| `agyconnect watch` | Отслеживать и подключаться к процессу Antigravity | `agyconnect watch` |
| `agyconnect web` | Запустить встроенный Web UI сервер | `--listen 127.0.0.1:8990`, `--password <pass>`, `--no-browser` |
| `agyconnect install-xray` | Скачать и проверить по SHA-256 бинарный файл Xray-core | `--proxy <url>` |
| `agyconnect update` | Проверить и установить обновления с GitHub Releases | `--apply`, `--proxy <url>` |
| `agyconnect version` | Показать версию и коммит | `agyconnect version` |

### Команды сканера и встроенного VPN
```bash
# Сканировать бесплатные пресеты и подключиться к самому быстрому узлу
agyconnect scan --connect

# Сканировать выбранный источник и экспортировать рабочие ссылки
agyconnect scan --source top100 --concurrency 16 --top 5 --out healthy.txt --format links

# Проверка Clean-IP / цепочки поверх базового конфига
agyconnect scan clean_ips.txt --base "vless://..." --anti-dpi --connect

# Управление пулом VPN
agyconnect vpn status              # Список серверов и активный узел
agyconnect vpn setup <links-or-url># Сохранить ссылки/подписку и подключиться
agyconnect vpn switch 2            # Переключиться на сервер #2
agyconnect vpn next                # Переключиться на следующий сервер
agyconnect vpn off                 # Отключить встроенный VPN
agyconnect vpn clear               # Отключить VPN и очистить пул
```

Поддерживаемые источники `--source`: `default`, `top100`, `verified`, `fast`, `secure`, `all`, `heavy`, `vless`, `vmess`, `trojan`, `ss`.  
Поддерживаемые форматы `--format`: `links`, `base64`, `json`, `xray`.

### Команды управления аккаунтами
```bash
agyconnect account list                    # Список сохраненных профилей, активной сессии и квоты
agyconnect account quota [name]            # Проверить остаток квоты/тарифа (--json для вывода в JSON)
agyconnect account save [name]             # Сохранить снимок текущей сессии
agyconnect account switch <name>           # Переключить профиль и перезапустить Antigravity
agyconnect account switch <name> --no-restart
agyconnect account delete <name>           # Удалить сохраненный профиль
agyconnect account doctor                  # Проверить все 4 хранилища на конфликты
```

---

## Конфигурация и пути

| Переменная | Назначение | По умолчанию |
| :--- | :--- | :--- |
| `AGY_PROXY_DIR` | Каталог конфигурации и состояния AgyConnect | `~/.config/agy-proxy` |
| `AGY_PROXY_PORT` | Порт локального MITM-прокси | `8899` (резерв `8899..8909`) |
| `AGY_HEADLESS` | Принудительный headless-режим (`1`) | Автоопределение без дисплея или по SSH |

Все рабочие файлы хранятся в `~/.config/agy-proxy/` (или `AGY_PROXY_DIR`):
- `ca/` — Локальный Root CA (`ca.crt`, `ca.key`, `ca-bundle.pem`) и кэш сертификатов (`leaves/`).
- `accounts/` — Зашифрованные снимки аккаунтов.
- `bin/` — Проверенный по SHA-256 бинарный файл `xray`.
- `vpn_state.json`, `vpn_runtime.json`, `configs.txt` — Пул серверов и состояние VPN.
- `proxy.port`, `proxy.pid`, `proxy.token`, `proxy.log` — Состояние демона и токен управления (`0600`).

---

## Безопасность и конфиденциальность

**AgyConnect v2** спроектирован с упором на минимальные привилегии, строгую изоляцию трафика и исключительно локальную обработку секретов:

- **Строгий список из 3 хостов для MITM:** Локальный прокси (`127.0.0.1:8899..8909`) расшифровывает трафик **только** для `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com` и `autopush-cloudcode-pa.googleapis.com` на порту `443`. Весь остальной трафик (банкинг, личный серфинг и т.д.) проходит как обычный TCP без расшифровки.
- **Полностью локальный Root CA:** Корневой сертификат и приватный ключ (`ca.key`) генерируются локально на вашем устройстве при первом запуске и никогда не покидают его.
- **Защита аккаунтов и токенов:** JWT/OAuth-токены декодируются локально без сетевых запросов (при явной проверке квоты запросы идут напрямую к официальному API Google CloudCode). Снимки аккаунтов и файлы отката шифруются через **Windows DPAPI** в Windows или защищаются правами `0600` в macOS/Linux с блокировкой файлов на уровне ОС.
- **Веб-панель только на Loopback и токен-аутентификация:** По умолчанию веб-интерфейс привязывается строго к `127.0.0.1` и требует случайный 32-символьный bearer-токен сессии. Внешняя привязка (`--listen 0.0.0.0:...`) отклоняется без явного указания `--password`.
- **Проверка целостности загрузок (SHA-256):** Самообновление (`agyconnect update --apply`), `install.sh` и `agyconnect install-xray` проверяют загруженные бинарные файлы по официальным контрольным суммам **SHA-256** (`checksums.txt` / `.dgst`).

Подробности и порядок конфиденциального сообщения об уязвимостях описаны в [SECURITY.md](SECURITY.md).

---

## Часто задаваемые вопросы (FAQ)

### Как AgyConnect v2 исправляет `UNSUPPORTED_LOCATION` и `"User location is not supported for the API use"` в Google Antigravity?
Когда Antigravity или `agy` CLI отправляет запрос `/v1internal:loadCodeAssist` на серверы CloudCode, локальный выборочный MITM-прокси удаляет `ineligibleTiers` и `ineligible_tiers` из JSON-ответа. В сочетании с маршрутизацией через рабочий Clean-IP / Anti-DPI узел (устраняющей `HTTP 403`, `400 FAILED_PRECONDITION` и `Error 1008`) доступ восстанавливается.

### Безопасен ли AgyConnect? Расшифровывает ли он весь мой трафик?
Нет. AgyConnect v2 использует **строгий белый список из 3 хостов**: расшифровываются только `daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com` и `autopush-cloudcode-pa.googleapis.com` на порту `443`. Остальной трафик проходит как Raw TCP. Приватный ключ CA никогда не покидает ваше устройство. Подробнее см. в [SECURITY.md](SECURITY.md).

### Почему встроенный VPN отключается после перезагрузки компьютера?
По архитектуре (см. [INVARIANTS.md](INVARIANTS.md)) AgyConnect v2 автоматически сбрасывает сохраненное состояние VPN после перезагрузки ОС, чтобы система не стартовала с неактуальным или нерабочим маршрутом прокси.

### Как использовать AgyConnect на Linux-сервере (VPS) без GUI?
Установите через `curl -fsSL https://raw.githubusercontent.com/javadSharifi/AgyConnect/main/scripts/install.sh | bash`, выполните `agyconnect scan --connect` (или `agyconnect up`) и запускайте CLI через `agyconnect exec -- agy`. Для веб-интерфейса запустите `agyconnect web --no-browser` и пробросьте порт `8990` через SSH.

---

## Сборка из исходного кода

Требуется **Go 1.23+** (в CI используется **Go 1.25**):

```bash
# Установка напрямую через Go
go install github.com/javadSharifi/AgyConnect/v2/cmd/agyconnect@latest

# Или сборка из исходников
git clone https://github.com/javadSharifi/AgyConnect.git
cd AgyConnect

# Проверка кода и запуск тестов
make vet
make test

# Сборка бинарного файла для текущей ОС (результат в bin/agyconnect)
make build

# Кросс-компиляция для всех 6 платформ (результат в dist/)
make build-all
```

---

## Участие, безопасность и сообщество

- **Участие в разработке:** Ознакомьтесь с [CONTRIBUTING.md](CONTRIBUTING.md) и [INVARIANTS.md](INVARIANTS.md) перед созданием Pull Request.
- **Безопасность:** Прочитайте [SECURITY.md](SECURITY.md) для информации об архитектуре безопасности и сообщении об уязвимостях.
- **Сообщество и поддержка:** Присоединяйтесь к [группе в Telegram](https://t.me/+oaiLS5lL1bk3OTk0).
- **Лицензия:** Открытый исходный код под **MIT License** — см. [LICENSE](LICENSE).

---

## ⭐ Поддержка и история звёзд (Star History)

Если **AgyConnect v2** оказался полезным, поддержите проект, поставив **⭐ звезду (Star)** на GitHub!

[![Star History Chart](https://api.star-history.com/svg?repos=javadSharifi/AgyConnect&type=Date)](https://www.star-history.com/#javadSharifi/AgyConnect&Date)
