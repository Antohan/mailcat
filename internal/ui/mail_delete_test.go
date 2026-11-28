package ui

// W-4: d — удаление письма в «Удалённые» (DeleteItem, EWS-REFERENCE.md §13).
// Запрос — только после подтверждения; результат применяется по ItemID.

import (
	"strings"
	"testing"
	"time"

	"mailcat/internal/mail"
)

// TestApplyDeleteByItemID: строка исчезает, выделение — у следующего письма,
// total и offset уменьшаются на 1; счётчик непрочитанных — только за
// непрочитанное.
func TestApplyDeleteByItemID(t *testing.T) {
	a := newTestApp(t)
	s := a.mail
	s.folderName = "Входящие"
	s.mainFolders = []mail.Folder{{DisplayName: "Входящие", UnreadCount: 3}}
	s.items = []mail.MessageSummary{
		{ItemID: "a", Subject: "Первое", Received: time.Now(), IsRead: true},
		{ItemID: "b", Subject: "Второе", Received: time.Now()},
		{ItemID: "c", Subject: "Третье", Received: time.Now()},
	}
	s.appendRows(s.items)
	s.offset, s.totalInView, s.lastPage = 50, 120, true
	s.updateListTitle()

	s.applyDelete("b", true)

	if len(s.items) != 2 || s.items[0].ItemID != "a" || s.items[1].ItemID != "c" {
		t.Fatalf("items = %+v, хочу a,c", s.items)
	}
	if s.offset != 49 || s.totalInView != 119 {
		t.Errorf("offset=%d total=%d, хочу 49/119", s.offset, s.totalInView)
	}
	if got := s.mainFolders[0].UnreadCount; got != 2 {
		t.Errorf("непрочитанных папки = %d, хочу 2", got)
	}
	if !strings.Contains(s.messagesHeader.right, "всего 119") {
		t.Errorf("правый заголовок списка = %q без нового total", s.messagesHeader.right)
	}
	row, _ := s.messages.GetSelection()
	if idx := s.itemIndex(row); idx != 1 {
		t.Errorf("выделение на индексе %d, хочу соседа 1 (c)", idx)
	}

	// Последняя строка: сосед — предыдущая; прочитанное не трогает счётчик.
	s.applyDelete("c", false)
	if len(s.items) != 1 || s.items[0].ItemID != "a" {
		t.Fatalf("items = %+v, хочу a", s.items)
	}
	row, _ = s.messages.GetSelection()
	if idx := s.itemIndex(row); idx != 0 {
		t.Errorf("выделение на индексе %d, хочу 0 (a)", idx)
	}
	if got := s.mainFolders[0].UnreadCount; got != 2 {
		t.Errorf("счётчик изменился при удалении прочитанного: %d", got)
	}
}

// TestApplyDeleteReading: открытое в панели чтения удалённое письмо заменяется
// черновиком соседней строки, чтение сброшено.
func TestApplyDeleteReading(t *testing.T) {
	a := newTestApp(t)
	s := a.mail
	s.folderName = "Входящие"
	s.items = []mail.MessageSummary{
		{ItemID: "a", Subject: "Первое", Received: time.Now()},
		{ItemID: "b", Subject: "Второе", Received: time.Now()},
	}
	s.appendRows(s.items)
	s.lastPage = true // одна страница: выбор строки не догружает следующую
	s.reading = true
	s.readingItem = s.items[0]
	s.showReading(mail.Message{MessageSummary: s.items[0], BodyText: "тело"})

	s.applyDelete("a", true)

	if s.reading {
		t.Error("после удаления открытого письма панель осталась в режиме чтения")
	}
	if s.readingItem.ItemID != "" {
		t.Errorf("readingItem = %+v, хочу пусто", s.readingItem)
	}
	if text := s.preview.GetText(false); !strings.Contains(text, "Второе") {
		t.Errorf("панель не вернулась к черновику соседней строки: %q", text)
	}
}

// TestDeleteConfirmTextEscaped: отправитель и тема из EWS экранируются до
// tview.Escape; ESC-инъекции не проходят.
func TestDeleteConfirmTextEscaped(t *testing.T) {
	text := deleteConfirmText(
		mail.Address{Name: "[red]Злой", Email: "x@example.com"},
		"Тема\x1b]8;;http://evil\x1b\\",
	)
	if !strings.Contains(text, "[red[]") {
		t.Errorf("отправитель не экранирован: %q", text)
	}
	if !strings.Contains(text, "x@example.com") {
		t.Errorf("в подтверждении нет адреса отправителя (§4.1): %q", text)
	}
	if !strings.Contains(text, "Тема") || strings.ContainsRune(text, '\x1b') {
		t.Errorf("тема не очищена: %q", text)
	}
}
