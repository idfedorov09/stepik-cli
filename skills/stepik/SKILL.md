---
name: stepik
description: Просмотр обучения пользователя на Stepik.org через read-only CLI `stepik`: мои курсы и прогресс, на каком шаге остановился, программа курса, условия задач, мои отправленные решения и их вердикты, комментарии, отзывы, уведомления, сертификаты, поиск курсов. Используй, когда нужно узнать, как пользователь учится на Stepik, помочь с задачей/уроком или подобрать курс. Отправлять решения и записываться на курсы CLI не умеет — только наблюдение.
---

# stepik — read-only CLI для Stepik

CLI **только читает** данные. Он не отправляет решения, не записывает на курсы и не отмечает шаги
просмотренными — не пытайся этого делать и не предлагай обходные пути. Если пользователь просит
сдать решение, дай код/подсказку текстом, а отправит он сам на сайте.

## Правила работы
- Всегда добавляй `-o json` — вывод стабильный и компактный (иначе таблицы для людей).
- Везде, где нужен курс/урок/шаг, можно передать **id или ссылку из браузера**.
  В ссылке `https://stepik.org/lesson/58852/step/3` число `3` — это *позиция* шага в уроке, а не id; CLI сам это резолвит.
- Если команда пишет «не выполнен вход» — попроси пользователя выполнить `stepik auth login` (откроется браузер). Сам логин не делай.
- Не тяни лишнего: сначала `courses`/`next`, потом точечно `step`/`submissions`.
- Когда помогаешь с задачей — не выдавай готовый ответ, пока пользователь явно не попросил; сначала подсказки.

## Что где смотреть

| Вопрос пользователя | Команда |
|---|---|
| Какие курсы я прохожу, прогресс? | `stepik courses -o json` (`--archived`, `--favorite`, `--all`) |
| Где я остановился, что дальше? | `stepik next <курс> -o json` |
| Что в курсе, что пройдено? | `stepik course <курс> -o json` (`--steps` — до уровня шагов) |
| О чём курс, рейтинг, требования? | `stepik info <курс> -o json` |
| Что в уроке? | `stepik lesson <урок> -o json` |
| Условие задачи / теория | `stepik step <шаг> -o json` (поле `text_markdown`, для кода — `options`: шаблоны, лимиты, примеры) |
| Что говорят в видео | `stepik subtitles <шаг> -o json` (`--lang ru`) |
| Что я отправлял по задаче | `stepik submissions --step <шаг> -o json --limit 10` |
| Все мои попытки в уроке | `stepik submissions --lesson <урок> -o json` |
| Разобрать одно решение целиком | `stepik submission <id> -o json` |
| Как менялось решение | `stepik submission diff <id1> <id2>` |
| Обсуждение под шагом | `stepik comments <шаг> -o json --replies` |
| Мой темп, стрик, активность | `stepik activity -o json` |
| Профиль | `stepik me -o json`, `stepik whoami` |
| Баллы, место в рейтинге | `stepik grades <курс> -o json` |
| Уведомления | `stepik notifications --unread -o json` |
| Сертификаты | `stepik certificates -o json` |
| Подобрать курс | `stepik search "go" --free --certificate -o json`, затем `stepik reviews <курс>` |
| Список желаний | `stepik wishlist -o json` |
| Прочитать весь урок целиком | `stepik download lesson <урок> --dir /tmp/x` и прочитать `/tmp/x/lesson.md` (видео не качай без просьбы) |
| Выгрузить решения курса на диск | `stepik export <курс> --dir ./out` |

## Рецепты
**«Как у меня дела?»** → `stepik courses -o json`, `stepik activity -o json`, затем `stepik next <id> -o json` по активному курсу.

**«Помоги с задачей»** → `stepik step <url> -o json` (условие) → `stepik submissions --step <url> -o json --limit 5`
(что уже пробовал, `hint`/`feedback` грейдера, статус `wrong`/`correct`) → при необходимости `stepik comments <url> -o json`.
Объясни ошибку и направь, не пиши готовое решение без просьбы.

**«Разбери мой код»** → `stepik submission <id> -o json` (код + условие) и `stepik submission diff <старый> <новый>`.

**«Законспектируй видеоурок»** → `stepik lesson <урок> -o json`, для видеошагов `stepik subtitles <шаг> -o json`.

## Поля, которые стоит знать
- Прогресс: `steps_passed/steps_total`, `score/cost`, `percent`; у курса ещё `points_to_certificate`.
- Решение: `status` (`correct`/`wrong`/`evaluation`), `score`, `hint`, `language`, `code`, `reply` (для не-кода), `attempt_dataset` (данные попытки — варианты тестов и т.п.).
- Шаг: `type` (`text`, `video`, `choice`, `code`, `string`, `number`, `sql`, `matching`, `sorting`, `free-answer`, …), `passed`.

## Ошибки
- `HTTP 401/403` — токен недействителен или нет прав: `stepik auth status`, при необходимости `stepik auth login`.
- `HTTP 429` — CLI сам делает повторы; если не помогло, подожди.
