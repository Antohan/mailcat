package ui

// Тесты фоновой пробы связи (UI-1): после ошибки одна проба возвращает
// «Подключено» и одно сообщение, гаснет по контексту и не запускается дважды.

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// runTestApp — App с запущенным циклом событий на экране-симуляторе.
func runTestApp(t *testing.T) (*App, func()) {
	t.Helper()
	a := newTestApp(t)
	a.probeBase = time.Millisecond
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	sim.SetSize(120, 30)
	a.tapp.SetScreen(sim)
	done := make(chan struct{})
	go func() { defer close(done); _ = a.tapp.Run() }()
	return a, func() { a.cancel(); a.tapp.Stop(); <-done }
}

// connState читает индикатор и строку сообщений в главном потоке TUI.
func connState(a *App) (string, string) {
	var label, status string
	a.tapp.QueueUpdateDraw(func() {
		label, status = a.mail.connLabel, a.status.GetText(false)
	})
	return label, status
}

func TestProbeRestoresConnection(t *testing.T) {
	a, stop := runTestApp(t)
	defer stop()
	a.probeConn = func(context.Context) error { return nil }

	a.tapp.QueueUpdateDraw(func() { a.showError(errors.New("нет сети")) })
	deadline := time.Now().Add(2 * time.Second)
	for {
		label, status := connState(a)
		if label == "Подключено" && strings.Contains(status, "Связь восстановлена") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("после пробы индикатор %q, статус %q", label, status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestProbeStopsOnCancel(t *testing.T) {
	a, stop := runTestApp(t)
	defer stop()
	var calls atomic.Int64
	started := make(chan struct{}, 1)
	a.probeConn = func(context.Context) error {
		calls.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		return errors.New("нет сети")
	}

	a.tapp.QueueUpdateDraw(func() { a.showError(errors.New("нет сети")) })
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("проба не запустилась")
	}
	a.cancel()
	time.Sleep(30 * time.Millisecond)
	n := calls.Load()
	time.Sleep(50 * time.Millisecond)
	if got := calls.Load(); got != n {
		t.Errorf("после отмены контекста проба продолжилась: %d → %d запросов", n, got)
	}
}

func TestProbeSingle(t *testing.T) {
	a, stop := runTestApp(t)
	defer stop()
	var calls atomic.Int64
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	a.probeConn = func(context.Context) error {
		calls.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return errors.New("нет сети")
	}

	a.tapp.QueueUpdateDraw(func() { a.showError(errors.New("первая")) })
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("проба не запустилась")
	}
	a.tapp.QueueUpdateDraw(func() { a.showError(errors.New("вторая")) })
	time.Sleep(20 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Errorf("вторая ошибка запустила вторую пробу: %d запросов", got)
	}
	close(release)
}

func TestProbeStopsOnUserSuccess(t *testing.T) {
	a, stop := runTestApp(t)
	defer stop()
	var calls atomic.Int64
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	a.probeConn = func(context.Context) error {
		calls.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return errors.New("нет сети")
	}

	a.tapp.QueueUpdateDraw(func() { a.showError(errors.New("нет сети")) })
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("проба не запустилась")
	}
	a.tapp.QueueUpdateDraw(func() { a.mail.setConn(true) }) // u — обновить
	close(release)
	time.Sleep(30 * time.Millisecond)
	if _, status := connState(a); strings.Contains(status, "Связь восстановлена") {
		t.Errorf("действие пользователя не отменило сообщение пробы: %q", status)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("после успеха пользователя проба продолжилась: %d запросов", got)
	}
}
