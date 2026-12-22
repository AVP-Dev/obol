<div align="center">
  <img src="frontend/public/icon.svg" alt="Obol Logo" width="84" height="84" />
  <h1>Obol</h1>
  <p><strong>Персональная система учёта выполненных работ, заказов, оклада и выплат + Telegram-бот</strong></p>

  <p>
    <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" />
    <img alt="React 19" src="https://img.shields.io/badge/React-19-20232A?style=for-the-badge&logo=react&logoColor=61DAFB" />
    <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-5-3178C6?style=for-the-badge&logo=typescript&logoColor=white" />
    <img alt="Tailwind CSS" src="https://img.shields.io/badge/Tailwind_CSS-3-0F172A?style=for-the-badge&logo=tailwind-css&logoColor=38BDF8" />
    <img alt="SQLite WAL" src="https://img.shields.io/badge/SQLite-WAL-003B57?style=for-the-badge&logo=sqlite&logoColor=white" />
    <img alt="Telegram Bot" src="https://img.shields.io/badge/Telegram_Bot-API-26A5E4?style=for-the-badge&logo=telegram&logoColor=white" />
    <img alt="Docker" src="https://img.shields.io/badge/Docker-Compose-2496ED?style=for-the-badge&logo=docker&logoColor=white" />
    <img alt="PWA" src="https://img.shields.io/badge/PWA-Mobile_%26_Desktop-93000B?style=for-the-badge" />
  </p>

  <p>
    <a href="#-возможности">Возможности</a> ·
    <a href="#-архитектура-и-стек">Стек и структура</a> ·
    <a href="#-быстрый-старт">Быстрый старт</a> ·
    <a href="#-безопасность">Безопасность</a> ·
    <a href="#-проверки-и-тесты">Тесты</a> ·
    <a href="#-об-авторе">Об авторе</a>
  </p>
</div>

---

**Obol** — лёгкий self-hosted инструмент для личного учёта работы по нескольким независимым направлениям (основная работа по найму, подработки, фриланс/IT, монтаж и др.). Один Go-бинарник, единая база SQLite без внешних зависимостей, адаптивный PWA-интерфейс и встроенный Telegram-бот.

---

## ✨ Возможности

- **Независимые рабочие профили (`work_profiles`):** для каждого направления настраиваются нужные разделы (*Заказы, Работы, Выплаты, Услуги*), валюта, рабочий график и правила расчёта дохода. Полная изоляция данных между профилями.
- **Дашборд и План / Факт:** прозрачная формула месяца `Выполненные работы + Фиксированный оклад + Доп. начисления`, сравнение с прошлым месяцем и сводка активных и просроченных заказов.
- **Календарь посещаемости и производственный календарь:** автоматический пересчёт оклада по рабочим дням, дате начала работы, больничным, отпускам, учёбе и переработкам; клик по дню открывает карточку дня со статусом, заметкой и списком работ.
- **Учёт работ и мультивалюта:** быстрое добавление работ через модальное окно (включая офлайн-очередь в PWA), неизменяемый снимок тарифа в момент записи и поддержка нескольких валют (`BYN`, `USD`, `EUR`, `RUB`, `USDT`) внутри одного профиля.
- **Выплаты (Аванс и Основная ЗП):** контроль ожидаемых и фактически полученных выплат, опция переноса аванса и основной ЗП на следующий месяц, дополнительные начисления (премии, командировочные, доплаты).
- **Заказы и клиенты:** статусы, дедлайны, кастомные поля профиля, история изменений и привязка выполненных работ к заказу.
- **Telegram-бот:** привязка аккаунта, быстрая запись работы, просмотр заказов и статистики, еженедельный/ежемесячный опрос посещаемости, ежедневные напоминания о заполнении работ с учётом графика и ротируемые бэкапы SQLite в Telegram (включая группы/топики).
- **Нативный PWA-опыт:** светлая, тёмная и системная (`Авто`) темы, адаптивный bottom sheet на смартфонах, поддержка безопасных зон iOS/Android и защита от случайного выделения UI.

---

## 🧱 Архитектура и стек

| Слой | Технологии |
|---|---|
| **Backend & Bot** | Go `1.26.x`, стандартная библиотека `net/http`, `modernc.org/sqlite` (CGO-free, WAL mode), `golang.org/x/crypto/bcrypt` |
| **Frontend PWA** | React, TypeScript, Vite, Tailwind CSS, Service Worker (`sw.js`), Web App Manifest |
| **Хранилище** | Единый файл SQLite + встроенные SQL-миграции (`backend/internal/db/migrations/`) и снимки `VACUUM INTO` |
| **Деплой** | Docker / `docker-compose.yaml` или одиночный бинарник на Linux/ARM64 (`systemd`) |

