package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/config"
	"mailcat/internal/mail"
)

// TestRestylePreservesState (N-4): смена темы перекрашивает виджеты и текст
// панели чтения, не двигая выделение и прокрутку.
func TestRestylePreservesState(t *testing.T) {
	cfg := config.Defaults()
	cfg.UI.Theme = "light"
	a := New(cfg, nil, nil)
	a.mail.folderName = "Входящие"
	a.mail.mainFolders = []mail.Folder{{DisplayName: "Входящие", UnreadCount: 1}}
	a.mail.renderFolders()
	a.mail.lastPage = true
	a.mail.rebuildRows([]mail.MessageSummary{
		{ItemID: "1", Subject: "Первое"},
		{ItemID: "2", Subject: "Второе"},
	})
	a.mail.messages.Select(1, 0)
	long := mail.Message{MessageSummary: mail.MessageSummary{ItemID: "2", Subject: "Второе"}}
	long.BodyText = strings.Repeat("строка тела\n", 80)
	a.mail.showReading(long)
	a.mail.preview.ScrollTo(4, 0)

	a.cfg.UI.Theme = "dark"
	a.restyle()

	if got := tview.Styles.PrimitiveBackgroundColor; got != tcell.NewRGBColor(24, 24, 27) {
		t.Fatalf("глобальный фон не переключился на тёмный: %v", got)
	}
	if got := a.mail.folders.GetBackgroundColor(); got != colorPanelBg {
		t.Errorf("фон папок остался прежней темы: %v", got)
	}
	if row, _ := a.mail.messages.GetSelection(); row != 1 {
		t.Errorf("выделение сдвинулось: %d", row)
	}
	if off, _ := a.mail.preview.GetScrollOffset(); off != 4 {
		t.Errorf("прокрутка панели чтения сбилась: %d", off)
	}
	if text := a.mail.preview.GetText(true); !strings.Contains(text, "строка тела") {
		t.Errorf("панель чтения потеряла текст: %q", text)
	}
	if text := a.mail.preview.GetText(false); !strings.Contains(text, hexTag(colorTextSecondary)) {
		t.Errorf("текст панели чтения остался с тегами прежней темы")
	}
}

// TestThemeSettingRestyles (N-4): выбор темы в настройках запускает restyle.
func TestThemeSettingRestyles(t *testing.T) {
	cfg := config.Defaults()
	cfg.UI.Theme = "light"
	cfg.Server = "https://mail.corp.example"
	cfg.Username = "user@corp.example"
	a := New(cfg, nil, nil, withSaveConfig(func(string, *config.Config) error { return nil }))
	a.settingsFields = settingFields()
	for i := range a.settingsFields {
		if a.settingsFields[i].title == "тема" {
			a.applySetting(i, "dark")
			if got := tview.Styles.PrimitiveBackgroundColor; got != tcell.NewRGBColor(24, 24, 27) {
				t.Fatalf("тема из настроек не применилась: фон %v", got)
			}
			return
		}
	}
	t.Fatal("поля «тема» нет в каталоге настроек")
}
