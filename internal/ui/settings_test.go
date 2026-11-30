package ui

// N-2: окно настроек по Ctrl+P — применение, откат при ошибке, закрытие,
// одноразовая подсказка в строке сообщений.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/config"
	"mailcat/internal/ews"
	"mailcat/internal/mail"
)

// newSettingsTestApp — App с валидным конфигом и временным файлом, куда пишет
// окно настроек (config.Save проверяет весь конфиг).
func newSettingsTestApp(t *testing.T, opts ...Option) (*App, string) {
	t.Helper()
	cfg := config.Defaults()
	cfg.Server = "https://mail.example"
	cfg.Username = "user@example"
	cfg.Notify.Enabled = false // фоновый опрос в тестах не поднимается
	path := filepath.Join(t.TempDir(), "config.toml")
	all := append([]Option{WithConfigPath(path)}, opts...)
	return New(cfg, nil, nil, all...), path
}

// settingsIndex — индекс поля каталога.
func settingsIndex(t *testing.T, a *App, section, title string) int {
	t.Helper()
	for i, f := range a.settingsFields {
		if f.section == section && f.title == title {
			return i
		}
	}
	t.Fatalf("поле %q · %q не найдено", section, title)
	return -1
}

func ctrlP() *tcell.EventKey { return tcell.NewEventKey(tcell.KeyCtrlP, 0, tcell.ModCtrl) }

// TestSettingsButtons: в форме настроек после полей — две кнопки N-6.
func TestSettingsButtons(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.openSettings()
	if got := a.settingsForm.GetButtonCount(); got != 2 {
		t.Fatalf("кнопок %d, хочу 2", got)
	}
	if got := a.settingsForm.GetButton(0).GetLabel(); got != "Обновить пароль" {
		t.Errorf("кнопка 0 = %q", got)
	}
	if got := a.settingsForm.GetButton(1).GetLabel(); got != "Проверить подключение" {
		t.Errorf("кнопка 1 = %q", got)
	}
}

// TestSettingsUpdatePassword: «Обновить пароль» сворачивает TUI и зовёт хук с
// логином из поля (даже неприменённым), приложение пароль не хранит; успех —
// «применится после перезапуска», ошибка — в строке сообщений.
func TestSettingsUpdatePassword(t *testing.T) {
	var got string
	a, _ := newSettingsTestApp(t, WithSetupHooks(SetupHooks{
		StorePassword: func(username string) error {
			got = username
			return nil
		},
	}))
	a.openSettings()
	login := a.settingsForm.GetFormItem(settingsIndex(t, a, "Подключение", "логин")).(*tview.InputField)
	login.SetText(" new@example ")
	suspended := false
	a.suspend = func(f func()) { suspended = true; f() }

	a.updatePassword()
	if !suspended {
		t.Error("пароль запрошен без Suspend — терминал занят tview")
	}
	if got != "new@example" {
		t.Errorf("логин для Keychain = %q, хочу new@example", got)
	}
	if want := "Пароль обновлён — применится после перезапуска"; a.status.GetText(false) != want {
		t.Errorf("статус = %q, хочу %q", a.status.GetText(false), want)
	}

	a.hooks.StorePassword = func(string) error { return errors.New("отказ Keychain") }
	a.updatePassword()
	if got := a.status.GetText(false); !strings.Contains(got, "отказ Keychain") {
		t.Errorf("ошибка не показана: %q", got)
	}
}

// TestSettingsDoctorReport: «Проверить подключение» гоняет doctor по значениям
// формы и открывает отчёт страницей поверх настроек; Esc возвращает к форме.
func TestSettingsDoctorReport(t *testing.T) {
	var checked *config.Config
	a, _ := newSettingsTestApp(t, WithSetupHooks(SetupHooks{
		Check: func(c *config.Config) (string, bool) {
			checked = c
			return "mailcat doctor\n[1/4] OK", true
		},
	}))
	a.openSettings()
	server := a.settingsForm.GetFormItem(settingsIndex(t, a, "Подключение", "сервер")).(*tview.InputField)
	server.SetText("https://other.example")
	a.suspend = func(f func()) { f() }

	a.checkConnection()
	if front, _ := a.pages.GetFrontPage(); front != pageReport {
		t.Fatalf("отчёт не открыт: %q", front)
	}
	if checked == nil || checked.Server != "https://other.example" {
		t.Errorf("doctor не получил значение из формы: %+v", checked)
	}
	if got := a.hint.GetText(false); got != formatHint(hintReport) {
		t.Errorf("подсказка отчёта = %q", got)
	}
	a.closeDoctorReport()
	if front, _ := a.pages.GetFrontPage(); front != pageSettings {
		t.Errorf("Esc не вернул к настройкам: %q", front)
	}
	if !a.settingsForm.HasFocus() {
		t.Error("фокус не вернулся в форму настроек")
	}
}

