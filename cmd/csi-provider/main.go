package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"google.golang.org/grpc"
	pb "sigs.k8s.io/secrets-store-csi-driver/provider/v1alpha1"

	"github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/config"
	"github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/server"
	"github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/smclient"
)

func main() {
	endpoint := flag.String("endpoint", "/var/run/secrets-store-csi-providers/do-secrets-manager.sock", "Unix socket path for CSI driver gRPC.")
	healthAddr := flag.String("health-addr", ":8080", "HTTP listen address for /health/ready.")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log, *endpoint, *healthAddr); err != nil {
		log.Error("provider exited with error", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, endpoint, healthAddr string) error {
	fetcher, err := smclient.NewFromEnv()
	if err != nil {
		return fmt.Errorf("configure secrets manager client: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(endpoint), 0o755); err != nil {
		return fmt.Errorf("create socket directory: %w", err)
	}
	if err := removeIfExists(endpoint); err != nil {
		return err
	}

	lis, err := net.Listen("unix", endpoint)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", endpoint, err)
	}
	defer func() { _ = lis.Close() }()

	srv := grpc.NewServer()
	pb.RegisterCSIDriverProviderServer(srv, server.New(log, fetcher))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	go func() {
		<-ctx.Done()
		log.Info("shutting down")
		srv.GracefulStop()
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(config.ProviderName + " ok"))
	})
	hs := &http.Server{Addr: healthAddr, Handler: mux}
	go func() {
		log.Info("health listener starting", "addr", healthAddr)
		if err := hs.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("health listener failed", "err", err)
		}
	}()
	defer func() { _ = hs.Shutdown(context.Background()) }()

	log.Info("starting provider", "provider", config.ProviderName, "endpoint", endpoint)
	if err := srv.Serve(lis); err != nil {
		return fmt.Errorf("grpc serve: %w", err)
	}
	return nil
}

func removeIfExists(path string) error {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat socket path: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove stale socket: %w", err)
	}
	return nil
}
