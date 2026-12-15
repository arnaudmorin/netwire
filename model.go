package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	boxW = 30
	boxH = 5
	top  = 3
	x0   = 1
)

var (
	stDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	stText     = lipgloss.NewStyle()
	stBold     = lipgloss.NewStyle().Bold(true)
	stTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	stFocus    = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	stMarked   = lipgloss.NewStyle().Foreground(lipgloss.Color("13"))
	stWire     = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	stSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("11"))
	stDrag     = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	stDownload = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14"))
	stUpload   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("13"))
	stUp       = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	stDown     = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	stOther    = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	stError    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

var uplinkPrefixes = []string{"enx", "usb", "wwan", "ppp"}

type tickMsg time.Time

type frameMsg struct{}

type linksMsg struct {
	links []Link
	err   error
}

type actionMsg struct {
	text string
	err  error
}

type point struct{ x, y int }

type model struct {
	backend Backend
	showAll bool

	ifaces map[string]Iface
	links  []Link
	moved  map[string]bool

	leftCol  []string
	rightCol []string

	focus    string
	marked   string
	selected *Link

	dragFrom string
	dragTo   point
	dragging bool

	frame  int
	status string
	err    string
	width  int
	height int
	canvas *canvas
	drawn  []Link
}

func newModel(b Backend, showAll bool) *model {
	return &model{backend: b, showAll: showAll, ifaces: map[string]Iface{}, moved: map[string]bool{}}
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.fetchLinks(), tick(), nextFrame())
}

func nextFrame() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return frameMsg{} })
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) fetchLinks() tea.Cmd {
	b := m.backend
	return func() tea.Msg {
		links, err := b.Links()
		return linksMsg{links, err}
	}
}

func (m *model) apply(l Link, add bool) tea.Cmd {
	b := m.backend
	return func() tea.Msg {
		if add {
			return actionMsg{fmt.Sprintf("linked %s → %s", l.LAN, l.Uplink), b.Link(l)}
		}
		return actionMsg{fmt.Sprintf("unlinked %s → %s", l.LAN, l.Uplink), b.Unlink(l)}
	}
}

func (m *model) refreshIfaces() {
	keep := map[string]bool{}
	for _, l := range m.links {
		keep[l.LAN] = true
		keep[l.Uplink] = true
	}
	list := listIfaces(m.showAll, keep, m.ifaces)
	m.ifaces = map[string]Iface{}
	m.leftCol, m.rightCol = nil, nil
	for _, i := range list {
		m.ifaces[i.Name] = i
		if m.isUplink(i) {
			m.rightCol = append(m.rightCol, i.Name)
		} else {
			m.leftCol = append(m.leftCol, i.Name)
		}
	}
	if _, ok := m.ifaces[m.focus]; !ok {
		m.focus = ""
		if len(m.leftCol) > 0 {
			m.focus = m.leftCol[0]
		} else if len(m.rightCol) > 0 {
			m.focus = m.rightCol[0]
		}
	}
	if m.selected != nil && !m.hasLink(*m.selected) {
		m.selected = nil
	}
}

func (m *model) isUplink(i Iface) bool {
	for _, l := range m.links {
		if l.Uplink == i.Name {
			return true
		}
		if l.LAN == i.Name {
			return false
		}
	}
	guess := i.Default
	for _, p := range uplinkPrefixes {
		if strings.HasPrefix(i.Name, p) {
			guess = true
		}
	}
	return guess != m.moved[i.Name]
}

func (m *model) hasLink(l Link) bool {
	for _, o := range m.links {
		if o == l {
			return true
		}
	}
	return false
}

func (m *model) linked(name string) bool {
	for _, l := range m.links {
		if l.LAN == name || l.Uplink == name {
			return true
		}
	}
	return false
}

func (m *model) column(name string) (col []string, idx int, isRight bool) {
	for i, n := range m.leftCol {
		if n == name {
			return m.leftCol, i, false
		}
	}
	for i, n := range m.rightCol {
		if n == name {
			return m.rightCol, i, true
		}
	}
	return nil, -1, false
}

func (m *model) connect(a, b string) tea.Cmd {
	_, _, aRight := m.column(a)
	_, _, bRight := m.column(b)
	if a == b {
		return nil
	}
	if aRight == bRight {
		m.status = "link a left interface (LAN) to a right one (uplink)"
		return nil
	}
	l := Link{LAN: a, Uplink: b}
	if aRight {
		l = Link{LAN: b, Uplink: a}
	}
	if m.hasLink(l) {
		m.status = "already linked"
		return nil
	}
	return m.apply(l, true)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case frameMsg:
		m.frame++
		return m, nextFrame()
	case tickMsg:
		return m, tea.Batch(m.fetchLinks(), tick())
	case linksMsg:
		if msg.err != nil {
			m.err = msg.err.Error()
		} else {
			m.links = msg.links
		}
		m.refreshIfaces()
	case actionMsg:
		if msg.err != nil {
			m.err = msg.err.Error()
		} else {
			m.err = ""
			m.status = msg.text
		}
		return m, m.fetchLinks()
	case tea.KeyMsg:
		return m.key(msg)
	case tea.MouseMsg:
		return m.mouse(msg)
	}
	return m, nil
}

