import type { Request, Response, NextFunction } from 'express';
import { grpcClient } from '../grpc-client.js';

export async function listPods(req: Request, res: Response, _next: NextFunction) {
  const namespace = typeof req.query.namespace === 'string' ? req.query.namespace : '';
  const result = await grpcClient.listPods({ namespace });
  res.json(result);
}
