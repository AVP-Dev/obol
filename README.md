<div align="center">
  <img src="frontend/public/icon.svg" alt="Obol Logo" width="84" height="84" />
  <h1>Obol</h1>
  <p><strong>Лёгкая self-hosted мини-CRM и система учёта заработка по разным направлениям — со встроенным Telegram-ботом для быстрого ввода работ, напоминаний, опросов и бэкапов</strong></p>

  <p>
    <img alt="License MIT" src="https://img.shields.io/badge/License-MIT-456818?style=for-the-badge" />
    <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" />
    <img alt="React 19" src="https://img.shields.io/badge/React-19-20232A?style=for-the-badge&logo=react&logoColor=61DAFB" />
    <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-5-3178C6?style=for-the-badge&logo=typescript&logoColor=white" />
    <img alt="Tailwind CSS" src="https://img.shields.io/badge/Tailwind_CSS-3-0F172A?style=for-the-badge&logo=tailwind-css&logoColor=38BDF8" />
    <img alt="SQLite WAL" src="https://img.shields.io/badge/SQLite-WAL-003B57?style=for-the-badge&logo=sqlite&logoColor=white" />
    <img alt="Telegram Bot" src="https://img.shields.io/badge/Telegram_Bot-API-26A5E4?style=for-the-badge&logo=telegram&logoColor=white" />
    <img alt="Docker" src="https://img.shields.io/badge/Docker-amd64_%2F_arm64-2496ED?style=for-the-badge&logo=docker&logoColor=white" />
    <img alt="PWA" src="https://img.shields.io/badge/PWA-Mobile_%26_Desktop-93000B?style=for-the-badge" />
  </p>

  <p>
    <a href="#-скриншоты">Скриншоты</a> ·
    <a href="#-возможности">Возможности</a> ·
    <a href="#-часовой-пояс-и-валюта-по-умолчанию">Настройки по умолчанию</a> ·
    <a href="#-быстрый-старт">Быстрый старт</a> ·
    <a href="#-архитектура-и-стек">Стек и структура</a> ·
    <a href="#-безопасность">Безопасность</a> ·
    <a href="#-участие-в-разработке">Контрибьютинг</a>
  </p>
</div>

---

**Obol** — простой self-hosted инструмент для личного учёта работы и заработка сразу по нескольким независимым направлениям: основная работа по найму, подработки, фриланс/IT, монтаж, разовые заказы и услуги.

> **Что это (и что это НЕ):** Obol фокусируется на **доходе от работы** — выполненных операциях, заказах/клиентах, окладе, премиях, авансах и выплатах. Это **не** домашняя бухгалтерия повседневных трат (нет категорий расходов, чеков и переводов между картами).

Один Go-бинарник, единая база SQLite без PostgreSQL/Redis и адаптивное PWA. Работает везде, где есть **Docker** (**Linux, macOS, Windows, Raspberry Pi**), либо запускается напрямую как обычный Go-бинарник.

---

## 🖼️ Скриншоты

<table width="100%">
  <tr>
    <td width="50%" align="center">
      <img src="docs/screenshots/dashboard-light.png" alt="Дашборд Obol — светлая тема" /><br />
      <sub><strong>Дашборд и план/факт месяца</strong> (светлая тема)</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/screenshots/calendar-dark.png" alt="Календарь посещаемости Obol — тёмная тема" /><br />
      <sub><strong>Календарь посещаемости и динамика</strong> (тёмная тема)</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/screenshots/orders.png" alt="Заказы и контроль дедлайнов" /><br />
      <sub><strong>Заказы, клиенты и контроль дедлайнов</strong></sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/screenshots/accruals.png" alt="Оклад, выплаты и дополнительные начисления" /><br />
      <sub><strong>Оклад, выплаты (аванс/ЗП) и начисления</strong></sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/screenshots/period-stats.png" alt="Статистика за период и производственный календарь" /><br />
      <sub><strong>Статистика за период и светлый календарь</strong> (праздники, выходные)</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/screenshots/settings.png" alt="Настройки системы Obol — Telegram, календарь и бэкапы" /><br />
      <sub><strong>Настройки системы:</strong> Telegram-бот, календарь и бэкапы SQLite</sub>
    </td>
  </tr>
