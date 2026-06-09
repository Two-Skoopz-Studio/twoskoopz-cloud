# TwoSkoopz Cloud

A self-hosted virtualization management platform that pairs a lightweight Kubernetes cluster (k3s + KubeVirt) with a modern three-tier control plane for provisioning and operating VMs.

![VM Detail page with VNC console](img/twoskoopz-cloud-vnc.png)

## Overview

TwoSkoopz Cloud lets you run virtual machines on bare-metal or cloud instances as easily as cloud VMs — without a full OpenStack deployment. It layers a Go gRPC controller, a TypeScript API gateway, and a React dashboard on top of **k3s** and **KubeVirt** to give you:

- **VM lifecycle management** — create, start, stop, restart, and delete VMs through the UI or REST API
- **In-browser VNC console** — connect to running VMs directly from the detail page via noVNC
- **Live WebSocket updates** — VM and image state pushed to the dashboard every 5 seconds
- **Image management** — import OS images (qcow2/raw) via URL; DataVolume-backed cloning
- **IP auto-discovery** — guest-agent reported IPs, VMI interfaces, pod annotations, and cloud-init fallback
- **Multi-namespace** — organize VMs across Kubernetes namespaces with a filterable dashboard

## Architecture

```
┌──────────────┐     watches / mutates       ┌──────────────┐
│   KubeVirt   │ ◄────────────────────────── │  Controller  │
│  (k3s CRDs)  │ ──────────────────────────► │  (Go gRPC)   │
│              │     state changes            │   :50051     │
└──────────────┘                             └──────┬───────┘
                                                    │
                                              write │ read
                                                    ▼
┌──────────────┐  read (list)  ┌──────────────┐
│  PostgreSQL  │ ◄──────────── │  API Gateway │
│  (inventory) │               │  (Node/TS)   │
└──────────────┘               │   :3000      │
                               └──────┬───────┘
                                      │
                                REST  │  WebSocket
                                      ▼
                               ┌──────────────┐
                               │   React UI   │
                               │   :5173      │
                               └──────────────┘
```

| Component | Language | Port | Purpose |
|---|---|---|---|
| **Controller** | Go | 50051 (gRPC) | Orchestrates KubeVirt CRDs, syncs cluster state to Postgres |
| **API Gateway** | TypeScript (Express) | 3000 (HTTP/WS) | REST API, WebSocket push, VNC proxy |
| **UI** | React + TypeScript (Vite) | 5173 | Dashboard, VM detail, VNC console, image/pod tables |
| **Database** | PostgreSQL 17 | 5432 | VM inventory, image registry |

## Repository Structure

```
twoskoopz-cloud/
├── proto/                  # Protobuf API contract (single source of truth)
│   └── vmmanager.proto     # 11 RPCs: VM lifecycle + images + pods
├── controller/             # Go gRPC server
│   ├── main.go
│   └── internal/
│       ├── server/         # gRPC handlers, validation, cloud-init rendering
│       ├── kubevirt/       # KubeVirt / dynamic client, IP discovery pipeline
│       ├── database/       # SQLC-generated queries (Postgres)
│       ├── sync/           # 30s cluster ↔ DB reconciliation
│       └── template/       # YAML template rendering for VM + DataVolume specs
├── api/                    # TypeScript Express gateway
│   └── src/
│       ├── index.ts        # Server entry point + graceful shutdown
│       ├── grpc-client.ts  # Dynamic proto loading, promisified gRPC methods
│       ├── db.ts           # Direct Postgres reads (bypass gRPC for list ops)
│       ├── ws-server.ts    # WebSocket server, periodic state push
│       ├── vnc-proxy.ts    # WebSocket VNC proxy (guest-agent validated)
│       ├── routes/         # Express route definitions
│       ├── controllers/    # UUID resolution, gRPC delegation
│       └── middleware/     # gRPC → HTTP status mapping
├── ui/                     # React dashboard (Vite + Tailwind CSS)
│   └── src/
│       ├── App.tsx         # Routes: /, /pods, /images, /vms/:namespace/:id
│       ├── context/        # WebSocket context + VM actions
│       ├── api/client.ts   # Typed fetch functions for all endpoints
│       └── components/     # Dashboard, VMDetail, VNC console, modals, tables
├── sqlc/                   # Database layer
│   ├── queries.sql         # 17 parameterized queries (VM + image CRUD)
│   └── migrations/         # DDL: vms table, images table
└── scripts/                # Bootstrap + YAML templates
    ├── bootstrap.sh        # Full cluster setup (k3s, KubeVirt, Multus, CDI)
    ├── ubuntu-template.yaml
    └── base-ubuntu-img.yaml
```

## Getting Started

### Prerequisites

- **Bare metal or VM** running Ubuntu 24.04+ with a public IP or bridge-capable NIC
- **PostgreSQL 17** (can be local or Docker)
- **k3s** with KubeVirt, Multus CNI, and CDI installed (use the bootstrap script)

### Quick Start

**1. Bootstrap the cluster (master node)**

```bash
sudo bash scripts/bootstrap.sh
```

This installs k3s, configures a Linux bridge, deploys Multus CNI, KubeVirt, and the Containerized Data Importer — everything needed to run VMs.

**2. Start PostgreSQL**

```bash
docker run -d --name twoskoopz-db \
  -e POSTGRES_USER=twoskoopz -e POSTGRES_PASSWORD=twoskoopz \
  -e POSTGRES_DB=twoskoopz -p 5432:5432 postgres:17-alpine
```

