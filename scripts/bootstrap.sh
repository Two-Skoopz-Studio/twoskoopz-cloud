#!/bin/bash
# Exit immediately if a command exits with a non-zero status or a pipe fails
set -eo pipefail

# Ensure the script is run with root privileges
if [ "$EUID" -ne 0 ]; then
  echo "❌ Please run this script with sudo or as root."
  exit 1
fi

echo "========================================"
echo "🚀 Bootstrapping TwoSkoopz Master Node"
echo "========================================"

# --- 1. Account & Security Setup ---
echo -n "Enter the username for the new infrastructure admin: "
read ADMIN_USER

echo -n "Enter a password for $ADMIN_USER: "
read -s ADMIN_PASS
echo ""

echo -n "Enter a secure secret token for K3s: "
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

ADMIN_HOME=$(eval echo ~$ADMIN_USER)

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

# --- 3. Install K3s ---
echo "--> Installing K3s..."
curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server" sh -s - --token "$K3S_TOKEN"

# --- 4. Configure Kubeconfig for the New User ---
echo "--> Waiting for K3s kubeconfig..."

for i in $(seq 1 30); do
    if [ -s /etc/rancher/k3s/k3s.yaml ]; then
        break
    fi
    sleep 2
done

if [ ! -s /etc/rancher/k3s/k3s.yaml ]; then
    echo "ERROR: K3s kubeconfig was not generated."
    echo "Check logs: sudo journalctl -u k3s -n 100 --no-pager"
    exit 1
fi

echo "--> Configuring kubeconfig for $ADMIN_USER..."
mkdir -p "$ADMIN_HOME/.kube"
cp /etc/rancher/k3s/k3s.yaml "$ADMIN_HOME/.kube/config"
chown -R "$ADMIN_USER:$ADMIN_USER" "$ADMIN_HOME/.kube"

if ! grep -q 'export KUBECONFIG=~/.kube/config' "$ADMIN_HOME/.bashrc"; then
    echo 'export KUBECONFIG=~/.kube/config' >> "$ADMIN_HOME/.bashrc"
    chown "$ADMIN_USER:$ADMIN_USER" "$ADMIN_HOME/.bashrc"
fi

echo "--> Waiting for K3s API and node registration (this can take up to 30 seconds)..."
sleep 10
while ! KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl get nodes 2>/dev/null | grep -q "Ready\|NotReady"; do
    sleep 2
done

echo "--> Node registered! Waiting for it to become Ready..."
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl wait --for=condition=Ready nodes --all --timeout=60s

# --- 5. Configure Host Networking & Firewall for Bridging ---
echo "--> Configuring Host Firewall for Bridge Forwarding..."
modprobe br_netfilter
echo "br_netfilter" | tee /etc/modules-load.d/br_netfilter.conf > /dev/null

iptables -I FORWARD -m physdev --physdev-is-bridged -j ACCEPT
iptables -I FORWARD -i br0 -o br0 -j ACCEPT

# --- 6. Extract Native K3s CNI Binaries ---
echo "--> Extracting K3s Native CNI plugins..."
mkdir -p /opt/cni/bin

# Find K3s's dynamically hashed bin folders and copy their native contents out
for dir in $(find /var/lib/rancher/k3s/data -type d -name "bin"); do 
    cp -f "$dir"/* /opt/cni/bin/ 2>/dev/null || true
done

# Map the configuration directory for Multus
mkdir -p /etc/cni
mkdir -p /var/lib/rancher/k3s/agent/etc/cni/net.d

if [ -L /etc/cni/net.d ]; then
    rm /etc/cni/net.d
elif [ -e /etc/cni/net.d ]; then
    echo "ERROR: /etc/cni/net.d exists and is not a symlink."
    exit 1
fi

ln -s /var/lib/rancher/k3s/agent/etc/cni/net.d /etc/cni/net.d

# --- 7. Install Multus & Mirror Shim to K3s ---
echo "--> Installing Multus CNI..."
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl apply -f https://raw.githubusercontent.com/k8snetworkplumbingwg/multus-cni/master/deployments/multus-daemonset-thick.yml

echo "--> Waiting for Multus pods to be scheduled by Kubernetes..."
sleep 5
while ! KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl get pods -n kube-system -l app=multus 2>/dev/null | grep -q "multus"; do
    sleep 2
done

echo "--> Pods scheduled! Waiting for Multus to initialize..."
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl -n kube-system wait pods -l app=multus --for condition=Ready --timeout=90s

echo "--> Mirroring Multus shim back to K3s internal directories..."
sleep 5 # Brief buffer to ensure Multus has finished writing to disk
for dir in $(find /var/lib/rancher/k3s/data -type d -name "bin"); do 
    cp /opt/cni/bin/multus* "$dir/" 2>/dev/null || true
done

mkdir -p /var/lib/rancher/k3s/data/cni
cp /opt/cni/bin/multus* /var/lib/rancher/k3s/data/cni/ 2>/dev/null || true

# --- 8. Create Network Attachment Definition ---
echo "--> Creating the bridge-net configuration..."
cat <<EOF | KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl apply -f -
apiVersion: "k8s.cni.cncf.io/v1"
kind: NetworkAttachmentDefinition
metadata:
  name: bridge-net
spec:
  config: '{
      "cniVersion": "0.3.1",
      "name": "bridge-net",
      "type": "bridge",
      "bridge": "br0",
      "ipam": {}
    }'
EOF

# --- 9. Install KubeVirt ---
echo "--> Installing KubeVirt Operator and CR..."
export KV_VERSION=$(curl -s https://api.github.com/repos/kubevirt/kubevirt/releases/latest | grep '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/')
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl create -f https://github.com/kubevirt/kubevirt/releases/download/${KV_VERSION}/kubevirt-operator.yaml
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl create -f https://github.com/kubevirt/kubevirt/releases/download/${KV_VERSION}/kubevirt-cr.yaml
echo "--> Waiting for KubeVirt to become available (this may take a few minutes)..."
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl -n kubevirt wait kv kubevirt --for condition=Available --timeout=5m

# --- 10. Install virtctl ---
echo "--> Installing virtctl..."
export ARCH=$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')
curl -L -o /usr/local/bin/virtctl "https://github.com/kubevirt/kubevirt/releases/download/${KV_VERSION}/virtctl-${KV_VERSION}-linux-${ARCH}"
chmod +x /usr/local/bin/virtctl

# --- 11. Install CDI ---
echo "--> Installing KubeVirt CDI..."
export CDI_VERSION=$(curl -s https://api.github.com/repos/kubevirt/containerized-data-importer/releases/latest | grep '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/')
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl create -f https://github.com/kubevirt/containerized-data-importer/releases/download/${CDI_VERSION}/cdi-operator.yaml
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl create -f https://github.com/kubevirt/containerized-data-importer/releases/download/${CDI_VERSION}/cdi-cr.yaml
echo "--> Waiting for CDI operator to initialize..."
KUBECONFIG="$ADMIN_HOME/.kube/config" kubectl -n cdi wait cdi cdi --for condition=Available --timeout=5m

# --- 12. Persist detected network values for the controller ---
# The controller auto-detects these at startup, but writing them here
# gives deployments an explicit reference for the GATEWAY_IP / DNS_SERVER
# environment variables (useful when the controller runs in a pod without
# host networking).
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
echo "✅ Master Infrastructure Setup Complete!"
echo "========================================"
echo "To begin managing your cluster, switch to your new user:"
echo "  su - $ADMIN_USER"
