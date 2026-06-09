// Package sync reconciles the PostgreSQL inventory with the live state of the
// KubeVirt cluster on controller startup and periodically thereafter.
package sync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/database"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/kubevirt"
)

// FromCluster lists every VirtualMachine in the cluster and reconciles them
// into the PostgreSQL inventory: inserts VMs that aren't yet tracked, and
// updates the status/IP of VMs that are already known.
func FromCluster(ctx context.Context, kv *kubevirt.Client, queries *database.Queries) error {
	slog.Info("syncing VMs from cluster into inventory")

	vms, err := kv.ListVirtualMachines(ctx)
	if err != nil {
		return fmt.Errorf("sync.FromCluster: list VMs: %w", err)
	}

	slog.Info("found VMs in cluster", "count", len(vms))

	// Track which VMs exist in the cluster so we can clean up stale DB rows.
	clusterVMs := make(map[string]map[string]bool) // namespace -> name -> true

	for _, vm := range vms {
		name := vm.GetName()
		namespace := vm.GetNamespace()
		if name == "" || namespace == "" {
			continue
		}

		if clusterVMs[namespace] == nil {
			clusterVMs[namespace] = make(map[string]bool)
		}
		clusterVMs[namespace][name] = true

		_, printStatus := kubevirt.VMRunningStatus(&vm)
		ip := kubevirt.GetVMIPAddress(ctx, kv, &vm)
		cpu := kubevirt.VMCPU(&vm)
		mem := kubevirt.VMMemoryMiB(&vm)

		// Apply defaults when the VM spec is missing fields.
		if cpu == 0 {
			cpu = 1
		}
		if mem == 0 {
			mem = 512
		}

		_, err := queries.GetVM(ctx, &database.GetVMParams{
			Name: name, Namespace: namespace,
		})
		if err != nil && errors.Is(err, sql.ErrNoRows) {
			// Not yet tracked — insert.
			insertErr := queries.InsertVM(ctx, &database.InsertVMParams{
				Name:      name,
				Namespace: namespace,
				CpuCores:  cpu,
				MemoryMib: mem,
				IpAddress: ip,
				ImageUrl:  "",
				Status:    printStatus,
			})
			if insertErr != nil {
				slog.Warn("failed to insert synced VM", "name", name, "namespace", namespace, "error", insertErr)
			} else {
				slog.Info("synced new VM into inventory", "name", name, "namespace", namespace, "status", printStatus)
			}
		} else if err == nil {
			// Already tracked — update status and IP if they drifted.
			updateErr := queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
				Name:      name,
				Namespace: namespace,
				Status:    printStatus,
				IpAddress: ip,
			})
			if updateErr != nil {
				slog.Warn("failed to update synced VM status", "name", name, "namespace", namespace, "error", updateErr)
			}
		} else {
			slog.Warn("failed to look up VM during sync", "name", name, "namespace", namespace, "error", err)
		}
	}

	// Clean up DB records for VMs that no longer exist in the cluster.
	dbVMs, err := queries.ListVMs(ctx)
	if err != nil {
		slog.Warn("failed to list VMs for cleanup", "error", err)
		return nil
	}
	for _, dbVM := range dbVMs {
		if nsMap, ok := clusterVMs[dbVM.Namespace]; ok && nsMap[dbVM.Name] {
			continue // still exists in cluster
		}
		delErr := queries.DeleteVM(ctx, &database.DeleteVMParams{
			Name: dbVM.Name, Namespace: dbVM.Namespace,
		})
		if delErr != nil {
			slog.Warn("failed to delete stale VM from inventory", "name", dbVM.Name, "namespace", dbVM.Namespace, "error", delErr)
		} else {
			slog.Info("removed stale VM from inventory", "name", dbVM.Name, "namespace", dbVM.Namespace)
		}
	}

	return nil
}

