// Package kubevirt provides a client wrapper around the KubeVirt client-go
// library with automatic kubeconfig fallback when not running inside a cluster.
package kubevirt

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/retry"

	kubecli "kubevirt.io/client-go/kubecli"
	virtv1 "kubevirt.io/api/core/v1"
)

// ---------------------------------------------------------------------------
// GVR constants for KubeVirt / CDI resources
// ---------------------------------------------------------------------------

var (
	// DataVolumeGVR is the GroupVersionResource for CDI DataVolumes.
	DataVolumeGVR = schema.GroupVersionResource{
		Group:    "cdi.kubevirt.io",
		Version:  "v1beta1",
		Resource: "datavolumes",
	}

	// VirtualMachineGVR is the GroupVersionResource for KubeVirt VirtualMachines.
	VirtualMachineGVR = schema.GroupVersionResource{
		Group:    "kubevirt.io",
		Version:  "v1",
		Resource: "virtualmachines",
	}
)

// ---------------------------------------------------------------------------
// Client
// ---------------------------------------------------------------------------

// Client wraps the typed KubeVirt client, a dynamic Kubernetes client, and a
// typed core/v1 client for operations the KubeVirt client doesn't directly
// support (e.g. DataVolumes, Pod listing).
type Client struct {
	VirtClient kubecli.KubevirtClient
	Dynamic    dynamic.Interface
	Clientset  kubernetes.Interface
	config     *rest.Config
}

// NewClient creates a new Client. It first attempts in-cluster authentication;
// if that fails it falls back to ~/.kube/config (or the path set by the
// KUBECONFIG environment variable).
func NewClient() (*Client, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	configOverrides := &clientcmd.ConfigOverrides{}

	var config *rest.Config
	var err error

	// Try in-cluster config first.
	config, err = rest.InClusterConfig()
	if err != nil {
		kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
			loadingRules,
			configOverrides,
		)
		config, err = kubeConfig.ClientConfig()
		if err != nil {
			return nil, fmt.Errorf("kubevirt.NewClient: cannot load kubeconfig (tried in-cluster and %s): %w",
				loadingRules.GetDefaultFilename(), err)
		}
	}

	virtClient, err := kubecli.GetKubevirtClientFromRESTConfig(config)
	if err != nil {
		return nil, fmt.Errorf("kubevirt.NewClient: create virt client: %w", err)
	}

	dynClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("kubevirt.NewClient: create dynamic client: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("kubevirt.NewClient: create clientset: %w", err)
	}

	return &Client{
		VirtClient: virtClient,
		Dynamic:    dynClient,
		Clientset:  clientset,
		config:     config,
	}, nil
}

// ---------------------------------------------------------------------------
// DataVolume operations (via dynamic client)
// ---------------------------------------------------------------------------

// ApplyDataVolume creates or updates a DataVolume from a YAML manifest string.
// It returns the name and namespace of the resulting resource.
func (c *Client) ApplyDataVolume(ctx context.Context, yamlStr string) (string, string, error) {
	obj, err := ParseYAMLToUnstructured(yamlStr)
	if err != nil {
		return "", "", fmt.Errorf("ApplyDataVolume: parse yaml: %w", err)
	}

	name := obj.GetName()
	namespace := obj.GetNamespace()
	if name == "" || namespace == "" {
		return "", "", fmt.Errorf("ApplyDataVolume: manifest missing metadata.name or metadata.namespace")
	}

	dr := c.Dynamic.Resource(DataVolumeGVR).Namespace(namespace)

	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		existing, getErr := dr.Get(ctx, name, getOpts())
		if getErr != nil {
			_, createErr := dr.Create(ctx, obj, createOpts())
			return createErr
		}
		obj.SetResourceVersion(existing.GetResourceVersion())
		_, updateErr := dr.Update(ctx, obj, updateOpts())
		return updateErr
	})
	if err != nil {
		return "", "", fmt.Errorf("ApplyDataVolume: %w", err)
	}

	return name, namespace, nil
}

// DataVolumeExists returns true if the named DataVolume exists.
func (c *Client) DataVolumeExists(ctx context.Context, name, namespace string) (bool, error) {
	dr := c.Dynamic.Resource(DataVolumeGVR).Namespace(namespace)
	_, err := dr.Get(ctx, name, getOpts())
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("DataVolumeExists: %w", err)
	}
	return true, nil
}

