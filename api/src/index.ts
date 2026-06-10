import http from 'http';
import { WebSocket } from 'ws';
import express from 'express';
import router from './routes/index.js';
import { errorHandler } from './middleware/index.js';
import { config } from './config.js';
import { closePool } from './db.js';
import { setupWebSocket, getWSClients } from './ws-server.js';
import { setupVNCProxy } from './vnc-proxy.js';
import { logger } from './logger.js';

const app = express();
app.use(express.json());
app.use('/', router);
app.use(errorHandler);

const server = http.createServer(app);
setupWebSocket(server);
setupVNCProxy(server);

server.listen(config.port, () => {
  logger.info('API Gateway running', { port: config.port });
  logger.info('WebSocket endpoint ready', { path: '/api/v1/vms/ws' });
  logger.info('gRPC backend configured', { host: config.grpcHost, port: config.grpcPort });
});

async function shutdown() {
  logger.info('Shutting down...');
  // Close WebSocket connections gracefully.
  for (const [ws] of getWSClients()) {
    if (ws.readyState === WebSocket.OPEN) {
      ws.close(1001, 'Server shutting down');
    }
  }
  server.close();
  await closePool();
  process.exit(0);
}

process.on('SIGINT', shutdown);
process.on('SIGTERM', shutdown);
