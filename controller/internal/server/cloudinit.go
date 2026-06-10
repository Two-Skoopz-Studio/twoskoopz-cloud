package server

import (
	"fmt"
	"strings"
)

func renderCloudInitUserData(hostname, ip, username, sshKey string) string {
	if username == "" {
		username = "ubuntu"
	}
	var b strings.Builder
	b.WriteString("            userData: |\n")
	b.WriteString("              #cloud-config\n")
	b.WriteString(fmt.Sprintf("              hostname: %s\n", hostname))
	b.WriteString("              users:\n")
	b.WriteString(fmt.Sprintf("                - name: %s\n", username))
	b.WriteString("                  sudo: ALL=(ALL) NOPASSWD:ALL\n")
	b.WriteString("                  groups: sudo\n")
	b.WriteString("                  shell: /bin/bash\n")
	b.WriteString("                  lock_passwd: false\n")
	if sshKey != "" {
		b.WriteString("                  ssh_authorized_keys:\n")
		b.WriteString(fmt.Sprintf("                    - %s\n", sshKey))
	}
	b.WriteString(fmt.Sprintf("              chpasswd:\n"))
	b.WriteString(fmt.Sprintf("                list: |\n"))
	b.WriteString(fmt.Sprintf("                  %s:%s\n", username, username))
	b.WriteString(fmt.Sprintf("                expires: false\n"))
	b.WriteString("              ssh_pwauth: True\n")
	b.WriteString("              package_update: true\n")
	b.WriteString("              package_upgrade: false\n")
	b.WriteString("              packages:\n")
	b.WriteString("                - qemu-guest-agent\n")
	b.WriteString("              runcmd:\n")
	b.WriteString("                - systemctl enable --now qemu-guest-agent\n")
	return b.String()
}

func (s *VMManagerServer) renderCloudInitNetworkData(hostname, ip string) string {
	ip = sanitizeIP(ip)
	var b strings.Builder
	b.WriteString("            networkData: |\n")
	b.WriteString("              version: 2\n")
	b.WriteString("              ethernets:\n")
	b.WriteString("                eth0:\n")
	if ip != "" {
		b.WriteString("                  addresses:\n")
		b.WriteString(fmt.Sprintf("                    - %s/24\n", ip))
		b.WriteString(fmt.Sprintf("                  gateway4: %s\n", s.gatewayIP))
		b.WriteString("                  nameservers:\n")
		b.WriteString(fmt.Sprintf("                    addresses: [%s, 1.1.1.1]\n", s.dnsServer))
	} else {
		b.WriteString("                  dhcp4: yes\n")
		b.WriteString("                  dhcp-identifier: mac\n")
	}
	return b.String()
}