// TestSettingsOpenClose: Ctrl+P открывает форму, повторный — закрывает и
// возвращает фокус и подсказку почты; 1/2/q на странице настроек не действуют.
func TestSettingsOpenClose(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	messagesBefore := a.tapp.GetFocus()

	a.globalKeys(ctrlP())
	if front, _ := a.pages.GetFrontPage(); front != pageSettings {
		t.Fatalf("Ctrl+P не открыл настройки: %q", front)
	}
	if a.settingsForm == nil || !a.settingsForm.HasFocus() {
		t.Fatal("фокус не в форме настроек")
	}
	if got := a.hint.GetText(false); got != formatHint(hintSettings) {
		t.Errorf("подсказка настроек = %q", got)
	}

	for _, r := range []rune{'1', '2', 'q'} {
		if ev := a.globalKeys(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)); ev == nil {
			t.Errorf("%q поглощена окном настроек — не ввести в поле", r)
		}
		if front, _ := a.pages.GetFrontPage(); front != pageSettings {
			t.Fatalf("%q сменила страницу настроек на %q", r, front)
		}
	}

	a.globalKeys(ctrlP())
	if front, _ := a.pages.GetFrontPage(); front != pageMail {
		t.Fatalf("Ctrl+P не вернул на почту: %q", front)
	}
	if a.tapp.GetFocus() != messagesBefore {
		t.Error("фокус не вернулся на прежний виджет")
	}
	if a.settingsForm != nil {
		t.Error("форма настроек не освобождена")
	}
	if got := a.hint.GetText(false); got != formatHint(hintMail) {
		t.Errorf("подсказка почты после закрытия = %q", got)
	}
}

// TestSettingsApplySaves: тема записывается в память и в config.toml; список
// через запятую нормализуется; строка сообщений — «Сохранено».
func TestSettingsApplySaves(t *testing.T) {
	a, path := newSettingsTestApp(t)
	a.openSettings()

	theme := settingsIndex(t, a, "Внешний вид", "тема")
	a.applySetting(theme, "dark")
	if a.cfg.UI.Theme != "dark" {
		t.Errorf("тема в памяти = %q, хочу dark", a.cfg.UI.Theme)
	}
	saved, err := config.Load(path)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if saved.UI.Theme != "dark" {
		t.Errorf("тема на диске = %q, хочу dark", saved.UI.Theme)
	}
	if got := a.status.GetText(false); got != "Сохранено" {
		t.Errorf("статус = %q, хочу «Сохранено»", got)
	}

	senders := settingsIndex(t, a, "Уведомления", "отправители")
	a.applySetting(senders, " boss@corp.ru,  @hr.corp.ru ,")
	if got := a.cfg.Notify.Senders; len(got) != 2 || got[0] != "boss@corp.ru" || got[1] != "@hr.corp.ru" {
		t.Errorf("отправители = %#v", got)
	}
}

// TestSettingsRollbackInvalid: значение вне диапазона откатывает поле и
// конфиг, ошибка — в строке сообщений.
func TestSettingsRollbackInvalid(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.openSettings()

	pageSize := settingsIndex(t, a, "Почта", "писем на странице")
	a.applySetting(pageSize, "101") // pageSizeCap = 100
	if a.cfg.PageSize != 50 {
		t.Errorf("page_size после отказа = %d, хочу 50", a.cfg.PageSize)
	}
	if field, ok := a.settingsForm.GetFormItem(pageSize).(*tview.InputField); ok {
		if got := field.GetText(); got != "50" {
			t.Errorf("поле не откатилось: %q", got)
		}
	}
	if got := a.status.GetText(false); !strings.HasPrefix(got, "Ошибка: ") {
		t.Errorf("статус = %q, хочу ошибку", got)
	}

	interval := settingsIndex(t, a, "Уведомления", "период, сек")
	a.applySetting(interval, "10") // Validate: минимум 30 при enabled=true
	if a.cfg.Notify.IntervalSec != 60 {
		t.Errorf("interval_sec после отказа = %d, хочу 60", a.cfg.Notify.IntervalSec)
	}
}

// TestSettingsSaveErrorRollback: сбой записи возвращает прежнее значение в
// память, поле и строку сообщений.
func TestSettingsSaveErrorRollback(t *testing.T) {
	a, path := newSettingsTestApp(t, withSaveConfig(func(string, *config.Config) error {
		return errors.New("диск недоступен")
	}))
	a.openSettings()

	theme := settingsIndex(t, a, "Внешний вид", "тема")
	a.applySetting(theme, "dark")
	if a.cfg.UI.Theme != "light" {
		t.Errorf("тема после сбоя записи = %q, хочу light", a.cfg.UI.Theme)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("файл записан, хотя saveCfg вернул ошибку")
	}
	if got := a.status.GetText(false); !strings.Contains(got, "диск недоступен") {
		t.Errorf("статус = %q без причины отказа", got)
	}
}

// TestSettingsRestartFields: отметка «перезапуск» стоит ровно у подключения
// и лога; каталог полей — 17 (восемь уведомлений).
func TestSettingsRestartFields(t *testing.T) {
	fields := settingFields()
	if len(fields) != 17 {
		t.Errorf("полей в каталоге = %d, хочу 17", len(fields))
	}
	restart := map[string]bool{"сервер": true, "логин": true, "сертификат": true, "файл": true}
	for _, f := range fields {
		if f.restart != restart[f.title] {
			t.Errorf("отметка перезапуска у %q = %v", f.title, f.restart)
		}
	}
}

