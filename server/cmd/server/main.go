package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/csdesk/im-server/internal/api"
	"github.com/csdesk/im-server/internal/db"
	"github.com/csdesk/im-server/internal/hub"
	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/rag"
	"github.com/csdesk/im-server/internal/store"
	"github.com/csdesk/im-server/internal/ws"
)

func main() {
	httpAddr := flag.String("http", ":3855", "HTTP API + static UI listen address")
	wsAddr := flag.String("ws", "tcp://0.0.0.0:3856", "gnet WebSocket IM listen address")
	webDir := flag.String("web", "", "directory of built web assets (optional)")
	dbURL := flag.String("db", "", "PostgreSQL URL (default: env DATABASE_URL)")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := db.Open(ctx, *dbURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()
	log.Printf("connected to PostgreSQL")

	st := store.NewPGStore(pool)
	users := store.NewUserStore(pool)
	if err := store.SeedUsers(users, st); err != nil {
		log.Fatalf("seed users: %v", err)
	}
	if err := st.SeedCS(); err != nil {
		log.Fatalf("seed cs agents: %v", err)
	}

	llmSettings := llm.NewSettingsStore(pool)
	llmClient := llm.NewClient(llmSettings)
	engine := rag.NewEngine(pool, llmClient)
	h := hub.New(st, engine, llmClient)

	apiSrv := &api.Server{
		Hub:         h,
		Store:       st,
		Users:       users,
		RAG:         engine,
		LLM:         llmClient,
		LLMSettings: llmSettings,
		WebDir:      *webDir,
	}
	go func() {
		log.Printf("HTTP API listening on %s", *httpAddr)
		if err := http.ListenAndServe(*httpAddr, apiSrv.Handler()); err != nil {
			log.Fatalf("http server: %v", err)
		}
	}()

	gnetSrv := ws.NewGnetServer(*wsAddr, h)
	if err := gnetSrv.Run(); err != nil {
		log.Fatalf("gnet server: %v", err)
	}
}
