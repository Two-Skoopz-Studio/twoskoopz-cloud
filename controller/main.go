// TwoSkoopz Controller — a gRPC server that orchestrates KubeVirt-backed VMs
// on a k3s cluster and persists inventory state to PostgreSQL.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/database"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/kubevirt"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/server"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/sync"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/template"
	pb "github.com/Two-Skoopz-Studio/twoskoopz-cloud/proto/generated/go/vmmanager"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// ---- config ---------------------------------------------------------
	port := envOrDefault("GRPC_PORT", "50051")
	vncPort := envOrDefault("VNC_PORT", "50052")
	dbURL := envOrDefault("DATABASE_URL", "postgres://twoskoopz:twoskoopz@localhost:5432/twoskoopz?sslmode=disable")
	templatesDir := envOrDefault("TEMPLATES_DIR", "../scripts")
	migrationsDir := envOrDefault("MIGRATIONS_DIR", "../sqlc/migrations")

	// ---- dependencies ---------------------------------------------------
	slog.Info("initializing template engine", "dir", templatesDir)
	tmpl, err := template.NewEngine(templatesDir)
	if err != nil {
		return fmt.Errorf("template engine: %w", err)
	}

	slog.Info("connecting to Kubernetes (in-cluster or kubeconfig)")
	kv, err := kubevirt.NewClient()
	if err != nil {
		return fmt.Errorf("kubevirt client: %w", err)
	}

	slog.Info("connecting to PostgreSQL", "url", maskConnStr(dbURL))
	queries, err := database.Connect(dbURL, migrationsDir)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer queries.Close()

	// ---- sync cluster state into inventory --------------------------------
	if err := sync.FromCluster(context.Background(), kv, queries); err != nil {
		slog.Warn("VM cluster sync failed, continuing anyway", "error", err)
	}

	if err := sync.ImagesFromCluster(context.Background(), kv, queries); err != nil {
		slog.Warn("Image cluster sync failed, continuing anyway", "error", err)
	}

	// Background sync keeps inventory aligned with cluster state.
	go func() {
		for {
			time.Sleep(30 * time.Second)
			if err := sync.FromCluster(context.Background(), kv, queries); err != nil {
				slog.Warn("background VM sync failed", "error", err)
			}
			if err := sync.ImagesFromCluster(context.Background(), kv, queries); err != nil {
				slog.Warn("background Image sync failed", "error", err)
			}
		}
	}()

	// ---- gRPC server ----------------------------------------------------
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("listen :%s: %w", port, err)
	}

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			loggingInterceptor(),
			recoveryInterceptor(),
		),
	)

	svc := server.New(kv, queries, tmpl)
	pb.RegisterVMManagerServer(grpcServer, svc)

	// Enable server reflection for debugging (grpcurl, etc.).
	reflection.Register(grpcServer)

	// ---- VNC HTTP server --------------------------------------------------
	vncMux := http.NewServeMux()
	vncMux.HandleFunc("/vnc", server.VNCHandler(kv))
	vncSrv := &http.Server{
		Addr:    ":" + vncPort,
		Handler: vncMux,
	}

	// ---- signal handling ------------------------------------------------
	errCh := make(chan error, 2)
	go func() {
		slog.Info("gRPC server starting", "port", port)
		if err := grpcServer.Serve(lis); err != nil {
			errCh <- fmt.Errorf("grpc serve: %w", err)
		}
	}()
	go func() {
		slog.Info("VNC HTTP server starting", "port", vncPort)
		if err := vncSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("vnc serve: %w", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		slog.Info("received signal, shutting down", "signal", sig.String())
	case err := <-errCh:
		slog.Error("server error", "error", err)
	}

	grpcServer.GracefulStop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := vncSrv.Shutdown(ctx); err != nil {
		slog.Error("VNC HTTP server shutdown error", "error", err)
	}
	slog.Info("server stopped")
	return nil
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// maskConnStr hides the password in log output.
func maskConnStr(s string) string {
	// Naive: hide anything between "://" and "@".
	// For user:pass@host → user:***@host
	idx := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ':' && i+2 < len(s) && s[i+1] == '/' && s[i+2] == '/' {
			idx = i + 3
			break
		}
	}
	if idx == 0 {
		return s
	}
	atIdx := 0
	for i := idx; i < len(s); i++ {
		if s[i] == '@' {
			atIdx = i
			break
		}
	}
	if atIdx == 0 {
		return s
	}
	// Keep user, hide password.
	userEnd := 0
	for i := idx; i < atIdx; i++ {
		if s[i] == ':' {
			userEnd = i
			break
		}
	}
	if userEnd == 0 {
		return s
	}
	return s[:userEnd+1] + "***" + s[atIdx:]
}

// ---------------------------------------------------------------------------
// gRPC interceptors
// ---------------------------------------------------------------------------

func loggingInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		slog.Info("grpc request", "method", info.FullMethod)
		resp, err := handler(ctx, req)
		if err != nil {
			slog.Error("grpc error", "method", info.FullMethod, "error", err)
		}
		return resp, err
	}
}

func recoveryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered", "method", info.FullMethod, "panic", r)
				err = fmt.Errorf("internal server error")
			}
		}()
		return handler(ctx, req)
	}
}
