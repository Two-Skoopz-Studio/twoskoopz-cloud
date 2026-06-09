package kubevirt

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

// ParseYAMLToUnstructured parses a YAML manifest string into an
// *unstructured.Unstructured object.
func ParseYAMLToUnstructured(yamlStr string) (*unstructured.Unstructured, error) {
	jsonBytes, err := yaml.YAMLToJSON([]byte(yamlStr))
	if err != nil {
		return nil, fmt.Errorf("yaml.Convert: %w", err)
	}
	obj := &unstructured.Unstructured{}
	if err := obj.UnmarshalJSON(jsonBytes); err != nil {
		return nil, fmt.Errorf("unstructured.UnmarshalJSON: %w", err)
	}
	// Some manifests contain multiple documents; we only handle the first.
	return obj, nil
}

// VMCPU extracts the number of vCPUs from a KubeVirt VirtualMachine's
// unstructured representation. Returns 0 if the field is not found.
func VMCPU(vm *unstructured.Unstructured) int32 {
	cores, found, _ := unstructured.NestedInt64(vm.Object, "spec", "template", "spec", "domain", "cpu", "cores")
	if !found {
		return 0
	}
	return int32(cores)
}

// VMMemoryMiB extracts the memory request (in MiB) from a KubeVirt
// VirtualMachine's unstructured representation. Returns 0 on failure.
func VMMemoryMiB(vm *unstructured.Unstructured) int64 {
	memStr, found, _ := unstructured.NestedString(vm.Object, "spec", "template", "spec", "domain", "resources", "requests", "memory")
	if !found {
		return 0
	}
	qty, err := resource.ParseQuantity(memStr)
	if err != nil {
		return 0
	}
	return qty.Value() / (1024 * 1024)
}

// isNotFound returns true when err is a Kubernetes "not found" error.
func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	// The dynamic client wraps errors differently; check the status cause.
	return errors.IsNotFound(err) ||
		strings.Contains(err.Error(), "not found")
}
