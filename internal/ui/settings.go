package ui

// Окно настроек (PLAN-ITER6 N-2): Ctrl+P открывает страницу «Настройки» —
// форму tview в колонке по центру. Переключатели и списки выбора применяются
// сразу, текст и числа — по Enter или Tab. Каждое применение: Validate, запись
// в память, config.Save, «Сохранено» в строке сообщений; ошибка откатывает
// поле. Эффекты без перезапуска — N-3/N-4, здесь только файл и память.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/config"
	"mailcat/internal/security"
)

// Вид поля формы: от него зависит виджет и момент применения.
const (
	settingText = iota
	settingNumber
	settingToggle
	settingChoice
	settingList
)

// settingField — одно поле настроек: раздел для подписи, вид, отметка
// «перезапуск» и чтение/запись значения в конфиг. Значения — строки конфига
// (для выбора — values, подписи — options).
type settingField struct {
	section string
	title   string
	kind    int
	restart bool
	options []string // подписи выбора (kind == settingChoice)
	values  []string // значения конфига, параллельно options
	get     func(*config.Config) string
	set     func(*config.Config, string) error
}

// label — подпись поля в форме: раздел, поле, отметка перезапуска.
func (f settingField) label() string {
	s := f.section + " · " + f.title
	if f.restart {
		s += " · перезапуск"
	}
	return s
}

// accept — фильтр ввода: числа принимают только цифры.
func (f settingField) accept() func(string, rune) bool {
	if f.kind != settingNumber {
		return nil
	}
	return func(_ string, r rune) bool { return r >= '0' && r <= '9' }
}

// currentOption — индекс текущего значения в списке выбора.
func (f settingField) currentOption(c *config.Config) int {
	cur := f.get(c)
	for i, v := range f.values {
		if v == cur {
			return i
		}
	}
	return 0
}

// stringField — текстовое поле: значение хранится строкой без пробелов по краям.
func stringField(section, title string, restart bool, ptr func(*config.Config) *string) settingField {
	return settingField{
		section: section, title: title, kind: settingText, restart: restart,
		get: func(c *config.Config) string { return strings.TrimSpace(*ptr(c)) },
		set: func(c *config.Config, v string) error {
			*ptr(c) = strings.TrimSpace(v)
			return nil
		},
	}
}

// numberField — числовое поле с диапазоном; max <= 0 — без верхней границы.
func numberField(section, title string, lower, upper int, ptr func(*config.Config) *int) settingField {
	return settingField{
		section: section, title: title, kind: settingNumber,
		get: func(c *config.Config) string { return strconv.Itoa(*ptr(c)) },
		set: func(c *config.Config, raw string) error {
			n, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil {
				return fmt.Errorf("%s: нужно целое число", title)
			}
			if n < lower || (upper > 0 && n > upper) {
				if upper > 0 {
					return fmt.Errorf("%s: допустимо %d–%d, получено %d", title, lower, upper, n)
				}
				return fmt.Errorf("%s: минимум %d, получено %d", title, lower, n)
			}
			*ptr(c) = n
			return nil
		},
	}
}

// toggleField — переключатель (Checkbox): значение конфига true/false.
func toggleField(section, title string, ptr func(*config.Config) *bool) settingField {
	return settingField{
		section: section, title: title, kind: settingToggle,
		get: func(c *config.Config) string { return strconv.FormatBool(*ptr(c)) },
		set: func(c *config.Config, raw string) error {
			v, err := strconv.ParseBool(raw)
			if err != nil {
				return fmt.Errorf("%s: ожидалось true|false", title)
			}
			*ptr(c) = v
			return nil
		},
	}
}

// choiceField — список выбора: подписи options, значения конфига values.
func choiceField(section, title string, options, values []string, ptr func(*config.Config) *string) settingField {
	return settingField{
		section: section, title: title, kind: settingChoice,
		options: options, values: values,
		get: func(c *config.Config) string { return *ptr(c) },
		set: func(c *config.Config, raw string) error {
			for _, v := range values {
				if v == raw {
					*ptr(c) = raw
					return nil
				}
			}
			return fmt.Errorf("%s: недопустимое значение %q", title, raw)
		},
	}
}

