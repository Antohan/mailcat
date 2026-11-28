package ui

// UI-2: панель «Сегодня» под списком писем — порядок Tab, подсказки,
// сворачивание на терминале ниже 22 строк (V-54…V-56).

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/mail"
)

// testMeetings — одна будущая и одна прошедшая встреча сегодня.
func testMeetings() []mail.Event {
	now := time.Now()
	return []mail.Event{
		{ItemID: "m1", Subject: "Планёрка", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour)},
		{ItemID: "m2", Subject: "Обед с командой", Start: now.Add(-3 * time.Hour), End: now.Add(-2 * time.Hour)},
	}
}

// TestMeetingsTabOrder (UI-2): панели почты идут папки → письма → встречи →
// просмотр; свёрнутая панель встреч пропускается.
func TestMeetingsTabOrder(t *testing.T) {
	a := newTestApp(t)
	a.mail.meetingsData = testMeetings()
	a.mail.renderMeetings()
	a.tapp.SetFocus(a.mail.messages)

	for i, want := range []tview.Primitive{a.mail.meetings, a.mail.preview, a.mail.folders, a.mail.messages} {
		a.mail.cycleFocus()
		if got := a.tapp.GetFocus(); got != want {
			t.Fatalf("Tab #%d: фокус на %T, хочу %T", i+1, got, want)
		}
	}

	a.mail.layoutMeetings(meetingsFoldH - 1)
	a.tapp.SetFocus(a.mail.messages)
	a.mail.cycleFocus() // встречи свёрнуты — сразу просмотр
	if got := a.tapp.GetFocus(); got != a.mail.preview {
		t.Errorf("на свёрнутой панели Tab ушёл в %T, хочу просмотр", got)
	}
}

// TestMeetingsFoldedRendering (V-56): на 21 строке панель — одна строка
// «Сегодня · N встреч · Ближайшее: …»; на 37 строках — панель с заголовком.
func TestMeetingsFoldedRendering(t *testing.T) {
	a := newTestApp(t)
	a.mail.meetingsData = testMeetings()
	a.mail.renderMeetings()
	a.tapp.SetFocus(a.mail.messages)

	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	a.tapp.SetScreen(sim)
	sim.SetSize(132, 21)
	a.tapp.ForceDraw()
	if !a.mail.meetingsFolded {
		t.Fatal("на 21 строке панель встреч не свёрнута")
	}
	if !screenHas(sim, "Сегодня · 2 встречи · Ближайшее:") {
		t.Error("свёрнутая строка «Сегодня · N встреч · Ближайшее» не найдена")
	}

	sim.SetSize(132, 37)
	a.tapp.ForceDraw()
	if a.mail.meetingsFolded {
		t.Fatal("на 37 строках панель встреч осталась свёрнутой")
	}
	if !screenHas(sim, "Сегодня") || !screenHas(sim, "Планёрка") {
		t.Error("на 37 строках нет заголовка «Сегодня» или строки встречи")
	}
}

// TestMeetingsHint (UI-2, UI-3): набор панели встреч — ↑↓/Enter/Esc/g/1/2/q
// и укладывается в 100 колонок без обрезанного края.
func TestMeetingsHint(t *testing.T) {
	a := newTestApp(t)
	a.tapp.SetFocus(a.mail.meetings)
	if got := a.pageHintSegs(); len(got) != len(hintMeetings) {
		t.Errorf("подсказки панели встреч: %d сегментов, хочу %d", len(got), len(hintMeetings))
	}
	for _, w := range []int{100, 132} {
		text := formatHintFit(hintMeetings, w)
		for _, key := range []string{"↑↓", "Enter", "Esc", "g", "1/2", "q"} {
			if !strings.Contains(text, key) {
				t.Errorf("подсказка на %d колонках без «%s»: %q", w, key, text)
			}
		}
	}
}

