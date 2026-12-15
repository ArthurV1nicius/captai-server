package ui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// scenePicker é um campo para escolher uma cena do OBS.
//
//   - Clicar no campo ou na seta abre a lista com todas as cenas.
//   - No topo da lista há uma busca: digitar filtra pelas cenas com nome
//     parecido (sem diferenciar maiúsculas nem acentos) e destaca a mais
//     próxima; Enter confirma, ↑/↓ mudam o destaque e Esc fecha.
//   - Com a lista aberta, cenas criadas, apagadas ou renomeadas no OBS
//     aparecem na hora (SetOptions).
//
// O campo em si não aceita texto livre: só cenas que existem no OBS.
type scenePicker struct {
	widget.Entry
	source  func() []string // lê as cenas atuais
	current bool            // oferece "(cena atual)" como primeira opção
	options []string

	pop    *widget.PopUp
	search *searchEntry
	list   *widget.List
	empty  *widget.Label
	shown  []sceneItem // itens filtrados, na ordem da lista
	sel    int         // item destacado em shown (-1 = nenhum)
}

type sceneItem struct {
	label string
	value string // "" = cena atual
}

const currentSceneLabel = "(cena atual)"

func newScenePicker(source func() []string, withCurrent bool) *scenePicker {
	p := &scenePicker{source: source, current: withCurrent, sel: -1}
	p.ExtendBaseWidget(p)
	p.options = source()
	btn := widget.NewButtonWithIcon("", theme.MenuDropDownIcon(), func() { p.open("") })
	btn.Importance = widget.LowImportance
	p.ActionItem = btn
	return p
}

// ---- o campo: só abre a lista ----

func (p *scenePicker) Tapped(*fyne.PointEvent) { p.open("") }

func (p *scenePicker) TypedRune(r rune) { p.open(string(r)) }

// TappedSecondary: sem menu de colar, o campo não aceita texto livre.
func (p *scenePicker) TappedSecondary(*fyne.PointEvent) { p.open("") }

func (p *scenePicker) TypedKey(k *fyne.KeyEvent) {
	switch k.Name {
	case fyne.KeyDown, fyne.KeyReturn, fyne.KeyEnter, fyne.KeySpace:
		p.open("")
	}
}

// ---- busca ----

// fold deixa o texto em minúsculas e sem acentos, para comparar.
func fold(s string) string {
	r := strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u",
		"ç", "c", "ñ", "n",
	)
	return r.Replace(strings.ToLower(s))
}

// matchScore: 0 = nome igual, 1 = começa com, 2 = uma palavra começa com,
// 3 = contém; -1 = não combina.
func matchScore(name, query string) int {
	n, q := fold(name), fold(strings.TrimSpace(query))
	switch {
	case q == "":
		return 3
	case n == q:
		return 0
	case strings.HasPrefix(n, q):
		return 1
	case strings.Contains(" "+n, " "+q):
		return 2
	case strings.Contains(n, q):
		return 3
	}
	return -1
}

// noShadowTheme é o tema do programa sem a cor de sombra.
type noShadowTheme struct{ fyne.Theme }

func (t noShadowTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if n == theme.ColorNameShadow {
		return color.Transparent
	}
	return t.Theme.Color(n, v)
}

// pickerRows é quantas cenas a lista mostra de uma vez (o resto rola).
const pickerRows = 3

func (p *scenePicker) allItems() []sceneItem {
	var items []sceneItem
	if p.current {
		items = append(items, sceneItem{currentSceneLabel, ""})
	}
	for _, s := range p.options {
		items = append(items, sceneItem{s, s})
	}
	return items
}

// refilter refaz a lista para o texto buscado e destaca o melhor resultado.
func (p *scenePicker) refilter() {
	query := ""
	if p.search != nil {
		query = p.search.Text
	}
	p.shown = p.shown[:0]
	best, bestScore := -1, 99
	for _, it := range p.allItems() {
		sc := matchScore(it.label, query)
		if sc < 0 {
			continue
		}
		if strings.TrimSpace(query) == "" {
			// sem busca: destacar a cena já escolhida
			if it.value == strings.TrimSpace(p.Text) {
				best = len(p.shown)
			}
		} else if sc < bestScore {
			best, bestScore = len(p.shown), sc
		}
		p.shown = append(p.shown, it)
	}
	if best < 0 && len(p.shown) > 0 {
		best = 0
	}
	p.highlight(best)
	if p.empty != nil {
		if len(p.shown) == 0 {
			p.empty.Show()
		} else {
			p.empty.Hide()
		}
	}
}

func (p *scenePicker) highlight(i int) {
	p.sel = i
	if p.list == nil {
		return
	}
	p.list.Refresh()
	if i >= 0 && i < len(p.shown) {
		p.list.Select(i)
		p.list.ScrollTo(i)
	} else {
		p.list.UnselectAll()
	}
}