</table>

---

## ✨ Возможности

- **Независимые рабочие профили (`work_profiles`):** для каждого направления включаются нужные разделы (*Заказы, Работы, Выплаты, Услуги*), своя валюта, график работы и правила расчёта дохода. Данные между профилями полностью изолированы.
- **Дашборд, период и План / Факт:** прозрачная формула месяца `Выполненные работы + Фиксированный оклад + Доп. начисления`, явное отображение выплат за прошлый месяц (если зарплата приходит в следующем месяце) и интерактивный график **«Статистика за период»** с произвольным диапазоном *с … по …*, пресетами (`3 мес` / `6 мес` / `12 мес` / `Год`), итогами и средним за месяц. (Сумма в заказе никогда не считается заработанной автоматически.)
- **Календарь посещаемости:** автоматический пересчёт оклада по рабочим дням, дате начала работы, больничным, отпускам, учёбе и дополнительным сменам. Клик по дню открывает карточку дня со статусом, заметкой и списком работ.
- **Учёт работ и мультивалюта:** быстрое добавление выполненных работ (включая офлайн-очередь в PWA), неизменяемый снимок тарифа в момент записи и поддержка нескольких валют (`BYN`, `RUB`, `USD`, `EUR`, `USDT` и любые пользовательские ISO-коды) внутри одного профиля.
- **Выплаты (Аванс и Основная ЗП):** контроль ожидаемых и фактически полученных сумм, перенос выплат на следующий месяц, дополнительные начисления (премии, командировочные, доплаты).
- **Мини-CRM (Заказы и клиенты):** статусы, дедлайны, кастомные поля под профиль, история смены статусов и привязка выполненных работ к заказу.
- **Встроенный Telegram-бот — ваш карманный пульт и уведомитель:**
  - **Быстрый ввод работ и заказов** прямо из чата (`/work`, `/neworder`) с интерактивным подтверждением и выбором профиля.
  - **Просмотр заказов, статусов и статистики** за месяц (`/orders`, `/inwork`, `/overdue`, `/status`, `/stats`).
  - **Уведомления и напоминания:** предупреждения о приближающихся/просроченных дедлайнах, ежедневные напоминания о заполнении работ (с учётом выходных, отпуска и больничных) и еженедельный/ежемесячный опрос посещаемости в один тап.
  - **Резервные копии по расписанию:** отправка ротируемых SQLite-снимков прямо в Telegram (в ЛС, группу или конкретный топик форума) — при этом токен бота и активные сессии автоматически вырезаются из копии.
- **PWA для телефона и десктопа:** светлая, тёмная и системная (`Авто`) темы, адаптивные модалки/bottom sheet, локальные шрифты и иконки (без внешних CDN).

---

## 🌍 Часовой пояс и валюта по умолчанию

Из коробки установлены следующие значения по умолчанию:

| Параметр | По умолчанию | Где и как изменить |
|---|---|---|
| **Часовой пояс (`TZ`)** | `Europe/Moscow` | Задайте переменную `TZ` в `.env` (например, `TZ=Europe/Berlin`, `TZ=Europe/Minsk`, `TZ=Asia/Almaty`, `TZ=UTC`) и перезапустите контейнер/сервер. От `TZ` зависят границы «сегодня», напоминания, опросы посещаемости и расписание бэкапов. |
| **Валюта** | `BYN` | Меняется в веб-интерфейсе: **Настройки → Профили → [редактировать профиль] → Валюта профиля**. Доступны пресеты (`BYN`, `RUB`, `USD`, `EUR`, `USDT`, `GBP`, `PLN`, `UAH`, `KZT`, `GEL`) и ввод любого ISO-кода (`CHF`, `AED` и др.). При необходимости включите переключатель **Мультивалюта** внутри профиля, чтобы задавать валюту отдельно для каждого заказа, услуги или работы. |
| **Производственный календарь** | Беларусь (`by`, `isdayoff.ru`) | Приоритет выбора страны: **`OBOL_CALENDAR_COUNTRY` в `.env` → Настройки → Система → `by`**. Можно выбрать другую страну (`ru`, `kz`, `ua`, `uz`, `ge`, `tr`, `us` или любой 2-буквенный ISO-код) либо указать `off`, чтобы считать рабочие дни только по графику недели и ручным отметкам. |