// TestMeetingDetailsFromMail (UI-5): Enter на встрече открывает её в панели
// просмотра — без смены экрана; v/m/d ничего не делают, Esc возвращает на
// панель встреч, повторное открытие берёт кэш и в сеть не идёт.
func TestMeetingDetailsFromMail(t *testing.T) {
	a := newTestApp(t)
	ev := testMeetings()[0]
	a.mail.meetingsData = []mail.Event{ev}
	a.mail.renderMeetings()
	a.tapp.SetFocus(a.mail.meetings)
	a.calendar.eventBodies = map[string]mail.EventBody{ev.ItemID: {BodyText: "Повестка"}}

	a.mail.openMeeting()
	if name, _ := a.pages.GetFrontPage(); name != pageMail {
		t.Fatalf("Enter открыл %q, хочу %q", name, pageMail)
	}
	if a.tapp.GetFocus() != a.mail.preview {
		t.Fatal("Enter не перевёл фокус в панель просмотра")
	}
	if !a.mail.readingEvent {
		t.Error("признак открытой в панели встречи не выставлен")
	}
	if got := a.mail.preview.GetText(true); !strings.Contains(got, "Планёрка") || !strings.Contains(got, "Повестка") {
		t.Errorf("в панели не описание встречи: %q", got)
	}
	if got := formatHint(a.pageHintSegs()); got != formatHint(hintReadingEvent) {
		t.Errorf("подсказка панели с встречей: %q", got)
	}
	if w := tview.TaggedStringWidth(formatHint(hintReadingEvent)); w > 100 {
		t.Errorf("подсказка встречи в панели шире 100 колонок: %d", w)
	}

	hook := a.mail.preview.GetInputCapture()
	for _, r := range []rune{'v', 'm', 'd'} {
		hook(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
		if name, _ := a.pages.GetFrontPage(); name != pageMail {
			t.Fatalf("«%c» на встрече открыл %q", r, name)
		}
	}
	if a.mail.marking || a.mail.deleting {
		t.Error("v/m/d на встрече запустили запись")
	}

	hook(tcell.NewEventKey(tcell.KeyEsc, 0, tcell.ModNone))
	if a.tapp.GetFocus() != a.mail.meetings {
		t.Error("Esc вернул фокус не на панель встреч")
	}
	a.mail.openMeeting() // повторно — из кэша, без клиента
	if name, _ := a.pages.GetFrontPage(); name != pageMail || !a.mail.readingEvent {
		t.Fatalf("повторный Enter: страница %q, readingEvent=%v", name, a.mail.readingEvent)
	}
	if len(a.calendar.eventLoading) != 0 {
		t.Errorf("кэш-путь оставил загрузку: %v", a.calendar.eventLoading)
	}
}

// TestMeetingLinksFromReadingPanel (UI-5): g в панели просмотра с открытой
// встречей открывает реестр ссылок её описания.
func TestMeetingLinksFromReadingPanel(t *testing.T) {
	a := newTestApp(t)
	ev := testMeetings()[0]
	a.mail.meetingsData = []mail.Event{ev}
	a.mail.renderMeetings()
	a.tapp.SetFocus(a.mail.meetings)
	a.calendar.eventBodies = map[string]mail.EventBody{ev.ItemID: {BodyText: "Сайт https://example.com"}}

	a.mail.openMeeting()
	hook := a.mail.preview.GetInputCapture()
	if got := hook(tcell.NewEventKey(tcell.KeyRune, 'g', tcell.ModNone)); got != nil {
		t.Fatal("g в панели с открытой встречей не поглощён")
	}
	if name, _ := a.pages.GetFrontPage(); name != pageLinks {
		t.Fatalf("g открыл %q, хочу %q", name, pageLinks)
	}
}

// TestMeetingLinksFromMail (UI-3): g без ссылок — сообщение «Ссылок нет»;
// со ссылками — модал реестра поверх почты.
func TestMeetingLinksFromMail(t *testing.T) {
	a := newTestApp(t)
	ev := testMeetings()[0]
	a.mail.meetingsData = []mail.Event{ev}
	a.mail.renderMeetings()
	a.calendar.eventBodies = map[string]mail.EventBody{ev.ItemID: {BodyText: "Без ссылок"}}

	a.mail.openMeetingLinks()
	if got := a.status.GetText(false); !strings.Contains(got, "Ссылок нет") {
		t.Errorf("нет сообщения «Ссылок нет»: %q", got)
	}
	a.calendar.eventBodies[ev.ItemID] = mail.EventBody{BodyText: "Сайт https://example.com"}
	a.mail.openMeetingLinks()
	if name, _ := a.pages.GetFrontPage(); name != pageLinks {
		t.Fatalf("g открыл %q, хочу %q", name, pageLinks)
	}
}

// screenHas — есть ли подстрока в любой строке экрана симуляции.
func screenHas(sim tcell.SimulationScreen, sub string) bool {
	_, h := sim.Size()
	for y := 0; y < h; y++ {
		if strings.Contains(string(simRow(sim, y)), sub) {
			return true
		}
	}
	return false
}
