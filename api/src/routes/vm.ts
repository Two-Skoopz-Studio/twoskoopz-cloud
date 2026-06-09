import { Router } from 'express';
import {
  listVms,
  getVM,
  createVM,
  updateVM,
  startVM,
  stopVM,
  restartVM,
  deleteVM,
} from '../controllers/vm.js';

export const vmRoutes = Router();

vmRoutes.get('/', listVms);
vmRoutes.get('/:id', getVM);
vmRoutes.post('/', createVM);
vmRoutes.put('/:id', updateVM);
vmRoutes.post('/:id/start', startVM);
vmRoutes.post('/:id/stop', stopVM);
vmRoutes.post('/:id/restart', restartVM);
vmRoutes.delete('/:id', deleteVM);
