# stepik-cli

Read-only CLI для [Stepik](https://stepik.org), написанный на Go. Даёт человеку и ИИ-агенту
полную картину обучения: курсы, прогресс, где остановились, условия задач, отправленные решения
и вердикты, комментарии, отзывы, уведомления, сертификаты.

> **Только наблюдение.** CLI не отправляет решения, не записывает на курсы и не отмечает шаги
> просмотренными. В коде используются исключительно `GET`-запросы.

## Установка

```bash
go install github.com/idfedorov09/stepik-cli/cmd/stepik@latest
# или из исходников: бинарник в ~/.local/bin + автодополнение bash + skill
make install-all
# автодополнение для других оболочек: stepik completion zsh|fish|powershell
```

## Авторизация (OAuth2 через браузер)

1. Создайте приложение на <https://stepik.org/oauth2/applications/>:
   - **Client type**: confidential
   - **Authorization grant type**: authorization-code
   - **Redirect uris**: `http://127.0.0.1:18787/callback` (порт меняется флагом `--port`)
2. Войдите:
   ```bash
   stepik auth login --client-id <ID> --client-secret <SECRET>
   ```
   Откроется браузер; после подтверждения токен сохранится в `~/.config/stepik-cli/token.json` (права 0600)
   и будет автоматически обновляться по `refresh_token`. Client ID/Secret запоминаются, дальше достаточно `stepik auth login`.
3. `stepik auth status` — проверка, `stepik auth logout` — выход.

Переменные окружения: `STEPIK_CLIENT_ID`, `STEPIK_CLIENT_SECRET`, `STEPIK_TOKEN` (готовый токен, без обновления),
`STEPIK_CONFIG_DIR` (каталог конфигурации).

## Команды

| Команда | Что делает |
|---|---|
| `courses` | мои курсы: шаги, баллы, %, очков до сертификата, последний просмотр |
| `course <id\|url> [--steps]` | программа курса с прогрессом по разделам/урокам/шагам |
| `next <course>` | последний просмотренный шаг, следующий шаг и следующая нерешённая задача |
| `info <course>` | описание, авторы, рейтинг, требования, цена |
| `lesson <id\|url>` | шаги урока с типами и статусом |
| `step <id\|url>` | условие в Markdown, тип, лимиты/шаблоны кода, видео |
| `subtitles <step>` | субтитры видеошага как текст |
| `submissions --step/--lesson` | мои решения: код/ответ, статус, баллы, подсказка |
| `submission <id>` · `submission diff <a> <b>` | решение целиком; diff двух попыток |
| `comments <step> [--replies]` | обсуждение под шагом |
| `activity` · `me` · `whoami` | активность и стрик; профиль |
| `grades <course>` · `certificates` · `notifications` · `wishlist` | оценки, сертификаты, уведомления, желаемые курсы |
| `search <запрос>` · `reviews <course>` | каталог (фильтры `--free --certificate --lang`) и отзывы |
| `download lesson\|course <id\|url> [--videos --quality 720]` | скачать урок/курс: текст шагов (Markdown), субтитры, видео mp4 |
| `export <course> --dir out` | выгрузка моих верных решений и условий на диск |
| `skill` · `skill install` | SKILL.md для ИИ-агента |

Везде вместо id можно вставить ссылку из браузера, включая `https://stepik.org/lesson/58852/step/3`
(тройка — позиция шага в уроке, CLI сам находит step id).

Вывод — читаемый текст, `--json` (или `STEPIK_OUTPUT=json`) — структурированный JSON для агентов.

## Навык для агента

Готовый skill лежит в [`skills/stepik/SKILL.md`](skills/stepik/SKILL.md) и встроен в бинарник:

```bash
stepik skill              # напечатать
stepik skill install      # положить в ~/.agents/skills/stepik/SKILL.md (или --dir <каталог>)
```

## Разработка

```bash
make test
```

Структура: `cmd/stepik` — точка входа, `internal/cli` — команды (cobra), `internal/api` — HTTP-клиент
и типы, `internal/auth` — OAuth2, `internal/htmlmd` — HTML→Markdown, `internal/resolve` — разбор ссылок.