// listField — список через запятую (домены, отправители, ключевые слова).
func listField(section, title string, ptr func(*config.Config) *[]string) settingField {
	return settingField{
		section: section, title: title, kind: settingList,
		get: func(c *config.Config) string { return strings.Join(*ptr(c), ", ") },
		set: func(c *config.Config, raw string) error {
			*ptr(c) = splitSettingList(raw)
			return nil
		},
	}
}

// splitSettingList режет список по запятым, отбрасывая пустые элементы.
func splitSettingList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// settingFields — каталог полей окна настроек: порядок и разделы. Списка
// языков нет: MVP поддерживает только «ru». Пароля здесь нет (Keychain).
func settingFields() []settingField {
	return []settingField{
		stringField("Подключение", "сервер", true, func(c *config.Config) *string { return &c.Server }),
		stringField("Подключение", "логин", true, func(c *config.Config) *string { return &c.Username }),
		stringField("Подключение", "сертификат", true, func(c *config.Config) *string { return &c.CAPath }),
		choiceField("Внешний вид", "тема", []string{"светлая", "тёмная"}, []string{"light", "dark"},
			func(c *config.Config) *string { return &c.UI.Theme }),
		numberField("Почта", "писем на странице", 1, pageSizeCap, func(c *config.Config) *int { return &c.PageSize }),
		numberField("Почта", "вложение до МБ", 1, 380, func(c *config.Config) *int { return &c.MaxAttachmentMB }),
		{
			section: "Почта", title: "домены организации", kind: settingList,
			get: func(c *config.Config) string { return strings.Join(c.InternalDomains(), ", ") },
			set: func(c *config.Config, raw string) error {
				c.OrgDomains = splitSettingList(raw)
				c.OrgDomain = "" // устаревшее поле: Save сам переводит его в org_domains
				return nil
			},
		},
		listField("Почта", "скрытые папки", func(c *config.Config) *[]string { return &c.UI.HiddenFolders }),
		toggleField("Уведомления", "включены", func(c *config.Config) *bool { return &c.Notify.Enabled }),
		numberField("Уведомления", "период, сек", 30, 0, func(c *config.Config) *int { return &c.Notify.IntervalSec }),
		choiceField("Уведомления", "мин. важность", []string{"низкая", "обычная", "высокая"}, []string{"low", "normal", "high"},
			func(c *config.Config) *string { return &c.Notify.MinImportance }),
		toggleField("Уведомления", "только внешние", func(c *config.Config) *bool { return &c.Notify.OnlyExternal }),
		listField("Уведомления", "отправители", func(c *config.Config) *[]string { return &c.Notify.Senders }),
		listField("Уведомления", "ключевые слова", func(c *config.Config) *[]string { return &c.Notify.Keywords }),
		toggleField("Уведомления", "тема в уведомлении", func(c *config.Config) *bool { return &c.Notify.ShowSubject }),
		toggleField("Уведомления", "звук", func(c *config.Config) *bool { return &c.Notify.Sound }),
		stringField("Лог", "файл", true, func(c *config.Config) *string { return &c.Log.File }),
	}
}

// styleSettingsForm красит форму под текущую тему (N-4): вызывается при
// создании и из App.restyle, если окно открыто во время смены темы.
// WHY: tview по умолчанию заливает поля и кнопки ContrastBackgroundColor
// (акцентом) — как модал подтверждения до UI-4. Поля — на поверхности окна,
// акцент остаётся у выбранной кнопки.
// Не делать: менять глобальный ContrastBackgroundColor — он держит пару
// «текст выделения» в theme_test.go.
func styleSettingsForm(form *tview.Form) {
	form.SetFieldStyle(tcell.StyleDefault.Foreground(colorTextPrimary).Background(colorPanelBg)).
		SetButtonStyle(tcell.StyleDefault.Foreground(colorTextPrimary).Background(colorButtonBg)).
		SetButtonActivatedStyle(tcell.StyleDefault.Foreground(colorOnAccent).Background(colorAccent)).
		SetLabelColor(colorTextSecondary)
	form.SetBackgroundColor(colorPanelBg)
	form.SetBorderColor(colorFocusBorder)
	form.SetTitleColor(tview.Styles.TitleColor)
}