// GetDataVolume retrieves a single DataVolume by name and namespace.
// Returns nil, nil when the DataVolume is not found.
func (c *Client) GetDataVolume(ctx context.Context, name, namespace string) (*unstructured.Unstructured, error) {
	dr := c.Dynamic.Resource(DataVolumeGVR).Namespace(namespace)
	obj, err := dr.Get(ctx, name, getOpts())
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("GetDataVolume %s/%s: %w", namespace, name, err)
	}
	return obj, nil
}

// ListDataVolumes returns all DataVolumes, optionally scoped to a namespace.
// Pass an empty namespace to list across all namespaces.
func (c *Client) ListDataVolumes(ctx context.Context, namespace string) ([]unstructured.Unstructured, error) {
	if namespace != "" {
		dr := c.Dynamic.Resource(DataVolumeGVR).Namespace(namespace)
		list, err := dr.List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("ListDataVolumes in %s: %w", namespace, err)
		}
		return list.Items, nil
	}
	dr := c.Dynamic.Resource(DataVolumeGVR)
	list, err := dr.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("ListDataVolumes: %w", err)
	}
	return list.Items, nil
}

// DeleteDataVolume deletes a DataVolume by name and namespace.
func (c *Client) DeleteDataVolume(ctx context.Context, name, namespace string) error {
	dr := c.Dynamic.Resource(DataVolumeGVR).Namespace(namespace)
	err := dr.Delete(ctx, name, deleteOpts())
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("DeleteDataVolume %s/%s: %w", namespace, name, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// VirtualMachine operations (via typed KubeVirt client + dynamic fallback)
// ---------------------------------------------------------------------------

// ApplyVirtualMachine creates or updates a VirtualMachine from a YAML manifest
// string. Returns the name and namespace of the resulting resource.
func (c *Client) ApplyVirtualMachine(ctx context.Context, yamlStr string) (string, string, error) {
	obj, err := ParseYAMLToUnstructured(yamlStr)
	if err != nil {
		return "", "", fmt.Errorf("ApplyVirtualMachine: parse yaml: %w", err)
	}

	name := obj.GetName()
	namespace := obj.GetNamespace()
	if name == "" || namespace == "" {
		return "", "", fmt.Errorf("ApplyVirtualMachine: manifest missing metadata.name or metadata.namespace")
	}

	dr := c.Dynamic.Resource(VirtualMachineGVR).Namespace(namespace)

	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		existing, getErr := dr.Get(ctx, name, getOpts())
		if getErr != nil {
			_, createErr := dr.Create(ctx, obj, createOpts())
			return createErr
		}
		obj.SetResourceVersion(existing.GetResourceVersion())
		_, updateErr := dr.Update(ctx, obj, updateOpts())
		return updateErr
	})
	if err != nil {
		return "", "", fmt.Errorf("ApplyVirtualMachine: %w", err)
	}

	return name, namespace, nil
}

// VMExists returns true if the named VirtualMachine exists.
func (c *Client) VMExists(ctx context.Context, name, namespace string) (bool, error) {
	_, err := c.VirtClient.VirtualMachine(namespace).Get(ctx, name, getOpts())
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("VMExists: %w", err)
	}
	return true, nil
}

// StartVM starts a stopped VirtualMachine via the KubeVirt start subresource.
func (c *Client) StartVM(ctx context.Context, name, namespace string) error {
	return c.VirtClient.VirtualMachine(namespace).Start(ctx, name, &virtv1.StartOptions{})
}

// StopVM stops a running VirtualMachine via the KubeVirt stop subresource.
func (c *Client) StopVM(ctx context.Context, name, namespace string) error {
	return c.VirtClient.VirtualMachine(namespace).Stop(ctx, name, &virtv1.StopOptions{})
}

// RestartVM restarts a VirtualMachine via the KubeVirt restart subresource.
func (c *Client) RestartVM(ctx context.Context, name, namespace string) error {
	return c.VirtClient.VirtualMachine(namespace).Restart(ctx, name, &virtv1.RestartOptions{})
}

// DeleteVM deletes a VirtualMachine and its associated resources.
func (c *Client) DeleteVM(ctx context.Context, name, namespace string) error {
	return c.VirtClient.VirtualMachine(namespace).Delete(ctx, name, deleteOpts())
}

