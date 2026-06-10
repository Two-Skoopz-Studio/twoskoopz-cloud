import { WebSocketServer, WebSocket } from 'ws';
import type { Server } from 'http';
import { listVms as queryListVms, listImagesFromDB } from './db.js';

interface ConnectionInfo {
  path: string;
}

const clients = new Map<WebSocket, ConnectionInfo>();
let wss: WebSocketServer | null = null;

export function setupWebSocket(server: Server) {
  wss = new WebSocketServer({ noServer: true });

  server.on('upgrade', (req, socket, head) => {
    // Support both the legacy VM-only endpoint and a new combined endpoint.
    if (req.url === '/api/v1/vms/ws' || req.url === '/api/v1/ws') {
      wss!.handleUpgrade(req, socket, head, (ws) => {
        // Store the requested path so we know what data to push.
        clients.set(ws, { path: req.url || '/api/v1/ws' });
        wss!.emit('connection', ws, req);
      });
    }
  });

  wss.on('connection', async (ws: WebSocket) => {
    // Send current state immediately on connect.
    const info = clients.get(ws);
    const payload = await buildPayload(info?.path);
    ws.send(JSON.stringify(payload));

    ws.on('close', () => clients.delete(ws));
    ws.on('error', () => clients.delete(ws));
  });

  // Periodic push to catch status changes from controller background sync.
  setInterval(async () => {
    if (clients.size === 0) return;
    // Fetch VMs and Images independently — a failure in one must not block
    // the other from reaching clients.
    const [vms, images] = await Promise.allSettled([
      queryListVms(),
      listImagesFromDB(),
    ]);
    const vmsData = vms.status === 'fulfilled' ? vms.value : [];
    const imgData = images.status === 'fulfilled' ? images.value : [];

    const fullMsg = JSON.stringify({ vms: vmsData, images: imgData });
    const vmsMsg = JSON.stringify({ vms: vmsData });

    for (const [client, info] of clients) {
      if (client.readyState !== WebSocket.OPEN) continue;
      // Legacy endpoint only gets VMs; new endpoint gets both.
      if (info.path === '/api/v1/vms/ws') {
        client.send(vmsMsg);
      } else {
        client.send(fullMsg);
      }
    }
  }, 5_000);
}

async function buildPayload(path?: string) {
  const [vmsResult, imgResult] = await Promise.allSettled([
    queryListVms(),
    path === '/api/v1/ws' ? listImagesFromDB() : Promise.resolve([]),
  ]);
  const vms = vmsResult.status === 'fulfilled' ? vmsResult.value : [];
  const images = imgResult.status === 'fulfilled' ? imgResult.value : [];
  return { vms, images };
}

// broadcastAll pushes current state (VMs + images) to every connected client.
export async function broadcastAll() {
  if (clients.size === 0) return;
  const [vmsResult, imgResult] = await Promise.allSettled([
    queryListVms(),
    listImagesFromDB(),
  ]);
  const vms = vmsResult.status === 'fulfilled' ? vmsResult.value : [];
  const images = imgResult.status === 'fulfilled' ? imgResult.value : [];
  const fullMsg = JSON.stringify({ vms, images });
  const vmsMsg = JSON.stringify({ vms });

  for (const [client, info] of clients) {
    if (client.readyState !== WebSocket.OPEN) continue;
    if (info.path === '/api/v1/vms/ws') {
      client.send(vmsMsg);
    } else {
      client.send(fullMsg);
    }
  }
}

// getWSClients returns the internal WebSocket clients map so callers can
// iterate over connected clients (e.g. for graceful shutdown).
export function getWSClients(): Map<WebSocket, ConnectionInfo> {
  return clients;
}
