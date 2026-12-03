package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/csdesk/im-server/internal/agent"
	"github.com/csdesk/im-server/internal/db"
	"github.com/csdesk/im-server/internal/embedclient"
	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/rag"
	"github.com/csdesk/im-server/internal/redisx"
	"github.com/csdesk/im-server/internal/store"
	"github.com/csdesk/im-server/internal/worker"
)

func main() {
	dbURL := flag.String("db", "", "PostgreSQL URL (default: env DATABASE_URL)")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := db.Open(ctx, *dbURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()

	bus, err := redisx.Open()
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer bus.Close()

	st := store.NewPGStore(pool)
	llmSettings := llm.NewSettingsStore(pool)
	llmClient := llm.NewClient(llmSettings)
	embed := embedclient.New()
	engine := rag.NewEngine(pool, embed)
	bot := &agent.Bot{RAG: engine, LLM: llmClient}

	runCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	w := &worker.AgentWorker{Store: st, Leads: store.NewLeadStore(pool), Bot: bot, Bus: bus}
	log.Printf("agent-worker started")
	w.Run(runCtx)
}
