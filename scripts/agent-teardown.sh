#!/bin/bash
# Exit immediately if a command exits with a non-zero status or a pipe fails
set -eo pipefail

# Ensure the script is run with root privileges
if [ "$EUID" -ne 0 ]; then
  echo "❌ Please run this script with sudo or as root."
  exit 1
fi

echo "========================================"
echo "💀 Tearing Down TwoSkoopz Agent Node"
echo "========================================"

# --- 1. Stop K3s Agent ---
echo "--> Stopping K3s Agent service..."
systemctl stop k3s-agent || true

# --- 2. Force Unmount K3s Data ---
echo "--> Unmounting internal K3s mounts to prevent 'Device Busy' errors..."
for mount in $(mount | grep /var/lib/rancher/k3s | awk '{print $3}'); do
    umount -f "$mount" 2>/dev/null || true
done

# --- 3. Purge Directories ---
echo "--> Purging binaries and data..."
rm -rf /var/lib/rancher/k3s
rm -rf /opt/cni/bin
rm -rf /etc/rancher/k3s

# --- 4. Network Cleanup ---
echo "--> Cleaning up Netplan bridge..."
rm -f /etc/netplan/99-twoskoopz-bridge.yaml
netplan apply
sleep 2
ip link set br0 down 2>/dev/null || true
ip link delete br0 2>/dev/null || true

# --- 5. Firewall Cleanup ---
echo "--> Flushing iptables rules..."
iptables -F
iptables -t nat -F

echo "========================================"
echo "✅ Agent Node fully wiped and ready for fresh bootstrap."
echo "========================================"
