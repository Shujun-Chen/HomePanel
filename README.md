# HomePanel

**A read-only home LAN device inventory — one Go binary + an embedded TypeScript UI that lists what is on your local network and guesses what each device is, without logging in, guessing passwords, or sending anything to the internet.**

一个只读的家庭局域网设备清单面板：Go 单二进制 + 内嵌 TypeScript 前端，探测局域网里有哪些设备并推断类型；不登录、不猜密码、不向外部发送任何信息。

<p align="center">
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go" alt="Go 1.26+"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/badge/TypeScript-frontend-3178C6?style=flat-square&logo=typescript" alt="TypeScript"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/badge/platform-macOS%20LAN-lightgrey?style=flat-square&logo=apple" alt="macOS LAN"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-green?style=flat-square" alt="MIT License"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/github/stars/Shujun-Chen/HomePanel?style=flat-square&logo=github" alt="GitHub stars"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel/commits/main"><img src="https://img.shields.io/github/last-commit/Shujun-Chen/HomePanel?style=flat-square" alt="Last commit"></a>
</p>

English | [中文](README.zh-CN.md)

## Table of Contents

- [Why HomePanel](#why-homepanel)
- [Features](#features)
- [How it works](#how-it-works)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [Usage](#usage)
- [HTTP API](#http-api)
- [Configuration](#configuration)
- [Data files](#data-files)
- [FAQ](#faq)
- [Roadmap](#roadmap)
- [Contributing](#contributing)
- [License](#license)
- [Acknowledgements](#acknowledgements)

## Why HomePanel

Routers show a list of MAC addresses; you still do not know which one is the TV, the camera, or your laptop. HomePanel pings every address in your subnet, reads the ARP table, probes a small set of common TCP ports, listens for multicast discovery protocols (SSDP/UPnP, mDNS, Xiaomi miio) and fetches the title of web pages on web ports — then puts everything on one local page with a vendor name from the IEEE OUI registry and a best-guess device type.

It is deliberately **read-only**: no logins, no password guessing, no vulnerability scanning, no outbound traffic. It binds to `127.0.0.1` by default.

## Features

- 🔎 **Host discovery** — ICMP ping sweep of the local /24-style subnet (up to 1022 hosts) plus the kernel ARP table, so devices that do not answer ping still show up.
- 🧾 **Vendor lookup** — every MAC is matched against a bundled IEEE OUI table (`data/oui.json`, 54,799 prefixes) embedded into the binary; lookups never leave the machine.
- 🔌 **Port probe** — TCP connect test on a small set of common ports: `22, 53, 80, 443, 554, 1883, 5000, 5357, 7000, 8000, 8080, 8443, 8554, 32100, 37777, 62078, 9100`.
- 📡 **Discovery protocols** — SSDP/UPnP (`M-SEARCH` on 239.255.255.250:1900, UPnP device description), mDNS (AirPlay, Google Cast, Matter, HomeKit, miio, printers, NAS and more), and a Xiaomi **miio** discovery hello on UDP/54321 to flag miio-protocol devices.
- 🌐 **HTTP fingerprint** — for hosts with web ports, fetches the page title and `Server` header as a hint (e.g. router, NAS, camera web UI).
- 🏷 **Heuristic classification** — vendor, hostname from mDNS, open ports, UPnP and HTTP hints are combined into a category (本机 / 网络设备 / 小米·米家 / 家电 / 游戏 / 智能家居 / Apple / 个人设备 / 个人设备（随机 MAC） / 其他) plus tags such as `miio`, `摄像头候选`, `网关`, `涂鸦`, `美的`; everything is labelled as a guess.
- 🕘 **History** — first-seen / last-online timestamps per MAC are stored in `data/seen.json`; hostnames and IPs are remembered across scans.
- 🖥 **One binary, embedded UI** — the Go binary embeds both the frontend bundle (`web/dist`) and the OUI table, so there is no runtime file dependency beyond the data directory.
- 🛡 **Loopback by default** — listens on `127.0.0.1:8787`; there is no authentication, so it is meant to stay local.
- 💡 **Next-step hints** — the UI notes how devices that need a token (miio) or a cloud API (Petkit) could be integrated; none of that is performed by this tool.

## How it works

```text
 route -n get default ──► interface, local IP, subnet, gateway
        │
        ▼
 ping sweep (ICMP, parallel)  ─┐
 ARP table read (native/text)  ─┴─► candidate hosts
        │
        ▼  all probes run in parallel
 ┌──── TCP ports ──── UDP/54321 miio hello ──── SSDP/UPnP ──── mDNS ────┐
 └──────────────────────────────┬────────────────────────────────────────┘
                                ▼
        OUI vendor lookup ─► HTTP title fingerprint ─► classifyDevice()
                                ▼
        ScanResult (devices, mdns, summary, notes) ─► /api/state  ─► embedded web UI
```

- `detectNetwork()` runs `route -n get default` to find the default interface and IPv4 subnet, then enumerates up to 1022 host addresses.
- `pingSweep()` pings with a 128-way concurrency limit; `readARP()` (native `sysctl` route table, with text fallback) adds hosts that did not answer ping.
- `tcpProbeAll()`, `miioProbeAll()`, `ssdpDiscover()` and `mdnsDiscover()` run concurrently; ARP is read again after probing to catch hosts that appeared during the scan.
- `classifyDevice()` assigns category, type and tags; results are sorted by IP and summarised.

## Installation

Requirements: macOS (uses `route`, `ping`, `sysctl`), Go 1.26.4+ (as declared in `go.mod`), Bun only if you want to rebuild the frontend.

```bash
git clone https://github.com/Shujun-Chen/HomePanel.git
cd HomePanel
go build -o bin/homepanel .
```

No prebuilt binary is committed (`bin/` is gitignored); build it yourself with the command above. The frontend bundle and the OUI table are already in the repo and are embedded at build time.

## Quick Start

```bash
./bin/homepanel                  # listens on 127.0.0.1:8787, starts one scan automatically
open http://127.0.0.1:8787/
```

Or run straight from source:

```bash
go run . -addr 127.0.0.1:8787
```

A scan takes roughly 8 seconds in a typical home network; the page waits for the startup scan (`GET /api/state` blocks until it is done or 25 s elapse) and then renders the inventory. Click **重新扫描** in the page to trigger `POST /api/scan`.

## Usage

```text
homepanel [-addr host:port] [-data dir] [-no-scan]
```

| Flag | Default | Description |
|---|---|---|
| `-addr` | `127.0.0.1:8787` | Listen address. Keep it on loopback — the server has no authentication |
| `-data` | `./data` | Directory for the history file (`seen.json`); created if missing |
| `-no-scan` | `false` | Do not start a scan on launch (the first `/api/state` or `/api/scan` triggers one) |

### HTTP API

| Method & path | Description |
|---|---|
| `GET /api/state` | Returns the latest `ScanResult` JSON. If the startup scan is still running it waits up to 25 s, then triggers one if still empty |
| `POST /api/scan` | Runs a new scan synchronously and returns the `ScanResult` (other methods get 405) |
| `GET /api/health` | `{"ok": true}` |
| `GET /` | The embedded single-page UI (`web/dist`) |

`ScanResult` fields: `time`, `interface`, `localIp`, `subnet`, `gateway`, `gatewayMac`, `devices[]`, `mdns[]`, `summary{total,online,xiaomi,miio,categories,scanSeconds}`, `notes[]`, `error`.

`Device` fields: `ip`, `mac`, `vendor`, `randomMac`, `hostname`, `type`, `category`, `tags`, `online`, `ports`, `miio`, `miioId`, `http{port,scheme,status,title,server,hint}`, `ssdp`, `upnp{friendlyName,manufacturer,modelName,modelDesc,serial,location}`, `mdns`, `note`, `firstSeen`, `lastSeen`, `lastOnline`.

## Configuration

There are no config files. Behaviour is controlled by the flags above.

Rebuilding the frontend (only needed if you change `web/src`):

```bash
bun build web/src/main.ts --outfile web/dist/app.js --minify
cp web/src/style.css web/dist/style.css
cp web/src/index.html web/dist/index.html
go build -o bin/homepanel .
```

## Data files

- `data/oui.json` — IEEE OUI registry derived table (ma-L / ma-M / ma-S assignment hex → vendor name and public postal address). Shipped in the repo and embedded into the binary.
- `data/seen.json` — runtime history written by the server (first/last seen time per MAC, last IP, vendor, type, hostname). **Gitignored**, contains data about your own network — never commit it.

## FAQ

**Does HomePanel log in to any device or try default passwords?** No. It only performs read-only probes: ping, TCP connect, one miio discovery hello, SSDP/mDNS multicast, and an HTTP GET of `/` for the title.
**Why do some devices show "随机 MAC（本地管理地址）"?** Modern phones and laptops use private Wi-Fi addresses; the locally-administered bit is set, so the OUI cannot identify the vendor.
**Why do two devices with the same MAC appear or disappear?** History is keyed by MAC; a device that rotates its MAC is treated as a new device.
**Why can't it show the model of a Xiaomi miio device?** miio device models and properties require the device token (from the Mi Home app); HomePanel only sends the discovery hello and flags the device as miio.
**Why does it only listen on 127.0.0.1?** Because there is no authentication. If you change `-addr` to `0.0.0.0`, anyone on your LAN can read your device inventory.
**Can I run it on Linux?** It is written for macOS (uses `route -n get default` and `sysctl` for the ARP table); other platforms are not supported.

## Roadmap

Ideas, not commitments:

- [ ] Optional nice-to-have: read miio device properties when a token is supplied by the user
- [ ] Export the inventory as JSON / CSV from the UI
- [ ] Configurable probe port list
- [ ] Linux support (netlink ARP table, `ip route`)

## Contributing

Issues and pull requests are welcome. Run `go build ./...` before opening a PR, do not commit `data/seen.json` or `bin/`, and do not add any login/password/exploit features — the read-only guarantee is the core of the project. Contributions are licensed under MIT.

## License

[MIT](LICENSE) © 2026 heyMerlin

## Acknowledgements

- IEEE [OUI registry](https://standards-oui.ieee.org/oui/oui.csv) for the public vendor prefix data; trademarks belong to their respective owners.
- The [Go](https://go.dev) standard library, [`golang.org/x/net/route`](https://pkg.go.dev/golang.org/x/net/route) for reading the routing table, and [Bun](https://bun.sh) for bundling the frontend.
