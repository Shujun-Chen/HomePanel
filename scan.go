package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/net/route"
)

var probePorts = []int{22, 53, 80, 443, 554, 1883, 5000, 5357, 7000, 8000, 8080, 8443, 8554, 32100, 37777, 62078, 9100}

type netInfo struct {
	Iface   string
	IP      string
	Gateway string
	IPNet   *net.IPNet
	Hosts   []string
}

func detectNetwork() (netInfo, error) {
	ni := netInfo{}
	out, err := exec.Command("route", "-n", "get", "default").Output()
	if err != nil {
		return ni, fmt.Errorf("route: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "gateway:") {
			ni.Gateway = strings.TrimSpace(strings.TrimPrefix(line, "gateway:"))
		}
		if strings.HasPrefix(line, "interface:") {
			ni.Iface = strings.TrimSpace(strings.TrimPrefix(line, "interface:"))
		}
	}
	if ni.Iface == "" {
		return ni, fmt.Errorf("无法确定默认网卡")
	}
	ifc, err := net.InterfaceByName(ni.Iface)
	if err != nil {
		return ni, err
	}
	addrs, err := ifc.Addrs()
	if err != nil {
		return ni, err
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		v4 := ipn.IP.To4()
		if v4 == nil {
			continue
		}
		ni.IP = v4.String()
		ni.IPNet = &net.IPNet{IP: v4.Mask(ipn.Mask), Mask: ipn.Mask}
		break
	}
	if ni.IP == "" || ni.IPNet == nil {
		return ni, fmt.Errorf("网卡 %s 没有 IPv4 地址", ni.Iface)
	}
	// enumerate hosts
	start := binary.BigEndian.Uint32(ni.IPNet.IP.To4())
	mask := binary.BigEndian.Uint32(ni.IPNet.Mask)
	network := start & mask
	broadcast := network | ^mask
	if broadcast <= network+1 {
		return ni, fmt.Errorf("网段 %s 没有可扫描的主机地址", ni.IPNet.String())
	}
	count := uint64(broadcast) - uint64(network) - 1
	if count > 1022 {
		count = 1022
	}
	for i := uint64(1); i <= count; i++ {
		ip := make(net.IP, 4)
		binary.BigEndian.PutUint32(ip, network+uint32(i))
		ni.Hosts = append(ni.Hosts, ip.String())
	}
	return ni, nil
}

var arpRe = regexp.MustCompile(`\(([0-9.]+)\) at ([0-9a-fA-F:]+)`)

func normalizeMAC(m string) string {
	parts := strings.Split(strings.ToLower(m), ":")
	if len(parts) != 6 {
		return m
	}
	for i, p := range parts {
		if len(p) == 1 {
			parts[i] = "0" + p
		}
	}
	return strings.Join(parts, ":")
}

func isLocallyAdministered(mac string) bool {
	parts := strings.Split(mac, ":")
	if len(parts) != 6 {
		return false
	}
	b, err := strconv.ParseUint(parts[0], 16, 8)
	if err != nil {
		return false
	}
	return b&0x02 != 0
}

func isUsableMAC(mac string) bool {
	if mac == "" || mac == "ff:ff:ff:ff:ff:ff" || mac == "00:00:00:00:00:00" {
		return false
	}
	parts := strings.Split(mac, ":")
	if len(parts) != 6 {
		return false
	}
	b, _ := strconv.ParseUint(parts[0], 16, 8)
	if b&0x01 == 1 { // multicast
		return false
	}
	return true
}

func readARP() map[string]string {
	if res := readARPNative(); len(res) > 0 {
		return res
	}
	return readARPText()
}

// readARPNative reads the kernel ARP cache (RTF_LLINFO entries) via the
// routing sysctl, so we do not depend on the arp(8) command's output.
func readARPNative() map[string]string {
	res := map[string]string{}
	rib, err := route.FetchRIB(syscall.AF_INET, syscall.NET_RT_FLAGS, syscall.RTF_LLINFO)
	if err != nil || len(rib) == 0 {
		return res
	}
	msgs, err := route.ParseRIB(syscall.NET_RT_FLAGS, rib)
	if err != nil {
		return res
	}
	for _, m := range msgs {
		rm, ok := m.(*route.RouteMessage)
		if !ok || rm.Flags&syscall.RTF_LLINFO == 0 {
			continue
		}
		ip, mac := "", ""
		for _, a := range rm.Addrs {
			switch v := a.(type) {
			case *route.Inet4Addr:
				if ip == "" {
					ip = net.IP(v.IP[:]).String()
				}
			case *route.LinkAddr:
				if len(v.Addr) == 6 && mac == "" {
					mac = normalizeMAC(net.HardwareAddr(v.Addr).String())
				}
			}
		}
		if ip != "" && mac != "" && isUsableMAC(mac) {
			res[ip] = mac
		}
	}
	return res
}

