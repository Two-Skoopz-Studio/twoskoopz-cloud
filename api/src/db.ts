import pg from 'pg';
import { config } from './config.js';
import { logger } from './logger.js';

const { Pool } = pg;

export const pool = new Pool({
  connectionString: config.databaseUrl,
  max: 10,
  idleTimeoutMillis: 30_000,
});

pool.on('error', (err) => {
  logger.error('Unexpected PostgreSQL pool error', { error: String(err) });
});

export interface VmRow {
  id: string;
  name: string;
  namespace: string;
  cpu_cores: number;
  memory_mib: number;
  ip_address: string;
  image_url: string;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface ImageRow {
  id: string;
  name: string;
  namespace: string;
  image_url: string;
  storage_size: string;
  phase: string;
  progress: string;
  size_bytes: number;
  created_at: string;
  updated_at: string;
}

export async function getVMById(id: string): Promise<VmRow | null> {
  const result = await pool.query<VmRow>(
    'SELECT id, name, namespace, cpu_cores, memory_mib, ip_address, image_url, status, created_at, updated_at FROM vms WHERE id = $1',
    [id],
  );
  return result.rows[0] || null;
}

export async function listVms(namespace?: string): Promise<VmRow[]> {
  if (namespace) {
    const result = await pool.query<VmRow>(
      'SELECT id, name, namespace, cpu_cores, memory_mib, ip_address, image_url, status, created_at, updated_at FROM vms WHERE namespace = $1 ORDER BY created_at DESC',
      [namespace],
    );
    return result.rows;
  }
  const result = await pool.query<VmRow>(
    'SELECT id, name, namespace, cpu_cores, memory_mib, ip_address, image_url, status, created_at, updated_at FROM vms ORDER BY created_at DESC',
  );
  return result.rows;
}

export async function listImagesFromDB(namespace?: string): Promise<ImageRow[]> {
  if (namespace) {
    const result = await pool.query<ImageRow>(
      'SELECT id, name, namespace, image_url, storage_size, phase, progress, size_bytes, created_at, updated_at FROM images WHERE namespace = $1 ORDER BY created_at DESC',
      [namespace],
    );
    return result.rows;
  }
  const result = await pool.query<ImageRow>(
    'SELECT id, name, namespace, image_url, storage_size, phase, progress, size_bytes, created_at, updated_at FROM images ORDER BY created_at DESC',
  );
  return result.rows;
}

export async function closePool(): Promise<void> {
  await pool.end();
}
