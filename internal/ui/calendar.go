package ui

// Экран календаря (PLAN.md этап 4): Flex[ месяц-сетка 55% | повестка 45% ].
// Повторяющиеся встречи уже раскрыты сервером (CalendarView); переключение
// Почта↔Календарь переиспользует один Client (DoD). Загруженный месяц
// кэшируется до смены месяца.

import (
	"fmt"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mailcat/internal/mail"
)

type calendarScreen struct {
	app    *App
	root   *tview.Flex
	grid   *monthGrid
	agenda *agendaList
	// V-34: полоса прокрутки повестки — колонка за рамкой панели (как на почте).
	agendaBar *scrollbar

	// Строки-заголовки панелей (RD-2): месяц и повестка дня.
	gridHeader   *panelHeader
	agendaHeader *panelHeader

	// V-53: строка «Ближайшее: …» под сеткой месяца.
	gridFooter *calendarFooter

	year      int
	month     time.Month
	events    []mail.Event // кэш текущего месяца
	loadedKey string       // "2026-11" — загружен ли месяц

	dayEvents []mail.Event    // события выбранного дня (для повестки)
	dayLinks  []mail.LinkInfo // ссылки повестки дня (модал g)

	// V-36: описания встреч по ItemId — GetItem один раз на встречу.
	eventBodies  map[string]mail.EventBody
	eventLoading map[string]bool
}

func newCalendarScreen(a *App) *calendarScreen {
	s := &calendarScreen{app: a}
	now := time.Now()
	s.year, s.month = now.Year(), now.Month()

	s.grid = newMonthGrid()
	s.grid.SetBorder(true)
	// V-42: повестка — собственный Box+Draw: событие блоком строк, перенос по
	// ширине панели (tview.List длинную строку обрезал).
	s.agenda = newAgendaList()
	s.agenda.SetBorder(true)

	// RD-2: заголовки — отдельные строки над панелями (см. panel.go).
	s.gridHeader = newPanelHeader("Календарь")
	s.agendaHeader = newPanelHeader("Повестка дня")
	// V-30: баннера месяца нет — месяц показывает шапка панели (RD-2), сетка
	// начинается сразу под ней.
	// WHY (V-31): разделитель между колонками — как на почте (V-3): правый
	// счётчик шапки сетки иначе упирается в заголовок «Повестка» соседней
	// панели. Не делать: отступ пустой колонкой — линия есть у почты.
	// V-34/V-42: полоса прокрутки повестки — своя колонка справа; трек —
	// строки раскладки agendaList (offset/total), геометрия — свежий rect панели.
	s.agendaBar = newScrollbar()
	s.agendaBar.geom = func() (int, int, int) {
		x, _, _, _ := s.agendaBar.GetRect()
		_, y, _, h := s.agenda.GetInnerRect()
		return x, y, h
	}
	s.agendaBar.track = s.agenda.ScrollTrack
	agendaCol := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(panelColumn(s.agendaHeader, s.agenda), 0, 1, false).
		AddItem(s.agendaBar, 1, 0, false)

	// V-53: колонка сетки — заголовок, сетка и строка «Ближайшее» под ней;
	// сетка отдаёт футеру 1 строку (высота недель уменьшается).
	s.gridFooter = newCalendarFooter()
	gridCol := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.gridHeader, 1, 0, false).
		AddItem(s.grid, 0, 1, true).
		AddItem(s.gridFooter, 1, 0, false)

	s.root = tview.NewFlex().
		AddItem(gridCol, 0, 55, true).
		AddItem(newDivider(), 1, 0, false).
		AddItem(agendaCol, 0, 45, false)

	s.grid.SetSelectFunc(func(row, col int) {
		s.onDaySelected(row, col)
	})
	// V-34: при смене события пересобираются сегменты (время/место выбранного —
	// onAccent), как applyActiveFolderStyle у папок; индекс приходит из Move/клика.
	s.agenda.SetSelectFunc(func(idx int) {
		s.restyleAgenda(idx)
	})

	// Смена месяца: Ctrl-←/→ или n/p (PLAN этап 4); g — модал ссылок
	// повестки дня (UI-4); 1/2/q — глобально (app).
	monthHook := func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyLeft:
			if event.Modifiers()&tcell.ModCtrl != 0 {
				s.shiftMonth(-1)
				return nil
			}
		case tcell.KeyRight:
			if event.Modifiers()&tcell.ModCtrl != 0 {
				s.shiftMonth(1)
				return nil
			}
		case tcell.KeyRune:
			switch event.Rune() {
			case 'n', 'N':
				s.shiftMonth(1)
				return nil
			case 'p', 'P':
				s.shiftMonth(-1)
				return nil
			case 't', 'T':
				s.jumpToToday()
				return nil
			case 'g', 'G':
				// WHY: фокус запоминаем до модала: Esc из модала ссылок
				// должен вернуть фокус той панели, с которой нажали g.
				prev := s.app.tapp.GetFocus()
				s.app.showLinks(s.dayLinks, func() {
					s.app.pages.SwitchToPage(pageCalendar)
					s.app.tapp.SetFocus(prev)
				})
				return nil
			}
		}
		return event
	}
	// V-32: стрелки на сетке двигают выбор на день/неделю с зажимом в месяце;
	// на повестке те же клавиши остаются списку (hook туда не вешаем).
	// V-35: Tab/Shift-Tab — сетка↔повестка, Enter — фокус в повестку.
	gridHook := func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyTab, tcell.KeyBacktab:
			s.cycleFocus()
			return nil
		case tcell.KeyEnter:
			s.app.tapp.SetFocus(s.agenda)
			s.app.showHint()
			return nil
		}
		if event.Modifiers() == tcell.ModNone {
			switch event.Key() {
			case tcell.KeyLeft:
				s.grid.Move(-1)
				return nil
			case tcell.KeyRight:
				s.grid.Move(1)
				return nil
			case tcell.KeyUp:
				s.grid.Move(-7)
				return nil
			case tcell.KeyDown:
				s.grid.Move(7)
				return nil
			}
		}
		return monthHook(event)
	}
	s.grid.SetInputCapture(gridHook)
	// V-35: Esc и ← (без Ctrl) с повестки возвращают фокус сетке; V-42: ↑↓ —
	// события, Enter — детали выбранного.
	s.agenda.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyTab, tcell.KeyBacktab:
			s.cycleFocus()
			return nil
		case tcell.KeyEsc:
			s.focusGrid()
			return nil
		case tcell.KeyEnter:
			s.openEventDetails(s.agenda.Selected())
			return nil
		case tcell.KeyUp:
			s.agenda.Move(-1)
			return nil
		case tcell.KeyDown:
			s.agenda.Move(1)
			return nil
		case tcell.KeyLeft:
			if event.Modifiers()&tcell.ModCtrl == 0 {
				s.focusGrid()
				return nil
			}
		}
		return monthHook(event)
	})
	return s
}

