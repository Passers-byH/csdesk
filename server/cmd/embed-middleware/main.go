package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/csdesk/im-server/internal/embedmw"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	addr := flag.String("http", ":3861", "embed middleware listen address")
	dbURL := flag.String("db", "", "PostgreSQL URL (default: env DATABASE_URL)")
	flag.Parse()

	if *dbURL == "" {
		*dbURL = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if *dbURL == "" {
		*dbURL = "postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable"
	}

	cfg := embedmw.LoadConfig()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, *dbURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("postgres ping: %v", err)
	}

	store := embedmw.NewStore(pool, cfg)
	if err := store.EnsureSchema(ctx); err != nil {
		log.Fatalf("schema: %v", err)
	}

	var rdb *redis.Client
	redisURL := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if redisURL == "" {
		redisURL = "redis://127.0.0.1:6379/0"
	}
	if opt, err := redis.ParseURL(redisURL); err == nil {
		c := redis.NewClient(opt)
		pingCtx, pingCancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := c.Ping(pingCtx).Err(); err != nil {
			log.Printf("redis unavailable, jobs disabled: %v", err)
			_ = c.Close()
		} else {
			rdb = c
		}
		pingCancel()
	}

	resolver := embedmw.NewResolver(pool, cfg)
	live := resolver.Current()
	srv := embedmw.NewServer(resolver, store, rdb)
	runCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv.StartRedisWorker(runCtx)

	httpSrv := &http.Server{Addr: *addr, Handler: srv.Handler()}
	go func() {
		<-runCtx.Done()
		shutdownCtx, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	log.Printf("embed-middleware (go) listening on %s mode=%s model=%s via=third-party", *addr, live.Mode(), live.ModelName())
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http: %v", err)
	}
}