```text
obol/
├── backend/
│   ├── cmd/obol/            # Точка входа HTTP-сервера, статики и Telegram-поллера
│   └── internal/
│       ├── accruals/        # Оклад, переопределения по месяцам и доп. начисления
│       ├── analytics/       # Дашборд, итоги за месяц, сравнение периодов
│       ├── auth/            # Bcrypt-авторизация и SHA-256 сессии
│       ├── buildinfo/       # Версия, короткий коммит и дата сборки (ldflags)
│       ├── catalog/         # Услуги и тарифы по профилям
│       ├── db/              # SQLite-подключение, миграции 001..005, VACUUM INTO
│       ├── httpapi/         # REST API, middleware, rate-limiter, SPA-раздача
│       ├── orders/          # Заказы, клиенты, кастомные поля и история статусов
│       ├── profiles/        # Рабочие профили и календарь посещаемости
│       ├── settings/        # Настройки, CSV-экспорт, ротируемые SQLite-бэкапы
│       ├── telegram/        # Bot API клиент, поллер, напоминания, бэкапы, версия
│       └── timesheet/       # Записи выполненных работ (с неизменяемым снимком тарифа)
├── frontend/                # React + Vite + Tailwind PWA (локальные PNG-иконки и Material Symbols)
├── docs/                    # Архитектура, ADR-решения, жизненный цикл и дизайн-система
├── scripts/                 # verify-project.sh, security-scan.sh, auto-update.sh, restore.sh
├── .env.example
├── Caddyfile                # Опциональный локальный HTTPS для obol.work (tls internal)
├── Dockerfile
└── docker-compose.yaml
```

---

## 🚀 Быстрый старт и развёртывание на сервере

### Вариант 1: Docker Compose + локальный HTTPS (`https://obol.work` за WireGuard)

Ниже — полный сценарий развёртывания для приватного домашнего сервера (без публичного доступа и без проброса портов).

1. **Подготовьте `.env`:**

   ```bash
   cp .env.example .env
   ```

   Основные параметры в `.env`:

   ```env
   OBOL_IMAGE=ghcr.io/avp-dev/obol:latest
   COMPOSE_PROFILES=https
   OBOL_BIND_HOST=127.0.0.1
   OBOL_PORT=8080
   OBOL_HOST=obol.work
   OBOL_CADDY_BIND_HOST=<WireGuard-IP>   # например, 10.0.0.2
   OBOL_TRUST_PRIVATE_PROXY=true         # чтобы rate-limiter видел X-Real-IP от Caddy
   TZ=Europe/Berlin                      # или ваш часовой пояс
   ```

   > **Важно перед первым запуском:**
   > - Проверьте архитектуру сервера (`uname -m`): образ в GHCR сейчас собирается для `linux/amd64`. На `arm64`-серверах (например, Raspberry Pi / `dietpi-lan`) используйте локальную сборку `docker compose up -d --build` (без `OBOL_IMAGE` или с добавлением `linux/arm64` в CI).
   > - Если репозиторий приватный и тянете образ из GHCR — один раз выполните `docker login ghcr.io` (PAT с правом `read:packages`).
   > - Если переезжаете с существующей базы (например, systemd-сервиса `obol.service`), сначала остановите старый сервис, сохраните бэкап и перенесите файл SQLite в том `obol_data` (`/data/obol.sqlite`).

2. **Запустите стек:**

   ```bash
   # Готовый образ из GHCR:
   docker compose up -d

   # Или локальная сборка из исходников:
   docker compose up -d --build
   ```

   *(Без `COMPOSE_PROFILES=https` поднимется только `obol` на `http://127.0.0.1:8080`.)*

3. **Проверьте конфигурацию Caddy, здоровье и версию:**

   ```bash
   docker compose exec caddy caddy validate --config /etc/caddy/Caddyfile
   docker compose exec obol wget -qO- http://127.0.0.1:8080/api/health
   ```

   Ответ `/api/health` должен содержать `"ok":true`, `"version"` и `"commit"`.

4. **Настройте локальное имя и сертификат (для работы PWA и Service Worker на телефоне):**
   - Направьте `obol.work` → `<WireGuard-IP>` в локальном DNS (AdGuard/Pi-hole/роутер) или в `hosts` на устройствах.
   - Один раз экспортируйте корневой сертификат Caddy ([Caddyfile](Caddyfile)) и добавьте его в доверенные на устройствах:

     ```bash
     docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt ./obol-root-ca.crt
     ```

     *(На iOS: установить профиль и включить полное доверие в «Настройки → Основные → Об этом устройстве → Доверие сертификатам».)*