// ListVirtualMachines returns all VirtualMachines across all namespaces using
// the dynamic client. Used by the startup sync to discover pre-existing VMs.
func (c *Client) ListVirtualMachines(ctx context.Context) ([]unstructured.Unstructured, error) {
	dr := c.Dynamic.Resource(VirtualMachineGVR)
	list, err := dr.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("ListVirtualMachines: %w", err)
	}
	return list.Items, nil
}

// GetVM retrieves a VirtualMachine by name and namespace. Returns the
// unstructured representation for flexibility.
func (c *Client) GetVM(ctx context.Context, name, namespace string) (*unstructured.Unstructured, error) {
	vm, err := c.VirtClient.VirtualMachine(namespace).Get(ctx, name, getOpts())
	if err != nil {
		return nil, fmt.Errorf("GetVM %s/%s: %w", namespace, name, err)
	}

	raw, err := runtime.DefaultUnstructuredConverter.ToUnstructured(vm)
	if err != nil {
		return nil, fmt.Errorf("GetVM: convert to unstructured: %w", err)
	}
	return &unstructured.Unstructured{Object: raw}, nil
}

// ---------------------------------------------------------------------------
// Pod operations (via typed clientset)
// ---------------------------------------------------------------------------

// ListPods returns all Pods, optionally scoped to a namespace.
// Pass an empty namespace to list across all namespaces.
func (c *Client) ListPods(ctx context.Context, namespace string) ([]corev1.Pod, error) {
	listOpts := metav1.ListOptions{
		LabelSelector: "vm.kubevirt.io/name",
	}
	if namespace != "" {
		pods, err := c.Clientset.CoreV1().Pods(namespace).List(ctx, listOpts)
		if err != nil {
			return nil, fmt.Errorf("ListPods in %s: %w", namespace, err)
		}
		return pods.Items, nil
	}
	pods, err := c.Clientset.CoreV1().Pods(metav1.NamespaceAll).List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("ListPods: %w", err)
	}
	return pods.Items, nil
}

// ListVirtLauncherPods returns all virt-launcher pods across all namespaces.
// These are the pods that host running VMIs.
func (c *Client) ListVirtLauncherPods(ctx context.Context) ([]corev1.Pod, error) {
	listOpts := metav1.ListOptions{
		LabelSelector: "kubevirt.io=virt-launcher",
	}
	pods, err := c.Clientset.CoreV1().Pods(metav1.NamespaceAll).List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("ListVirtLauncherPods: %w", err)
	}
	return pods.Items, nil
}

// ---------------------------------------------------------------------------
// Status helpers (pure functions on unstructured VM objects)
// ---------------------------------------------------------------------------

// VMRunningStatus returns whether a VM is ready along with its printable status
// string (e.g. "Running", "Stopped", "Provisioning").
func VMRunningStatus(vm *unstructured.Unstructured) (bool, string) {
	status, found, err := unstructured.NestedMap(vm.Object, "status")
	if err != nil || !found {
		return false, "UNKNOWN"
	}
	ready, _, _ := unstructured.NestedBool(status, "ready")
	printableStatus, _, _ := unstructured.NestedString(status, "printableStatus")
	return ready, printableStatus
}

// VMIPAddress extracts the first IP address from the VM's status interfaces.
// For Multus bridge-net VMs this may return empty — use VMIPAddressFromPod as
// a fallback.
func VMIPAddress(vm *unstructured.Unstructured) string {
	interfaces, found, err := unstructured.NestedSlice(vm.Object, "status", "interfaces")
	if err != nil || !found || len(interfaces) == 0 {
		vmiInterfaces, found2, _ := unstructured.NestedSlice(vm.Object, "status", "virtualMachineInstanceStatus", "interfaces")
		if !found2 || len(vmiInterfaces) == 0 {
			return ""
		}
		interfaces = vmiInterfaces
	}
	iface, ok := interfaces[0].(map[string]interface{})
	if !ok {
		return ""
	}
	ip, _, _ := unstructured.NestedString(iface, "ipAddress")
	return ip
}

