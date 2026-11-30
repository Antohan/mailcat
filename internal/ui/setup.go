package ui

// Первичная настройка (PLAN-ITER6 N-5): mailcat run без config.toml открывает
// окно «Подключение» — те же поля, что в окне настроек, но с кнопками
// «Проверить подключение» / «Сохранить и начать» / «Выход». Диагностика и
// запись файла приходят хуками: internal/ui не импортирует cmd (N-5).

import (
	"bufio"
	"fmt"
	"os"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/config"
)

// SetupHooks — зависимости окон настройки и настроек: проверка подключения
// (отчёт doctor и признак успеха), запись пароля в Keychain (N-6) и запись
// конфига (только первичная настройка, N-5).
type SetupHooks struct {
	Check         func(*config.Config) (string, bool)
	Save          func(*config.Config) error
	StorePassword func(username string) error
}

// setupSection — единственный раздел формы на первом запуске: остальные
// значения берутся из config.Defaults (или из невалидного файла).
const setupSection = "Подключение"

// setupFields — поля раздела «Подключение» в порядке N-2.
func setupFields() []settingField {
	all := settingFields()
	fields := make([]settingField, 0, 3)
	for _, f := range all {
		if f.section == setupSection {
			fields = append(fields, f)
		}
	}
	return fields
}

// readSetupFields переносит текст полей формы в конфиг.
func readSetupFields(form *tview.Form, cfg *config.Config, fields []settingField) error {
	for i := range fields {
		item, ok := form.GetFormItem(i).(*tview.InputField)
		if !ok {
			continue
		}
		if err := fields[i].set(cfg, item.GetText()); err != nil {
			return err
		}
	}
	return nil
}

// newSetupApplication — своё tview.Application; переменная для тестов
// (симуляция экрана, как в screen-тестах).
var newSetupApplication = tview.NewApplication

// RunSetup показывает окно первичной настройки и возвращает сохранённый
// конфиг; nil — выбран «Выход», файл не тронут. problem — текст ошибки
// невалидного конфига (пусто при первом запуске).
func RunSetup(initial *config.Config, problem string, hooks SetupHooks) (*config.Config, error) {
	if initial == nil {
		initial = config.Defaults()
	}
	applyTheme(initial.UI.Theme) // палитра — до создания виджетов (theme.go)
	cfg := initial
	fields := setupFields()

	status := tview.NewTextView()
	status.SetWrap(true)
	status.SetBackgroundColor(colorPanelBg)
	showStatus := func(text string, isErr bool) {
		status.SetText(text)
		if isErr {
			status.SetTextColor(colorError)
		} else {
			status.SetTextColor(colorTextSecondary)
		}
	}
	if problem != "" {
		showStatus(problem, true)
	} else {
		showStatus("Заполните подключение к Exchange.", false)
	}

	app := newSetupApplication()
	var result *config.Config

	form := buildSettingsForm(cfg, fields, " Первичная настройка mailcat ", func(i int, raw string) {
		// Значение живёт в памяти; на диск его пишет только «Сохранить и начать».
		_ = fields[i].set(cfg, raw)
	}, nil)

	check := func() {
		if err := readSetupFields(form, cfg, fields); err != nil {
			showStatus(err.Error(), true)
			return
		}
		if err := cfg.Validate(); err != nil {
			showStatus(err.Error(), true)
			return
		}
		if hooks.Check == nil {
			showStatus("Проверка подключения недоступна.", true)
			return
		}
		var ok bool
		// WHY: отчёт doctor печатается в настоящий терминал, поэтому TUI на
		// это время сворачивается. Пауза до Enter нужна: после Resume экран
		// перерисовывается и отчёт исчез бы, не будучи прочитанным.
		// Not to do: печатать отчёт без Suspend или без паузы.
		app.Suspend(func() {
			var report string
			report, ok = hooks.Check(cfg)
			_, _ = fmt.Fprint(os.Stdout, report)
			_, _ = fmt.Fprintln(os.Stdout, "\nНажмите Enter, чтобы вернуться в настройки…")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		})
		if ok {
			showStatus("Подключение проверено — можно сохранять.", false)
			return
		}
		showStatus("Проверка не пройдена — смотрите отчёт выше.", true)
	}
	save := func() {
		if err := readSetupFields(form, cfg, fields); err != nil {
			showStatus(err.Error(), true)
			return
		}
		if err := cfg.Validate(); err != nil {
			showStatus(err.Error(), true)
			return
		}
		if hooks.Save == nil {
			showStatus("Сохранение конфигурации недоступно.", true)
			return
		}
		if err := hooks.Save(cfg); err != nil {
			showStatus(err.Error(), true)
			return
		}
		result = cfg
		app.Stop()
	}

	form.AddButton("Проверить подключение", check).
		AddButton("Сохранить и начать", save).
		AddButton("Выход", func() { app.Stop() })
	saveBtn := form.GetButton(1)
	saveBtn.SetDisabledStyle(tcell.StyleDefault.Foreground(colorTextSecondary).Background(colorButtonBg))

	// «Сохранить и начать» доступна только для валидных значений: проверяем
	// по копии конфига на каждое изменение поля, чтобы не портить введённое.
	valid := func() error {
		probe := *cfg
		if err := readSetupFields(form, &probe, fields); err != nil {
			return err
		}
		return probe.Validate()
	}
	updateSave := func() { saveBtn.SetDisabled(valid() != nil) }
	for i := range fields {
		if input, ok := form.GetFormItem(i).(*tview.InputField); ok {
			input.SetChangedFunc(func(string) { updateSave() })
		}
	}
	updateSave()

	column := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(status, 4, 0, false).
		AddItem(form, 9, 0, true).
		AddItem(nil, 0, 1, false)
	root := tview.NewFlex()
	lastW := -1
	app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		w, _ := screen.Size()
		if w == lastW {
			return false
		}
		lastW = w
		root.Clear()
		if w >= settingsWidth+2*detailsNarrowPad {
			root.AddItem(nil, 0, 1, false).
				AddItem(column, settingsWidth, 0, true).
				AddItem(nil, 0, 1, false)
			return false
		}
		root.AddItem(nil, detailsNarrowPad, 0, false).
			AddItem(column, 0, 1, true).
			AddItem(nil, detailsNarrowPad, 0, false)
		return false
	})
	app.SetRoot(root, true).SetFocus(form)
	if err := app.Run(); err != nil {
		return nil, err
	}
	return result, nil
}
