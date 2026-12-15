package main

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestParseLinks(t *testing.T) {
	out := `-P FORWARD DROP
-A FORWARD -i wlp4s0 -o enx1 -m comment --comment netwire -j ACCEPT
-A FORWARD -i enx1 -o wlp4s0 -m conntrack --ctstate RELATED,ESTABLISHED -m comment --comment netwire -j ACCEPT
-A FORWARD -i eth0 -o enx1 -m comment --comment "netwire" -j ACCEPT
-A FORWARD -i usb0 -o enx1 -m comment --comment other -j ACCEPT
-A FORWARD -i docker0 -o eth0 -j ACCEPT
`
	got := parseLinks(out)
	want := []Link{{"eth0", "enx1"}, {"wlp4s0", "enx1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCanvasWire(t *testing.T) {
	c := newCanvas(7, 3)
	c.path(0, 0, 3, 6, 2, stText, 0)
	want := "───╮   \n   │   \n   ╰───"
	if got := stripANSI(c.String()); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if c.at(3, 1).wire != 0 {
		t.Fatal("lane cell should belong to wire 0")
	}
}

func TestCanvasCrossing(t *testing.T) {
	c := newCanvas(3, 3)
	c.hline(0, 2, 1, stText, -1)
	c.vline(1, 0, 2, stText, -1)
	if got := stripANSI(c.String()); got != " │ \n─┼─\n │ " {
		t.Fatalf("got\n%s", got)
	}
}

func testModel(t *testing.T) (*model, *Demo) {
	d := &Demo{}
	m := newModel(d, false)
	m.links = nil
	m.ifaces = map[string]Iface{}
	m.leftCol = []string{"eth0", "wlan0"}
	m.rightCol = []string{"enx1"}
	for _, n := range []string{"eth0", "wlan0", "enx1"} {
		m.ifaces[n] = Iface{Name: n, State: "up"}
	}
	m.focus = "eth0"
	return m, d
}

func run(t *testing.T, m *model, cmd tea.Cmd) {
	t.Helper()
	for cmd != nil {
		msg := cmd()
		switch msg := msg.(type) {
		case actionMsg:
			if msg.err != nil {
				t.Fatal(msg.err)
			}
			_, cmd = m.Update(msg)
		case linksMsg:
			m.links = msg.links
			cmd = nil
		default:
			cmd = nil
		}
	}
}

func TestKeyboardLink(t *testing.T) {
	m, d := testModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(tea.KeyMsg{Type: tea.KeyRight})
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	run(t, m, cmd)
	if want := []Link{{"eth0", "enx1"}}; !reflect.DeepEqual(d.links, want) {
		t.Fatalf("links %v, want %v", d.links, want)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	run(t, m, cmd)
	if len(d.links) != 0 {
		t.Fatalf("links %v, want none", d.links)
	}
}

func TestMouseDragLinkAndRightClickUnlink(t *testing.T) {
	m, d := testModel(t)
	m.View()

	lx, ly, _ := m.boxPos("wlan0")
	rx, ry, _ := m.boxPos("enx1")
	m.Update(tea.MouseMsg{X: rx + 3, Y: ry + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m.Update(tea.MouseMsg{X: rx - 5, Y: ry + 4, Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft})
	if !strings.Contains(stripANSI(m.View()), "●") {
		t.Fatal("drag wire should be drawn")
	}
	_, cmd := m.Update(tea.MouseMsg{X: lx + 3, Y: ly + 2, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})
	run(t, m, cmd)
	if want := []Link{{"wlan0", "enx1"}}; !reflect.DeepEqual(d.links, want) {
		t.Fatalf("links %v, want %v", d.links, want)
	}

	m.View()
	lane := x0 + boxW + 3
	_, cmd = m.Update(tea.MouseMsg{X: lane, Y: ly + 2 - 1, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	run(t, m, cmd)
	if len(d.links) != 0 {
		t.Fatalf("links %v, want none", d.links)
	}
}

func TestSameSideRefused(t *testing.T) {
	m, d := testModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	run(t, m, cmd)
	if len(d.links) != 0 || !strings.Contains(m.status, "left") {
		t.Fatalf("links %v status %q", d.links, m.status)
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	esc := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			esc = true
		case esc && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'):
			esc = false
		case !esc:
			b.WriteRune(r)
		}
	}
	return b.String()
}