// VMIPAddressFromPod extracts the VM's IP from the virt-launcher pod's
// k8s.v1.cni.cncf.io/network-status annotation. It only considers
// non-default interfaces (bridge-net); the default pod network IP is the
// pod's IP, not the VM's, and is deliberately ignored.
// Returns "" when no bridge-net IP annotation is found — the pod IP is NOT
// a valid fallback for Multus-attached VMs.
func VMIPAddressFromPod(pod *corev1.Pod) string {
	annotation, ok := pod.Annotations["k8s.v1.cni.cncf.io/network-status"]
	if !ok || annotation == "" {
		return ""
	}

	var statuses []map[string]interface{}
	if err := json.Unmarshal([]byte(annotation), &statuses); err != nil {
		return ""
	}

	for _, s := range statuses {
		// Skip the default Kubernetes pod network — that IP belongs to the
		// pod, not the VM.
		if isDefault, _ := s["default"].(bool); isDefault {
			continue
		}
		if ips, ok := s["ips"]; ok {
			switch v := ips.(type) {
			case []interface{}:
				if len(v) > 0 {
					if ip, ok := v[0].(string); ok && ip != "" {
						return ip
					}
				}
			case string:
				if v != "" {
					return v
				}
			}
		}
	}
	return ""
}

// GetVMIPAddress returns the best available IP address for a VM. It tries:
//  1. Guest-agent reported interfaces via VMI (qemu-guest-agent — works with DHCP)
//  2. VM embedded VMI status interfaces
//  3. Pod Multus annotation (non-default/bridge-net interfaces)
//  4. Cloud-init networkData in the VM spec (static IP assignment)
func GetVMIPAddress(ctx context.Context, kv *Client, vm *unstructured.Unstructured) string {
	name := vm.GetName()
	namespace := vm.GetNamespace()

	// 1: VMI-level guest-agent reported IP. Fetching the VMI directly gives us
	//    the full interface data that qemu-guest-agent reports.
	if vmiIP := guestAgentIPFromVMI(ctx, kv, name, namespace); vmiIP != "" {
		return vmiIP
	}

	// 2: VM embedded VMI status interfaces (may be a subset).
	if ip := VMIPAddress(vm); ip != "" {
		return ip
	}

	// 3: Pod annotation (Multus bridge-net).
	pods, err := kv.ListPods(ctx, namespace)
	if err == nil {
		for _, pod := range pods {
			if vmName, ok := pod.Labels["vm.kubevirt.io/name"]; ok && vmName == name {
				if pip := VMIPAddressFromPod(&pod); pip != "" {
					return pip
				}
				break
			}
		}
	}

	// 4: Parse cloud-init networkData for static IP assignment.
	if ip := cloudInitIP(vm); ip != "" {
		return ip
	}

	return ""
}

// guestAgentIPFromVMI fetches the VirtualMachineInstance for a VM and extracts
// the first non-loopback IP from its status.interfaces (populated by
// qemu-guest-agent). This is the most reliable way to discover DHCP-assigned IPs.
func guestAgentIPFromVMI(ctx context.Context, kv *Client, name, namespace string) string {
	vmi, err := kv.VirtClient.VirtualMachineInstance(namespace).Get(ctx, name, getOpts())
	if err != nil {
		return ""
	}
	raw, err := runtime.DefaultUnstructuredConverter.ToUnstructured(vmi)
	if err != nil {
		return ""
	}
	return guestAgentIP(&unstructured.Unstructured{Object: raw})
}

// guestAgentIP extracts the first non-loopback IP address reported by
// qemu-guest-agent via the VMI or VM status.interfaces. KubeVirt populates
// these fields when qemu-guest-agent is installed and running inside the guest.
func guestAgentIP(vm *unstructured.Unstructured) string {
	// Try both VMI-level (status.interfaces) and VM-level
	// (status.virtualMachineInstanceStatus.interfaces) paths.
	for _, path := range [][]string{
		{"status", "interfaces"},
		{"status", "virtualMachineInstanceStatus", "interfaces"},
	} {
		ifaces, found, _ := unstructured.NestedSlice(vm.Object, path...)
		if !found || len(ifaces) == 0 {
			continue
		}
		for _, iface := range ifaces {
			m, ok := iface.(map[string]interface{})
			if !ok {
				continue
			}
			// Skip loopback.
			if name, _ := m["interfaceName"].(string); name == "lo" {
				continue
			}
			// Prefer ipAddresses (list) over ipAddress (single).
			if addrs, ok := m["ipAddresses"].([]interface{}); ok && len(addrs) > 0 {
				for _, addr := range addrs {
					if ip, ok := addr.(string); ok && ip != "" && ip != "127.0.0.1" && !strings.HasPrefix(ip, "fe80:") {
						return ip
					}
				}
			}
			if ip, ok := m["ipAddress"].(string); ok && ip != "" && ip != "127.0.0.1" {
				return ip
			}
		}
	}
	return ""
}