// styleSettingsForm перекрашивает открытое окно настроек; спейсеры колонки
// получат новый фон при ближайшей отрисовке (layoutSettings пересоберёт их).
func (a *App) styleSettingsForm() {
	if a.settingsForm == nil {
		return
	}
	styleSettingsForm(a.settingsForm)
	if a.settingsPage != nil {
		a.settingsLayoutDone = false
	}
}

// buildSettingsForm собирает форму по полям: подписи, виджеты и обработчики.
// Окно настроек (N-2) передаёт все поля, первичная настройка (N-5) — только
// раздел «Подключение»; цвета и отступы у форм одинаковые. apply == nil —
// форма без обработчиков применения (чтение значений вручную).
func buildSettingsForm(cfg *config.Config, fields []settingField, title string, apply func(int, string), onEsc func()) *tview.Form {
	form := tview.NewForm().
		SetItemPadding(0) // N-2: 17 полей должны влезть в 22 строки терминала
	styleSettingsForm(form)
	form.SetBorder(true).
		SetTitle(title)
	form.SetBorderPadding(0, 0, 1, 1) // 17 полей влезают в 22 строки терминала

	for i := range fields {
		f := &fields[i]
		switch f.kind {
		case settingToggle:
			form.AddCheckbox(f.label(), f.get(cfg) == "true", nil)
		case settingChoice:
			form.AddDropDown(f.label(), f.options, f.currentOption(cfg), nil)
		default:
			form.AddInputField(f.label(), f.get(cfg), 0, f.accept(), nil)
		}
	}
	if apply == nil {
		return form
	}

	for i := range fields {
		f := &fields[i]
		item := form.GetFormItem(i)
		switch item := item.(type) {
		case *tview.InputField:
			// DoneFunc зовётся и по Enter, и по Tab (tview InputField):
			// текст и числа применяются при завершении правки поля.
			item.SetDoneFunc(func(key tcell.Key) {
				if key == tcell.KeyEnter || key == tcell.KeyTab {
					apply(i, item.GetText())
				}
			})
		case *tview.Checkbox:
			item.SetChangedFunc(func(checked bool) {
				apply(i, strconv.FormatBool(checked))
			})
		case *tview.DropDown:
			item.SetSelectedFunc(func(_ string, idx int) {
				if idx >= 0 && idx < len(f.values) {
					apply(i, f.values[idx])
				}
			})
		}
		// Esc закрывает окно с любого поля: события ввода получает само
		// поле (InputField/Checkbox/DropDown), capture формы их не видит.
		if onEsc != nil {
			if c, ok := item.(interface {
				SetInputCapture(func(*tcell.EventKey) *tcell.EventKey) *tview.Box
			}); ok {
				c.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
					if ev.Key() == tcell.KeyEsc {
						onEsc()
						return nil
					}
					return ev
				})
			}
		}
	}
	if onEsc != nil {
		// Esc на кнопках формы: без cancel tview переводит фокус на первое
		// поле, а окно должно закрываться (N-6: кнопки появились).
		form.SetCancelFunc(onEsc)
	}
	return form
}

// newSettingsForm собирает форму окна настроек: все поля settingFields и две
// кнопки N-6 — пароль (Keychain) и проверка подключения.
func (a *App) newSettingsForm() *tview.Form {
	a.settingsFields = settingFields()
	form := buildSettingsForm(a.cfg, a.settingsFields,
		" Настройки (Ctrl+P или Esc — закрыть) ", a.applySetting, a.closeSettings)
	form.AddButton("Обновить пароль", a.updatePassword).
		AddButton("Проверить подключение", a.checkConnection)
	return form
}

