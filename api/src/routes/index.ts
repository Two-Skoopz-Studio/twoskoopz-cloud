import { Router } from 'express';
import { vmRoutes } from './vm.js';
import { imageRoutes } from './images.js';
import { podRoutes } from './pods.js';
import { pool } from '../db.js';
import { grpcClient } from '../grpc-client.js';

const router = Router();

router.get('/health', async (req, res) => {
  if (req.query.deep === 'true') {
    const checks: Record<string, string> = {};
    try {
      await pool.query('SELECT 1');
      checks.db = 'ok';
    } catch (e: any) {
      checks.db = `error: ${e.message || e}`;
    }
    try {
      await grpcClient.listPods({ namespace: '' });
      checks.grpc = 'ok';
    } catch (e: any) {
      checks.grpc = `error: ${e.message || e}`;
    }
    const allOk = Object.values(checks).every((v) => v === 'ok');
    res.status(allOk ? 200 : 503).json({ status: allOk ? 'ok' : 'degraded', checks });
    return;
  }
  res.json({ status: 'ok' });
});

router.use('/api/v1/vms', vmRoutes);
router.use('/api/v1/images', imageRoutes);
router.use('/api/v1/pods', podRoutes);

export default router;
