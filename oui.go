package main

import (
	"encoding/json"
	"strings"
)

type Device struct {
	IP         string    `json:"ip"`
	MAC        string    `json:"mac"`
	Vendor     string    `json:"vendor"`
	RandomMAC  bool      `json:"randomMac"`
	Hostname   string    `json:"hostname,omitempty"`
	Type       string    `json:"type"`
	Category   string    `json:"category"`
	Tags       []string  `json:"tags,omitempty"`
	Online     bool      `json:"online"`
	Ports      []int     `json:"ports,omitempty"`
	Miio       bool      `json:"miio,omitempty"`
	MiioID     string    `json:"miioId,omitempty"`
	HTTP       *HTTPInfo `json:"http,omitempty"`
	SSDP       []string  `json:"ssdp,omitempty"`
	UPnP       *UPnPInfo `json:"upnp,omitempty"`
	MDNS       []string  `json:"mdns,omitempty"`
	Note       string    `json:"note,omitempty"`
	FirstSeen  string    `json:"firstSeen,omitempty"`
	LastSeen   string    `json:"lastSeen,omitempty"`
	LastOnline string    `json:"lastOnline,omitempty"`
}

type HTTPInfo struct {
	Port   int    `json:"port"`
	Scheme string `json:"scheme"`
	Status int    `json:"status"`
	Title  string `json:"title,omitempty"`
	Server string `json:"server,omitempty"`
	Hint   string `json:"hint,omitempty"`
}

type UPnPInfo struct {
	FriendlyName string `json:"friendlyName,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	ModelName    string `json:"modelName,omitempty"`
	ModelDesc    string `json:"modelDesc,omitempty"`
	Serial       string `json:"serial,omitempty"`
	Location     string `json:"location,omitempty"`
}

type MdnsService struct {
	Service  string `json:"service"`
	Instance string `json:"instance"`
	Host     string `json:"host,omitempty"`
	IP       string `json:"ip,omitempty"`
	Port     int    `json:"port,omitempty"`
	TXT      string `json:"txt,omitempty"`
}

type Summary struct {
	Total       int            `json:"total"`
	Online      int            `json:"online"`
	Xiaomi      int            `json:"xiaomi"`
	Miio        int            `json:"miio"`
	Categories  map[string]int `json:"categories"`
	ScanSeconds float64        `json:"scanSeconds"`
}

type ScanResult struct {
	Time      string        `json:"time"`
	Interface string        `json:"interface"`
	LocalIP   string        `json:"localIp"`
	Subnet    string        `json:"subnet"`
	Gateway   string        `json:"gateway"`
	GatewayMC string        `json:"gatewayMac,omitempty"`
	Devices   []Device      `json:"devices"`
	Mdns      []MdnsService `json:"mdns,omitempty"`
	Summary   Summary       `json:"summary"`
	Notes     []string      `json:"notes,omitempty"`
	Error     string        `json:"error,omitempty"`
}

// ouiTable maps upper-case 6-hex prefix to vendor name.
var ouiTable map[string]string

func loadOUI() error {
	if ouiTable != nil {
		return nil
	}
	raw := map[string]string{}
	if err := json.Unmarshal(ouiJSON, &raw); err != nil {
		return err
	}
	t := make(map[string]string, len(raw))
	for k, v := range raw {
		name := v
		if i := strings.IndexByte(name, '\n'); i >= 0 {
			name = name[:i]
		}
		t[strings.ToUpper(k)] = strings.TrimSpace(name)
	}
	ouiTable = t
	return nil
}

func lookupOUI(mac string) string {
	if ouiTable == nil || len(mac) < 8 {
		return ""
	}
	prefix := strings.ToUpper(strings.ReplaceAll(mac, ":", ""))
	if len(prefix) < 6 {
		return ""
	}
	return ouiTable[prefix[:6]]
}
