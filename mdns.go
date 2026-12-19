package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

var mdnsQueryTypes = []string{
	"_services._dns-sd._udp.local",
	"_http._tcp.local", "_https._tcp.local", "_airplay._tcp.local", "_raop._tcp.local",
	"_hap._tcp.local", "_googlecast._tcp.local", "_matter._tcp.local", "_miio._udp.local",
	"_esphomelib._tcp.local", "_smb._tcp.local", "_ipp._tcp.local", "_printer._tcp.local",
	"_ssh._tcp.local", "_sftp-ssh._tcp.local", "_companion-link._tcp.local", "_workstation._tcp.local",
	"_sleep-proxy._udp.local", "_meshcop._udp.local", "_spotify-connect._tcp.local",
	"_amzn-wplay._tcp.local", "_touch-able._tcp.local", "_dmap._tcp.local", "_homekit._tcp.local",
	"_airport._tcp.local", "_music._tcp.local", "_hue._tcp.local", "_scanner._tcp.local",
	"_privet._tcp.local", "_coap._udp.local", "_miot._tcp.local", "_api._tcp.local",
	"_http._udp.local", "_workstation._tcp.local", "_afpovertcp._tcp.local",
}

type dnsRR struct {
	name  string
	rtype uint16
	ttl   uint32
	// PTR
	target string
	// SRV
	port uint16
	// TXT
	txt string
	// A
	ip string
}

func encodeDNSName(name string) []byte {
	var b []byte
	for _, lab := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if lab == "" {
			continue
		}
		if len(lab) > 63 {
			lab = lab[:63]
		}
		b = append(b, byte(len(lab)))
		b = append(b, lab...)
	}
	return append(b, 0)
}

func buildMdnsQuery(qtype string) []byte {
	msg := make([]byte, 12, 128)
	binary.BigEndian.PutUint16(msg[4:6], 1) // QDCOUNT
	msg = append(msg, encodeDNSName(qtype)...)
	msg = append(msg, 0, 12)   // QTYPE PTR
	msg = append(msg, 0x80, 1) // QCLASS IN + QU (unicast response requested)
	return msg
}

func readName(msg []byte, off int) (string, int, error) {
	var labels []string
	end := off
	jumped := false
	for steps := 0; steps < 128; steps++ {
		if off < 0 || off >= len(msg) {
			return "", 0, errors.New("name overflow")
		}
		l := int(msg[off])
		if l == 0 {
			if !jumped {
				end = off + 1
			}
			return strings.Join(labels, "."), end, nil
		}
		if l&0xc0 == 0xc0 {
			if off+1 >= len(msg) {
				return "", 0, errors.New("bad pointer")
			}
			ptr := int(binary.BigEndian.Uint16(msg[off:off+2]) & 0x3fff)
			if !jumped {
				end = off + 2
				jumped = true
			}
			off = ptr
			continue
		}
		if off+1+l > len(msg) {
			return "", 0, errors.New("bad label")
		}
		labels = append(labels, string(msg[off+1:off+1+l]))
		off += 1 + l
	}
	return "", 0, errors.New("too many jumps")
}

func parseDNS(msg []byte, out *[]dnsRR) {
	if len(msg) < 12 {
		return
	}
	qd := int(binary.BigEndian.Uint16(msg[4:6]))
	an := int(binary.BigEndian.Uint16(msg[6:8]))
	ns := int(binary.BigEndian.Uint16(msg[8:10]))
	ar := int(binary.BigEndian.Uint16(msg[10:12]))
	off := 12
	var err error
	for i := 0; i < qd; i++ {
		_, off, err = readName(msg, off)
		if err != nil || off+4 > len(msg) {
			return
		}
		off += 4
	}
	total := an + ns + ar
	if total > 512 {
		return
	}
	for i := 0; i < total; i++ {
		name, noff, err := readName(msg, off)
		if err != nil || noff+10 > len(msg) {
			return
		}
		rr := dnsRR{name: name}
		rr.rtype = binary.BigEndian.Uint16(msg[noff : noff+2])
		// class 2 bytes at noff+2
		rr.ttl = binary.BigEndian.Uint32(msg[noff+4 : noff+8])
		rdlen := int(binary.BigEndian.Uint16(msg[noff+8 : noff+10]))
		rdoff := noff + 10
		if rdoff+rdlen > len(msg) {
			return
		}
		switch rr.rtype {
		case 12: // PTR
			rr.target, _, _ = readName(msg, rdoff)
		case 33: // SRV
			if rdlen >= 6 {
				rr.port = binary.BigEndian.Uint16(msg[rdoff+4 : rdoff+6])
				rr.target, _, _ = readName(msg, rdoff+6)
			}
		case 16: // TXT
			var sb strings.Builder
			p := rdoff
			for p < rdoff+rdlen {
				l := int(msg[p])
				if p+1+l > rdoff+rdlen {
					break
				}
				if sb.Len() > 0 {
					sb.WriteByte(' ')
				}
				sb.Write(msg[p+1 : p+1+l])
				p += 1 + l
			}
			rr.txt = sb.String()
		case 1: // A
			if rdlen == 4 {
				rr.ip = net.IP(msg[rdoff : rdoff+4]).String()
			}
		}
		*out = append(*out, rr)
		off = rdoff + rdlen
	}
}

