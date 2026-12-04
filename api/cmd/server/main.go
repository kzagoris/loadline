// Command server runs the planner API on :8080.
//
// Without DATABASE_URL it starts (or reuses) an embedded Postgres with its
// data in api/.data, so no database install is needed.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/kzagoris/loadline/api/internal/db"
	"github.com/kzagoris/loadline/api/internal/httpapi"
	"github.com/kzagoris/loadline/api/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", ".data", "embedded Postgres data directory")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	log.Info("opening database (the first run downloads Postgres, about 25 MB)")
	pool, closeDB, err := db.Open(ctx, *dataDir)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer closeDB()

	st := store.New(pool)
	now := time.Now().Year()
	if err := st.EnsureHolidays(ctx, now-2, now+2); err != nil {
		log.Error("holidays", "err", err)
		os.Exit(1)
	}

	srv := &http.Server{Addr: *addr, Handler: httpapi.New(st, log), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	log.Info("listening", "addr", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server", "err", err)
	}
}
