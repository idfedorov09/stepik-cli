# stepik-cli

Read-only CLI для [Stepik](https://stepik.org), написанный на Go. Даёт человеку и ИИ-агенту
полную картину обучения: курсы, прогресс, где остановились, условия задач, отправленные решения
и вердикты, комментарии, отзывы, уведомления, сертификаты. Умеет скачивать уроки и видео.

> **Только наблюдение.** CLI не отправляет решения, не записывает на курсы и не отмечает шаги
> просмотренными. API-клиент выполняет исключительно `GET`-запросы.

## Установка

Нужны Go 1.24+ и [Task](https://taskfile.dev).

```bash
task install        # бинарник в ~/.local/bin, автодополнение bash, skill для агента
# или
go install github.com/idfedorov09/stepik-cli/cmd/stepik@latest
```

Автодополнение для других оболочек: `stepik completion zsh|fish|powershell`.

## Авторизация (OAuth2 через браузер)

1. Один раз создайте приложение на <https://stepik.org/oauth2/applications/>:
   **Client type** — Public, **Authorization grant type** — Authorization code,
   **Redirect uris** — `http://127.0.0.1:18787/callback`.
2. `stepik auth login --client-id <ID>` — откроется браузер. Если CLI запущен на удалённой машине,
   добавьте `--manual` и вставьте в терминал адрес, на который перебросит браузер.
3. `stepik auth status` — проверка, `stepik auth logout` — выход.

Токен хранится в `~/.config/stepik-cli/token.json` (0600) и обновляется автоматически.
Переменные окружения: `STEPIK_CLIENT_ID`, `STEPIK_CLIENT_SECRET`, `STEPIK_TOKEN`, `STEPIK_CONFIG_DIR`,
`STEPIK_OUTPUT=json`.

## Команды

| Группа | Команды |
|---|---|
| Моё обучение | `courses`, `course <курс> [--steps]`, `next <курс>`, `activity`, `grades <курс>`, `certificates` |
| Материалы | `info <курс>`, `lesson <урок>`, `step <шаг>`, `subtitles <шаг>`, `comments <шаг>`, `download lesson\|course <id> [--videos]` |
| Мои решения | `submissions --step/--lesson`, `submission <id>`, `submission diff <a> <b>`, `export <курс>` |
| Каталог | `search <запрос>`, `reviews <курс>`, `wishlist` |
| Аккаунт | `auth login\|logout\|status`, `whoami`, `me`, `notifications` |
| Прочее | `skill [install]`, `version`, `completion` |

Вместо id везде можно вставить ссылку из браузера, включая `https://stepik.org/lesson/58852/step/3`
(тройка — позиция шага в уроке, CLI сам находит step id). Вывод — текст для человека,
`-o json` / `-o yaml` — для агентов и скриптов.

## Навык для агента

[`skills/stepik/SKILL.md`](skills/stepik/SKILL.md) встроен в бинарник: `stepik skill` печатает его,
`stepik skill install` кладёт в `~/.agents/skills/stepik/SKILL.md`.

## Разработка

```bash
task            # список задач
task check      # gofmt, go vet, staticcheck, тесты с -race
task run -- courses -o json
```

Структура повторяет [kubectl](https://github.com/kubernetes/kubernetes/tree/master/staging/src/k8s.io/kubectl):

```
cmd/stepik/            точка входа
internal/cmd/          корневая команда и группы
internal/cmd/<name>/   по пакету на команду: Options + NewCmdX + Complete/Validate/Run
internal/cmd/util/     Factory, CheckErr, общие хелперы (cmdutil)
internal/cmd/testing/  фейковая Factory с httptest-сервером (cmdtesting)
internal/stepik/       read-only клиент Stepik REST API и типы ресурсов
internal/syllabus/     дерево курса с прогрессом
internal/oauth/        OAuth2 authorization code flow и обновляемый TokenSource
internal/config/       хранение настроек и токена
internal/printers/     -o json|yaml и человекочитаемые принтеры
internal/...           htmlmd, resolve, subtitles, textdiff, filename, humanize, iostreams, version
```

Каждая команда устроена одинаково: `Options` со всеми параметрами, `Complete` достаёт зависимости
из `Factory` и разбирает аргументы, `Validate` проверяет их, `Run(ctx)` делает запросы и печатает
результат через `printers.ResourcePrinter`. Тесты гоняют команды против фейкового API.
