# mailcat — HANDOFF

## Дальше
- Итерация 5 — `docs/PLAN-ITER5.md`. Следующая задача — `/stage UI-1` (индикатор связи): раздел «Задачи», UI-1, «Инварианты» §4.2, `internal/ui/app.go::showError`, `internal/ui/mail.go::setConn`; тесты — `newTestApp` и подмена пробы. До старта — smoke S9 (W-3) и S10 (W-4) на живом сервере.

## Сделано
- `77281dd` — iter5:W-4: «Удалить» — клавиша `d` (DeleteItem).
- `5ca2248` — iter5:W-3: «Прочитано» — клавиша `m` (UpdateItem).
- `206be29` — iter5:W-2: справочник EWS §12–13 (UpdateItem/DeleteItem).
- `5d7bea7` — iter5:W-1: правило 1 «чтение + две операции», policy-тесты.

## Открыто
- S9 (W-3) и S10 (W-4) на живом Exchange — до старта UI-1 (`TESTING.md §5`); S11–S15 — после.
- Живой Exchange: устаревший `ChangeKey` в `UpdateItem`/`DeleteItem` и `ErrorCannotDeleteObject` — проверить подсказки (§9/§13).

## Не трогать
- Запись — ровно две операции, только по явному нажатию: `UpdateItem`+`SetItemField` (только `message:IsRead`) и `DeleteItem` (`MoveToDeletedItems`, после подтверждения); не из фоновых горутин, без авторетраев.
- `ChangeKey` после `UpdateItem` — из ответа; пустой ключ в ответе — ошибка, а не откат к старому.
- Результат записи применяется к строке по ItemID; после удаления `offset`−1, открытое удалённое письмо → черновик соседней строки.
- Модал подтверждения: «Отмена» первая (Enter отменяет, Esc = −1); текст — `Sanitize` + `tview.Escape`; отправитель — «Имя <адрес>», адрес виден всегда (`SECURITY.md §4.1`).
- Подсказки: `d удалить` перед `m прочитано`, m снимается первой; на 100 в панели чтения d остаётся (набор короче), в списке — снята.
- `policy_test.go` — запреты плюс разрешающий тест; `TestEWSSkillMatchesReference` не трогать.
- `docs/EWS-REFERENCE.md` §12–13 — XML только из официальных источников §10; `item:IsRead` как FieldURI не существует.
- Вложения — только `security.CreateUnique` (O_EXCL), имя без ведущих точек/пробелов, лимит 10 000; усечение — `truncateEllipsis` до `tview.Escape`.
- Опасные расширения — `SECURITY.md §4`; `#nosec` — ровно семь мест A-8; close-task.sh: журнал только на dev, CURRENT — первая непустая строка без `#`.