---

## 🚀 Быстрый старт

### Вариант 1: Docker Compose (рекомендуемый — Linux, macOS, Windows, Raspberry Pi)

Самый простой способ, который одинаково работает на любой платформе — достаточно установленного **Docker** (на macOS и Windows подойдёт Docker Desktop). Готовые образы публикуются для **`linux/amd64`** и **`linux/arm64`**.

1. **Клонируйте репозиторий и создайте `.env`:**

   ```bash
   git clone https://github.com/AVP-Dev/obol.git
   cd obol
   cp .env.example .env
   ```

   *(На Windows в PowerShell: `Copy-Item .env.example .env`.)*

   При необходимости откройте `.env` и поменяйте `TZ` (по умолчанию `Europe/Moscow`).

2. **Запустите контейнер:**

   ```bash
   # Сборка из исходников (работает сразу, без доступа к registry):
   docker compose up -d --build

   # Или используйте готовый образ из GHCR (раскомментируйте OBOL_IMAGE в .env):
   docker compose up -d
   ```

3. **Откройте приложение:**

   Перейдите в браузере на `http://localhost:8080`, создайте логин/пароль владельца (при желании можно сразу создать 3 пустых шаблона профилей: *Монтажные работы*, *IT-разработка*, *Подработка*) и настройте валюту под себя.

4. **Подключите Telegram-бота (опционально):**

   Создайте бота через `@BotFather` и вставьте токен в **Настройки → Система, Telegram и бэкапы** (или в `TELEGRAM_BOT_TOKEN` в `.env`), затем привяжите аккаунт одноразовым кодом `/link КОД`.

> **Обновление через Docker:** `git pull && docker compose up -d --build` (или `docker compose pull && docker compose up -d`, если используете образ из GHCR). Данные хранятся в именованном томе `obol_data` и не теряются при пересоздании контейнера.

---

### Вариант 2: Одиночный Go-бинарник (без Docker)

Бэкенд использует pure-Go драйвер `modernc.org/sqlite` (`CGO_ENABLED=0`), поэтому собирается и работает на **Linux, macOS и Windows** без C-компилятора.

**Требования:** Go `1.26+`, Node.js `20+`.

```bash
# 1. Сборка фронтенда PWA
cd frontend
npm ci
npm run build
cd ..

# 2. Запуск (API + раздача собранного frontend/dist)
cd backend
OBOL_STATIC_DIR=../frontend/dist OBOL_DB_PATH=./data/obol.sqlite go run ./cmd/obol
```

Либо соберите автономный бинарник:

```bash
cd backend
CGO_ENABLED=0 go build -o ../obol ./cmd/obol
cd ..
OBOL_STATIC_DIR=./frontend/dist OBOL_DB_PATH=./data/obol.sqlite TZ=Europe/Berlin ./obol
```

*(На Windows: `set TZ=Europe/Berlin && set OBOL_STATIC_DIR=.\frontend\dist && set OBOL_DB_PATH=.\data\obol.sqlite && go build -o ..\obol.exe .\cmd\obol`.)*

---

### Вариант 3 (опционально): Локальный HTTPS через Caddy

Нужен, если вы хотите открывать Obol с телефона по локальной сети или VPN (WireGuard/Tailscale) как полноценное **PWA** с Service Worker и `Secure`-куками — публичный домен и проброс портов наружу не требуются ([Caddyfile](Caddyfile)).

1. В `.env` задайте:

   ```env
   COMPOSE_PROFILES=https
   OBOL_HOST=obol.work
   OBOL_CADDY_BIND_HOST=<IP-сервера-в-LAN-или-VPN>   # например, 10.0.0.2
   OBOL_TRUST_PRIVATE_PROXY=true
   ```

