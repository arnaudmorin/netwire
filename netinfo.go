package main

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Iface struct {
	Name    string
	State   string
	IP      string
	Default bool
	RxRate  float64
	TxRate  float64
	rxBytes uint64
	txBytes uint64
	at      time.Time
}

var hiddenPrefixes = []string{"lo", "veth", "docker", "br-", "virbr"}

func hidden(name string) bool {
	for _, p := range hiddenPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func readSys(name, file string) string {
	b, err := os.ReadFile(filepath.Join("/sys/class/net", name, file))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readCounter(name, file string) uint64 {
	n, _ := strconv.ParseUint(readSys(name, "statistics/"+file), 10, 64)
	return n
}

func defaultRouteIface() string {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) > 7 && fields[1] == "00000000" && fields[7] == "00000000" {
			return fields[0]
		}
	}
	return ""
}

func ipv4(name string) string {
	ifc, err := net.InterfaceByName(name)
	if err != nil {
		return ""
	}
	addrs, _ := ifc.Addrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			return n.String()
		}
	}
	return ""
}

// listIfaces returns the visible interfaces plus any in keep, with rates
// computed against prev.
func listIfaces(showAll bool, keep map[string]bool, prev map[string]Iface) []Iface {
	ifcs, _ := net.Interfaces()
	def := defaultRouteIface()
	now := time.Now()
	seen := map[string]bool{}
	var out []Iface
	for _, ifc := range ifcs {
		seen[ifc.Name] = true
		if !showAll && hidden(ifc.Name) && !keep[ifc.Name] {
			continue
		}
		i := Iface{
			Name:    ifc.Name,
			State:   readSys(ifc.Name, "operstate"),
			IP:      ipv4(ifc.Name),
			Default: ifc.Name == def,
			rxBytes: readCounter(ifc.Name, "rx_bytes"),
			txBytes: readCounter(ifc.Name, "tx_bytes"),
			at:      now,
		}
		if p, ok := prev[ifc.Name]; ok {
			dt := now.Sub(p.at).Seconds()
			if dt < 0.5 {
				i.RxRate, i.TxRate = p.RxRate, p.TxRate
				i.rxBytes, i.txBytes, i.at = p.rxBytes, p.txBytes, p.at
			} else if i.rxBytes >= p.rxBytes && i.txBytes >= p.txBytes {
				i.RxRate = float64(i.rxBytes-p.rxBytes) / dt
				i.TxRate = float64(i.txBytes-p.txBytes) / dt
			}
		}
		out = append(out, i)
	}
	for name := range keep {
		if !seen[name] {
			out = append(out, Iface{Name: name, State: "missing"})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

func humanRate(r float64) string {
	units := []string{"B/s", "kB/s", "MB/s", "GB/s"}
	i := 0
	for r >= 1000 && i < len(units)-1 {
		r /= 1000
		i++
	}
	if i == 0 {
		return strconv.Itoa(int(r)) + " " + units[i]
	}
	return strconv.FormatFloat(r, 'f', 1, 64) + " " + units[i]
}