func splitInstance(full string) (instance, service string) {
	full = strings.TrimSuffix(full, ".")
	parts := strings.Split(full, ".")
	for i := 0; i < len(parts); i++ {
		if parts[i] == "_tcp" || parts[i] == "_udp" {
			if i >= 1 {
				service = parts[i-1] + "." + parts[i] + ".local"
				instance = strings.Join(parts[:i-1], ".")
				return
			}
		}
	}
	return full, ""
}

// mdnsDiscover does a short active mDNS browse (PTR queries with QU bit)
// on the given interface, reading both unicast and multicast responses.
func mdnsDiscover(ifaceName string, wait time.Duration) []MdnsService {
	iface, err := net.InterfaceByName(ifaceName)
	if err != nil {
		return nil
	}
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	lconn, err := net.ListenMulticastUDP("udp4", iface, group)
	if err != nil {
		lconn = nil
	} else {
		defer lconn.Close()
	}
	sconn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil
	}
	defer sconn.Close()

	deadline := time.Now().Add(wait)
	packets := make(chan []byte, 256)
	var wg sync.WaitGroup
	reader := func(conn *net.UDPConn) {
		defer wg.Done()
		buf := make([]byte, 9000)
		for {
			_ = conn.SetReadDeadline(deadline)
			n, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n < 12 {
				continue
			}
			cp := make([]byte, n)
			copy(cp, buf[:n])
			select {
			case packets <- cp:
			default:
			}
		}
	}
	if lconn != nil {
		wg.Add(1)
		go reader(lconn)
	}
	wg.Add(1)
	go reader(sconn)

	// send queries (staggered slightly)
	for i, qt := range mdnsQueryTypes {
		_, _ = sconn.WriteToUDP(buildMdnsQuery(qt), group)
		if i%4 == 3 {
			time.Sleep(12 * time.Millisecond)
		}
	}

	var rrs []dnsRR
	done := make(chan struct{})
	go func() {
		for p := range packets {
			parseDNS(p, &rrs)
		}
		close(done)
	}()
	// wait for readers then close channel
	wg.Wait()
	close(packets)
	<-done

	// resolve
	ptrBy := map[string]string{}    // instance full -> service name
	ptrInst := map[string]string{}  // instance full -> instance label
	srvHost := map[string]string{}  // instance full -> target host
	srvPort := map[string]int{}     // instance full -> port
	txtBy := map[string]string{}    // instance full -> txt
	ipByHost := map[string]string{} // lower host -> ip
	for _, r := range rrs {
		switch r.rtype {
		case 12:
			inst, svc := splitInstance(r.target)
			if svc == "" || inst == "" || strings.HasPrefix(inst, "_") {
				continue
			}
			ptrBy[strings.ToLower(r.target)] = svc
			ptrInst[strings.ToLower(r.target)] = inst
		case 33:
			srvHost[strings.ToLower(r.name)] = r.target
			srvPort[strings.ToLower(r.name)] = int(r.port)
		case 16:
			txtBy[strings.ToLower(r.name)] = r.txt
		case 1:
			if r.ip != "" {
				ipByHost[strings.ToLower(r.name)] = r.ip
			}
		}
	}
	var out []MdnsService
	seen := map[string]bool{}
	for instFull, svc := range ptrBy {
		host := srvHost[instFull]
		ip := ""
		if host != "" {
			ip = ipByHost[strings.ToLower(host)]
		}
		if ip == "" {
			// sometimes A record matches instance name directly (rare)
			ip = ipByHost[instFull]
		}
		key := svc + "|" + ptrInst[instFull] + "|" + ip
		if seen[key] {
			continue
		}
		seen[key] = true
		txt := txtBy[instFull]
		if len(txt) > 120 {
			txt = txt[:120]
		}
		out = append(out, MdnsService{
			Service:  svc,
			Instance: ptrInst[instFull],
			Host:     host,
			IP:       ip,
			Port:     srvPort[instFull],
			TXT:      txt,
		})
	}
	return out
}

var _ = fmt.Sprintf