// style применяет роли темы к постоянным виджетам календаря (N-4): сетка,
// повестка, полоса прокрутки, шапки и строка «Ближайшее».
func (s *calendarScreen) style() {
	s.grid.style()
	s.agenda.style()
	s.agendaBar.style()
	s.gridHeader.style()
	s.agendaHeader.style()
	s.gridFooter.style()
}

// restyle перекрашивает календарь после смены темы, не сбрасывая выбор дня и
// прокрутку: render() выбирал бы сегодня/1-е и двигал повестку. Стили сетки
// Draw считает из ролей сам — пересобираются только сегменты с hex-тегами.
func (s *calendarScreen) restyle() {
	s.style()
	s.gridFooter.SetSegments(nearestLine(s.events, agendaNow()))
	if sel := s.agenda.Selected(); sel >= 0 {
		s.restyleAgenda(sel)
	}
}

// cycleFocus перебирает панели календаря (Tab). Панелей две, поэтому
// Shift-Tab (как и Tab) ведёт в соседнюю: сетка ↔ повестка.
func (s *calendarScreen) cycleFocus() {
	var next tview.Primitive = s.grid
	if s.app.tapp.GetFocus() == s.grid {
		next = s.agenda
	}
	s.app.tapp.SetFocus(next)
	// V-23: набор подсказок зависит от фокуса — его пересобирает showHint.
	s.app.showHint()
}

// focusGrid возвращает фокус сетке (Esc/← на повестке).
func (s *calendarScreen) focusGrid() {
	s.app.tapp.SetFocus(s.grid)
	s.app.showHint()
}

// ensureFocus ставит фокус на сетку, если он остался в скрытой панели почты:
// переключение 1/2 фокус не переносит, иначе стрелки уходили бы в список
// писем. Фокус, уже стоящий в календаре (повестка), не трогаем.
func (s *calendarScreen) ensureFocus() {
	if p := s.app.tapp.GetFocus(); p == s.grid || p == s.agenda {
		return
	}
	s.app.tapp.SetFocus(s.grid)
}

// ensureLoaded подгружает месяц при входе на экран (кэш — до смены месяца).
func (s *calendarScreen) ensureLoaded() {
	if s.loadedKey == s.monthKey() {
		return
	}
	s.loadMonth()
}

func (s *calendarScreen) monthKey() string {
	return fmt.Sprintf("%04d-%02d", s.year, int(s.month))
}

func (s *calendarScreen) shiftMonth(delta int) {
	t := time.Date(s.year, s.month+time.Month(delta), 1, 0, 0, 0, 0, time.Local)
	s.year, s.month = t.Year(), t.Month()
	// V-41: верхний бар календаря не зависит от месяца — не пересобираем.
	s.loadMonth()
}

