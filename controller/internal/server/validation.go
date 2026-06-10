package server

import (
	"fmt"
	"regexp"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ---------------------------------------------------------------------------
// Validation constants
// ---------------------------------------------------------------------------

const (
	defaultNamespace  = "default"
	defaultStorageSize = "10Gi"
	minCPU            = 1
	maxCPU            = 64
	minMemoryMiB      = 512
	maxMemoryMiB      = 262144 // 256 GiB
)

var (
	// nameRe allows lowercase DNS-label-compliant names up to 63 chars.
	nameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

	// imageURLRe matches URLs with a scheme (http://, https://, docker://, etc.).
	imageURLRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)
)

// ---------------------------------------------------------------------------
// validation / sanitization helpers
// ---------------------------------------------------------------------------

func validateName(name string) error {
	if name == "" {
		return status.Error(codes.InvalidArgument, "name is required")
	}
	if !nameRe.MatchString(name) {
		return status.Errorf(codes.InvalidArgument,
			"name %q must be a valid DNS-1123 label", name)
	}
	return nil
}

func sanitizeNamespace(ns string) string {
	ns = strings.TrimSpace(ns)
	if ns == "" {
		return defaultNamespace
	}
	return ns
}

// sanitizeNamespaceOpt returns an empty string if no namespace is specified,
// signalling "all namespaces" to downstream queries.
func sanitizeNamespaceOpt(ns string) string {
	return strings.TrimSpace(ns)
}

func sanitizeIP(ip string) string {
	return strings.TrimSpace(ip)
}

// isImageName returns true when the given string looks like a bare DataVolume
// name (no :// scheme), as opposed to a full URL.
func isImageName(s string) bool {
	return !imageURLRe.MatchString(s)
}

// deriveImageName creates a deterministic, DNS-safe name for the base
// DataVolume from the image URL.
func deriveImageName(vmName, imageURL string) string {
	return deriveImageNameFromURL(imageURL)
}

// deriveImageNameFromURL creates a DNS-safe DataVolume name from an image URL.
func deriveImageNameFromURL(imageURL string) string {
	parts := strings.Split(imageURL, "/")
	fileName := parts[len(parts)-1]
	fileName = strings.TrimSuffix(fileName, ".img")
	fileName = strings.TrimSuffix(fileName, ".qcow2")
	fileName = strings.TrimSuffix(fileName, ".raw")
	fileName = strings.ToLower(fileName)
	return fmt.Sprintf("img-%s", sanitizeDNSLabel(fileName))
}

func sanitizeDNSLabel(s string) string {
	s = strings.ToLower(s)
	s = replaceNonDNS(s)
	if len(s) > 63 {
		s = s[:63]
	}
	s = strings.Trim(s, "-")
	if s == "" {
		return "x"
	}
	return s
}

func replaceNonDNS(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}
