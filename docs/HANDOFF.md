# mailcat — HANDOFF

## Дальше
- Итерация 5 — `docs/PLAN-ITER5.md`. Следующая задача — `/stage UI-2` (панель «Сегодня»): раздел «Задачи», UI-2, «Инварианты» §4.2; `internal/ui/mail.go::newMailScreen`, `internal/ui/app.go::focusPanels/pageHintSegs`, `internal/ews/calendar.go::FindEvents`. Визуальная — скриншоты 132×37, 100×24 и 21 строка.

## Сделано
- `fef5015` — iter5:UI-1: индикатор «Подключено» и фоновая проба связи.
- `77281dd` — iter5:W-4: «Удалить» — клавиша `d` (DeleteItem).
- `5ca2248` — iter5:W-3: «Прочитано» — клавиша `m` (UpdateItem).
- `206be29` — iter5:W-2: справочник EWS §12–13 (UpdateItem/DeleteItem).
- `5d7bea7` — iter5:W-1: правило 1 «чтение + две операции», policy-тесты.

## Открыто
- Smoke S9–S15 на живом Exchange (`TESTING.md §5`, включая S14 — индикатор) и визуал V-54…V-58 — за пользователем; устаревший `ChangeKey` и `ErrorCannotDeleteObject` — проверить подсказки §9/§13.

## Не трогать
- Запись — ровно две операции, только по явному нажатию: `UpdateItem`+`SetItemField` (только `message:IsRead`) и `DeleteItem` (`MoveToDeletedItems`, после подтверждения); не из фоновых горутин, без авторетраев.
- Проба связи — только чтение `FindDistinguishedMessages`; одна одновременно, неудачи не в статус, успех пользователя гасит без сообщения, `App.ctx` — вместе с TUI.
- `ChangeKey` после `UpdateItem` — из ответа; пустой ключ — ошибка; результат записи — к строке по ItemID; после удаления `offset`−1, открытое удалённое письмо → черновик соседа.
- Модал подтверждения: «Отмена» первая (Enter отменяет, Esc = −1); текст — `Sanitize` + `tview.Escape`; отправитель — «Имя <адрес>», адрес виден всегда (`SECURITY.md §4.1`).
- Подсказки: `d удалить` перед `m прочитано`, m снимается первой; на 100 в панели чтения d остаётся, в списке — снята.
- `policy_test.go` — запреты плюс разрешающий тест; `TestEWSSkillMatchesReference` не трогать.
- `docs/EWS-REFERENCE.md` §12–13 — XML только из официальных источников §10; `item:IsRead` как FieldURI не существует.
- Вложения — только `security.CreateUnique` (O_EXCL), имя без ведущих точек/пробелов, лимит 10 000; усечение — `truncateEllipsis` до `tview.Escape`; опасные расширения — `SECURITY.md §4`; `#nosec` — ровно семь мест A-8; close-task.sh: журнал только на dev, CURRENT — первая непустая строка без `#`.