// openSettings открывает страницу настроек, запомнив экран и фокус для
// возврата (Esc/повторный Ctrl+P).
func (a *App) openSettings() {
	if front, _ := a.pages.GetFrontPage(); front == pageSettings {
		return
	}
	a.settingsReturnPage, _ = a.pages.GetFrontPage()
	a.settingsReturnFocus = a.tapp.GetFocus()
	a.settingsForm = a.newSettingsForm()
	a.settingsPage = tview.NewFlex()
	a.settingsCol = 0
	a.settingsLayoutDone = false
	a.pages.AddPage(pageSettings, a.settingsPage, true, true)
	a.tapp.SetFocus(a.settingsForm)
	a.showHint()
}

// closeSettings закрывает страницу настроек и возвращает фокус и подсказку
// прежнего экрана.
func (a *App) closeSettings() {
	if front, _ := a.pages.GetFrontPage(); front != pageSettings {
		return
	}
	a.pages.RemovePage(pageReport) // отчёт мог остаться, если его не закрыли
	a.pages.RemovePage(pageSettings)
	if a.settingsReturnPage != "" {
		a.pages.SwitchToPage(a.settingsReturnPage)
	}
	if a.settingsReturnFocus != nil {
		a.tapp.SetFocus(a.settingsReturnFocus)
	}
	a.settingsPage = nil
	a.settingsForm = nil
	a.settingsFields = nil
	a.settingsReturnFocus = nil
	a.showHint()
}

// layoutSettings — колонка настроек: ≥ detailsWideMin — settingsWidth по
// центру, уже — вся ширина минус узкие поля (как колонка чтения).
// Вызывается из paintFocusFrames (before-draw), чтобы кадр рисовался сразу
// в новой раскладке; пересборка — только при смене режима/ширины.
func (a *App) layoutSettings(w int) {
	if a.settingsPage == nil {
		return
	}
	wide := w >= settingsWidth+2*detailsNarrowPad
	col := settingsWidth
	if !wide {
		col = w - 2*detailsNarrowPad
	}
	if col < 10 {
		col = 10
	}
	if a.settingsLayoutDone && a.settingsWide == wide && a.settingsCol == col {
		return
	}
	a.settingsWide, a.settingsCol, a.settingsLayoutDone = wide, col, true
	a.settingsPage.Clear()
	// WHY: спейсеры — не nil, а Box с фоном панели: Pages рисует все видимые
	// страницы, а Flex не заливает фон (dontClear), и почта просвечивала бы
	// слева/справа от колонки. Не делать: пустые спейсеры — виден прежний экран.
	bg := func() *tview.Box { return tview.NewBox().SetBackgroundColor(colorPanelBg) }
	if wide {
		a.settingsPage.AddItem(bg(), 0, 1, false).
			AddItem(a.settingsForm, settingsWidth, 0, true).
			AddItem(bg(), 0, 1, false)
		return
	}
	a.settingsPage.AddItem(bg(), detailsNarrowPad, 0, false).
		AddItem(a.settingsForm, 0, 1, true).
		AddItem(bg(), detailsNarrowPad, 0, false)
}

// applySetting применяет значение поля idx: Validate, запись в память,
// config.Save. Ошибка откатывает поле и конфиг в памяти, текст — в строку
// сообщений. Успех — «Сохранено».
func (a *App) applySetting(idx int, raw string) {
	if a.settingsRestoring || idx < 0 || idx >= len(a.settingsFields) {
		return
	}
	f := &a.settingsFields[idx]
	old := f.get(a.cfg)
	err := f.set(a.cfg, raw)
	if err == nil {
		err = a.cfg.Validate()
	}
	if err == nil {
		err = a.saveCfg(a.cfgPath, a.cfg)
	}
	if err != nil {
		// Откат значения, принятого до ошибки: в памяти снова прежний конфиг.
		_ = f.set(a.cfg, old)
		a.restoreSetting(idx, old)
		a.showSettingsError(err)
		return
	}
	// Списки и пробелы нормализуются: поле показывает то, что записано.
	a.restoreSetting(idx, f.get(a.cfg))
	if f.restart {
		// N-3: поля подключения и лога читаются только при старте.
		a.flashStatus("Сохранено — применится после перезапуска")
		return
	}
	a.applyLiveSetting(f)
	a.flashStatus("Сохранено")
}

