package ui

import (
	"errors"
	"os"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/security"
)

// errWriter падает посреди записи (limit байт), при закрытии или и не пишет
// вовсе: так проверяется, что недописанный файл не остаётся на диске.
type errWriter struct {
	*os.File
	limit    int
	writeErr error
	closeErr error
}

func (w *errWriter) Write(p []byte) (int, error) {
	if w.limit >= 0 && len(p) > w.limit {
		n, _ := w.File.Write(p[:w.limit])
		return n, w.writeErr
	}
	return w.File.Write(p)
}

func (w *errWriter) Close() error {
	err := w.File.Close()
	if w.closeErr != nil {
		return w.closeErr
	}
	return err
}

// Чужой файл не удаляется, если путь в вызове разошёлся с писателем: ошибка
// записи не должна сносить файл, в который писал не этот writer.
func TestWriteAttachmentKeepsForeignFile(t *testing.T) {
	dir := t.TempDir()
	f, _, err := security.CreateUnique(dir, "own.bin")
	if err != nil {
		t.Fatal(err)
	}
	_, foreign, err := security.CreateUnique(dir, "foreign.bin")
	if err != nil {
		t.Fatal(err)
	}
	w := &errWriter{File: f, limit: 0, writeErr: errors.New("сбой")}
	if err := writeAttachment(foreign, w, []byte("0123456789")); err == nil {
		t.Fatal("writeAttachment() = nil, ожидалась ошибка")
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("чужой файл %s удалён: %v", foreign, err)
	}
}

// TestConfirmModalStyle (UI-4): окно подтверждения — карточка на поверхности
// панелей; акцент — только у кнопки с фокусом, окно не залито акцентом.
// Фокус по умолчанию — первая кнопка («Отмена»), поэтому её заливка акцентная.
func TestConfirmModalStyle(t *testing.T) {
	a := newTestApp(t)
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	a.tapp.SetScreen(sim)
	sim.SetSize(110, 28)
	done := make(chan struct{})
	go func() { defer close(done); _ = a.tapp.Run() }()
	a.tapp.QueueUpdateDraw(func() {
		a.confirm("Точно?", []string{"Отмена", "Удалить"}, func(int) {})
	})

	find := func(label string) (x, y int) {
		for row := 0; row < 28; row++ {
			if x := runeIndex(simRow(sim, row), label); x >= 0 {
				return x, row
			}
		}
		t.Fatalf("кнопка %q не найдена на экране", label)
		return 0, 0
	}
	bgAt := func(x, y int) (bg, fg tcell.Color) {
		_, _, st, _ := sim.GetContent(x, y)
		fg, bg, _ = st.Decompose()
		return bg, fg
	}

	ox, oy := find("Отмена")
	if bg, fg := bgAt(ox, oy); bg != colorAccent || fg != colorOnAccent {
		t.Errorf("кнопка с фокусом: фон %v, текст %v; хочу %v/%v", bg, fg, colorAccent, colorOnAccent)
	}
	// Строка над кнопкой — пустая поверхность формы: не заливка окна акцентом.
	if bg, _ := bgAt(ox, oy-1); bg != colorPanelBg {
		t.Errorf("фон внутри окна %v, хочу colorPanelBg %v", bg, colorPanelBg)
	}
	ux, uy := find("Удалить")
	if bg, fg := bgAt(ux, uy); bg != colorButtonBg || fg != colorTextPrimary {
		t.Errorf("кнопка без фокуса: фон %v, текст %v; хочу %v/%v", bg, fg, colorButtonBg, colorTextPrimary)
	}

	a.tapp.Stop()
	<-done
}

// TestConfirmDangerousEnterCancels (T-1): «Отмена» — первая кнопка, поэтому
// Enter по привычке не открывает опасное вложение (Esc тоже отменяет).
func TestConfirmDangerousEnterCancels(t *testing.T) {
	a := newTestApp(t)
	a.pages.AddPage(pageAttachments, tview.NewBox(), true, true)
	opened := false
	a.confirmDangerous("report.pdf.exe", func() { opened = true })

	modal, ok := a.pages.GetPage(pageConfirm).(*tview.Modal)
	if !ok {
		t.Fatal("модал подтверждения не открыт")
	}
	// Фокус по умолчанию — первая кнопка, как в запущенном приложении.
	modal.SetFocus(0)
	var setFocus func(p tview.Primitive)
	setFocus = func(p tview.Primitive) { p.Focus(setFocus) }
	modal.Focus(setFocus)
	modal.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), setFocus)

	if opened {
		t.Error("Enter открыл опасное вложение")
	}
	if a.pages.HasPage(pageConfirm) {
		t.Error("модал не закрыт после Enter")
	}
}

func TestWriteAttachmentRemovesPartialFile(t *testing.T) {
	writeFail := errors.New("диск полон")
	closeFail := errors.New("сбой закрытия")
	for _, tc := range []struct {
		name      string
		limit     int
		writeErr  error
		closeErr  error
		wantErr   bool
		wantExist bool
	}{
		{name: "успех", limit: -1, wantExist: true},
		{name: "сбой записи", limit: 2, writeErr: writeFail, wantErr: true},
		{name: "сбой закрытия", limit: -1, closeErr: closeFail, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, path, err := security.CreateUnique(t.TempDir(), "att.bin")
			if err != nil {
				t.Fatal(err)
			}
			w := &errWriter{File: f, limit: tc.limit, writeErr: tc.writeErr, closeErr: tc.closeErr}
			err = writeAttachment(path, w, []byte("0123456789"))
			if (err != nil) != tc.wantErr {
				t.Fatalf("writeAttachment() = %v, want error %v", err, tc.wantErr)
			}
			_, statErr := os.Stat(path)
			if got := statErr == nil; got != tc.wantExist {
				t.Fatalf("файл существует = %v, want %v (stat: %v)", got, tc.wantExist, statErr)
			}
		})
	}
}
