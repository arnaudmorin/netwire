# netwire

A terminal UI to share an uplink with other interfaces (NAT), by drawing
wires between them.

```
 ╭──────────────────╮              ╭──────────────────╮
 │ ● wlp4s0         │              │ ● enx5ab608cc3fe6│
 │ 10.42.0.1/24     ├─────────────▶┤ 192.168.42.17/24 │
 │ ↓ 12 kB/s ↑ 3 kB │              │ ↓ 3 kB/s ↑ 12 kB │
 ╰──────────────────╯              ╰──────────────────╯
```

## Build

    make            # builds ./netwire
    make install    # installs into $GOBIN (or $GOPATH/bin)
    make test

sudo does not search `$GOPATH/bin`, so after `make install` run it with
`sudo $(which netwire)`.

## Run

    sudo ./netwire          # changes iptables
    ./netwire -demo         # try it without root, nothing is changed
    ./netwire -all          # also show lo, docker, veth and bridges

LAN interfaces are on the left, uplinks on the right. A wire from a LAN
interface to an uplink adds, tagged with the comment `netwire`:

    iptables -t nat -I POSTROUTING -o UPLINK -j MASQUERADE
    iptables -I FORWARD -i LAN -o UPLINK -j ACCEPT
    iptables -I FORWARD -i UPLINK -o LAN -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT

and turns on `net.ipv4.ip_forward`. Its previous value is saved in
`/run/netwire.ip_forward` and restored when the last wire is removed.

## Traffic

Dots move along each wire: magenta dots go toward the uplink (sent by the
LAN), cyan dots go toward the LAN (received by it). The busier the link,
the closer the dots. Rates are read from the LAN interface.

## Keys and mouse

| Action          | Mouse                         | Keyboard                         |
|-----------------|-------------------------------|----------------------------------|
| link            | drag a box onto another       | enter on one box, enter on other |
| select a wire   | click it                      | tab / shift+tab                  |
| unlink          | right-click a wire            | select it, then d                |
| move focus      | click a box                   | arrows or hjkl                   |
| swap a box side |                               | m                                |
| show all        |                               | a                                |
| quit            |                               | q                                |