// applyLiveSetting применяет сохранённое поле к работающему клиенту (N-3).
// Логин и метки [ВНЕШН] читаются при отрисовке — их обновляет перерисовка от
// flashStatus; тему перекрашивает отдельный restyle (N-4).
func (a *App) applyLiveSetting(f *settingField) {
	switch {
	case f.title == "тема":
		// N-4: перекраска работающего интерфейса — restyle (app.go).
		a.restyle()
	case f.title == "писем на странице":
		a.mail.setPageSize(a.cfg.PageSize)
	case f.title == "скрытые папки":
		a.mail.applyHiddenFolders(a.cfg.UI.HiddenFolders)
	case f.title == "домены организации", f.section == "Уведомления":
		// Домены входят в правила уведомлений: опрос перезапускается целиком
		// с новой конфигурацией, клиент EWS при этом не пересобирается.
		a.restartWatcher()
	}
}

// restoreSetting возвращает виджету поле значение из конфига (после отката или
// нормализации). Гасит курсор только у текстовых полей — так tview и делает.
func (a *App) restoreSetting(idx int, val string) {
	if a.settingsForm == nil || idx >= a.settingsForm.GetFormItemCount() {
		return
	}
	// WHY: SetCurrentOption/SetChecked сами зовут selected/changed — без
	// флага применение ушло бы в рекурсию (сохранение файла на каждом витке).
	a.settingsRestoring = true
	defer func() { a.settingsRestoring = false }()
	switch item := a.settingsForm.GetFormItem(idx).(type) {
	case *tview.InputField:
		item.SetText(val)
	case *tview.Checkbox:
		item.SetChecked(val == "true")
	case *tview.DropDown:
		for i, v := range a.settingsFields[idx].values {
			if v == val {
				item.SetCurrentOption(i)
				return
			}
		}
	}
}

// settingsConnectionConfig — копия конфига с текстами полей «Подключение»:
// проверка и пароль идут по введённым значениям, даже если Enter/Tab ещё не
// применили правку (остальные поля применяются сразу).
func (a *App) settingsConnectionConfig() (*config.Config, error) {
	cfg := *a.cfg
	if a.settingsForm == nil {
		return &cfg, nil
	}
	for i := range a.settingsFields {
		f := &a.settingsFields[i]
		if f.section != setupSection {
			continue
		}
		item, ok := a.settingsForm.GetFormItem(i).(*tview.InputField)
		if !ok {
			continue
		}
		if err := f.set(&cfg, item.GetText()); err != nil {
			return nil, err
		}
	}
	return &cfg, nil
}

// updatePassword («Обновить пароль», N-6): macOS спрашивает пароль скрыто на
// унаследованном терминале внутри Suspend; приложение видит только логин
// (SECURITY.md §2). WHY: Suspend обязателен — tview держит терминал в
// raw-режиме, и запрос пароля в нём не сработает. Not to do: поле пароля в
// форме или аргумент команды — пароль через приложение не проходит.
func (a *App) updatePassword() {
	if a.hooks.StorePassword == nil {
		a.showSettingsError(fmt.Errorf("обновление пароля недоступно"))
		return
	}
	cfg, err := a.settingsConnectionConfig()
	if err != nil {
		a.showSettingsError(err)
		return
	}
	if cfg.Username == "" {
		a.showSettingsError(fmt.Errorf("логин не заполнен"))
		return
	}
	var storeErr error
	a.suspend(func() { storeErr = a.hooks.StorePassword(cfg.Username) })
	if storeErr != nil {
		a.showSettingsError(storeErr)
		return
	}
	a.flashStatus("Пароль обновлён — применится после перезапуска")
}

