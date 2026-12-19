# HomePanel

**只读的家庭局域网设备清单面板——Go 单二进制 + 内嵌 TypeScript 前端，列出局域网里有哪些设备并推断类型；不登录、不猜密码、不向外部发送任何信息。**

[English](README.md) | 中文

<p align="center">
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go" alt="Go 1.26+"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/badge/TypeScript-frontend-3178C6?style=flat-square&logo=typescript" alt="TypeScript"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/badge/platform-macOS%20LAN-lightgrey?style=flat-square&logo=apple" alt="macOS LAN"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-green?style=flat-square" alt="MIT License"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel"><img src="https://img.shields.io/github/stars/Shujun-Chen/HomePanel?style=flat-square&logo=github" alt="GitHub stars"></a>
  <a href="https://github.com/Shujun-Chen/HomePanel/commits/main"><img src="https://img.shields.io/github/last-commit/Shujun-Chen/HomePanel?style=flat-square" alt="最后提交"></a>
</p>

## 目录

- [为什么需要 HomePanel](#为什么需要-homepanel)
- [特性](#特性)
- [工作原理](#工作原理)
- [安装](#安装)
- [快速开始](#快速开始)
- [用法](#用法)
- [HTTP 接口](#http-接口)
- [配置](#配置)
- [数据文件](#数据文件)
- [FAQ](#faq)
- [Roadmap](#roadmap)
- [贡献](#贡献)
- [许可](#许可)
- [致谢](#致谢)

## 为什么需要 HomePanel

路由器后台只能看到一串 MAC 地址，你还是不知道哪个是电视、哪个是摄像头、哪个是自己的笔记本。HomePanel 会 ping 网段内所有地址、读 ARP 表、探测一小撮常见 TCP 端口、监听组播发现协议（SSDP/UPnP、mDNS、小米 miio 发现握手），并对有 Web 端口的设备抓取页面标题——然后把这些汇总到一个本地页面：厂商名来自内嵌的 IEEE OUI 注册表，设备类型是启发式推断并明确标为推测。

它刻意保持**只读**：不登录、不猜密码、不做漏洞扫描、不向外部发任何流量；默认只监听 `127.0.0.1`。

## 特性

- 🔎 **主机发现**：对本地子网做 ICMP ping 扫描（最多 1022 个地址），并读取内核 ARP 表，所以不回 ping 的设备也能发现。
- 🧾 **厂商查询**：每个 MAC 都到随二进制内嵌的 IEEE OUI 表（`data/oui.json`，54,799 条前缀）里匹配，查询不出网。
- 🔌 **端口探测**：对一小撮常见端口做 TCP 连接测试：`22, 53, 80, 443, 554, 1883, 5000, 5357, 7000, 8000, 8080, 8443, 8554, 32100, 37777, 62078, 9100`。
- 📡 **发现协议**：SSDP/UPnP（向 239.255.255.250:1900 发 `M-SEARCH` 并拉取 UPnP 设备描述）、mDNS（AirPlay、Google Cast、Matter、HomeKit、miio、打印机、NAS 等）、以及向 UDP/54321 发小米 **miio** 发现握手来标记 miio 协议设备。
- 🌐 **HTTP 指纹**：对有 Web 端口的设备抓取页面标题与 `Server` 头作为线索（路由器、NAS、摄像头 Web 界面等）。
- 🏷 **启发式分类**：综合厂商、mDNS 主机名、开放端口、UPnP 与 HTTP 线索给出分类（本机 / 网络设备 / 小米·米家 / 家电 / 游戏 / 智能家居 / Apple / 个人设备 / 个人设备（随机 MAC） / 其他）和标签（`miio`、`摄像头候选`、`网关`、`涂鸦`、`美的` 等），并明确标注为推测结果。
- 🕘 **历史记录**：按 MAC 记录首次发现 / 最近在线时间，存于 `data/seen.json`；主机名与 IP 跨扫描保留。
- 🖥 **单二进制、内嵌界面**：Go 二进制同时内嵌前端产物（`web/dist`）和 OUI 表，运行时除了数据目录不依赖任何外部文件。
- 🛡 **默认只绑回环**：监听 `127.0.0.1:8787`；服务没有鉴权，只适合本机访问。
- 💡 **后续接入提示**：界面里会说明需要 token 的 miio 设备、或走云端 API 的小佩设备可以怎么接入，但本工具本身不做这些操作。

## 工作原理

```text
 route -n get default ──► 默认网卡、本机 IP、子网、网关
        │
        ▼
 ICMP ping 扫描（并发）        ─┐
 读取 ARP 表（native / 文本）  ─┴─► 候选主机
        │
        ▼  所有探测并行进行
 ┌──── TCP 端口 ──── UDP/54321 miio 握手 ──── SSDP/UPnP ──── mDNS ────┐
 └──────────────────────────────┬────────────────────────────────────────┘
                                ▼
        OUI 厂商查询 ─► HTTP 标题指纹 ─► classifyDevice()
                                ▼
        ScanResult（设备、mdns、汇总、说明）─► /api/state ─► 内嵌前端页面
```

- `detectNetwork()` 执行 `route -n get default` 找到默认网卡和 IPv4 子网，然后枚举最多 1022 个主机地址。
- `pingSweep()` 以 128 并发做 ping；`readARP()`（优先原生 `sysctl` 路由表，失败回退文本解析）把不回 ping 的主机补进来。
- `tcpProbeAll()`、`miioProbeAll()`、`ssdpDiscover()`、`mdnsDiscover()` 并发执行；探测结束后再读一次 ARP，补上扫描过程中新出现的设备。
- `classifyDevice()` 赋分类、类型与标签；结果按 IP 排序并汇总。

## 安装

要求：macOS（用到 `route`、`ping`、`sysctl`），Go 1.26.4+（见 `go.mod`）；只有想重新打包前端时才需要 Bun。

```bash
git clone https://github.com/Shujun-Chen/HomePanel.git
cd HomePanel
go build -o bin/homepanel .
```

仓库不提交预编译二进制（`bin/` 已在 `.gitignore`），用上面的命令自行编译；前端产物和 OUI 表已随仓库提供，编译时内嵌进二进制。

## 快速开始

```bash
./bin/homepanel                  # 默认监听 127.0.0.1:8787，启动后自动扫描一次
open http://127.0.0.1:8787/
```

也可以直接从源码运行：

```bash
go run . -addr 127.0.0.1:8787
```

典型家庭网络下一次扫描约 8 秒；页面会等待启动扫描完成（`GET /api/state` 最多等 25 秒，仍为空则触发一次扫描）后渲染清单。在页面点「重新扫描」即可触发 `POST /api/scan`。

## 用法

```text
homepanel [-addr host:port] [-data dir] [-no-scan]
```

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-addr` | `127.0.0.1:8787` | 监听地址。请保持在回环地址——服务没有鉴权 |
| `-data` | `./data` | 历史记录文件（`seen.json`）所在目录，不存在会自动创建 |
| `-no-scan` | `false` | 启动时不自动扫描（首次访问 `/api/state` 或 `/api/scan` 时才扫描） |

### HTTP 接口

| 方法与路径 | 说明 |
|---|---|
| `GET /api/state` | 返回最近一次 `ScanResult` JSON。启动扫描还在跑时会等（最多 25 秒），仍为空则触发一次 |
| `POST /api/scan` | 同步执行一次新扫描并返回 `ScanResult`（其他方法返回 405） |
| `GET /api/health` | `{"ok": true}` |
| `GET /` | 内嵌的单页前端（`web/dist`） |

`ScanResult` 字段：`time`、`interface`、`localIp`、`subnet`、`gateway`、`gatewayMac`、`devices[]`、`mdns[]`、`summary{total,online,xiaomi,miio,categories,scanSeconds}`、`notes[]`、`error`。

`Device` 字段：`ip`、`mac`、`vendor`、`randomMac`、`hostname`、`type`、`category`、`tags`、`online`、`ports`、`miio`、`miioId`、`http{port,scheme,status,title,server,hint}`、`ssdp`、`upnp{friendlyName,manufacturer,modelName,modelDesc,serial,location}`、`mdns`、`note`、`firstSeen`、`lastSeen`、`lastOnline`。

## 配置

没有配置文件，行为由上面的命令行参数控制。

修改了 `web/src` 才需要重新打包前端：

```bash
bun build web/src/main.ts --outfile web/dist/app.js --minify
cp web/src/style.css web/dist/style.css
cp web/src/index.html web/dist/index.html
go build -o bin/homepanel .
```

## 数据文件

- `data/oui.json`：IEEE OUI 注册表派生表（MA-L / MA-M / MA-S 分配前缀十六进制 → 厂商名与公开通信地址），随仓库提供并在编译时内嵌进二进制。
- `data/seen.json`：服务运行时写入的历史记录（每个 MAC 的首次/最近发现时间、最近 IP、厂商、类型、主机名）。**已在 `.gitignore` 中排除**，它描述的是你自己的网络，不要提交。

## FAQ

**HomePanel 会登录设备或尝试默认密码吗？** 不会。它只做只读探测：ping、TCP 连接、一次 miio 发现握手、SSDP/mDNS 组播，以及对 `/` 的 HTTP GET 取页面标题。
**为什么有些设备显示「随机 MAC（本地管理地址）」？** 现代手机和笔记本会使用私有 Wi-Fi 地址，本地管理位被置位，因此 OUI 无法判断厂商。
**为什么同一个设备时有时无、或者出现两个？** 历史按 MAC 记录；会轮换 MAC 的设备会被当作新设备。
**为什么看不到小米 miio 设备的型号？** miio 设备的型号与属性需要设备 token（在米家 App 里取）；HomePanel 只发发现握手并把它标记为 miio 设备。
**为什么默认只监听 127.0.0.1？** 因为服务没有鉴权。把 `-addr` 改成 `0.0.0.0` 后，局域网里任何人都能看到你的设备清单。
**能在 Linux 上跑吗？** 目前面向 macOS（用 `route -n get default` 和 `sysctl` 读 ARP 表），其他平台未支持。

## Roadmap

以下只是想法，不是承诺：

- [ ] 可选：用户自行提供 token 时读取 miio 设备属性
- [ ] 在界面里把清单导出为 JSON / CSV
- [ ] 可配置的探测端口列表
- [ ] 支持 Linux（netlink ARP 表、`ip route`）

## 贡献

欢迎提 Issue 和 PR。提交前请跑 `go build ./...`，不要提交 `data/seen.json` 或 `bin/`，也不要加入登录/猜密码/漏洞利用功能——只读是本项目的核心约定。贡献按 MIT 许可授权。

## 许可

[MIT](LICENSE) © 2026 heyMerlin

## 致谢

- IEEE [OUI 注册表](https://standards-oui.ieee.org/oui/oui.csv)：公开的厂商前缀数据；商标归各自持有人所有。
- [Go](https://go.dev) 标准库、[`golang.org/x/net/route`](https://pkg.go.dev/golang.org/x/net/route)（读取路由表）与 [Bun](https://bun.sh)（打包前端）。
