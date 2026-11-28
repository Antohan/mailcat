package ui

// W-3: m — отметка письма прочитанным (UpdateItem, EWS-REFERENCE.md §12).
// Запрос — только по нажатию; результат применяется к строке по ItemID.

import (
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"mailcat/internal/config"
	"mailcat/internal/ews"
	"mailcat/internal/mail"
)

// TestMarkReadAlreadyRead: уже прочитанное — сообщение без запроса к серверу
// (client у newTestApp nil: любой вызов упал бы).
func TestMarkReadAlreadyRead(t *testing.T) {
	a := newTestApp(t)
	a.mail.markRead(mail.MessageSummary{ItemID: "AAMk-x", IsRead: true})
	if got := a.status.GetText(false); got != "Уже прочитано" {
		t.Fatalf("статус = %q, хочу «Уже прочитано»", got)
	}
}

// TestApplyReadByItemID: результат применяется по ItemID (список мог
// пересобраться), ChangeKey — из ответа; счётчик папки и заголовок
// уменьшаются на 1.
func TestApplyReadByItemID(t *testing.T) {
	a := newTestApp(t)
	s := a.mail
	s.folderName = "Входящие"
	s.mainFolders = []mail.Folder{{DisplayName: "Входящие", UnreadCount: 3}}
	s.items = []mail.MessageSummary{
		{ItemID: "a", ChangeKey: "old-a", Subject: "Первое", Received: time.Now()},
		{ItemID: "b", ChangeKey: "old-b", Subject: "Второе", Received: time.Now()},
	}
	s.appendRows(s.items)
	s.updateListTitle()
	s.readingItem = s.items[1]

	s.applyRead("b", "new-b")

	if s.items[1].ChangeKey != "new-b" || !s.items[1].IsRead {
		t.Errorf("письмо b = %+v, хочу прочитанным с new-b", s.items[1])
	}
	if s.items[0].IsRead || s.items[0].ChangeKey != "old-a" {
		t.Errorf("письмо a изменилось: %+v", s.items[0])
	}
	if s.readingItem.ChangeKey != "new-b" {
		t.Errorf("ChangeKey открытого письма = %q, хочу new-b", s.readingItem.ChangeKey)
	}
	if got := s.mainFolders[0].UnreadCount; got != 2 {
		t.Errorf("непрочитанных папки = %d, хочу 2", got)
	}
	if !strings.Contains(s.messagesHeader.title, "2 непрочитанных") {
		t.Errorf("заголовок списка = %q без нового счётчика", s.messagesHeader.title)
	}
	c := s.messages.GetCell(s.itemRows[1], 0)
	fg, _, attr := c.Style.Decompose()
	if fg != colorTextPrimary || attr != tcell.AttrNone {
		t.Errorf("строка не стала прочитанной: fg=%v attrs=%v", fg, attr)
	}
}

// TestKeyMOnListMarksRead: m на списке уходит в UpdateItem и по успеху даёт
// «Отмечено прочитанным».
func TestKeyMOnListMarksRead(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(mockFixture(t, string(b)))
	}))
	defer srv.Close()
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(caPath, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := ews.NewClient(srv.URL, ews.Credentials{Username: "u", Password: "p"}, caPath,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Server = srv.URL
	a := New(cfg, client, slog.New(slog.NewTextHandler(io.Discard, nil)))

	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	a.tapp.SetScreen(sim)
	sim.SetSize(132, 28)
	done := make(chan struct{})
	go func() { defer close(done); _ = a.tapp.Run() }()
	defer func() { a.tapp.Stop(); <-done }()

	a.mail.loadFolders() // старт с «Входящих»

	// Ждём штатную загрузку: папки → первая страница списка. Иначе
	// «Загрузка писем…» затрёт сообщение об успехе, как и в живом приложении.
	ready := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = a.tapp.QueueUpdateDraw(func() {
			ready = !a.mail.loading && len(a.mail.items) == 3 && len(a.mail.itemRows) == 3
		})
		if ready {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		var diag string
		_ = a.tapp.QueueUpdateDraw(func() {
			diag = fmt.Sprintf("loading=%v rebuild=%v items=%d rows=%d folders=%d status=%q",
				a.mail.loading, a.mail.rebuildPending, len(a.mail.items), len(a.mail.itemRows),
				len(a.mail.mainFolders), a.status.GetText(false))
		})
		t.Fatalf("стартовый список не загрузился: %s", diag)
	}

	var hook func(*tcell.EventKey) *tcell.EventKey
	_ = a.tapp.QueueUpdateDraw(func() {
		a.tapp.SetFocus(a.mail.messages)
		a.mail.messages.Select(a.mail.itemRows[0], 0)
		hook = a.mail.messages.GetInputCapture()
	})
	if hook == nil {
		t.Fatal("у списка нет обработчика клавиш")
	}
	_ = a.tapp.QueueUpdateDraw(func() {
		if got := hook(tcell.NewEventKey(tcell.KeyRune, 'm', 0)); got != nil {
			t.Errorf("m не перехвачена списком: %v", got)
		}
	})

	deadline = time.Now().Add(3 * time.Second)
	last := ""
	for time.Now().Before(deadline) {
		var status string
		_ = a.tapp.QueueUpdateDraw(func() { status = a.status.GetText(false) })
		if status != "" {
			last = status
		}
		if status == "Отмечено прочитанным" {
			var item mail.MessageSummary
			_ = a.tapp.QueueUpdateDraw(func() { item = a.mail.items[0] })
			if !item.IsRead || item.ChangeKey != "CQAAABYAAAAE" {
				t.Fatalf("письмо = %+v, хочу прочитанным с ключом из ответа", item)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("статус «Отмечено прочитанным» не появился; последний статус: %q", last)
}