// jumpToToday выбирает сегодняшний день (V-47). Если показан другой месяц —
// переходим на текущий и грузим его (monthStale — как у n/p); выбор сегодня
// сделает render после ответа, как при обычной загрузке месяца.
// WHY: не дублируем SelectDay для чужого месяца — сетки под него ещё нет.
// Not to do: переключать месяц без загрузки — в сетке остались бы старые дни.
func (s *calendarScreen) jumpToToday() {
	now := time.Now()
	if now.Year() != s.year || now.Month() != s.month {
		s.year, s.month = now.Year(), now.Month()
		s.loadMonth()
		return
	}
	s.grid.SelectDay(now.Day())
}

// monthStale сообщает, устарел ли ответ запроса месяца keyAtRequest
// относительно текущего месяца keyNow (ревью этапа 4: приземление ответа
// после смены месяца не должно портить кэш и события).
func monthStale(keyAtRequest, keyNow string) bool { return keyAtRequest != keyNow }

// loadMonth запрашивает встречи за месяц (CalendarView) и перерисовывает экран.
// Ответ месяца, сменившегося за время запроса, отбрасывается (monthStale).
func (s *calendarScreen) loadMonth() {
	key := s.monthKey()
	start, end := MonthBounds(s.year, s.month)
	id := s.app.beginLoad(fmt.Sprintf("Загрузка календаря: %s…", MonthTitle(s.year, s.month)))
	go func() {
		raw, err := s.app.client.FindEvents(s.app.ctx, start, end)
		if err != nil {
			s.app.tapp.QueueUpdateDraw(func() {
				s.app.endLoad(id)
				s.app.showError(err)
			})
			return
		}
		events := mail.Events(raw)
		s.app.tapp.QueueUpdateDraw(func() {
			s.app.endLoad(id)
			if monthStale(key, s.monthKey()) {
				return // месяц уже сменился — ответ неактуален
			}
			s.events = events
			s.loadedKey = key
			s.render()
		})
	}()
}

// render перерисовывает сетку и выбирает текущий день (или 1-е число).
// V-32: tview.Table заменён monthGrid — ячейки заполняют панель по высоте.
func (s *calendarScreen) render() {
	s.gridHeader.SetListTitle(MonthTitle(s.year, s.month), meetingsCount(len(s.events)))
	grid := MonthGrid(s.year, s.month, s.events)
	now := time.Now()
	inMonth := now.Year() == s.year && now.Month() == s.month
	today := 0
	if inMonth {
		today = now.Day()
	}
	s.grid.SetCells(grid, MonthWeeks(s.year, s.month), today)
	// V-53: ближайшее будущее месяца — пересчёт при каждой загрузке/смене
	// месяца (render зовётся после ответа и смены месяца); часы — agendaNow,
	// чтобы тесты не зависели от даты прогона.
	s.gridFooter.SetSegments(nearestLine(s.events, agendaNow()))
	// Выбор: сегодняшний день месяца, иначе 1-е — onSelect сам обновит повестку.
	pick := 1
	if inMonth {
		pick = now.Day()
	}
	s.grid.SelectDay(pick)
}

// onDaySelected обновляет повестку при движении по сетке (UI-4): блоки
// событий собирает agendaSegments (маркеры статуса + реестр ссылок из
// «Места»), пустой день — muted-заглушка «Встреч нет» без выбора.
func (s *calendarScreen) onDaySelected(row, col int) {
	if row < 0 || row >= len(s.grid.cells) || col < 0 || col >= 7 {
		return
	}
	if !s.grid.cells[row][col].InMonth {
		return
	}
	day := time.Date(s.year, s.month, s.grid.cells[row][col].Day, 0, 0, 0, 0, time.Local)
	s.dayEvents = DayEvents(s.events, day)
	if len(s.dayEvents) == 0 {
		s.dayLinks = nil
		s.agenda.SetItems(nil, -1)
	} else {
		s.restyleAgenda(0) // блоки заполняет общая формула (выбор — первый)
	}
	s.agendaHeader.SetListTitle(AgendaTitle(day), meetingsCount(len(s.dayEvents)))
}

// restyleAgenda пересобирает блоки повестки под выбор sel (V-34/V-42/V-51):
// две строки каждого события через agendaSegments (время+тема / место),
// выбранное — onAccent, прошедшее — muted. Реестр
// ссылок новый, но порядок тот же — маркеры [N] не меняются; прокрутка не
// сбрасывается (строки те же, меняются только стили).
func (s *calendarScreen) restyleAgenda(sel int) {
	if sel < 0 || sel >= len(s.dayEvents) {
		return
	}
	reg := mail.NewLinkRegistry()
	now := agendaNow()
	items := make([][][]agendaSeg, len(s.dayEvents))
	for i, ev := range s.dayEvents {
		items[i] = agendaSegments(ev, reg, i == sel, now)
	}
	s.dayLinks = reg.List()
	s.agenda.SetItems(items, sel)
}

