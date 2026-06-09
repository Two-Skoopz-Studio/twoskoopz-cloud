import { Router } from 'express';
import { vmRoutes } from './vm.js';
import { imageRoutes } from './images.js';
import { podRoutes } from './pods.js';

const router = Router();

router.get('/health', (_req, res) => {
  res.json({ status: 'ok' });
});

router.use('/api/v1/vms', vmRoutes);
router.use('/api/v1/images', imageRoutes);
router.use('/api/v1/pods', podRoutes);

export default router;
