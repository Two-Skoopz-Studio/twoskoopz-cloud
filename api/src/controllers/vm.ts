import type { Request, Response, NextFunction } from 'express';
import { grpcClient } from '../grpc-client.js';
import { listVms as queryListVms, getVMById } from '../db.js';
import { broadcastAll } from '../ws-server.js';

const DEFAULT_NAMESPACE = 'default';
const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Returns true when s looks like a UUID v4 string. */
function isUUID(s: string): boolean {
  return UUID_RE.test(s);
}

/**
 * Resolve a VM lookup param (UUID or name) to a gRPC-ready { name, namespace }
 * payload.  When the param is a UUID we look up the VM in the local DB first,
 * which lets us resolve the name without relying on the gRPC controller having
 * the id field (the controller may not yet be restarted with the new proto).
 */
async function resolveVM(
  param: string,
  namespace: string,
): Promise<{ name: string; namespace: string }> {
  if (isUUID(param)) {
    const row = await getVMById(param);
    if (row) {
      return { name: row.name, namespace: row.namespace };
    }
    // UUID not found in local DB — fall through and let the controller try.
  }
  return { name: param, namespace };
}

/** Extract a guaranteed-string namespace from a query param. */
function nsParam(req: Request): string {
  return typeof req.query.namespace === 'string' ? req.query.namespace : DEFAULT_NAMESPACE;
}

/** Extract the :id route param as a string. */
function idParam(req: Request): string {
  return String(req.params.id || '');
}

export async function listVms(req: Request, res: Response, _next: NextFunction) {
  const namespace = typeof req.query.namespace === 'string' ? req.query.namespace : undefined;
  const rows = await queryListVms(namespace);
  res.json({ vms: rows });
}

export async function getVM(req: Request, res: Response, _next: NextFunction) {
  const namespace = nsParam(req);
  const result = await grpcClient.getVM(await resolveVM(idParam(req), namespace));
  // Normalize: the gRPC response uses "state" (proto field); REST clients expect "status".
  const vm = (result as any).vm;
  if (vm && vm.state !== undefined) {
    vm.status = vm.state;
  }
  res.json(result);
}

export async function createVM(req: Request, res: Response, _next: NextFunction) {
  const result = await grpcClient.createVM({
    name: req.body.name,
    cpu_cores: req.body.cpu_cores,
    memory_mib: req.body.memory_mib,
    ip_address: req.body.ip_address || '',
    cloud_init_image_url: req.body.cloud_init_image_url,
    namespace: req.body.namespace || DEFAULT_NAMESPACE,
    username: req.body.username || '',
    ssh_key: req.body.ssh_key || '',
  });
  res.status(201).json(result);
  broadcastAll();
}

export async function updateVM(req: Request, res: Response, _next: NextFunction) {
  const namespace = nsParam(req);
  const result = await grpcClient.updateVM({
    ...(await resolveVM(idParam(req), namespace)),
    cpu_cores: req.body.cpu_cores || 0,
    memory_mib: req.body.memory_mib || 0,
    ip_address: req.body.ip_address || '',
    cloud_init_image_url: req.body.cloud_init_image_url || '',
    username: req.body.username || '',
    ssh_key: req.body.ssh_key || '',
  });
  res.json(result);
  broadcastAll();
}

export async function startVM(req: Request, res: Response, _next: NextFunction) {
  const namespace = nsParam(req);
  const result = await grpcClient.startVM(await resolveVM(idParam(req), namespace));
  res.json(result);
  broadcastAll();
}

export async function stopVM(req: Request, res: Response, _next: NextFunction) {
  const namespace = nsParam(req);
  const result = await grpcClient.stopVM(await resolveVM(idParam(req), namespace));
  res.json(result);
  broadcastAll();
}

export async function restartVM(req: Request, res: Response, _next: NextFunction) {
  const namespace = nsParam(req);
  const result = await grpcClient.restartVM(await resolveVM(idParam(req), namespace));
  res.json(result);
  broadcastAll();
}

export async function deleteVM(req: Request, res: Response, _next: NextFunction) {
  const namespace = nsParam(req);
  const result = await grpcClient.deleteVM(await resolveVM(idParam(req), namespace));
  res.json(result);
  broadcastAll();
}
