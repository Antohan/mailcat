# mailcat — HANDOFF

## Дальше
- Итерация 5 — `docs/PLAN-ITER5.md`. Следующая задача — `/stage W-2` (справочник EWS §12–13): читать раздел «Задачи», W-2, «Инварианты» и `docs/EWS-REFERENCE.md`; EWS — консультация `ews-specialist` до реализации.

## Сделано
- `5d7bea7` — iter5:W-1: правило 1 «чтение + две операции», policy-тесты.

## Открыто
- W-1 закрыт без живого сервера; smoke S9–S15 — после W-3/W-4/UI-1 (`TESTING.md §5`).
- `shortcut:` policy-тест проверяет имя операции, не FieldURI: ограничение `message:IsRead` закрепить golden-тестом W-3.

## Не трогать
- `docs/ARCHITECTURE.md §4` — не ослаблять; §4.1: запись — ровно две операции (`UpdateItem`+`SetItemField` — только `message:IsRead`, `DeleteItem` — только `MoveToDeletedItems`, только по явному нажатию, не из фоновых горутин).
- `policy_test.go` — запреты плюс разрешающий тест; `TestEWSSkillMatchesReference` не трогать.
- Вложения — только `security.CreateUnique` (O_EXCL), имя без ведущих точек/пробелов, лимит 10 000, запись только `writeAttachment`, недописанный файл удаляется.
- Усечение списка — `truncateEllipsis` до `tview.Escape`; календарь — тонкие линии 55/45, колонка недель день не выбирает, ширина 3.
- Опасные расширения — `SECURITY.md §4` и `dangerousExtensions`; проверяется последнее расширение.
- `#nosec` — ровно семь мест A-8 с причиной; нет gosec/govulncheck — FAIL с командой установки.
- close-task.sh: журнал только на dev; сбой git — отказ до записи; CURRENT — первая непустая строка без `#`.
- Ошибки doctor — только `security.Sanitize`; `ca_path` — `platform.CheckFilePerm`; `env-check.sh` вне `check.sh`.
- Ревьюер и `ews-specialist` без shell (эксперт — без edit/webfetch); модель эксперта — `zai/glm-5.3`, ревьюер наследует сессию.