func (m *model) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k", "down", "j":
		col, idx, _ := m.column(m.focus)
		if len(col) == 0 {
			break
		}
		if msg.String() == "up" || msg.String() == "k" {
			idx = max(idx-1, 0)
		} else {
			idx = min(idx+1, len(col)-1)
		}
		m.focus = col[idx]
	case "left", "h", "right", "l":
		_, idx, isRight := m.column(m.focus)
		other := m.rightCol
		if isRight {
			other = m.leftCol
		}
		if len(other) > 0 {
			m.focus = other[min(idx, len(other)-1)]
		}
	case "enter", " ":
		switch {
		case m.focus == "":
		case m.marked == "":
			m.marked = m.focus
			m.status = "marked " + m.focus + ", now pick the other end"
		case m.marked == m.focus:
			m.marked = ""
			m.status = ""
		default:
			a := m.marked
			m.marked = ""
			return m, m.connect(a, m.focus)
		}
	case "tab", "shift+tab":
		if len(m.links) == 0 {
			break
		}
		i := -1
		for n, l := range m.links {
			if m.selected != nil && l == *m.selected {
				i = n
			}
		}
		if msg.String() == "tab" {
			i = (i + 1) % len(m.links)
		} else {
			i = (i - 1 + len(m.links)) % len(m.links)
		}
		l := m.links[i]
		m.selected = &l
	case "d", "x", "delete", "backspace":
		if m.selected != nil {
			l := *m.selected
			m.selected = nil
			return m, m.apply(l, false)
		}
	case "m":
		if m.focus == "" {
			break
		}
		if m.linked(m.focus) {
			m.status = "linked interfaces stay on their side"
			break
		}
		m.moved[m.focus] = !m.moved[m.focus]
		m.refreshIfaces()
	case "a":
		m.showAll = !m.showAll
		m.refreshIfaces()
	case "r":
		return m, m.fetchLinks()
	case "esc":
		m.marked = ""
		m.selected = nil
		m.status = ""
		m.err = ""
	}
	return m, nil
}

func (m *model) mouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft:
		if name := m.boxAt(msg.X, msg.Y); name != "" {
			m.focus = name
			m.dragFrom = name
			m.dragTo = point{msg.X, msg.Y}
			m.dragging = false
			return m, nil
		}
		if l := m.wireAt(msg.X, msg.Y); l != nil {
			m.selected = l
			return m, nil
		}
		m.selected = nil
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonRight:
		if l := m.wireAt(msg.X, msg.Y); l != nil {
			return m, m.apply(*l, false)
		}
	case msg.Action == tea.MouseActionMotion && m.dragFrom != "":
		m.dragTo = point{msg.X, msg.Y}
		if m.boxAt(msg.X, msg.Y) != m.dragFrom {
			m.dragging = true
		}
	case msg.Action == tea.MouseActionRelease && m.dragFrom != "":
		from, dragging := m.dragFrom, m.dragging
		m.dragFrom, m.dragging = "", false
		to := m.boxAt(msg.X, msg.Y)
		if dragging && to != "" && to != from {
			return m, m.connect(from, to)
		}
	}
	return m, nil
}

func (m *model) boxPos(name string) (x, y int, ok bool) {
	_, idx, isRight := m.column(name)
	if idx < 0 {
		return 0, 0, false
	}
	x = x0
	if isRight {
		x = m.rightX()
	}
	return x, top + idx*(boxH+1), true
}

func (m *model) rightX() int {
	return x0 + boxW + max(18, 8+3*len(m.links))
}

func (m *model) boxAt(x, y int) string {
	for _, name := range append(append([]string{}, m.leftCol...), m.rightCol...) {
		bx, by, _ := m.boxPos(name)
		if x >= bx && x < bx+boxW && y >= by && y < by+boxH {
			return name
		}
	}
	return ""
}

func (m *model) wireAt(x, y int) *Link {
	if m.canvas == nil {
		return nil
	}
	for dx := -1; dx <= 1; dx++ {
		if p := m.canvas.at(x+dx, y); p != nil && p.wire >= 0 && p.wire < len(m.drawn) {
			l := m.drawn[p.wire]
			return &l
		}
	}
	return nil
}

