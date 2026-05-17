# Практическое занятие №5 — HTTPS (TLS) и защита от SQL-инъекций

**Студент:** Выборнов Олег Андреевич
**Группа:** ЭФМО-02-25
**Дисциплина:** Технологии программирования

## Цель работы

Включить защищённый транспорт (HTTPS) и устранить уязвимость SQL-инъекций через использование параметризованных запросов.

## Архитектура

```
                  HTTPS (8443)             HTTP (8082)
   curl/браузер ─────────────► NGINX ─────────────► tasks ──┐
                          (TLS-терминатор)                   │
                                                             ▼
                                                       PostgreSQL
                                                             ▲
                                                             │
                                          auth (8081) ◄──────┘
```

NGINX выступает TLS-терминатором: принимает HTTPS, расшифровывает трафик и проксирует HTTP во внутреннюю сеть Docker. Приложение `tasks` остаётся HTTP-сервисом — это упрощает код и позволяет менять сертификаты без перезапуска сервиса.

## Стек

- Go 1.25, стандартный `net/http`
- PostgreSQL 15-alpine
- NGINX 1.27-alpine — TLS termination
- Docker Compose v2
- `github.com/lib/pq` — драйвер Postgres
- `github.com/google/uuid` — генерация идентификаторов

## Структура проекта

```
pz5/
├── deploy/
│   ├── Dockerfile.auth
│   ├── Dockerfile.tasks
│   ├── docker-compose.yml
│   ├── nginx.conf
│   └── tls/                # самоподписанный сертификат (в .gitignore)
├── migrations/
│   └── 01_create_tasks_table.sql
├── services/
│   ├── auth/               # HTTP-сервис авторизации
│   │   ├── cmd/auth/
│   │   └── internal/
│   │       ├── http/
│   │       └── service/
│   └── tasks/
│       ├── cmd/tasks/
│       └── internal/
│           ├── http/          # HTTP-хендлеры
│           ├── service/       # бизнес-логика
│           ├── repository/    # слой работы с БД (параметризованные запросы)
│           └── client/        # клиент к auth-сервису
├── shared/
│   ├── middleware/         # RequestID, Logging
│   └── httpx/
├── images/                 # скриншоты проверок
├── go.mod
└── README.md
```

## Генерация TLS-сертификата

```powershell
openssl req -x509 -newkey rsa:2048 -nodes `
  -keyout deploy/tls/key.pem `
  -out deploy/tls/cert.pem `
  -days 365 `
  -subj "/CN=localhost"
```

Сертификат самоподписанный, поэтому в `curl` используем флаг `-k` (skip TLS verification). Приватный ключ в репозиторий не коммитится.

## Запуск

```powershell
cd deploy
docker compose up -d --build
docker compose ps
```

После запуска должно быть 4 контейнера: `pz5-postgres` (healthy), `pz5-auth`, `pz5-tasks`, `pz5-nginx`.

## Переменные окружения

| Переменная | Сервис | По умолчанию | Описание |
|---|---|---|---|
| AUTH_PORT | auth | 8081 | Порт HTTP сервера |
| TASKS_PORT | tasks | 8082 | Порт HTTP сервера |
| AUTH_BASE_URL | tasks | http://auth:8081 | Адрес auth-сервиса |
| DB_HOST | tasks | postgres | Хост PostgreSQL |
| DB_PORT | tasks | 5432 | Порт PostgreSQL |
| DB_USER | tasks | tasks_user | Пользователь БД |
| DB_PASSWORD | tasks | tasks_pass | Пароль БД |
| DB_NAME | tasks | tasks_db | Имя базы |
| DB_SSLMODE | tasks | disable | Режим TLS до БД |

## Проверки

### 1. HTTPS — список задач

```powershell
curl.exe -k -i https://localhost:8443/v1/tasks `
  -H "Authorization: Bearer demo-token" `
  -H "X-Request-ID: pz5-001"
```

Ответ `200 OK` с массивом задач из БД. NGINX в заголовке `Server` подтверждает, что запрос прошёл через TLS-терминатор.

![Список задач по HTTPS](images/01_list.png)

### 2. TLS handshake

```powershell
curl.exe -k -v https://localhost:8443/v1/tasks -H "Authorization: Bearer demo-token"
```

В verbose-выводе видны ALPN-согласование `http/1.1` и установленное TLS-соединение.

![TLS handshake](images/02_tls.png)

### 3. Создание задачи через HTTPS

```powershell
Set-Content -Path body.json -Value '{"title":"Secure task","description":"via HTTPS","due_date":"2026-06-01"}'

curl.exe -k -i -X POST https://localhost:8443/v1/tasks `
  -H "Authorization: Bearer demo-token" `
  -H "Content-Type: application/json" `
  -H "X-Request-ID: pz5-002" `
  --data-binary "@body.json"
```

Ответ `201 Created`. Задача записывается в PostgreSQL, в JSON-ответе возвращается сгенерированный id и сохранённая дата.

![Создание задачи](images/03_create.png)

## Демонстрация SQL-инъекции

