package ui

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/config"
)

// TestSetupFields: на первом запуске — только раздел «Подключение» и ровно
// три поля в порядке N-2 (сервер, логин, сертификат).
func TestSetupFields(t *testing.T) {
	fields := setupFields()
	want := []string{"сервер", "логин", "сертификат"}
	if len(fields) != len(want) {
		t.Fatalf("полей %d, хочу %d", len(fields), len(want))
	}
	for i, f := range fields {
		if f.section != setupSection || f.title != want[i] {
			t.Errorf("поле %d = %q/%q, хочу %q/%q", i, f.section, f.title, setupSection, want[i])
		}
	}
}

// TestReadSetupFields: текст полей переносится в конфиг, и валидные значения
// проходят Validate (по ним «Сохранить и начать» становится доступной).
func TestReadSetupFields(t *testing.T) {
	cfg := config.Defaults()
	fields := setupFields()
	form := buildSettingsForm(cfg, fields, " тест ", nil, nil)
	texts := []string{"https://mail.company.example", "COMPANY\\ivanov", "/tmp/ca.pem"}
	for i, text := range texts {
		form.GetFormItem(i).(*tview.InputField).SetText(text)
	}

	got := config.Defaults()
	if err := readSetupFields(form, got, fields); err != nil {
		t.Fatalf("readSetupFields: %v", err)
	}
	if got.Server != texts[0] || got.Username != texts[1] || got.CAPath != texts[2] {
		t.Errorf("значения не перенесены: %+v", got)
	}
	if err := got.Validate(); err != nil {
		t.Errorf("валидные поля не прошли Validate: %v", err)
	}
}

// TestSetupScreen: окно первичной настройки рисует раздел «Подключение»,
// текст ошибки и три кнопки; «Выход» доступен с клавиатуры.
func TestSetupScreen(t *testing.T) {
	const w, h = 80, 24
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatalf("инициализация симуляции: %v", err)
	}
	sim.SetSize(w, h)
	drawn := make(chan struct{})
	old := newSetupApplication
	newSetupApplication = func() *tview.Application {
		app := tview.NewApplication().SetScreen(sim)
		var once sync.Once
		app.SetAfterDrawFunc(func(tcell.Screen) { once.Do(func() { close(drawn) }) })
		return app
	}
	defer func() { newSetupApplication = old }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := RunSetup(config.Defaults(), "server должен быть https-адресом", SetupHooks{}); err != nil {
			t.Errorf("RunSetup: %v", err)
		}
	}()
	<-drawn

	var screen strings.Builder
	for y := 0; y < h; y++ {
		screen.WriteString(strings.TrimRight(string(simRow(sim, y)), " "))
		screen.WriteByte('\n')
	}
	text := screen.String()
	for _, want := range []string{"Первичная настройка", "сервер", "логин", "сертификат",
		"https", "Проверить подключение", "Сохранить и начать", "Выход"} {
		if !strings.Contains(text, want) {
			t.Errorf("на экране нет %q:\n%s", want, text)
		}
	}

	// Поля → «Проверить подключение» → «Выход» (disabled «Сохранить»
	// пропускается): четыре Tab и Enter завершают окно без записи.
	for i := 0; i < 4; i++ {
		sim.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	}
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunSetup не завершился по «Выходу»")
	}
}