**3. Run database migrations**

```bash
# Apply migrations in sqlc/migrations/ in order:
psql postgres://twoskoopz:twoskoopz@localhost:5432/twoskoopz \
  -f sqlc/migrations/001_initial_schema.up.sql
psql postgres://twoskoopz:twoskoopz@localhost:5432/twoskoopz \
  -f sqlc/migrations/002_images.up.sql
```

**4. Regenerate generated code**

```bash
# Go protobuf stubs
cd proto && make go

# SQLC database layer
cd sqlc && sqlc generate
```

**5. Start the services**

```bash
# Controller (gRPC :50051)
cd controller && go run main.go

# API Gateway (HTTP :3000)
cd api && npx tsx src/index.ts

# UI (Vite dev server :5173)
cd ui && npx vite --host
```

**6. Open the dashboard**

Navigate to `http://localhost:5173`. The dashboard connects to the API gateway at `localhost:3000`.

## API Endpoints

### VMs

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/vms` | List all VMs (from Postgres, fast) |
| `GET` | `/api/v1/vms/:namespace?` | List VMs filtered by namespace |
| `GET` | `/api/v1/vms/:id` | Get VM detail (UUID-based, via gRPC) |
| `POST` | `/api/v1/vms` | Create a VM |
| `PUT` | `/api/v1/vms/:id` | Update VM resources |
| `POST` | `/api/v1/vms/:id/start` | Start a VM |
| `POST` | `/api/v1/vms/:id/stop` | Stop a VM |
| `POST` | `/api/v1/vms/:id/restart` | Restart a VM |
| `DELETE` | `/api/v1/vms/:id` | Delete a VM |
| `WS` | `/api/v1/vms/:id/vnc` | VNC console WebSocket |

### Images

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/images` | List all images |
| `POST` | `/api/v1/images` | Import an OS image (DataVolume) |
| `DELETE` | `/api/v1/images/:name` | Delete an image |

### Pods & Health

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/pods` | List virt-launcher pods |
| `GET` | `/health` | Basic health check |
| `GET` | `/health?deep=true` | Deep health (checks DB + gRPC) |
| `WS` | `/api/v1/ws` | Real-time VM + image state stream |

## How It Works

### VM Creation Flow

1. User submits a form (name, CPU, memory, OS image, optional static IP) in the React UI
2. API gateway forwards a `CreateVM` gRPC call to the controller
3. Controller validates inputs, renders a KubeVirt VirtualMachine YAML + cloud-init config
4. KubeVirt schedules the virt-launcher pod, CDI clones the base image
5. Controller persists VM metadata (UUID, specs, status) to Postgres
6. WebSocket pushes the new VM to all connected dashboards

### IP Discovery Pipeline

When a VM starts, the controller discovers its IP address through a four-stage fallback:

1. **Guest agent VMI** — reads `status.interfaces` from the VMI (requires `qemu-guest-agent`)
2. **VM embedded VMI status** — checks `status.virtualMachineInstanceStatus.interfaces`
3. **Pod Multus annotation** — parses `k8s.v1.cni.cncf.io/network-status` on the virt-launcher pod
4. **Cloud-init static IP** — falls back to the static IP from the network config

### Cluster Sync

Every 30 seconds, the controller reconciles the cluster state with the database:

- Inserts VMs and images that exist in KubeVirt but not in the database
- Updates status and IP addresses for tracked VMs
- Removes stale database records for deleted cluster resources

### WebSocket Push

The API gateway maintains a WebSocket endpoint (`/api/v1/ws`) that pushes VM and image lists every 5 seconds, plus immediately after any mutation (create/start/stop/delete). The React UI subscribes on mount and updates in place — no polling needed for the dashboard or VM list.

## Design Decisions

- **Monorepo, not split repos.** The three tiers share a proto contract and deploy together. A single PR can span proto → handler → route → component without cross-repo coordination.
- **Postgres as an inventory, not a cache.** The database holds what *should* exist. The 30-second sync loop reconciles it with what *actually* exists in the cluster. This means the API gateway can answer list queries from Postgres directly (fast, no gRPC overhead).
- **UUID-based lookups everywhere.** VM detail pages use database UUIDs in URLs (`/vms/:namespace/:uuid`). The API gateway resolves UUIDs via a direct DB query before forwarding to gRPC. This survives controller restarts that would lose the in-memory proto stub.
- **gRPC for mutations, REST+WS for reads.** Create/update/delete operations flow through the Go controller for orchestration. List and detail reads hit Postgres directly from the API gateway. WebSocket pushes keep the UI live.
- **Cloud-init with guest agent.** Every VM gets cloud-init that installs and starts `qemu-guest-agent` so KubeVirt can report accurate IPs, even for DHCP-assigned addresses.

## Tech Stack

| Layer | Technology |
|---|---|
| Hypervisor | KubeVirt on k3s (Kubernetes) |
| Networking | Multus CNI with Linux bridge attachment |
| Storage | Containerized Data Importer (CDI) — DataVolume PVCs |
| Controller | Go · gRPC · pgx · client-go |
| API Gateway | TypeScript · Express · WebSocket · protobuf · pg |
| UI | React · TypeScript · Vite · Tailwind CSS · noVNC |
| Database | PostgreSQL 17 · SQLC (typed query generation) |
| API Contract | Protocol Buffers (proto3) |

## License

[License TBD]