В таблице `tasks` есть запись с `title = 'Secret task'`. Покажем, что уязвимый код позволяет её получить через инъекцию, а безопасный — нет.

### Уязвимая реализация (ТОЛЬКО для демонстрации)

```go
// SearchVulnerable — НАМЕРЕННО уязвимая реализация.
// Конкатенация ввода пользователя с SQL = классическая SQL-инъекция.
func (r *PostgresRepo) SearchVulnerable(title string) ([]service.Task, error) {
    q := "SELECT id, title, description, COALESCE(due_date::text, ''), done " +
        "FROM tasks WHERE title = '" + title + "'"
    rows, err := r.db.Query(q)
    // ...
}
```

Запрос с пейлоадом `' OR '1'='1` (URL-encoded `%27%20OR%20%271%27%3D%271`):

```powershell
curl.exe -k "https://localhost:8443/v1/tasks/searchvulnerable?title=%27%20OR%20%271%27%3D%271" `
  -H "Authorization: Bearer demo-token" `
  -H "X-Request-ID: pz5-003"
```

Возвращаются **все** записи таблицы, включая `Secret task`:

![SQL-инъекция: уязвимый эндпоинт возвращает все строки](images/04_injection.png)

Финальный SQL, который выполнился на стороне БД:

```sql
SELECT id, title, description, COALESCE(due_date::text, ''), done
FROM tasks WHERE title = '' OR '1'='1'
```

Условие `'1'='1'` всегда истинно — фильтрация по title исчезла, БД вернула всё содержимое таблицы.

### Безопасная реализация

```go
// Search — параметризованный запрос.
// Ввод НЕ интерпретируется как SQL: драйвер передаёт его как значение параметра.
func (r *PostgresRepo) Search(title string) ([]service.Task, error) {
    const q = `SELECT id, title, description, COALESCE(due_date::text, ''), done
               FROM tasks WHERE title = $1`
    rows, err := r.db.Query(q, title)
    // ...
}
```

Тот же пейлоад в безопасный эндпоинт:

```powershell
curl.exe -k "https://localhost:8443/v1/tasks/search?title=%27%20OR%20%271%27%3D%271" `
  -H "Authorization: Bearer demo-token" `
  -H "X-Request-ID: pz5-004"
```

Ответ — пустой массив `[]`. Задачи с буквальным title равным `' OR '1'='1` в БД нет. Драйвер `lib/pq` передал значение как параметр запроса, а не как часть SQL-кода.

![Безопасный эндпоинт защищён от инъекции](images/05_safe.png)

### Логи сервиса

Один и тот же ввод от пользователя, разный код на сервере, разный результат:

```
[pz5-003] VULNERABLE search title="' OR '1'='1": 5 items
[pz5-004]            search title="' OR '1'='1": 0 items
```

![Логи запросов: уязвимый и безопасный варианты](images/06_logs.png)

## Обработка ошибок БД

Детали ошибок логируются на сервере. Клиенту возвращается общее сообщение:

```json
{"error":"internal error"}
```

Это не позволяет атакующему через сообщения об ошибках раскрывать информацию о структуре БД (имена таблиц, типы колонок, версии Postgres).

## Контрольные вопросы

**1. Что такое SQL-инъекция и почему она возникает?**

SQL-инъекция — внедрение пользователем фрагментов SQL в запросы приложения через входные параметры. Возникает, когда приложение конкатенирует строки с пользовательским вводом, формируя итоговый SQL. Драйвер БД не отличает «данные» от «кода», и пейлоад вида `' OR '1'='1` превращается в часть условия запроса.

**2. Чем параметризованные запросы защищают от инъекций?**

Драйвер передаёт SQL-шаблон и значения параметров отдельно. Сервер БД парсит шаблон один раз, а значения подставляет как литералы — они никогда не интерпретируются как SQL. Любые управляющие символы (`'`, `;`, `--`) в данных остаются обычными символами и не могут изменить структуру запроса.

**3. Зачем нужен HTTPS в учебном проекте?**

HTTP передаёт всё в открытом виде, включая заголовок `Authorization: Bearer ...`. Любой узел в сети между клиентом и сервером может прочитать токен и данные. HTTPS шифрует канал и подтверждает подлинность сервера сертификатом. Это базовое требование к любому сетевому сервису, работающему с авторизацией.

**4. Почему клиенту возвращается "internal error", а не текст ошибки БД?**

Сообщение БД может содержать имена таблиц, столбцов, версии, фрагменты запроса — это разведданные для атакующего. Принцип minimum disclosure: внутри — подробный лог для диагностики, наружу — общее сообщение без технических деталей.

**5. Что делает NGINX как TLS-терминатор и почему такая схема предпочтительна?**

NGINX принимает HTTPS, расшифровывает трафик и проксирует HTTP во внутреннюю сеть Docker. Преимущества схемы:
- приложение остаётся простым, без TLS-кода
- сертификаты управляются в одном месте, можно ротировать без перезапуска приложения
- NGINX берёт на себя ограничение размера тела, дополнительные заголовки, тайм-ауты
- проще горизонтальное масштабирование: можно поставить несколько инстансов приложения за одним NGINX