// cloudInitIP attempts to extract a static IP address from the VM's cloud-init
// networkData YAML block. Returns "" if not found or unparseable.
func cloudInitIP(vm *unstructured.Unstructured) string {
	volumes, found, _ := unstructured.NestedSlice(vm.Object, "spec", "template", "spec", "volumes")
	if !found {
		return ""
	}
	for _, vol := range volumes {
		v, ok := vol.(map[string]interface{})
		if !ok {
			continue
		}
		ci, ok := v["cloudInitNoCloud"].(map[string]interface{})
		if !ok {
			continue
		}
		nd, _ := ci["networkData"].(string)
		if nd == "" {
			continue
		}
		// The networkData is a cloud-init v2 YAML block. Look for lines like:
		//     addresses:
		//       - 192.168.1.93/24
		return extractFirstAddress(nd)
	}
	return ""
}

// extractFirstAddress parses a cloud-init networkData YAML string and returns
// the first IP address (without CIDR prefix) from an "addresses:" block.
// Uses simple line scanning to avoid pulling in a YAML library.
func extractFirstAddress(networkData string) string {
	lines := strings.Split(networkData, "\n")
	inAddresses := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !inAddresses {
			if strings.HasPrefix(trimmed, "addresses:") {
				inAddresses = true
			}
			continue
		}
		// We're inside the addresses block — look for "- a.b.c.d/xx".
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "-") {
			addr := strings.TrimPrefix(trimmed, "- ")
			addr = strings.TrimPrefix(addr, "-")
			// Strip CIDR suffix if present.
			if idx := strings.Index(addr, "/"); idx >= 0 {
				addr = addr[:idx]
			}
			addr = strings.TrimSpace(addr)
			if addr != "" {
				return addr
			}
		}
		// If we hit another key (not an address line), we're past the block.
		if !strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, ":") {
			break
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// DataVolume helpers
// ---------------------------------------------------------------------------

// DataVolumePhase returns the phase of a DataVolume (e.g. "Succeeded",
// "ImportScheduled", "PVCBound", "Failed").
func DataVolumePhase(dv *unstructured.Unstructured) string {
	phase, _, _ := unstructured.NestedString(dv.Object, "status", "phase")
	return phase
}

// DataVolumeProgress returns the progress percentage string of a DataVolume
// (e.g. "85.5%").
func DataVolumeProgress(dv *unstructured.Unstructured) string {
	progress, _, _ := unstructured.NestedString(dv.Object, "status", "progress")
	return progress
}

// DataVolumeImageURL extracts the source image URL from a DataVolume spec.
func DataVolumeImageURL(dv *unstructured.Unstructured) string {
	url, _, _ := unstructured.NestedString(dv.Object, "spec", "source", "http", "url")
	if url == "" {
		url, _, _ = unstructured.NestedString(dv.Object, "spec", "source", "registry", "url")
	}
	return url
}

// DataVolumeStorageSize extracts the requested storage size from a DataVolume
// spec (e.g. "10Gi").
func DataVolumeStorageSize(dv *unstructured.Unstructured) string {
	size, _, _ := unstructured.NestedString(dv.Object, "spec", "pvc", "resources", "requests", "storage")
	return size
}

// DataVolumeIsImport returns true when the DataVolume was created from an
// external source (HTTP, registry, S3, etc.) — i.e. it is a base image, not
// a clone/derived volume for a specific VM.
func DataVolumeIsImport(dv *unstructured.Unstructured) bool {
	// Check common import source types.
	for _, src := range []string{"http", "registry", "s3", "imageio", "vddk", "upload"} {
		if _, found, _ := unstructured.NestedMap(dv.Object, "spec", "source", src); found {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// meta option helpers
// ---------------------------------------------------------------------------

func getOpts() metav1.GetOptions     { return metav1.GetOptions{} }
func createOpts() metav1.CreateOptions { return metav1.CreateOptions{} }
func updateOpts() metav1.UpdateOptions { return metav1.UpdateOptions{} }
func deleteOpts() metav1.DeleteOptions { return metav1.DeleteOptions{} }
