package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const (
	up = 1 << iota
	down
	left
	right
)

var lineRunes = map[int]rune{
	up: '│', down: '│', up | down: '│',
	left: '─', right: '─', left | right: '─',
	down | right: '╭', down | left: '╮', up | right: '╰', up | left: '╯',
	up | down | right: '├', up | down | left: '┤',
	down | left | right: '┬', up | left | right: '┴',
	up | down | left | right: '┼',
}

type cell struct {
	r     rune
	mask  int
	style lipgloss.Style
	wire  int
}

type canvas struct {
	w, h  int
	cells [][]cell
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, cells: make([][]cell, h)}
	for y := range c.cells {
		c.cells[y] = make([]cell, w)
		for x := range c.cells[y] {
			c.cells[y][x].wire = -1
		}
	}
	return c
}

func (c *canvas) at(x, y int) *cell {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return nil
	}
	return &c.cells[y][x]
}

func (c *canvas) text(x, y int, s string, st lipgloss.Style) {
	for _, r := range s {
		if p := c.at(x, y); p != nil {
			p.r = r
			p.style = st
		}
		x++
	}
}

func (c *canvas) addMask(x, y, m int, st lipgloss.Style, wire int) {
	if p := c.at(x, y); p != nil {
		p.mask |= m
		p.style = st
		if wire >= 0 {
			p.wire = wire
		}
	}
}

func (c *canvas) hline(x1, x2, y int, st lipgloss.Style, wire int) {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	for x := x1; x <= x2; x++ {
		m := 0
		if x > x1 {
			m |= left
		}
		if x < x2 {
			m |= right
		}
		c.addMask(x, y, m, st, wire)
	}
}

func (c *canvas) vline(x, y1, y2 int, st lipgloss.Style, wire int) {
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	for y := y1; y <= y2; y++ {
		m := 0
		if y > y1 {
			m |= up
		}
		if y < y2 {
			m |= down
		}
		c.addMask(x, y, m, st, wire)
	}
}

// path draws a wire: across to lane x, along the lane, then across to the end.
func (c *canvas) path(x1, y1, lane, x2, y2 int, st lipgloss.Style, wire int) {
	c.hline(x1, lane, y1, st, wire)
	c.vline(lane, y1, y2, st, wire)
	c.hline(lane, x2, y2, st, wire)
}

func (c *canvas) box(x, y, w, h int, st lipgloss.Style) {
	c.hline(x, x+w-1, y, st, -1)
	c.hline(x, x+w-1, y+h-1, st, -1)
	c.vline(x, y, y+h-1, st, -1)
	c.vline(x+w-1, y, y+h-1, st, -1)
}

func (c *canvas) String() string {
	var b strings.Builder
	for y, row := range c.cells {
		var run strings.Builder
		var cur lipgloss.Style
		flush := func() {
			if run.Len() > 0 {
				b.WriteString(cur.Render(run.String()))
				run.Reset()
			}
		}
		for x, p := range row {
			r := p.r
			if r == 0 {
				r = lineRunes[p.mask]
			}
			if r == 0 {
				r = ' '
			}
			if x > 0 && !sameStyle(p.style, cur) {
				flush()
			}
			cur = p.style
			run.WriteRune(r)
		}
		flush()
		if y < len(c.cells)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func sameStyle(a, b lipgloss.Style) bool {
	return a.GetForeground() == b.GetForeground() && a.GetBold() == b.GetBold() && a.GetFaint() == b.GetFaint()
}
