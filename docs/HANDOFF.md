# mailcat — HANDOFF

## Дальше
- Итерация 5 — `docs/PLAN-ITER5.md`. Следующая задача — `/stage W-4` («Удалить» — `d` с подтверждением): раздел «Задачи», W-4, «Инварианты», `docs/EWS-REFERENCE.md` §13/§9, `docs/ARCHITECTURE.md` §4/§7; EWS — `ews-specialist`, security-ревью до коммита. До старта W-4 — smoke S9 (W-3) на живом сервере.

## Сделано
- `5ca2248` — iter5:W-3: «Прочитано» — клавиша `m` (UpdateItem).
- `206be29` — iter5:W-2: справочник EWS §12–13 (UpdateItem/DeleteItem).
- `5d7bea7` — iter5:W-1: правило 1 «чтение + две операции», policy-тесты.

## Открыто
- S9 (W-3) на живом Exchange — до старта W-4 (`TESTING.md §5`); S10–S15 — после W-4/UI-1.
- Живой Exchange: устаревший `ChangeKey` в `UpdateItem` — ошибка и подсказка «письмо изменилось — обновите список (u)» (§12/§9); `DeleteItem` с устаревшим ключом — в W-4 (§13).

## Не трогать
- Запись — ровно две операции, только по явному нажатию: `UpdateItem`+`SetItemField` (только `message:IsRead`) и `DeleteItem` (`MoveToDeletedItems`, после подтверждения); не из фоновых горутин.
- `ChangeKey` после `UpdateItem` — из ответа; пустой ключ в ответе — ошибка, а не откат к старому.
- Результат записи применяется к строке по ItemID; после удаления `offset` уменьшается на 1 (W-4).
- `policy_test.go` — запреты плюс разрешающий тест; `TestEWSSkillMatchesReference` не трогать.
- `docs/EWS-REFERENCE.md` §12–13 — XML только из официальных источников §10; `item:IsRead` как FieldURI не существует.
- Вложения — только `security.CreateUnique` (O_EXCL), имя без ведущих точек/пробелов, лимит 10 000.
- Усечение — `truncateEllipsis` до `tview.Escape`; календарь — линии 55/45, колонка недель день не выбирает; «Сегодня» — раскладка в хуке, страница встречи возвращает колбэком.
- Опасные расширения — `SECURITY.md §4`; `#nosec` — ровно семь мест A-8; нет gosec/govulncheck — FAIL с командой установки.
- close-task.sh: журнал только на dev; сбой git — отказ до записи; CURRENT — первая непустая строка без `#`.
- Ошибки doctor — только `security.Sanitize`; ревьюер и `ews-specialist` без shell.
