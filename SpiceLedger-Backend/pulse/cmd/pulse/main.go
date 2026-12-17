package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/Asif-Faizal/SpiceLedger-Backend/pulse"
	"github.com/Asif-Faizal/SpiceLedger-Backend/pulse/source"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

func main() {
	cfg, err := pulse.LoadConfig()
	if err != nil {
		log.Fatalf("pulse config: %v", err)
	}
	logger := util.NewLogger(cfg.Base.LogLevel)
	if err := run(cfg, logger); err != nil {
		logger.Service().Fatal().Err(err).Msg("pulse terminated")
	}
}

func openDB(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	for i := 0; i < 30; i++ {
		if err = db.PingContext(ctx); err == nil {
			return db, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("database not reachable: %w", err)
}

func run(cfg *pulse.Config, logger util.Logger) error {
	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()

	db, err := openDB(sigCtx, cfg.Base.DSN())
	if err != nil {
		return err
	}
	defer db.Close()
	store := pulse.NewStore(db, cfg.Loc)
	if err := store.FailStaleRuns(sigCtx); err != nil {
		return fmt.Errorf("pulse tables missing? run migrations: %w", err)
	}

	control, err := pulse.NewGRPCControl(cfg.Base.ResolveAccountGrpcURL(), cfg.Base.BasicAuthUser, cfg.Base.BasicAuthPass, cfg.Base.PulseServiceToken)
	if err != nil {
		return fmt.Errorf("control client: %w", err)
	}
	defer control.Close()

	httpClient := source.NewHTTPClient(cfg.HTTPTimeout, cfg.HTTPRetries)
	httpClient.UserAgent = cfg.HTTPUserAgent
	// The Spices Board site serves ~1.5 MB pages slowly; it gets its own longer timeout.
	boardClient := source.NewHTTPClient(cfg.SpicesBoardTimeout, cfg.HTTPRetries)
	boardClient.UserAgent = cfg.HTTPUserAgent
	hub := pulse.NewHub(store, logger, 64)
	syncer := &pulse.Syncer{
		Store:   store,
		Hub:     hub,
		Primary: source.NewSpicesinfo(cfg.SpicesinfoBaseURL, httpClient, pulse.ParseHeaders(cfg.SpicesinfoHeaders)),
		Control: control,
		Cfg:     cfg,
		Logger:  logger,
	}
	if cfg.SpicesBoardEnabled {
		syncer.Validators = append(syncer.Validators, source.NewSpicesBoard(cfg.SpicesBoardURL, boardClient))
	}
	if cfg.GradeCSVDir != "" {
		syncer.GradeSources = append(syncer.GradeSources, &source.CSVGradeFeed{Dir: cfg.GradeCSVDir})
	}

	sched, err := pulse.NewScheduler(appCtx, syncer, cfg)
	if err != nil {
		return err
	}
	api := &pulse.API{Store: store, Syncer: syncer, Scheduler: sched, Hub: hub, Cfg: cfg, Logger: logger, Started: time.Now()}
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second, // SSE clears its own deadline
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return appCtx },
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Service().Info().Str("addr", srv.Addr).Msg("pulse listening")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sched.Start()
	go func() {
		if err := sched.Backfill(); err != nil {
			logger.Service().Error().Err(err).Msg("startup backfill")
		}
	}()
	go func() { // event log retention
		t := time.NewTicker(6 * time.Hour)
		defer t.Stop()
		for {
			if err := store.PruneEvents(appCtx, time.Now().Add(-cfg.EventRetention)); err != nil && appCtx.Err() == nil {
				logger.Database().Warn().Err(err).Msg("prune events")
			}
			select {
			case <-appCtx.Done():
				return
			case <-t.C:
			}
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-sigCtx.Done():
		logger.Service().Info().Msg("pulse shutdown initiated")
	}
	<-sched.Stop().Done() // let a running sync finish
	cancelApp()           // ends SSE streams and background loops
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Service().Info().Msg("pulse stopped")
	return nil
}
