import type { Request, Response, NextFunction } from 'express';
import { grpcClient } from '../grpc-client.js';

const DEFAULT_NAMESPACE = 'default';

export async function listImages(req: Request, res: Response, _next: NextFunction) {
  const namespace = typeof req.query.namespace === 'string' ? req.query.namespace : '';
  const result = await grpcClient.listImages({ namespace });
  res.json(result);
}

export async function createImage(req: Request, res: Response, _next: NextFunction) {
  const result = await grpcClient.createImage({
    image_url: req.body.image_url,
    name: req.body.name || '',
    namespace: req.body.namespace || DEFAULT_NAMESPACE,
    storage_size: req.body.storage_size || '',
  });
  res.status(201).json(result);
}

export async function deleteImage(req: Request, res: Response, _next: NextFunction) {
  const namespace = typeof req.query.namespace === 'string' ? req.query.namespace : DEFAULT_NAMESPACE;
  const result = await grpcClient.deleteImage({ name: req.params.id, namespace });
  res.json(result);
}
