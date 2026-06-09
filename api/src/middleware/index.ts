import grpc from '@grpc/grpc-js';
import type { Request, Response, NextFunction } from 'express';

function grpcCodeToHttpStatus(code: number): number {
  switch (code) {
    case grpc.status.INVALID_ARGUMENT:
    case grpc.status.FAILED_PRECONDITION:
    case grpc.status.OUT_OF_RANGE:
      return 400;
    case grpc.status.UNAUTHENTICATED:
      return 401;
    case grpc.status.PERMISSION_DENIED:
      return 403;
    case grpc.status.NOT_FOUND:
      return 404;
    case grpc.status.ALREADY_EXISTS:
    case grpc.status.ABORTED:
      return 409;
    case grpc.status.RESOURCE_EXHAUSTED:
      return 429;
    case grpc.status.CANCELLED:
      return 499;
    case grpc.status.UNIMPLEMENTED:
      return 501;
    case grpc.status.UNAVAILABLE:
      return 503;
    case grpc.status.DEADLINE_EXCEEDED:
      return 504;
    case grpc.status.INTERNAL:
    case grpc.status.DATA_LOSS:
    case grpc.status.UNKNOWN:
    default:
      return 500;
  }
}

export interface GrpcError extends Error {
  code?: number;
  details?: string;
}

export function errorHandler(
  err: GrpcError | Error,
  _req: Request,
  res: Response,
  _next: NextFunction,
): void {
  const grpcErr = err as GrpcError;
  const httpStatus =
    grpcErr.code != null
      ? grpcCodeToHttpStatus(grpcErr.code)
      : 500;

  res.status(httpStatus).json({
    error: grpcErr.details || grpcErr.message || 'Internal server error',
  });
}
