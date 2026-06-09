import grpc from '@grpc/grpc-js';
import protoLoader from '@grpc/proto-loader';
import { promisify } from 'util';
import { config } from './config.js';

const packageDefinition = protoLoader.loadSync(config.protoPath, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true,
});

const proto = grpc.loadPackageDefinition(packageDefinition) as any;

const client = new proto.vmmanager.VMManager(
  `${config.grpcHost}:${config.grpcPort}`,
  grpc.credentials.createInsecure(),
);

export const grpcClient = {
  // VM lifecycle
  createVM: promisify(client.CreateVM.bind(client)),
  getVM: promisify(client.GetVM.bind(client)),
  updateVM: promisify(client.UpdateVM.bind(client)),
  startVM: promisify(client.StartVM.bind(client)),
  stopVM: promisify(client.StopVM.bind(client)),
  restartVM: promisify(client.RestartVM.bind(client)),
  deleteVM: promisify(client.DeleteVM.bind(client)),

  // Image management
  createImage: promisify(client.CreateImage.bind(client)),
  listImages: promisify(client.ListImages.bind(client)),
  deleteImage: promisify(client.DeleteImage.bind(client)),

  // Pod listing
  listPods: promisify(client.ListPods.bind(client)),
};
