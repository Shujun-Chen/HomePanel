# HomePanel — 家庭设备清单面板（只读原型）

Go 单二进制 + TypeScript 前端，只读探测家庭局域网（ARP / ICMP / 常见 TCP 端口 / miio 发现握手 / SSDP / mDNS / HTTP 首页标题），不做登录、不猜密码、不向外部发送设备信息。

## 运行

```bash
./bin/homepanel                  # 默认监听 127.0.0.1:8787，启动后自动扫描一次
# 浏览器打开 http://127.0.0.1:8787/
```

也可以从源码直接运行（无需先编译）：

```bash
go run . -addr 127.0.0.1:8787
```

参数：

- `-addr 127.0.0.1:8787` 监听地址（默认只绑本机回环，不建议改成 0.0.0.0）
- `-data ./data` 历史记录目录（首次 / 最近在线时间写入 seen.json）
- `-no-scan` 启动时不自动扫描

## 重新构建

需要 Go 1.26+，前端用 Bun 打包（产物已随仓库提供，只改后端时不需要重新打包前端）：

```bash
bun build web/src/main.ts --outfile web/dist/app.js --minify
cp web/src/style.css web/dist/style.css
cp web/src/index.html web/dist/index.html
go build -o bin/homepanel .
```

## 接口

- `GET /api/state` 返回最近一次扫描结果（启动扫描未完成时会等待）
- `POST /api/scan` 立即重新扫描（约 8 秒）
- `GET /api/health` 健康检查

## 说明

- 厂商来自本地内嵌的 IEEE OUI 数据库（`data/oui.json`，5.5 MB，随二进制 embed，查询不出网）。该文件来自 IEEE 公开的 OUI 注册表（https://standards-oui.ieee.org/oui/oui.csv 的派生数据），仅作厂商名查询；商标归各自持有人所有。
- `data/seen.json` 是运行时生成的本地历史记录（含设备 IP/MAC），已在 `.gitignore` 中排除，不会提交。
- `bin/` 是编译产物，同样不入库。
- 设备类型是推测结果；miio 设备的型号需 token 或米家 App 核对。
- 只读：不登录设备、不猜密码、不向外部发送设备信息。

## 许可

MIT
