package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/analytics"
	"github.com/avpdev/obol/internal/auth"
	"github.com/avpdev/obol/internal/buildinfo"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/db"
	"github.com/avpdev/obol/internal/httpapi"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/settings"
	"github.com/avpdev/obol/internal/telegram"
	"github.com/avpdev/obol/internal/timesheet"
)

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := envOrDefault("OBOL_ADDR", ":8080")
	dbPath := envOrDefault("OBOL_DB_PATH", "./data/obol.sqlite")
	staticDir := strings.TrimSpace(os.Getenv("OBOL_STATIC_DIR"))

	conn, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("open database %s: %v", dbPath, err)
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil {
			log.Printf("close database: %v", cerr)
		}
	}()

	appCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	authSvc := auth.NewService(conn)
	profilesSvc := profiles.NewService(conn)
	catalogSvc := catalog.NewService(conn, profilesSvc)
	ordersSvc := orders.NewService(conn, profilesSvc)
	accrualsSvc := accruals.NewService(conn, profilesSvc)
	timesheetSvc := timesheet.NewService(conn, profilesSvc, accrualsSvc)
	analyticsSvc := analytics.NewService(conn, profilesSvc, accrualsSvc)
	settingsSvc := settings.NewService(conn, dbPath)

	var staticFS fs.FS
	if staticDir != "" {
		if info, err := os.Stat(staticDir); err == nil && info.IsDir() {
			staticFS = os.DirFS(staticDir)
		} else {
			log.Printf("warning: static dir %q not found; serving API only", staticDir)
		}
	}

	srv := httpapi.NewServer(
		appCtx,
		conn,
		authSvc,
		profilesSvc,
		catalogSvc,
		ordersSvc,
		timesheetSvc,
		accrualsSvc,
		analyticsSvc,
		settingsSvc,
		nil,
		staticFS,
	)

	bot := telegram.NewBot(conn, srv, settingsSvc)
	runner := telegram.NewRunner(bot, settingsSvc)
	srv.SetTelegramReloader(runner)

	botToken, _ := settingsSvc.GetAppSetting(appCtx, settings.KeyTelegramBotToken, os.Getenv("TELEGRAM_BOT_TOKEN"))
	if strings.TrimSpace(botToken) != "" {
		runner.StartOrReload(appCtx, botToken)
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		bi := buildinfo.Current()
		log.Printf("obol listening on %s (version=%s commit=%s built_at=%s db=%s)", addr, bi.Version, bi.Commit, bi.BuiltAt, dbPath)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-appCtx.Done()
	log.Println("shutting down obol...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown error: %v", err)
	}
}