// ImagesFromCluster lists every DataVolume in the cluster and reconciles them
// into the PostgreSQL inventory via upsert.
func ImagesFromCluster(ctx context.Context, kv *kubevirt.Client, queries *database.Queries) error {
	slog.Info("syncing Images (DataVolumes) from cluster into inventory")

	dvs, err := kv.ListDataVolumes(ctx, "")
	if err != nil {
		return fmt.Errorf("sync.ImagesFromCluster: list DataVolumes: %w", err)
	}

	slog.Info("found DataVolumes in cluster", "count", len(dvs))

	// Track which DataVolumes are imports so we can clean up stale DB rows
	// that belong to clone/PVC volumes.
	importNames := make(map[string]map[string]bool) // namespace -> name -> true

	for _, dv := range dvs {
		name := dv.GetName()
		namespace := dv.GetNamespace()
		if name == "" || namespace == "" {
			continue
		}

		// Only track import-sourced DataVolumes as "images" — skip
		// clone/PVC volumes that belong to individual VMs.
		if !kubevirt.DataVolumeIsImport(&dv) {
			continue
		}

		if importNames[namespace] == nil {
			importNames[namespace] = make(map[string]bool)
		}
		importNames[namespace][name] = true

		phase := kubevirt.DataVolumePhase(&dv)
		progress := kubevirt.DataVolumeProgress(&dv)
		imageURL := kubevirt.DataVolumeImageURL(&dv)
		storageSize := kubevirt.DataVolumeStorageSize(&dv)

		// Extract size_bytes from the DataVolume status if available.
		var sizeBytes int64
		if raw, found := unstructuredNestedInt64(dv.Object, "status", "progress", "total"); found {
			sizeBytes = raw
		}

		upsertErr := queries.UpsertImage(ctx, &database.UpsertImageParams{
			Name:        name,
			Namespace:   namespace,
			ImageUrl:    imageURL,
			StorageSize: storageSize,
			Phase:       phase,
			Progress:    progress,
			SizeBytes:   sizeBytes,
		})
		if upsertErr != nil {
			slog.Warn("failed to upsert synced Image (DataVolume)", "name", name, "namespace", namespace, "error", upsertErr)
		} else {
			slog.Info("synced Image into inventory", "name", name, "namespace", namespace, "phase", phase)
		}
	}

	// Clean up DB rows that no longer correspond to import-sourced
	// DataVolumes (e.g. clone volumes like dev-node-1-pvc).
	dbImages, err := queries.ListImages(ctx)
	if err != nil {
		slog.Warn("failed to list images for cleanup", "error", err)
		return nil
	}
	for _, img := range dbImages {
		if nsMap, ok := importNames[img.Namespace]; ok && nsMap[img.Name] {
			continue // still a valid import DataVolume
		}
		// This image is no longer an import — remove from inventory.
		delErr := queries.DeleteImage(ctx, &database.DeleteImageParams{
			Name: img.Name, Namespace: img.Namespace,
		})
		if delErr != nil {
			slog.Warn("failed to delete stale image", "name", img.Name, "namespace", img.Namespace, "error", delErr)
		} else {
			slog.Info("removed stale image from inventory", "name", img.Name, "namespace", img.Namespace)
		}
	}

	return nil
}

// unstructuredNestedInt64 is a tiny helper to extract an int64 from a nested
// unstructured map path.
func unstructuredNestedInt64(obj map[string]interface{}, fields ...string) (int64, bool) {
	val, found, err := unstructuredNestedField(obj, fields...)
	if err != nil || !found {
		return 0, false
	}
	switch v := val.(type) {
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case int:
		return int64(v), true
	}
	return 0, false
}

func unstructuredNestedField(obj map[string]interface{}, fields ...string) (interface{}, bool, error) {
	// Simplified version — we don't need the full k8s unstructured helper here.
	var current interface{} = obj
	for i, field := range fields {
		m, ok := current.(map[string]interface{})
		if !ok {
			return nil, false, fmt.Errorf("field %q: not a map", fields[i])
		}
		val, exists := m[field]
		if !exists {
			return nil, false, nil
		}
		current = val
	}
	return current, true, nil
}
