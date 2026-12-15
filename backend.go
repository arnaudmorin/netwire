package main

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// Tag is shared with router.sh so both tools see each other's rules.
const Tag = "router.sh"

const forwardState = "/run/router.sh.ip_forward"

type Link struct {
	LAN    string
	Uplink string
}

type Backend interface {
	Links() ([]Link, error)
	Link(l Link) error
	Unlink(l Link) error
}

type IPTables struct {
	bin string
}

func NewIPTables() *IPTables {
	bin, err := exec.LookPath("iptables")
	if err != nil {
		bin = "/usr/sbin/iptables"
	}
	return &IPTables{bin: bin}
}

func (t *IPTables) run(args ...string) (string, error) {
	out, err := exec.Command(t.bin, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("iptables %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

type rule struct {
	table string
	chain string
	spec  []string
}

func (r rule) args(op string) []string {
	a := []string{"-t", r.table, op, r.chain}
	a = append(a, r.spec...)
	return append(a, "-m", "comment", "--comment", Tag)
}

func masquerade(uplink string) rule {
	return rule{"nat", "POSTROUTING", []string{"-o", uplink, "-j", "MASQUERADE"}}
}

func forwardRules(l Link) []rule {
	return []rule{
		{"filter", "FORWARD", []string{"-i", l.LAN, "-o", l.Uplink, "-j", "ACCEPT"}},
		{"filter", "FORWARD", []string{"-i", l.Uplink, "-o", l.LAN, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"}},
	}
}

func (t *IPTables) exists(r rule) bool {
	_, err := t.run(r.args("-C")...)
	return err == nil
}

func (t *IPTables) ensure(r rule) error {
	if t.exists(r) {
		return nil
	}
	_, err := t.run(r.args("-I")...)
	return err
}

func (t *IPTables) remove(r rule) error {
	for t.exists(r) {
		if _, err := t.run(r.args("-D")...); err != nil {
			return err
		}
	}
	return nil
}

func (t *IPTables) Links() ([]Link, error) {
	out, err := t.run("-t", "filter", "-S", "FORWARD")
	if err != nil {
		return nil, err
	}
	return parseLinks(out), nil
}

// parseLinks finds "-i LAN -o UPLINK ... -j ACCEPT" rules carrying our tag,
// skipping the conntrack return rules.
func parseLinks(out string) []Link {
	seen := map[Link]bool{}
	var links []Link
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, Tag) || strings.Contains(line, "state") {
			continue
		}
		f := strings.Fields(line)
		var l Link
		for i := 0; i+1 < len(f); i++ {
			switch f[i] {
			case "-i":
				l.LAN = f[i+1]
			case "-o":
				l.Uplink = f[i+1]
			}
		}
		if l.LAN != "" && l.Uplink != "" && !seen[l] {
			seen[l] = true
			links = append(links, l)
		}
	}
	sort.Slice(links, func(a, b int) bool {
		if links[a].LAN != links[b].LAN {
			return links[a].LAN < links[b].LAN
		}
		return links[a].Uplink < links[b].Uplink
	})
	return links
}

func (t *IPTables) Link(l Link) error {
	if l.LAN == l.Uplink {
		return fmt.Errorf("cannot link %s to itself", l.LAN)
	}
	if err := t.ensure(masquerade(l.Uplink)); err != nil {
		return err
	}
	for _, r := range forwardRules(l) {
		if err := t.ensure(r); err != nil {
			return err
		}
	}
	return enableForwarding()
}

func (t *IPTables) Unlink(l Link) error {
	for _, r := range forwardRules(l) {
		if err := t.remove(r); err != nil {
			return err
		}
	}
	links, err := t.Links()
	if err != nil {
		return err
	}
	used := false
	for _, o := range links {
		if o.Uplink == l.Uplink {
			used = true
		}
	}
	if !used {
		if err := t.remove(masquerade(l.Uplink)); err != nil {
			return err
		}
	}
	if len(links) == 0 {
		return restoreForwarding()
	}
	return nil
}

const forwardSysctl = "/proc/sys/net/ipv4/ip_forward"

func enableForwarding() error {
	if _, err := os.Stat(forwardState); os.IsNotExist(err) {
		cur, err := os.ReadFile(forwardSysctl)
		if err != nil {
			return err
		}
		if err := os.WriteFile(forwardState, cur, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(forwardSysctl, []byte("1\n"), 0o644)
}

func restoreForwarding() error {
	prev, err := os.ReadFile(forwardState)
	if err != nil {
		return nil
	}
	if err := os.WriteFile(forwardSysctl, prev, 0o644); err != nil {
		return err
	}
	return os.Remove(forwardState)
}

// Demo keeps links in memory, to try the UI without root.
type Demo struct {
	links []Link
}

func (d *Demo) Links() ([]Link, error) {
	return append([]Link(nil), d.links...), nil
}

func (d *Demo) Link(l Link) error {
	if l.LAN == l.Uplink {
		return fmt.Errorf("cannot link %s to itself", l.LAN)
	}
	for _, o := range d.links {
		if o == l {
			return nil
		}
	}
	d.links = append(d.links, l)
	return nil
}

func (d *Demo) Unlink(l Link) error {
	for i, o := range d.links {
		if o == l {
			d.links = append(d.links[:i], d.links[i+1:]...)
			return nil
		}
	}
	return nil
}
