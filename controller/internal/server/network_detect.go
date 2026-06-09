package server

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// detectGateway returns the IPv4 gateway address to use in cloud-init network
// configuration. It checks, in order:
//   1. GATEWAY_IP environment variable (explicit override)
//   2. Default route from /proc/net/route (works on bare-metal and containers
//      with host networking)
//   3. Fallback default
func detectGateway() string {
	if gw := os.Getenv("GATEWAY_IP"); gw != "" {
		return gw
	}
	if gw := gatewayFromProcRoute(); gw != "" {
		return gw
	}
	return "192.168.1.1"
}

// detectDNS returns the IPv4 DNS server address to use in cloud-init network
// configuration. It checks, in order:
//   1. DNS_SERVER environment variable (explicit override)
//   2. First nameserver in /etc/resolv.conf
//   3. Fallback default
func detectDNS() string {
	if dns := os.Getenv("DNS_SERVER"); dns != "" {
		return dns
	}
	if dns := dnsFromResolvConf(); dns != "" {
		return dns
	}
	return "1.1.1.1"
}

// gatewayFromProcRoute reads /proc/net/route and extracts the default gateway.
// The file format (little-endian hex) works on any Linux host or container.
func gatewayFromProcRoute() string {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Scan() // skip header
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 11 {
			continue
		}
		// Destination "00000000" is the default route.
		if fields[1] == "00000000" {
			gwHex := fields[2]
			if len(gwHex) != 8 {
				continue
			}
			return formatGatewayHex(gwHex)
		}
	}
	return ""
}

// formatGatewayHex converts a little-endian 8-char hex gateway string (e.g.
// "2A01A8C0") to dotted-quad notation ("192.168.1.42").
func formatGatewayHex(hex string) string {
	a, _ := strconv.ParseUint(hex[6:8], 16, 8)
	b, _ := strconv.ParseUint(hex[4:6], 16, 8)
	c, _ := strconv.ParseUint(hex[2:4], 16, 8)
	d, _ := strconv.ParseUint(hex[0:2], 16, 8)
	return fmt.Sprintf("%d.%d.%d.%d", a, b, c, d)
}

// dnsFromResolvConf reads /etc/resolv.conf and returns the first nameserver
// entry. Works on bare-metal hosts, containers, and pods.
func dnsFromResolvConf() string {
	f, err := os.Open("/etc/resolv.conf")
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "nameserver ") {
			addr := strings.TrimSpace(strings.TrimPrefix(line, "nameserver "))
			if addr != "" {
				return addr
			}
		}
	}
	return ""
}
