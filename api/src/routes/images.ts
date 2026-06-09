import { Router } from 'express';
import { listImages, createImage, deleteImage } from '../controllers/images.js';

export const imageRoutes = Router();

imageRoutes.get('/', listImages);
imageRoutes.post('/', createImage);
imageRoutes.delete('/:id', deleteImage);
