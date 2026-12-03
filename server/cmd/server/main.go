package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/csdesk/im-server/internal/api"
	"github.com/csdesk/im-server/internal/db"
	"github.com/csdesk/im-server/internal/embedclient"
	"github.com/csdesk/im-server/internal/hub"
	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/rag"
	"github.com/csdesk/im-server/internal/redisx"
	"github.com/csdesk/im-server/internal/store"
	"github.com/csdesk/im-server/internal/worker"
	"github.com/csdesk/im-server/internal/ws"
)

// server is a convenience process that runs gateway + embedded agent-worker
// in one binary while still using Redis routing (multi-service compatible).
func main() {
	httpAddr := flag.String("http", ":3855", "HTTP API + static UI listen address")
	wsAddr := flag.String("ws", "tcp://0.0.0.0:3856", "gnet WebSocket IM listen address")
	webDir := flag.String("web", "", "directory of built web assets (optional)")
	dbURL := flag.String("db", "", "PostgreSQL URL (default: env DATABASE_URL)")
	withWorker := flag.Bool("worker", true, "also run embedded agent-worker")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := db.Open(ctx, *dbURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()
	log.Printf("connected to PostgreSQL")

	bus, err := redisx.Open()
	if err != nil {
		log.Fatalf("redis required for multi-service routing: %v", err)
	}
	defer bus.Close()
	if err := bus.RegisterGateway(context.Background()); err != nil {
		log.Fatalf("register gateway: %v", err)
	}
	log.Printf("redis routing ready gateway=%s", bus.GatewayID)

	st := store.NewPGStore(pool)
	users := store.NewUserStore(pool)
	leads := store.NewLeadStore(pool)
	if err := store.SeedUsers(users, st); err != nil {
		log.Fatalf("seed users: %v", err)
	}
	if err := st.SeedCS(); err != nil {
		log.Fatalf("seed cs agents: %v", err)
	}

	llmSettings := llm.NewSettingsStore(pool)
	llmClient := llm.NewClient(llmSettings)
	embed := embedclient.New()
	engine := rag.NewEngine(pool, embed)
	h := hub.New(st, engine, llmClient, bus)
	settings := store.NewSettingsStore(pool)
	h.Settings = settings
	h.Leads = leads

	runCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	h.StartOutboxConsumer(runCtx)
	h.StartCascadeWatcher(runCtx)

	if *withWorker {
		go (&worker.AgentWorker{
			Store: st,
			Leads: leads,
			Bot:   h.Bot,
			Bus:   bus,
		}).Run(runCtx)
		log.Printf("embedded agent-worker started")
	}

	apiSrv := &api.Server{
		Hub:         h,
		Store:       st,
		Users:       users,
		Leads:       leads,
		Roles:       store.NewRoleStore(pool),
		Settings:    settings,
		RAG:         engine,
		LLM:         llmClient,
		LLMSettings: llmSettings,
		Bus:         bus,
		WebDir:      *webDir,
		WSHandler:   ws.HTTPHandler(h),
	}
	go func() {
		log.Printf("HTTP API listening on %s", *httpAddr)
		if err := http.ListenAndServe(*httpAddr, apiSrv.Handler()); err != nil {
			log.Fatalf("http server: %v", err)
		}
	}()

	go func() {
		<-runCtx.Done()
		log.Printf("shutting down")
		os.Exit(0)
	}()

	gnetSrv := ws.NewGnetServer(*wsAddr, h)
	if err := gnetSrv.Run(); err != nil {
		log.Fatalf("gnet server: %v", err)
	}
}