func (m *model) View() string {
	rows := max(len(m.leftCol), len(m.rightCol), 1)
	w := m.rightX() + boxW + 1
	h := top + rows*(boxH+1)
	c := newCanvas(w, h)

	c.text(x0, 0, "netwire", stTitle)
	c.text(x0+1, 1, "LAN", stDim)
	c.text(m.rightX()+1, 1, "uplinks", stDim)

	for _, name := range append(append([]string{}, m.leftCol...), m.rightCol...) {
		m.drawBox(c, name)
	}

	var drawn []Link
	var hidden []string
	var selected = -1
	for _, l := range m.links {
		ax, _, ok1 := m.boxPos(l.LAN)
		bx, _, ok2 := m.boxPos(l.Uplink)
		if !ok1 || !ok2 || ax == bx {
			hidden = append(hidden, l.LAN+" → "+l.Uplink)
			continue
		}
		if m.selected != nil && l == *m.selected {
			selected = len(drawn)
		}
		drawn = append(drawn, l)
	}
	paths := make([][]point, len(drawn))
	for i, l := range drawn {
		if i != selected {
			paths[i] = m.drawWire(c, l, i, stWire)
		}
	}
	if selected >= 0 {
		paths[selected] = m.drawWire(c, drawn[selected], selected, stSelected)
	}
	for i, l := range drawn {
		lan := m.ifaces[l.LAN]
		drawTraffic(c, paths[i], lan.RxRate, lan.TxRate, m.frame)
	}

	if m.dragging {
		if fx, fy, ok := m.boxPos(m.dragFrom); ok {
			sx := fx + boxW - 1
			if fx != x0 {
				sx = fx
			}
			c.path(sx, fy+boxH/2, m.dragTo.x, m.dragTo.x, m.dragTo.y, stDrag, -1)
			c.text(m.dragTo.x, m.dragTo.y, "●", stDrag)
		}
	}

	m.canvas = c
	m.drawn = drawn

	var footer []string
	if len(hidden) > 0 {
		footer = append(footer, stDim.Render("not drawn: "+strings.Join(hidden, ", ")))
	}
	if m.err != "" {
		footer = append(footer, stError.Render(m.err))
	} else if m.status != "" {
		footer = append(footer, m.status)
	}
	footer = append(footer, stDim.Render("link: drag or enter×2 · unlink: right-click or tab+d · m: swap side · a: all · q: quit"))
	return c.String() + "\n" + strings.Join(footer, "\n")
}

func (m *model) drawBox(c *canvas, name string) {
	x, y, _ := m.boxPos(name)
	i := m.ifaces[name]
	border := stDim
	switch name {
	case m.marked:
		border = stMarked
	case m.focus:
		border = stFocus
	}
	c.box(x, y, boxW, boxH, border)

	dot := stOther
	switch i.State {
	case "up":
		dot = stUp
	case "down", "missing":
		dot = stDown
	}
	inner := boxW - 4
	c.text(x+2, y+1, "●", dot)
	c.text(x+4, y+1, trunc(name, inner-2), stBold)
	if i.Default {
		c.text(x+boxW-10, y+1, "default", stOther)
	}
	ip := i.IP
	if ip == "" {
		ip = "no ipv4"
	}
	c.text(x+2, y+2, trunc(ip, inner), stText)
	c.text(x+2, y+3, trunc("↓ "+humanRate(i.RxRate)+"  ↑ "+humanRate(i.TxRate), inner), stDim)
}

func (m *model) drawWire(c *canvas, l Link, n int, st lipgloss.Style) []point {
	ax, ay, _ := m.boxPos(l.LAN)
	bx, by, _ := m.boxPos(l.Uplink)
	ay += boxH / 2
	by += boxH / 2
	lane := ax + boxW + 3 + 3*n
	c.path(ax+boxW-1, ay, lane, bx, by, st, n)
	c.text(bx-1, by, "▶", st)
	return wirePath(ax+boxW, ay, lane, bx-2, by)
}

// wirePath lists the cells of a wire in order, from the LAN side to the uplink side.
func wirePath(x1, y1, lane, x2, y2 int) []point {
	var p []point
	for x := x1; x < lane; x++ {
		p = append(p, point{x, y1})
	}
	step := 1
	if y2 < y1 {
		step = -1
	}
	for y := y1; y != y2; y += step {
		p = append(p, point{lane, y})
	}
	for x := lane; x <= x2; x++ {
		p = append(p, point{x, y2})
	}
	return p
}

// spacing is the gap between dots on a wire: busier links get denser dots.
func spacing(rate float64) int {
	if rate < 500 {
		return 0
	}
	return min(max(9-int(math.Log10(rate)), 2), 8)
}

// drawTraffic moves dots toward the uplink for traffic sent by the LAN (rx on
// the LAN interface) and toward the LAN for traffic it receives (tx).
func drawTraffic(c *canvas, path []point, rx, tx float64, frame int) {
	up, down := spacing(rx), spacing(tx)
	for i, p := range path {
		switch {
		case down > 0 && (i+frame)%down == 0:
			c.text(p.x, p.y, "•", stDownload)
		case up > 0 && ((i-frame)%up+up)%up == 0:
			c.text(p.x, p.y, "•", stUpload)
		}
	}
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
