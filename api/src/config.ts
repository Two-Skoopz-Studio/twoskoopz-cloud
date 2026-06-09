export const config = {
  grpcHost: process.env.GRPC_HOST || 'localhost',
  grpcPort: process.env.GRPC_PORT || '50051',
  vncPort: process.env.VNC_PORT || '50052',
  port: parseInt(process.env.PORT || '3000', 10),
  databaseUrl: process.env.DATABASE_URL || 'postgres://twoskoopz:twoskoopz@localhost:5432/twoskoopz?sslmode=disable',
  protoPath: process.env.PROTO_PATH || '../proto/vmmanager.proto',
};