// openEventDetails показывает детали выбранной встречи календаря; возврат
// с экрана (Esc) — к повестке.
func (s *calendarScreen) openEventDetails(idx int) {
	if idx < 0 || idx >= len(s.dayEvents) {
		return
	}
	s.showEvent(s.dayEvents[idx], func() {
		s.app.pages.SwitchToPage(pageCalendar)
		s.app.tapp.SetFocus(s.agenda)
	})
}

// showEvent — вход на экран встречи из календаря (UI-5: встреча из почтовой
// панели «Сегодня» открывается в панели просмотра, не этой страницей):
// описание догружается GetItem один раз на ItemId (V-36), повторный Enter
// берёт кэш; back — возврат открывшего экрана (инвариант плана: колбэк,
// не SwitchToPage в Esc).
func (s *calendarScreen) showEvent(ev mail.Event, back func()) {
	s.withEventBody(ev, func(body mail.EventBody) {
		s.app.eventBack = back
		s.app.showEventDetails(ev, body)
	})
}

// openEventLinks — `g` на встрече почтовой панели: реестр ссылок описания
// (описание сначала догружается тем же кэшем); ссылок нет — сообщение,
// модал не открывается.
func (s *calendarScreen) openEventLinks(ev mail.Event, back func()) {
	s.withEventBody(ev, func(body mail.EventBody) {
		_, links := eventRender(ev, body)
		if len(links) == 0 {
			s.app.setStatus("Ссылок нет")
			return
		}
		s.app.showLinks(links, back)
	})
}

// withEventBody отдаёт описание встречи из кэша или грузит его; пока идёт
// запрос, повторное открытие ничего не запускает.
func (s *calendarScreen) withEventBody(ev mail.Event, done func(mail.EventBody)) {
	if body, ok := s.eventBodies[ev.ItemID]; ok {
		done(body)
		return
	}
	if s.eventLoading[ev.ItemID] {
		return
	}
	if s.eventLoading == nil {
		s.eventLoading = make(map[string]bool)
	}
	s.eventLoading[ev.ItemID] = true
	id := s.app.beginLoad("Загрузка встречи…")
	go func() {
		raw, err := s.app.client.GetEventBody(s.app.ctx, ev.ItemID, ev.ChangeKey)
		s.app.tapp.QueueUpdateDraw(func() {
			s.app.endLoad(id)
			delete(s.eventLoading, ev.ItemID)
			if err != nil {
				s.app.showError(err)
				return
			}
			if s.eventBodies == nil {
				s.eventBodies = make(map[string]mail.EventBody)
			}
			body := mail.FullEventBody(raw)
			s.eventBodies[ev.ItemID] = body
			done(body)
		})
	}()
}

// calendarFooter — одна строка под сеткой месяца (V-53): «Ближайшее: …».
// Ту же строку используют почтовая панель «Сегодня» свёрнутой (V-56).
// Сегменты приходят уже с Sanitize и рисуются через tcell (tview.Escape не
// нужен — теги не разбираются), как в повестке.
type calendarFooter struct {
	*tview.Box
	segs []agendaSeg
}

func newCalendarFooter() *calendarFooter {
	f := &calendarFooter{Box: tview.NewBox()}
	f.style()
	return f
}

// style — фон строки «Ближайшее» из текущей темы (N-4).
func (f *calendarFooter) style() { f.SetBackgroundColor(colorPanelBg) }

// SetSegments задаёт текст строки; пересобирает его render при загрузке месяца.
func (f *calendarFooter) SetSegments(segs []agendaSeg) { f.segs = segs }

// Draw печатает сегменты с отступом 1 (как содержимое рамки сетки) и обрезает
// по ширине колонки: строка всегда одна.
func (f *calendarFooter) Draw(screen tcell.Screen) {
	f.DrawForSubclass(screen, f)
	x, y, w, h := f.GetInnerRect()
	if h <= 0 {
		// UI-2: свёрнутая панель «Сегодня» держит строку с нулевой высотой —
		// без гарда она печаталась бы поверх соседней строки.
		return
	}
	cx := x + 1
	for _, seg := range f.segs {
		for _, r := range seg.text {
			if cx >= x+w {
				return
			}
			screen.SetContent(cx, y, r, nil, seg.style)
			cx++
		}
	}
}

func cellOf(grid [][]DayCell, day int) (int, int) {
	for row := 0; row < len(grid); row++ {
		for col := 0; col < 7; col++ {
			// V-46: у соседних месяцев тоже есть числа — ищем только свой месяц.
			if grid[row][col].InMonth && grid[row][col].Day == day {
				return row, col
			}
		}
	}
	return -1, -1
}