// checkConnection («Проверить подключение», N-6): отчёт doctor по значениям
// формы. Suspend, как в первичной настройке: doctor читает Keychain и при
// отсутствии записи спрашивает пароль в терминале. Отчёт показывается уже
// после Resume отдельной страницей — на время проверки экран сворачивается.
func (a *App) checkConnection() {
	if a.hooks.Check == nil {
		a.showSettingsError(fmt.Errorf("проверка подключения недоступна"))
		return
	}
	cfg, err := a.settingsConnectionConfig()
	if err != nil {
		a.showSettingsError(err)
		return
	}
	if err := cfg.Validate(); err != nil {
		a.showSettingsError(err)
		return
	}
	var report string
	var ok bool
	a.suspend(func() { report, ok = a.hooks.Check(cfg) })
	a.showDoctorReport(report, ok)
}

// showDoctorReport открывает отчёт «Проверить подключение» (N-6) страницей
// поверх настроек, как showLinks: Esc и Ctrl+P возвращают к форме. Цвета —
// при создании: окна на лету не перекрашиваются при смене темы (инвариант).
// Отчёт — наш текст с серверными ошибками: Sanitize; style-теги TextView не
// разбирает (SetDynamicColors выключен), поэтому Escape не нужен.
func (a *App) showDoctorReport(report string, ok bool) {
	a.pages.RemovePage(pageReport)
	title := " Проверка подключения — есть ошибки (Esc — назад) "
	if ok {
		title = " Проверка подключения — успешно (Esc — назад) "
	}
	view := tview.NewTextView().
		SetScrollable(true).
		SetWrap(true)
	view.SetBackgroundColor(colorPanelBg)
	view.SetTextColor(colorTextPrimary)
	view.SetBorder(true).
		SetTitle(title).
		SetBorderColor(colorFocusBorder)
	view.SetText(security.Sanitize(report))
	view.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEsc {
			a.closeDoctorReport()
			return nil
		}
		return event
	})
	a.pages.AddPage(pageReport, view, true, true)
	a.tapp.SetFocus(view)
	a.showHint()
}

// closeDoctorReport возвращает с отчёта к форме настроек.
func (a *App) closeDoctorReport() {
	if front, _ := a.pages.GetFrontPage(); front != pageReport {
		return
	}
	a.pages.RemovePage(pageReport)
	if a.settingsForm != nil {
		a.tapp.SetFocus(a.settingsForm)
	}
	a.showHint()
}

// showSettingsError — ошибка применения в строке сообщений красным, без пробы
// связи (это не сеть) и без отметки связи в сайдбаре. Текст с сервера/диска —
// через Sanitize; усечение по рунам, как у showError.
func (a *App) showSettingsError(err error) {
	msg := security.Sanitize(err.Error())
	if runes := []rune(msg); len(runes) > 200 {
		msg = string(runes[:200]) + "…"
	}
	a.statusGen++
	a.errorShown = true
	gen := a.statusGen
	a.status.SetTextColor(colorError)
	a.status.SetText("Ошибка: " + msg)
	time.AfterFunc(errStatusTTL, func() {
		a.tapp.QueueUpdateDraw(func() { a.clearError(gen) })
	})
}

// flashStatus — сообщение в строке сообщений на 8 секунд (Ctrl+P — настройки
// один раз за сессию; «Сохранено»). Таймер живёт по поколению statusGen, как
// у ошибки: новый статус его гасит, чужое сообщение он не затирает.
const flashStatusTTL = 8 * time.Second

func (a *App) flashStatus(text string) {
	a.statusGen++
	gen := a.statusGen
	a.errorShown = false
	a.status.SetTextColor(tview.Styles.PrimaryTextColor)
	a.status.SetText(text)
	time.AfterFunc(flashStatusTTL, func() {
		a.tapp.QueueUpdateDraw(func() {
			if a.statusGen != gen {
				return
			}
			if label, ok := a.loadLabel(); ok {
				a.setStatus(label)
				return
			}
			a.setStatus("")
		})
	})
}