// TestSettingsFlashOnce: когда закончились стартовые загрузки, строка
// сообщений один раз показывает «Ctrl+P — настройки»; ошибку не трогает.
func TestSettingsFlashOnce(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.loads = map[int]string{1: "Загрузка…"}
	a.setStatus("Загрузка…")
	a.endLoad(1)
	if got := a.status.GetText(false); got != "Ctrl+P — настройки" {
		t.Errorf("статус после старта = %q", got)
	}

	a.loads[2] = "Загрузка…"
	a.setStatus("Загрузка…")
	a.endLoad(2)
	if got := a.status.GetText(false); got != "" {
		t.Errorf("подсказка показана повторно: %q", got)
	}
}

// TestSettingsFlashSkipsError: ошибка в строке — сообщение не показывается и
// не затирает её.
func TestSettingsFlashSkipsError(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.showError(errors.New("нет связи"))
	a.loads = map[int]string{1: "Загрузка…"}
	a.endLoad(1)
	if got := a.status.GetText(false); !strings.HasPrefix(got, "Ошибка: ") {
		t.Errorf("статус = %q, хочу ошибку", got)
	}
}

// TestSettingsPageSizeLive: размер страницы действует на следующий запрос
// сразу; значение сверх pageSizeCap список молча заменяет на 50 (N-3).
func TestSettingsPageSizeLive(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.openSettings()

	pageSize := settingsIndex(t, a, "Почта", "писем на странице")
	a.applySetting(pageSize, "25")
	if a.mail.pageSize != 25 {
		t.Errorf("pageSize = %d, хочу 25", a.mail.pageSize)
	}
	a.mail.setPageSize(pageSizeCap + 1)
	if a.mail.pageSize != 50 {
		t.Errorf("pageSize сверх потолка = %d, хочу 50", a.mail.pageSize)
	}
}

// TestSettingsHiddenFoldersLive: скрытая папка исчезает из панели без нового
// запроса; открытая папка и курсор остаются на месте (N-3).
func TestSettingsHiddenFoldersLive(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.mail.foldersAll = []mail.Folder{
		{ID: "in", DisplayName: "Входящие"},
		{ID: "arch", DisplayName: "Архив"},
		{ID: "spam", DisplayName: "Спам"},
	}
	a.mail.applyHiddenFolders(nil)
	a.mail.folder, a.mail.folderName = ews.FolderID{ID: "arch"}, "Архив"
	for row, f := range a.mail.rowByItem {
		if f.ID == "arch" {
			a.mail.folders.SetCurrentItem(row)
		}
	}
	a.openSettings()

	hidden := settingsIndex(t, a, "Почта", "скрытые папки")
	a.applySetting(hidden, "Спам")
	for _, f := range a.mail.rowByItem {
		if f.ID == "spam" {
			t.Error("скрытая папка осталась в панели")
		}
	}
	if a.mail.folder.ID != "arch" {
		t.Errorf("открытая папка = %q, хочу arch", a.mail.folder.ID)
	}
	if f, ok := a.mail.rowByItem[a.mail.folders.GetCurrentItem()]; !ok || f.ID != "arch" {
		t.Errorf("курсор не на открытой папке: %#v", f)
	}
}

// TestSettingsWatcherRestart: любое поле уведомлений перезапускает опрос
// целиком — старый контекст погашен, новый жив (N-3).
func TestSettingsWatcherRestart(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.cfg.Notify.Enabled = true
	var starts []context.Context
	a.watchStart = func(ctx context.Context) { starts = append(starts, ctx) }
	a.startWatcher()
	if len(starts) != 1 {
		t.Fatalf("опрос не запущен: %d", len(starts))
	}
	a.openSettings()

	interval := settingsIndex(t, a, "Уведомления", "период, сек")
	a.applySetting(interval, "120")
	if len(starts) != 2 {
		t.Fatalf("опрос не перезапущен: %d", len(starts))
	}
	select {
	case <-starts[0].Done():
	default:
		t.Error("старый опрос не остановлен")
	}
	select {
	case <-starts[1].Done():
		t.Error("новый опрос уже погашен")
	default:
	}
	a.stopWatcher()
}

// TestSettingsRestartFieldMessage: поле с отметкой «перезапуск» сохраняется,
// но в работающем клиенте не применяется — это видно по строке сообщений.
func TestSettingsRestartFieldMessage(t *testing.T) {
	a, _ := newSettingsTestApp(t)
	a.openSettings()

	server := settingsIndex(t, a, "Подключение", "сервер")
	a.applySetting(server, "https://other.example")
	if a.cfg.Server != "https://other.example" {
		t.Errorf("сервер = %q, хочу сохранённый", a.cfg.Server)
	}
	if got := a.status.GetText(false); got != "Сохранено — применится после перезапуска" {
		t.Errorf("статус = %q", got)
	}
}
