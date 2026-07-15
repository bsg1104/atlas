package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/api"
	"github.com/atlas-compute/atlas/coordinator/internal/scheduler"
	"github.com/atlas-compute/atlas/coordinator/internal/store"
	atlasv1 "github.com/atlas-compute/atlas/gen/go/atlas/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: parseLevel(env("ATLAS_LOG_LEVEL", "info")),
	}))

	dsn := env("ATLAS_DB_DSN", "")
	listen := env("ATLAS_LISTEN_ADDR", ":50051")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	var st store.Store
	if dsn == "" {
		log.Warn("ATLAS_DB_DSN unset; using in-memory store (non-durable)")
		st = store.NewMemory()
	} else {
		pg, err := store.NewPostgres(ctx, dsn)
		if err != nil {
			log.Error("postgres", "err", err)
			os.Exit(1)
		}
		defer pg.Close()
		st = pg
		log.Info("connected to postgres")
	}

	sched := scheduler.New(st, 30*time.Second)
	srv := api.New(st, sched, log)

	lis, err := net.Listen("tcp", listen)
	if err != nil {
		log.Error("listen", "err", err)
		os.Exit(1)
	}

	gs := grpc.NewServer()
	atlasv1.RegisterJobServiceServer(gs, srv)
	atlasv1.RegisterWorkerServiceServer(gs, srv)
	reflection.Register(gs)

	go func() {
		<-ctx.Done()
		log.Info("shutting down")
		gs.GracefulStop()
	}()

	log.Info("coordinator listening", "addr", listen)
	if err := gs.Serve(lis); err != nil {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func parseLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