func readARPText() map[string]string {
	res := map[string]string{}
	out, err := exec.Command("/usr/sbin/arp", "-an").Output()
	if err != nil {
		return res
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		m := arpRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		ip, mac := m[1], normalizeMAC(m[2])
		if !isUsableMAC(mac) {
			continue
		}
		res[ip] = mac
	}
	return res
}

func pingOne(ip string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1700*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ping", "-c", "1", "-W", "600", "-t", "1", ip)
	return cmd.Run() == nil
}

func pingSweep(hosts []string) map[string]bool {
	online := map[string]bool{}
	var mu sync.Mutex
	sem := make(chan struct{}, 128)
	var wg sync.WaitGroup
	for _, ip := range hosts {
		wg.Add(1)
		sem <- struct{}{}
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			if pingOne(ip) {
				mu.Lock()
				online[ip] = true
				mu.Unlock()
			}
		}(ip)
	}
	wg.Wait()
	return online
}

func tcpProbe(ip string) []int {
	var ports []int
	for _, p := range probePorts {
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort(ip, strconv.Itoa(p)), 320*time.Millisecond)
		if err == nil {
			ports = append(ports, p)
			conn.Close()
		}
	}
	return ports
}

func tcpProbeAll(ips []string) map[string][]int {
	res := map[string][]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 96)
	for _, ip := range ips {
		wg.Add(1)
		sem <- struct{}{}
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			ports := tcpProbe(ip)
			if len(ports) > 0 {
				sort.Ints(ports)
				mu.Lock()
				res[ip] = ports
				mu.Unlock()
			}
		}(ip)
	}
	wg.Wait()
	return res
}

func hasPort(ports []int, p int) bool {
	for _, x := range ports {
		if x == p {
			return true
		}
	}
	return false
}

// ---- miio (Xiaomi LAN protocol) discovery hello on UDP/54321 ----

func miioProbe(ip string) (uint32, bool) {
	conn, err := net.DialTimeout("udp4", net.JoinHostPort(ip, "54321"), 400*time.Millisecond)
	if err != nil {
		return 0, false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(1200 * time.Millisecond))
	hello := make([]byte, 32)
	hello[0], hello[1], hello[2], hello[3] = 0x21, 0x31, 0x00, 0x20
	for i := 4; i < 32; i++ {
		hello[i] = 0xff
	}
	if _, err := conn.Write(hello); err != nil {
		return 0, false
	}
	buf := make([]byte, 256)
	n, err := conn.Read(buf)
	if err != nil || n < 32 {
		return 0, false
	}
	if buf[0] != 0x21 || buf[1] != 0x31 {
		return 0, false
	}
	return binary.BigEndian.Uint32(buf[8:12]), true
}

func miioProbeAll(ips []string) map[string]uint32 {
	res := map[string]uint32{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	// Bound concurrency the same way as the TCP probe so a large subnet does not
	// spawn hundreds of simultaneous UDP sockets.
	sem := make(chan struct{}, 64)
	for _, ip := range ips {
		wg.Add(1)
		sem <- struct{}{}
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			if id, ok := miioProbe(ip); ok {
				mu.Lock()
				res[ip] = id
				mu.Unlock()
			}
		}(ip)
	}
	wg.Wait()
	return res
}

// ---- SSDP / UPnP discovery ----

type ssdpHit struct {
	ST       string
	Location string
	Server   string
}