5. **Настройте бота в веб-интерфейсе:** откройте `https://obol.work` → **Настройки → Система, Telegram и бэкапы** и задайте токен бота, ID группы/чата и топик. Дублировать чат/топик в `.env` не нужно — и бэкапы, и заменяемое сообщение об обновлении версии берутся оттуда автоматически.

### Фоновое автообновление из GitHub

Один коммит в `main` = один прогон проверок и одна сборка образа: workflow [.github/workflows/ci.yml](.github/workflows/ci.yml) после успешного `verify` публикует образ в `ghcr.io/<owner>/<repo>:latest` (с кэшем слоёв и автоматическим прикреплением тега `v*`, если делать `git push origin main v1.x.y`). На домашнем сервере без открытых портов обновление работает по pull-схеме через [scripts/auto-update.sh](scripts/auto-update.sh):

```cron
*/15 * * * * /path/to/obol/scripts/auto-update.sh >> /var/log/obol-update.log 2>&1
```

Если новый образ не появился, скрипт тихо завершается без перезапуска. Если появился — останавливает контейнер (сброс SQLite WAL), сохраняет бэкап в `./backups/` (хранит 5 последних), запускает новый образ и ждёт `healthy`. После запуска новой версии сам Obol **автоматически редактирует одно и то же статус-сообщение** в Telegram (`v1.1.1 → v1.1.2`), используя настройки из **Настройки → Система**. Текущая версия, коммит и время сборки также видны в футере вкладки **Система**.

### Восстановление SQLite из бэкапа

- Для локального файла БД используйте [scripts/restore.sh](scripts/restore.sh) (проверяет заголовок `SQLite format 3`, сохраняет копию текущей БД `*.before-restore-*`, удаляет старые `-wal`/`-shm` и атомарно подменяет файл):

  ```bash
  ./scripts/restore.sh ./backups/backup.sqlite /path/to/obol.sqlite
  ```

- Для Docker-тома `obol_data`: остановите `obol` (`docker compose stop obol`), восстановите файл в `/data/obol.sqlite` (предварительно удалив `/data/obol.sqlite-wal` и `/data/obol.sqlite-shm`) и запустите `docker compose start obol`. Если бэкап был скачан из Telegram, токен бота из него вырезан — при необходимости задайте его повторно в **Настройки → Система** (или через `TELEGRAM_BOT_TOKEN` в `.env`).

### Вариант 2: Локальный запуск для разработки

**Требования:** Go `1.26+`, Node.js `20+`.

```bash
# 1. Сборка фронтенда
cd frontend
npm ci
npm run build
cd ..

# 2. Запуск бэкенда (раздаёт API + собранный frontend/dist)
cd backend
OBOL_STATIC_DIR=../frontend/dist OBOL_DB_PATH=./data/obol.sqlite go run ./cmd/obol
```

Откройте `http://localhost:8080` и при первом входе создайте учётную запись владельца.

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
| `TZ` | `Europe/Moscow` | Часовой пояс для напоминаний, опросов и бэкапов |
| `TELEGRAM_BOT_TOKEN` | — | Опциональный токен бота (также настраивается прямо в UI) |

---

## 🔐 Безопасность

- Пароли хранятся только в виде `bcrypt`-хэшей, токены сессий — в виде `SHA-256` хэшей в SQLite; cookie устанавливается с `HttpOnly` и `SameSite=Lax` (`Secure` при HTTPS / `X-Forwarded-Proto: https`).
- Встроенный rate-limiter на `POST /api/auth/login` (блокировка после 8 неудачных попыток в минуту с одного IP -> `429 Too Many Requests`).
- Параметризованные SQL-запросы во всех сервисах, ограничение размера JSON-тела (`2 МБ`), маскировка токена Telegram-бота в транспортных ошибках и экранирование формул при экспорте CSV.
- При публикации в публичный интернет рекомендуется запускать за HTTPS reverse proxy (Caddy / Nginx).

---

## 🧪 Проверки и тесты

Единый скрипт полной проверки проекта (Go `vet`, unit/integration-тесты бэкенда, TypeScript `typecheck`, production-сборка Vite и скан секретов):

```bash
./scripts/verify-project.sh
```

Отдельные команды:

```bash
cd backend && go vet ./... && go test ./...
cd frontend && npm run typecheck && npm run build
./scripts/security-scan.sh
```

---

## 👤 Об авторе

**AVPdev** — разработка программного обеспечения, веб-сервисов, PWA-приложений и автоматизации процессов.

- 🌐 Сайт: [avpdev.com](https://avpdev.com/)
- 💼 GitHub: [@AVP-Dev](https://github.com/AVP-Dev)

---

<div align="center">
<sub>AVPdev · Software Development &amp; Automation · <a href="https://avpdev.com/">avpdev.com</a></sub>
</div>
