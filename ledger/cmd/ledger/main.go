package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Glide28/go_hw_10/ledger"
	ledgerrpc "github.com/Glide28/go_hw_10/ledger/rpc"
	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type healthServer struct {
	healthpb.UnimplementedHealthServer
	ready    func(context.Context) bool
	stopping atomic.Bool
}

func (h *healthServer) Check(ctx context.Context, _ *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	status := healthpb.HealthCheckResponse_NOT_SERVING
	if !h.stopping.Load() && h.ready(ctx) {
		status = healthpb.HealthCheckResponse_SERVING
	}
	return &healthpb.HealthCheckResponse{Status: status}, nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	service, ready, closeService, err := ledger.OpenService(startup)
	cancel()
	if err != nil {
		return err
	}
	defer closeService()

	port := os.Getenv("LEDGER_PORT")
	if port == "" {
		port = "50051"
	}
	listener, err := net.Listen("tcp", "0.0.0.0:"+port)
	if err != nil {
		return err
	}
	defer listener.Close()

	server := grpc.NewServer()
	health := &healthServer{ready: ready}
	healthpb.RegisterHealthServer(server, health)
	ledgerrpc.Register(server, service)
	errs := make(chan error, 1)
	go func() {
		log.Printf("Ledger gRPC server listening on %s", listener.Addr())
		errs <- server.Serve(listener)
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		health.stopping.Store(true)
		done := make(chan struct{})
		go func() {
			server.GracefulStop()
			close(done)
		}()
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
			server.Stop()
			<-done
		}
		return nil
	}
}