func ssdpDiscover() map[string][]ssdpHit {
	res := map[string][]ssdpHit{}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return res
	}
	defer conn.Close()
	msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: ssdp:all\r\n\r\n"
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	_, _ = conn.WriteToUDP([]byte(msg), dst)
	time.Sleep(150 * time.Millisecond)
	_, _ = conn.WriteToUDP([]byte(msg), dst)
	deadline := time.Now().Add(2300 * time.Millisecond)
	seen := map[string]map[string]bool{}
	buf := make([]byte, 4096)
	for {
		_ = conn.SetReadDeadline(deadline)
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		text := string(buf[:n])
		st := headerValue(text, "ST")
		if st == "" {
			st = headerValue(text, "NT")
		}
		loc := headerValue(text, "LOCATION")
		srv := headerValue(text, "SERVER")
		key := st + "|" + loc
		if seen[addr.IP.String()] == nil {
			seen[addr.IP.String()] = map[string]bool{}
		}
		if seen[addr.IP.String()][key] {
			continue
		}
		seen[addr.IP.String()][key] = true
		res[addr.IP.String()] = append(res[addr.IP.String()], ssdpHit{ST: st, Location: loc, Server: srv})
	}
	return res
}

func headerValue(text, key string) string {
	for _, line := range strings.Split(text, "\r\n") {
		if i := strings.IndexByte(line, ':'); i > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:i]), key) {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return ""
}

var (
	reFriendly  = regexp.MustCompile(`(?is)<friendlyName>(.*?)</friendlyName>`)
	reManufact  = regexp.MustCompile(`(?is)<manufacturer>(.*?)</manufacturer>`)
	reModelName = regexp.MustCompile(`(?is)<modelName>(.*?)</modelName>`)
	reModelDesc = regexp.MustCompile(`(?is)<modelDescription>(.*?)</modelDescription>`)
	reSerial    = regexp.MustCompile(`(?is)<serialNumber>(.*?)</serialNumber>`)
)

var plainClient = &http.Client{
	Timeout: 4500 * time.Millisecond,
	Transport: &http.Transport{
		Proxy:                 nil,
		DisableKeepAlives:     true,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
		ForceAttemptHTTP2:     false,
		ResponseHeaderTimeout: 3500 * time.Millisecond,
	},
}

func httpGet(url string, maxBytes int64) (int, http.Header, []byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("User-Agent", "homepanel/0.1 (local read-only probe)")
	resp, err := plainClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if rerr != nil && len(body) == 0 {
		return resp.StatusCode, resp.Header, body, rerr
	}
	return resp.StatusCode, resp.Header, body, nil
}

func fetchUPnP(loc string) *UPnPInfo {
	if loc == "" {
		return nil
	}
	_, _, body, err := httpGet(loc, 64*1024)
	if err != nil {
		return nil
	}
	info := &UPnPInfo{Location: loc}
	pick := func(re *regexp.Regexp) string {
		m := re.FindSubmatch(body)
		if m == nil {
			return ""
		}
		return strings.TrimSpace(string(m[1]))
	}
	info.FriendlyName = pick(reFriendly)
	info.Manufacturer = pick(reManufact)
	info.ModelName = pick(reModelName)
	info.ModelDesc = pick(reModelDesc)
	info.Serial = pick(reSerial)
	if info.FriendlyName == "" && info.ModelName == "" && info.Manufacturer == "" {
		return nil
	}
	return info
}

var reTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

var htmlKeywords = []struct{ key, label string }{
	{"中国电信", "中国电信页面"}, {"天翼", "天翼页面"}, {"中国移动", "中国移动页面"}, {"中国联通", "中国联通页面"},
	{"智能网关", "智能网关"}, {"光猫", "光猫页面"}, {"LuCI", "LuCI (OpenWrt)"}, {"OpenWrt", "OpenWrt"},
	{"Huawei", "Huawei 页面"}, {"RTSP", "RTSP 字样"}, {"IP Camera", "摄像头页面"}, {"NVR", "NVR 页面"}, {"DVR", "DVR 页面"},
	{"Petkit", "Petkit 页面"}, {"PETKIT", "Petkit 页面"}, {"小米", "小米页面"}, {"Xiaomi", "小米页面"}, {"米家", "米家页面"},
	{"login", "登录页"}, {"Login", "登录页"}, {"SSLHostIp", "Huawei ONT 风格登录页"}, {"IsMaintWan", "Huawei ONT 风格登录页"},
}

