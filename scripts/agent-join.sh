#!/bin/bash
# Exit immediately if a command exits with a non-zero status or a pipe fails
set -eo pipefail

# Ensure the script is run with root privileges
if [ "$EUID" -ne 0 ]; then
  echo "❌ Please run this script with sudo or as root."
  exit 1
fi

echo "========================================"
echo "🏗️ Bootstrapping TwoSkoopz Agent Node"
echo "========================================"

# --- 1. Account & Security Setup ---
echo -n "Enter the username for the infrastructure admin (match your master node): "
read ADMIN_USER

echo -n "Enter a password for $ADMIN_USER: "
read -s ADMIN_PASS
echo ""

echo -n "Enter the IP address of your Master Node (e.g., 192.168.1.100): "
read MASTER_IP

echo -n "Enter your secure K3s Token: "
read -s K3S_TOKEN
echo ""

if id "$ADMIN_USER" &>/dev/null; then
    echo "--> User $ADMIN_USER already exists. Using existing account."
else
    echo "--> Creating user $ADMIN_USER and granting sudo privileges..."
    useradd -m -s /bin/bash "$ADMIN_USER"
    echo "$ADMIN_USER:$ADMIN_PASS" | chpasswd
    usermod -aG sudo "$ADMIN_USER"
fi

# --- 2. Universal Auto-Detecting Netplan Bridge Configuration ---
echo "--> Detecting current network configuration..."
PRIMARY_IFACE=$(ip route show default | awk '/default/ {print $5}' | head -n1)
MAC_ADDR=$(cat /sys/class/net/$PRIMARY_IFACE/address)
echo "--> Primary interface is $PRIMARY_IFACE ($MAC_ADDR)"

if ip -d addr show $PRIMARY_IFACE | grep -q "dynamic"; then
    echo "--> Detected DHCP configuration. Cloning to bridge..."
    cat <<EOF | tee /etc/netplan/99-twoskoopz-bridge.yaml > /dev/null
network:
  version: 2
  ethernets:
    $PRIMARY_IFACE:
      dhcp4: false
      dhcp6: false
      addresses: []
  bridges:
    br0:
      interfaces: [$PRIMARY_IFACE]
      dhcp4: true
      macaddress: $MAC_ADDR
EOF
else
    echo "--> Detected Static configuration. Transferring IP to bridge..."
    CURRENT_IP=$(ip -o -f inet addr show $PRIMARY_IFACE | awk '{print $4}' | head -n1)
    GATEWAY_IP=$(ip route show default | awk '/default/ {print $3}' | head -n1)
    CURRENT_DNS=$(resolvectl status | awk '/DNS Servers:/ {print $3}' | head -n1)
    if [ -z "$CURRENT_DNS" ]; then CURRENT_DNS="8.8.8.8"; fi

    cat <<EOF | tee /etc/netplan/99-twoskoopz-bridge.yaml > /dev/null
network:
  version: 2
  ethernets:
    $PRIMARY_IFACE:
      dhcp4: false
      dhcp6: false
      addresses: []
  bridges:
    br0:
      interfaces: [$PRIMARY_IFACE]
      dhcp4: false
      macaddress: $MAC_ADDR
      addresses:
        - $CURRENT_IP
      routes:
        - to: default
          via: $GATEWAY_IP
      nameservers:
        addresses: [$CURRENT_DNS, 1.1.1.1]
EOF
fi

echo "--> Applying Netplan bridge configuration..."
nohup netplan apply > /dev/null 2>&1 &
sleep 6
echo "--> Bridge configured successfully."

# Ensure GATEWAY_IP and CURRENT_DNS are set (DHCP branch doesn't set them).
if [ -z "$GATEWAY_IP" ]; then
	GATEWAY_IP=$(ip route show default | awk '/default/ {print $3}' | head -n1)
fi
if [ -z "$CURRENT_DNS" ]; then
	CURRENT_DNS=$(resolvectl status | awk '/DNS Servers:/ {print $3}' | head -n1)
	if [ -z "$CURRENT_DNS" ]; then CURRENT_DNS="1.1.1.1"; fi
fi

# --- 3. Configure Host Networking & Firewall for Bridging ---
echo "--> Configuring Host Firewall for Bridge Forwarding..."
modprobe br_netfilter
echo "br_netfilter" | tee /etc/modules-load.d/br_netfilter.conf > /dev/null

iptables -I FORWARD -m physdev --physdev-is-bridged -j ACCEPT || true
iptables -I FORWARD -i br0 -o br0 -j ACCEPT || true

# --- 4. Join K3s Cluster ---
echo "--> Joining the TwoSkoopz Cluster..."
curl -sfL https://get.k3s.io | K3S_URL="https://${MASTER_IP}:6443" K3S_TOKEN="${K3S_TOKEN}" INSTALL_K3S_EXEC="agent --kubelet-arg=cni-bin-dir=/opt/cni/bin" sh -

echo "--> Waiting for K3s agent files to unpack..."
sleep 15

# --- 5. Extract Native K3s CNI Binaries & Mirror Multus ---
echo "--> Ensuring Agent CNI stability..."
mkdir -p /opt/cni/bin

for dir in $(find /var/lib/rancher/k3s/data -type d -name "bin"); do 
    cp -f "$dir"/* /opt/cni/bin/ 2>/dev/null || true
done

mkdir -p /var/lib/rancher/k3s/agent/etc/cni/net.d
rm -rf /etc/cni/net.d
ln -s /var/lib/rancher/k3s/agent/etc/cni/net.d /etc/cni/net.d

echo "--> Waiting for the Master node to deploy the Multus pod to this agent..."
echo "--> (This may take up to 60 seconds as the DaemonSet initializes)"
while [ ! -f /opt/cni/bin/multus-shim ]; do
    sleep 2
done

echo "--> Multus intercepted! Mirroring shim into internal K3s directories..."
sleep 5

for dir in $(find /var/lib/rancher/k3s/data -type d -name "bin"); do 
    cp -f /opt/cni/bin/multus* "$dir/" 2>/dev/null || true
done

mkdir -p /var/lib/rancher/k3s/data/cni
cp -f /opt/cni/bin/multus* /var/lib/rancher/k3s/data/cni/ 2>/dev/null || true

# --- 6. Persist detected network values for the controller ---
CONTROLLER_ENV_FILE="/etc/twoskoopz/controller.env"
mkdir -p /etc/twoskoopz
cat <<EOF | tee "$CONTROLLER_ENV_FILE" > /dev/null
# Auto-detected during bootstrap — used by the TwoSkoopz controller.
GATEWAY_IP=$GATEWAY_IP
DNS_SERVER=$CURRENT_DNS
EOF
chmod 644 "$CONTROLLER_ENV_FILE"
echo "--> Network config persisted to $CONTROLLER_ENV_FILE"

echo "========================================"
echo "✅ Agent Setup Complete!"
echo "========================================"
