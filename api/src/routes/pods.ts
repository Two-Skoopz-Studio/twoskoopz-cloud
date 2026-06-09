import { Router } from 'express';
import { listPods } from '../controllers/pods.js';

export const podRoutes = Router();

podRoutes.get('/', listPods);