func (p *scenePicker) choose(i int) {
	if i < 0 || i >= len(p.shown) {
		return
	}
	p.SetText(p.shown[i].value)
	p.close()
}

func (p *scenePicker) close() {
	if p.pop != nil {
		p.pop.Hide()
	}
}

// ---- lista aberta ----

func (p *scenePicker) open(initial string) {
	c := fyne.CurrentApp().Driver().CanvasForObject(p)
	if c == nil {
		return
	}
	p.close()
	p.options = p.source()

	p.search = newSearchEntry()
	p.search.SetPlaceHolder("Buscar cena...")
	p.search.onKey = func(k *fyne.KeyEvent) bool {
		switch k.Name {
		case fyne.KeyDown:
			if p.sel < len(p.shown)-1 {
				p.highlight(p.sel + 1)
			}
		case fyne.KeyUp:
			if p.sel > 0 {
				p.highlight(p.sel - 1)
			}
		case fyne.KeyReturn, fyne.KeyEnter:
			p.choose(p.sel)
		case fyne.KeyEscape:
			p.close()
		default:
			return false
		}
		return true
	}
	p.list = widget.NewList(
		func() int { return len(p.shown) },
		func() fyne.CanvasObject { return newSceneRow(p) },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			l := o.(*sceneRow)
			l.id = i
			if i < len(p.shown) {
				l.SetText(p.shown[i].label)
				l.TextStyle = fyne.TextStyle{Italic: p.shown[i].value == "" && p.current}
				l.Refresh()
			}
		})
	// O clique é tratado pela própria linha (sceneRow.Tapped): o OnSelected
	// do Fyne não dispara ao clicar na linha que já está destacada.
	p.empty = widget.NewLabelWithStyle("Nenhuma cena encontrada", fyne.TextAlignLeading, fyne.TextStyle{Italic: true})
	if len(p.options) == 0 && !p.current {
		p.empty.SetText("Nenhuma cena (OBS desconectado)")
	}

	// Sem a sombra de rolagem que o Fyne desenha nas bordas da lista.
	list := container.NewThemeOverride(p.list, noShadowTheme{fyne.CurrentApp().Settings().Theme()})
	body := container.NewStack(list, p.empty)
	content := container.NewBorder(p.search, nil, nil, nil, body)
	p.pop = widget.NewPopUp(content, c)

	p.search.SetText(initial)
	p.search.OnChanged = func(string) { p.refilter() }
	p.refilter()

	// Altura para mostrar no máximo pickerRows cenas; as outras ficam na
	// rolagem. No widget.List cada linha tem a altura do rótulo e as linhas
	// são separadas por theme.Padding(); o Border põe mais um Padding entre a
	// busca e a lista.
	labelH := widget.NewLabel("X").MinSize().Height
	pad := theme.Padding()
	rows := len(p.allItems())
	if rows < 1 {
		rows = 1
	}
	if rows > pickerRows {
		rows = pickerRows
	}
	h := p.search.MinSize().Height + pad + float32(rows)*labelH + float32(rows-1)*pad
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(p)
	p.pop.ShowAtPosition(pos)
	p.pop.Resize(fyne.NewSize(p.Size().Width, h))
	c.Focus(p.search)
	if initial != "" {
		p.search.CursorColumn = len([]rune(initial))
		p.search.Refresh()
	}
}

// SetOptions troca a lista de cenas; com a lista aberta, ela é refeita na
// hora mantendo o que foi digitado na busca.
func (p *scenePicker) SetOptions(opts []string) {
	if strings.Join(opts, "\x00") == strings.Join(p.options, "\x00") {
		return
	}
	p.options = opts
	// a cena escolhida sumiu do OBS (apagada ou renomeada): limpa o campo
	if t := strings.TrimSpace(p.Text); t != "" && len(opts) > 0 && !hasScene(opts, t) {
		p.SetText("")
	}
	if p.pop != nil && p.pop.Visible() {
		p.refilter()
	}
}

// sceneRow é uma linha da lista. Clicar nela escolhe a cena, mesmo que ela
// já esteja destacada (o Fyne não avisa o clique numa linha já selecionada).
type sceneRow struct {
	widget.Label
	p  *scenePicker
	id widget.ListItemID
}

func newSceneRow(p *scenePicker) *sceneRow {
	r := &sceneRow{p: p}
	r.ExtendBaseWidget(r)
	return r
}

func (r *sceneRow) Tapped(*fyne.PointEvent) { r.p.choose(r.id) }

// searchEntry é a caixa de busca; repassa ↑ ↓ Enter Esc para a lista.
type searchEntry struct {
	widget.Entry
	onKey func(*fyne.KeyEvent) bool
}

func newSearchEntry() *searchEntry {
	e := &searchEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func (e *searchEntry) TypedKey(k *fyne.KeyEvent) {
	if e.onKey != nil && e.onKey(k) {
		return
	}
	e.Entry.TypedKey(k)
}
