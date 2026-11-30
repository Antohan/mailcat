package ui

// Полоса прокрутки панели: в tview своей полосы нет — рисуем одноколонную
// (жёлоб + бегунок) по данным панели. Высота бегунка — доля видимого в общем;
// полоса рисуется после панели, поэтому берёт её свежий rect на этом кадре.

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// scrollThumb — позиция и высота бегунка в полосе visible клеток:
// total <= visible — прокручивать нечего (0, 0); бегунок не меньше клетки.
func scrollThumb(offset, total, visible int) (top, height int) {
	if visible <= 0 || total <= visible {
		return 0, 0
	}
	// Округление вверх: бегунок не меньше честной доли, иначе на 10 видимых
	// из 40 он терял бы клетку (100/40 = 2 вместо 2.5).
	height = (visible*visible + total - 1) / total
	if height < 1 {
		height = 1
	}
	if height > visible {
		height = visible
	}
	maxOff := total - visible
	if offset < 0 {
		offset = 0
	}
	if offset > maxOff {
		offset = maxOff
	}
	top = (visible - height) * offset / maxOff
	return top, height
}

// scrollbar — одноколонная полоса прокрутки: geom отдаёт экранные координаты
// и высоту внутренней области панели (рисуем после панели — rect свежий),
// track — offset и total прокручиваемого содержимого.
type scrollbar struct {
	*tview.Box
	geom  func() (x, y, h int)
	track func() (offset, total int)
}

func newScrollbar() *scrollbar {
	sb := &scrollbar{Box: tview.NewBox()}
	sb.style()
	return sb
}

// style — фон колонки из текущей темы: при пустой полосе не остаётся полосы
// терминального цвета (та же причина, что у panelHeader, V-16). Вызывается
// при создании и из restyle (N-4).
func (sb *scrollbar) style() { sb.SetBackgroundColor(colorPanelBg) }

// Draw рисует жёлоб «│» hairline и бегунок «█» secondary; рамку не рисует.
func (sb *scrollbar) Draw(screen tcell.Screen) {
	sb.Box.Draw(screen)
	if sb.geom == nil || sb.track == nil {
		return
	}
	x, y, h := sb.geom()
	if h <= 0 {
		return
	}
	offset, total := sb.track()
	top, thumb := scrollThumb(offset, total, h)
	if thumb == 0 {
		return
	}
	// Бегунок — заливка ячейки цветом, а не глиф «█»: у шрифтов с межстрочным
	// интервалом блоки идут пунктиром, а фон заливает клетку целиком и стыкуется
	// с соседней — полоса сплошная (V-17, фидбек).
	trackStyle := tcell.StyleDefault.Foreground(colorHairline)
	thumbStyle := tcell.StyleDefault.Background(colorTextSecondary)
	for i := 0; i < h; i++ {
		r, style := '│', trackStyle
		if i >= top && i < top+thumb {
			r, style = ' ', thumbStyle
		}
		screen.SetContent(x, y+i, r, nil, style)
	}
}
