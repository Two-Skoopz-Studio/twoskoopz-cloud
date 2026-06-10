// Package template handles loading and rendering YAML templates for KubeVirt
// resources. Templates are loaded from the /scripts directory and rendered with
// dynamic values from gRPC requests.
package template

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
)

// ---------------------------------------------------------------------------
// Template data transfer objects
// ---------------------------------------------------------------------------

// DataVolumeTemplateData holds the values injected into the base DataVolume
// YAML template (base-ubuntu-img.yaml).
type DataVolumeTemplateData struct {
	ImageName   string // name of the DataVolume resource
	Namespace   string // k8s namespace
	ImageURL    string // URL of the qcow2/raw OS image
	StorageSize string // PVC storage size, e.g. "10Gi"
}

// VMTemplateData holds the values injected into the VirtualMachine YAML
// template (ubuntu-template.yaml).
type VMTemplateData struct {
	Name                 string // VM name (also used for hostname and PVC naming)
	Namespace            string // k8s namespace
	CPU                  int32  // number of vCPUs
	MemoryMiB            int64  // memory in MiB
	ImageName            string // name of the base DataVolume to clone from
	StorageSize          string // PVC storage size, e.g. "10Gi"
	Username             string // SSH username (defaults to "ubuntu" if empty)
	SSHKey               string // optional public key for cloud-init
	CloudInitUserData    string // rendered cloud-init user-data YAML block (indented)
	CloudInitNetworkData string // rendered cloud-init network-data YAML block (indented)
	Running              bool   // auto-start the VM after creation (spec.running)
}

// ---------------------------------------------------------------------------
// Template engine
// ---------------------------------------------------------------------------

// Engine loads YAML templates from a directory and renders them with Go
// text/template interpolation.
type Engine struct {
	templatesDir string
}

// NewEngine returns an Engine that reads templates from the given directory.
func NewEngine(templatesDir string) (*Engine, error) {
	abs, err := filepath.Abs(templatesDir)
	if err != nil {
		return nil, fmt.Errorf("template.NewEngine: resolve path %q: %w", templatesDir, err)
	}
	if _, err := os.Stat(abs); os.IsNotExist(err) {
		return nil, fmt.Errorf("template.NewEngine: templates directory %q does not exist", abs)
	}
	return &Engine{templatesDir: abs}, nil
}

// RenderDataVolume renders the base DataVolume YAML template with the given
// data. It loads the file "base-ubuntu-img.yaml" from the templates directory.
func (e *Engine) RenderDataVolume(data DataVolumeTemplateData) (string, error) {
	path := filepath.Join(e.templatesDir, "base-ubuntu-img.yaml")
	return e.render(path, data)
}

// RenderVirtualMachine renders the VirtualMachine YAML template with the given
// data. It loads the file "ubuntu-template.yaml" from the templates directory.
func (e *Engine) RenderVirtualMachine(data VMTemplateData) (string, error) {
	path := filepath.Join(e.templatesDir, "ubuntu-template.yaml")
	return e.render(path, data)
}

// render parses a single template file and executes it with the provided data.
func (e *Engine) render(path string, data any) (string, error) {
	tmpl, err := template.ParseFiles(path)
	if err != nil {
		return "", fmt.Errorf("template: parse %q: %w", path, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("template: execute %q: %w", path, err)
	}
	return buf.String(), nil
}