func httpFingerprint(ip string, ports []int) *HTTPInfo {
	for _, p := range []int{80, 8080, 8000, 443, 8443} {
		if !hasPort(ports, p) {
			continue
		}
		scheme := "http"
		if p == 443 || p == 8443 {
			scheme = "https"
		}
		url := fmt.Sprintf("%s://%s:%d/", scheme, ip, p)
		status, hdr, body, err := httpGet(url, 80*1024)
		if err != nil || status == 0 {
			continue
		}
		info := &HTTPInfo{Port: p, Scheme: scheme, Status: status, Server: hdr.Get("Server")}
		if m := reTitle.FindSubmatch(body); m != nil {
			info.Title = strings.TrimSpace(strings.Join(strings.Fields(string(m[1])), " "))
			if len(info.Title) > 80 {
				info.Title = info.Title[:80]
			}
		}
		text := string(body)
		for _, k := range htmlKeywords {
			if strings.Contains(text, k.key) {
				info.Hint = k.label
				break
			}
		}
		return info
	}
	return nil
}

// ---- classification ----

func addTag(d *Device, t string) {
	for _, x := range d.Tags {
		if x == t {
			return
		}
	}
	d.Tags = append(d.Tags, t)
}

func classifyDevice(d *Device, ni netInfo) {
	d.Category = "其他"
	d.Type = "未知设备"
	v := strings.ToLower(d.Vendor)
	title := ""
	hint := ""
	if d.HTTP != nil {
		title = d.HTTP.Title
		hint = d.HTTP.Hint
	}
	titleLower := strings.ToLower(title + " " + hint)

	switch {
	case d.IP == ni.IP:
		d.Category = "本机"
		d.Type = "本机（这台 Mac）"
		addTag(d, "本机")
		return
	case d.IP == ni.Gateway:
		d.Category = "网络设备"
		if title != "" {
			d.Type = "主路由 / 光猫 · " + title
		} else {
			d.Type = "主路由 / 光猫 · 网关"
		}
		addTag(d, "网关")
		return
	}

	has62078 := hasPort(d.Ports, 62078)
	hasAirplay := hasPort(d.Ports, 5000) || hasPort(d.Ports, 7000)

	switch {
	case strings.Contains(v, "xiaomi"):
		d.Category = "小米·米家"
		if d.Miio {
			d.Type = "小米 miio 协议设备（型号待确认）"
			addTag(d, "miio")
		} else {
			d.Type = "小米设备（可能是手机或生态链设备）"
		}
		addTag(d, "小米")
	case d.Miio && strings.Contains(v, "hualai"):
		d.Category = "小米·米家"
		d.Type = "小米 miio 设备 · 天津华来（小方摄像头代工，疑似小米摄像头）"
		addTag(d, "小米")
		addTag(d, "miio")
		addTag(d, "摄像头候选")
	case d.Miio:
		d.Category = "小米·米家"
		d.Type = "小米 miio 协议设备（型号待确认）"
		addTag(d, "小米")
		addTag(d, "miio")
	case strings.Contains(v, "huawei"):
		d.Category = "网络设备"
		if hasPort(d.Ports, 80) && strings.Contains(titleLower, "网关") {
			d.Type = "华为网络设备 · 智能网关"
		} else if hasPort(d.Ports, 80) {
			d.Type = "华为网络设备（疑似 AP / 子路由 / 扩展）"
		} else {
			d.Type = "华为网络设备"
		}
		addTag(d, "网络")
	case strings.Contains(titleLower, "智能网关") || strings.Contains(titleLower, "光猫") || strings.Contains(titleLower, "luci"):
		d.Category = "网络设备"
		d.Type = "网络设备 · " + firstNonEmpty(title, hint)
	case strings.Contains(v, "midea"):
		d.Category = "家电"
		d.Type = "美的空调"
		addTag(d, "美的")
	case strings.Contains(v, "roborock"):
		d.Category = "家电"
		d.Type = "石头扫地机器人"
	case strings.Contains(v, "nintendo"):
		d.Category = "游戏"
		d.Type = "任天堂 Switch"
	case strings.Contains(v, "tmall"):
		d.Category = "智能家居"
		d.Type = "天猫精灵 / 阿里智能设备"
	case strings.Contains(v, "hualai"):
		d.Category = "智能家居"
		d.Type = "华来科技设备（小米生态链 / 小方摄像头代工）— 疑似小米摄像头或小爱音箱"
		addTag(d, "小米生态链")
		addTag(d, "摄像头候选")
	case strings.Contains(v, "ai-link"):
		d.Category = "智能家居"
		d.Type = "IoT 设备（四川爱联 Wi-Fi 模块，常见于美的等家电）"
	case strings.Contains(v, "tuya"):
		d.Category = "智能家居"
		d.Type = "涂鸦生态智能设备（型号待确认）"
		addTag(d, "涂鸦")
	case strings.Contains(v, "zhen shi"):
		d.Category = "智能家居"
		d.Type = "IoT 设备（上海真识 OUI，常见于摄像头 / 智能家居代工）"
	case strings.Contains(v, "apple"):
		d.Category = "Apple / 个人设备"
		if has62078 && hasAirplay {
			d.Type = "Apple TV / HomePod（AirPlay + 隔空播放）"
			addTag(d, "Apple TV/HomePod")
		} else if has62078 {
			d.Type = "Apple 移动设备（iPhone / iPad）"
			addTag(d, "iPhone/iPad")
		} else if hasAirplay {
			d.Type = "Apple TV / HomePod（AirPlay）"
		} else {
			d.Type = "Apple 设备"
		}
	case d.Hostname != "" && (strings.HasPrefix(strings.ToLower(d.Hostname), "macbook") || strings.HasPrefix(strings.ToLower(d.Hostname), "imac") || strings.HasPrefix(strings.ToLower(d.Hostname), "mac-mini") || strings.HasPrefix(strings.ToLower(d.Hostname), "mac-studio")):
		d.Category = "Apple / 个人设备"
		d.Type = "Mac · " + d.Hostname
		addTag(d, "Mac")
	case d.RandomMAC:
		d.Category = "个人设备（随机 MAC）"
		d.Type = "私有 Wi-Fi 地址设备（手机 / 平板 / 笔记本等）"
		addTag(d, "随机 MAC")
	default:
		d.Category = "其他"
		d.Type = "未知设备"
	}
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// runScan performs a complete read-only LAN scan.
func runScan() *ScanResult {
	start := time.Now()
	res := &ScanResult{Time: start.Format("2006-01-02 15:04:05")}
	ni, err := detectNetwork()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Interface = ni.Iface
	res.LocalIP = ni.IP
	res.Subnet = ni.IPNet.String()
	res.Gateway = ni.Gateway

	online := pingSweep(ni.Hosts)
	arp := readARP()

	// collect known IPs: online, in ARP, within subnet
	devIPs := map[string]bool{}
	ipInSubnet := func(ip string) bool {
		p := net.ParseIP(ip)
		return p != nil && ni.IPNet.Contains(p)
	}
	for ip := range online {
		devIPs[ip] = true
	}
	for ip := range arp {
		if ipInSubnet(ip) {
			devIPs[ip] = true
		}
	}

	var wg sync.WaitGroup
	var tcpRes map[string][]int
	var miioRes map[string]uint32
	var ssdpRes map[string][]ssdpHit
	var mdnsRes []MdnsService

	// Start all network probes in parallel.
	ips := make([]string, 0, len(devIPs))
	for ip := range devIPs {
		ips = append(ips, ip)
	}
	sort.Slice(ips, func(i, j int) bool {
		a, _ := strconv.Atoi(strings.Split(ips[i], ".")[3])
		b, _ := strconv.Atoi(strings.Split(ips[j], ".")[3])
		return a < b
	})

	wg.Add(4)
	go func() { defer wg.Done(); tcpRes = tcpProbeAll(ips) }()
	go func() { defer wg.Done(); miioRes = miioProbeAll(ips) }()
	go func() { defer wg.Done(); ssdpRes = ssdpDiscover() }()
	go func() { defer wg.Done(); mdnsRes = mdnsDiscover(ni.Iface, 3500*time.Millisecond) }()
	wg.Wait()

	// refresh ARP after probes (TCP/miio generates ARP entries too)
	arp2 := readARP()
	for ip, mac := range arp2 {
		if ipInSubnet(ip) && !devIPs[ip] {
			// new host discovered only via ARP; still add
			devIPs[ip] = true
			arp[ip] = mac
		}
	}
	// add any IP that answered probes
	for ip := range tcpRes {
		devIPs[ip] = true
	}
	for ip := range miioRes {
		devIPs[ip] = true
	}
	// merge arp2 into arp
	for ip, mac := range arp2 {
		if ipInSubnet(ip) {
			arp[ip] = mac
		}
	}

	// mDNS IP → services/host
	mdnsByIP := map[string][]MdnsService{}
	for _, m := range mdnsRes {
		if m.IP != "" {
			mdnsByIP[m.IP] = append(mdnsByIP[m.IP], m)
		}
	}

	devs := make([]Device, 0, len(devIPs))
	for ip := range devIPs {
		d := Device{IP: ip}
		d.MAC = arp[ip]
		d.Online = online[ip]
		d.RandomMAC = isLocallyAdministered(d.MAC)
		if d.MAC != "" {
			d.Vendor = lookupOUI(d.MAC)
		}
		if d.RandomMAC {
			d.Vendor = "随机 MAC（本地管理地址）"
		}
		if d.Vendor == "" && d.MAC != "" {
			d.Vendor = "未知厂商"
		}
		d.Ports = tcpRes[ip]
		if id, ok := miioRes[ip]; ok {
			d.Miio = true
			d.MiioID = fmt.Sprintf("0x%08x", id)
		}
		if hits, ok := ssdpRes[ip]; ok {
			for _, h := range hits {
				if h.ST != "" {
					d.SSDP = appendUnique(d.SSDP, h.ST)
				}
				if h.Location != "" && d.UPnP == nil {
					d.UPnP = fetchUPnP(h.Location)
					if d.UPnP != nil {
						d.UPnP.Location = h.Location
					}
				}
			}
		}
		for _, m := range mdnsByIP[ip] {
			label := m.Instance
			if m.Port > 0 {
				label += fmt.Sprintf(" (%d)", m.Port)
			}
			d.MDNS = appendUnique(d.MDNS, m.Service+" · "+label)
			if d.Hostname == "" && m.Host != "" {
				d.Hostname = strings.TrimSuffix(m.Host, ".local")
			}
		}
		devs = append(devs, d)
	}
	// HTTP fingerprint for hosts with web ports (concurrently)
	var hwg sync.WaitGroup
	for i := range devs {
		if devs[i].Ports == nil {
			continue
		}
		hwg.Add(1)
		go func(i int) {
			defer hwg.Done()
			devs[i].HTTP = httpFingerprint(devs[i].IP, devs[i].Ports)
		}(i)
	}
	hwg.Wait()

	// hostname heuristics from mDNS (already set). classify
	for i := range devs {
		classifyDevice(&devs[i], ni)
	}

	// sort devices by IP last octet
	sort.Slice(devs, func(i, j int) bool {
		return ipLess(devs[i].IP, devs[j].IP)
	})
	// mDNS results come from map iteration; sort them so repeated scans are stable.
	sort.Slice(mdnsRes, func(i, j int) bool {
		a, b := mdnsRes[i], mdnsRes[j]
		if a.Service != b.Service {
			return a.Service < b.Service
		}
		if a.Instance != b.Instance {
			return a.Instance < b.Instance
		}
		return ipLess(a.IP, b.IP)
	})

	res.Devices = devs
	res.Mdns = mdnsRes
	// summary
	sum := Summary{Total: len(devs), Categories: map[string]int{}}
	for _, d := range devs {
		if d.Online {
			sum.Online++
		}
		if strings.Contains(d.Category, "小米") {
			sum.Xiaomi++
		}
		if d.Miio {
			sum.Miio++
		}
		sum.Categories[d.Category]++
	}
	sum.ScanSeconds = float64(time.Since(start).Milliseconds()) / 1000.0
	res.Summary = sum
	res.Notes = []string{
		"只读探测：ARP 表、ICMP ping、常见 TCP 端口连接测试、miio 发现握手（UDP 54321）、SSDP/UPnP、mDNS。",
		"不做登录、不猜密码、不做漏洞扫描；不发送任何设备信息到外网。",
		"厂商来自本地 IEEE OUI 数据库；随机 MAC 设备（本地管理地址）无法靠 OUI 判断厂商。",
	}
	return res
}

func appendUnique(xs []string, x string) []string {
	for _, v := range xs {
		if v == x {
			return xs
		}
	}
	return append(xs, x)
}

func ipLess(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	for i := 0; i < 4 && i < len(pa) && i < len(pb); i++ {
		ai, _ := strconv.Atoi(pa[i])
		bi, _ := strconv.Atoi(pb[i])
		if ai != bi {
			return ai < bi
		}
	}
	return a < b
}