2. Запустите стек и проверьте здоровье:

   ```bash
   docker compose up -d
   docker compose exec caddy caddy validate --config /etc/caddy/Caddyfile
   docker compose exec obol wget -qO- http://127.0.0.1:8080/api/health
   ```

3. Направьте `obol.work` на IP сервера в локальном DNS / `hosts` и один раз экспортируйте корневой сертификат Caddy в доверенные на устройствах:

   ```bash
   docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt ./obol-root-ca.crt
   ```

   *(На iOS: установить профиль и включить доверие в «Настройки → Основные → Об этом устройстве → Доверие сертификатам».)*

---

### Фоновое автообновление на Linux-сервере (cron)

Workflow [.github/workflows/ci.yml](.github/workflows/ci.yml) на каждый push в `main` проверяет код и публикует multi-arch образ `ghcr.io/<owner>/<repo>:latest` (`linux/amd64` + `linux/arm64`, а также тег `v*` для релизов). На Linux-сервере обновление по pull-схеме (без открытых портов) можно повесить на cron через [scripts/auto-update.sh](scripts/auto-update.sh):

```cron
*/15 * * * * /path/to/obol/scripts/auto-update.sh >> /var/log/obol-update.log 2>&1
```

Скрипт проверяет новый образ, перед заменой чисто останавливает контейнер (сброс SQLite WAL), сохраняет бэкап в `./backups/` (хранит 5 последних), поднимает новую версию и ждёт `healthy`. После старта Obol сам обновляет статус-сообщение о версии в Telegram (если бот настроен).

### Восстановление SQLite из бэкапа

- Для локального файла БД используйте [scripts/restore.sh](scripts/restore.sh) (проверяет заголовок `SQLite format 3`, делает страхующую копию `*.before-restore-*`, удаляет старые `-wal`/`-shm` и атомарно подменяет файл):

  ```bash
  ./scripts/restore.sh ./backups/backup.sqlite /path/to/obol.sqlite
  ```

- Для Docker-тома `obol_data`: остановите `obol` (`docker compose stop obol`), восстановите файл в `/data/obol.sqlite` (удалив старые `/data/obol.sqlite-wal` и `/data/obol.sqlite-shm`) и запустите `docker compose start obol`. Если бэкап был скачан из Telegram, токен бота из него вырезан — при необходимости задайте его повторно в **Настройки → Система** (или через `TELEGRAM_BOT_TOKEN`).

### Основные переменные окружения

| Переменная | По умолчанию | Описание |
|---|---|---|
| `OBOL_IMAGE` | `obol:latest` | Образ контейнера (например, `ghcr.io/avp-dev/obol:latest`) |
| `OBOL_BIND_HOST` | `127.0.0.1` | Интерфейс публикации порта `OBOL_PORT` |
| `OBOL_PORT` | `8080` | Порт HTTP-сервера на хосте |
| `OBOL_ADDR` | `:8080` | Адрес и порт HTTP-сервера внутри контейнера |
| `OBOL_DB_PATH` | `./data/obol.sqlite` | Путь к файлу SQLite |
| `OBOL_STATIC_DIR` | `./dist` | Директория собранного фронтенда |
| `OBOL_HOST` | `obol.work` | Локальное имя для Caddy (`tls internal`) |
| `OBOL_CADDY_BIND_HOST` | `127.0.0.1` | Интерфейс публикации портов `80`/`443` для Caddy |
| `OBOL_TRUST_PRIVATE_PROXY` | `false` | Доверять `X-Real-IP` от Caddy внутри Docker-сети |
| `TZ` | `Europe/Moscow` | Часовой пояс для дат, напоминаний, опросов и бэкапов |
| `OBOL_CALENDAR_COUNTRY` | `by` (из настроек / по умолчанию) | Код страны для `isdayoff.ru` (`by`, `ru`, `kz`, `ua`, `uz`, `ge`, `tr`, `us` или `off`). Если задан в `.env`, перекрывает настройку в UI |
| `TELEGRAM_BOT_TOKEN` | — | Опциональный токен бота (также настраивается прямо в UI) |

