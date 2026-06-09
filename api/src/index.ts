import http from 'http';
import express from 'express';
import router from './routes/index.js';
import { errorHandler } from './middleware/index.js';
import { config } from './config.js';
import { closePool } from './db.js';
import { setupWebSocket } from './ws-server.js';
import { setupVNCProxy } from './vnc-proxy.js';

const app = express();
app.use(express.json());
app.use('/', router);
app.use(errorHandler);

const server = http.createServer(app);
setupWebSocket(server);
setupVNCProxy(server);

server.listen(config.port, () => {
  console.log(`API Gateway running at http://localhost:${config.port}`);
  console.log(`WebSocket at ws://localhost:${config.port}/api/v1/vms/ws`);
  console.log(`gRPC backend: ${config.grpcHost}:${config.grpcPort}`);
});

async function shutdown() {
  console.log('Shutting down...');
  server.close();
  await closePool();
  process.exit(0);
}

process.on('SIGINT', shutdown);
process.on('SIGTERM', shutdown);
