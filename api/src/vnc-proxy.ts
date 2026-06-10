import type { Server } from 'http';
import { WebSocketServer, WebSocket } from 'ws';
import { config } from './config.js';
import { getVMById } from './db.js';
import { logger } from './logger.js';

/**
 * Set up a WebSocket proxy for VNC connections.
 *
 * Accepts connections at /api/v1/vms/:id/vnc?namespace=...
 * Upgrades the browser connection immediately, then resolves the VM and
 * connects to the Go controller's VNC handler asynchronously. Messages
 * from the browser are buffered until the upstream connection is ready.
 */
export function setupVNCProxy(server: Server) {
  const wss = new WebSocketServer({ noServer: true });

  server.on('upgrade', (req, socket, head) => {
    // Match /api/v1/vms/:id/vnc
    const match = req.url?.match(/^\/api\/v1\/vms\/([^/?]+)\/vnc/);
    if (!match) return;

    const vmId = match[1]!; // guaranteed by regex capture group

    // Extract namespace from query string
    const fullUrl = req.url || '/';
    const url = new URL(fullUrl, `http://${req.headers.host || 'localhost'}`);
    const namespace = url.searchParams.get('namespace') || 'default';

    // Upgrade the browser connection immediately so the handshake completes
    // without timing out. We connect to the upstream controller async below.
    wss.handleUpgrade(req, socket, head, (browserWS) => {
      let closed = false;
      let controllerWS: WebSocket | null = null;
      const pendingMessages: Buffer[] = [];

      function cleanup() {
        if (closed) return;
        closed = true;
        pendingMessages.length = 0;
        try { browserWS.close(); } catch (_) { /* ignore */ }
        try { controllerWS?.close(); } catch (_) { /* ignore */ }
      }

      // Buffer messages from the browser until the controller is connected.
      browserWS.on('message', (data) => {
        if (closed) return;
        const buf = Buffer.isBuffer(data) ? data : Buffer.from(data as any);
        if (controllerWS && controllerWS.readyState === WebSocket.OPEN) {
          controllerWS.send(buf);
        } else {
          pendingMessages.push(buf);
        }
      });

      browserWS.on('close', cleanup);
      browserWS.on('error', cleanup);

      // Resolve VM and connect to the Go controller asynchronously.
      getVMById(vmId)
        .then((vm) => {
          if (closed) return;

          if (!vm) {
            logger.error('VNC proxy: VM not found', { vmId });
            browserWS.close(4001, 'VM not found');
            return;
          }

          const vmName = vm.name;
          const vmNamespace = vm.namespace || namespace;

          logger.info('VNC proxy: connecting to controller', { namespace: vmNamespace, name: vmName });

          const controllerURL =
            `ws://${config.grpcHost}:${config.vncPort}/vnc` +
            `?namespace=${encodeURIComponent(vmNamespace)}` +
            `&name=${encodeURIComponent(vmName)}`;

          controllerWS = new WebSocket(controllerURL);

          controllerWS.on('open', () => {
            if (closed) {
              controllerWS!.close();
              return;
            }

            // Flush any messages the browser sent while we were connecting.
            for (const msg of pendingMessages) {
              if (controllerWS!.readyState === WebSocket.OPEN) {
                controllerWS!.send(msg);
              }
            }
            pendingMessages.length = 0;
          });

          // Controller → Browser
          controllerWS.on('message', (data) => {
            if (closed) return;
            if (browserWS.readyState === WebSocket.OPEN) {
              browserWS.send(data);
            }
          });

          controllerWS.on('close', () => {
            if (!closed) browserWS.close();
            cleanup();
          });
          controllerWS.on('error', (err) => {
            logger.error('VNC proxy: controller error', { namespace: vmNamespace, name: vmName, error: err.message });
            if (!closed) browserWS.close(4002, 'Upstream connection failed');
            cleanup();
          });
        })
        .catch((err) => {
          logger.error('VNC proxy: DB lookup failed', { vmId, error: String(err) });
          if (!closed) browserWS.close(4002, 'DB lookup failed');
          cleanup();
        });
    });
  });
}