---

## 🧱 Архитектура и стек

| Слой | Технологии |
|---|---|
| **Backend & Bot** | Go `1.26.x`, стандартная библиотека `net/http`, `modernc.org/sqlite` (CGO-free, WAL mode), `golang.org/x/crypto/bcrypt` |
| **Frontend PWA** | React 19, TypeScript, Vite, Tailwind CSS, Service Worker (`sw.js`), Web App Manifest |
| **Хранилище** | Единый файл SQLite + встроенные SQL-миграции (`backend/internal/db/migrations/001..006`) и снимки `VACUUM INTO` |
| **Деплой** | Docker Compose (`linux/amd64`, `linux/arm64`) или одиночный Go-бинарник (Linux / macOS / Windows) |

```text
obol/
├── backend/
│   ├── cmd/obol/            # Точка входа HTTP-сервера, статики и Telegram-поллера
│   └── internal/
│       ├── accruals/        # Оклад, календарь посещаемости, переопределения и доп. начисления
│       ├── analytics/       # Дашборд, итоги за месяц, сравнение периодов
│       ├── auth/            # Bcrypt-авторизация и SHA-256 сессии
│       ├── buildinfo/       # Версия, короткий коммит и дата сборки (ldflags)
│       ├── catalog/         # Услуги и тарифы по профилям
│       ├── db/              # SQLite-подключение, миграции 001..006, VACUUM INTO
│       ├── httpapi/         # REST API, middleware, rate-limiter, SPA-раздача
│       ├── model/           # Ошибки домена, символы валют, даты и выбор страны календаря
│       ├── orders/          # Заказы, клиенты, кастомные поля и история статусов
│       ├── profiles/        # Рабочие профили и настройки направлений
│       ├── settings/        # Настройки, экспорт (HTML/текст/CSV), ротируемые SQLite-бэкапы
│       ├── telegram/        # Bot API клиент, поллер, напоминания, опросы, бэкапы
│       └── timesheet/       # Записи выполненных работ (с неизменяемым снимком тарифа)
├── frontend/                # React + Vite + Tailwind PWA (локальные иконки и шрифты)
├── docs/                    # Архитектура, ADR-решения, модель данных, дизайн-токены и скриншоты
├── scripts/                 # verify-project.sh, security-scan.sh, auto-update.sh, restore.sh
├── .env.example
├── Caddyfile                # Опциональный локальный HTTPS (tls internal)
├── Dockerfile
└── docker-compose.yaml
```

---

## 🔐 Безопасность

- Пароли хранятся только в виде `bcrypt`-хэшей, токены сессий — в виде `SHA-256` хэшей в SQLite; cookie устанавливается с `HttpOnly` и `SameSite=Lax` (`Secure` при HTTPS / `X-Forwarded-Proto: https`).
- Встроенный rate-limiter на `POST /api/auth/login` (`8` неудачных попыток/мин с одного IP → `429 Too Many Requests`), отзыв остальных сессий при смене пароля.
- Параметризованные SQL-запросы, лимит JSON-тела (`2 МБ`), маскировка токена Telegram-бота в ошибках, вырезание токена и сессий из Telegram-бэкапов, экранирование формул при экспорте CSV.
- Подробности и порядок сообщения об уязвимостях — в [SECURITY.md](SECURITY.md).

---

## 🧪 Проверки и тесты

```bash
# Полный прогон проверок (Go vet, build, test -race, TS typecheck, Vite build, скан секретов)
./scripts/verify-project.sh
```

Отдельные команды:

```bash
cd backend && go vet ./... && go test -race ./...
cd frontend && npm run typecheck && npm run build
./scripts/security-scan.sh
```

---

## 🤝 Участие в разработке

Будем рады баг-репортам, идеям и pull request'ам! Подробности о запуске, проверках и правилах оформления PR — в [CONTRIBUTING.md](CONTRIBUTING.md).

---

## 📄 Лицензия

Проект распространяется под лицензией [MIT License](LICENSE).

---

<div align="center">
<sub>Obol · <a href="LICENSE">MIT License</a></sub>
</div>
