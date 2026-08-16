package main
import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"foodbatch/config"
	"foodbatch/internal/logx"
	"foodbatch/internal/server"
	"foodbatch/internal/service"
	"foodbatch/internal/store"
)
func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}
func run() error {
	cfg, err := config.Load()
	if err != nil {
		println("config error:", err.Error())
		return err
	}
	log := logx.New(cfg.LogLevel)
	log.Info("starting foodbatch service",
		"listen", cfg.ListenAddr, "driver", cfg.DBDriver)
	ctx := context.Background()
	st, err := store.New(ctx, cfg.DBDriver, cfg.DBDSN, cfg.MaxOpenConns, cfg.MaxIdleConns)
	if err != nil {
		log.Warn("database ping failed at startup, continuing in degraded mode", "err", err)
		st, err = store.Open(cfg.DBDriver, cfg.DBDSN, cfg.MaxOpenConns, cfg.MaxIdleConns)
		if err != nil {
			log.Error("open database pool", "err", err)
			return err
		}
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		log.Warn("migration skipped (database may be unavailable)", "err", err)
	} else {
		log.Info("database migration applied")
	}
	svc := service.New(st)
	handler := server.NewRouter(svc, log)
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Info("http server listening", "addr", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server stopped", "err", err)
			os.Exit(1)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Info("shutdown signal received")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Error("graceful shutdown failed", "err", err)
		return err
	}
	log.Info("foodbatch service stopped")
	return nil
}
