package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	demo := flag.Bool("demo", false, "keep links in memory instead of changing iptables (no root needed)")
	all := flag.Bool("all", false, "also show lo, docker, veth and bridge interfaces")
	flag.Parse()

	var b Backend = NewIPTables()
	if *demo {
		b = &Demo{}
	} else if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "netwire changes iptables and needs root: run it with sudo, or use -demo")
		os.Exit(1)
	}

	p := tea.NewProgram(newModel(b, *all), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
