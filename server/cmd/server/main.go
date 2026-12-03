package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/csdesk/im-server/internal/api"
	"github.com/csdesk/im-server/internal/hub"
	"github.com/csdesk/im-server/internal/rag"
	"github.com/csdesk/im-server/internal/store"
	"github.com/csdesk/im-server/internal/ws"
)

func main() {
	httpAddr := flag.String("http", ":3855", "HTTP API + static UI listen address")
	wsAddr := flag.String("ws", "tcp://0.0.0.0:3856", "gnet WebSocket IM listen address")
	webDir := flag.String("web", "", "directory of built web assets (optional)")
	dataDir := flag.String("data", "./data", "data directory for knowledge base")
	flag.Parse()

	kbPath := filepath.Join(*dataDir, "kb.json")
	_ = os.MkdirAll(*dataDir, 0o755)

	st := store.NewMemoryStore()
	st.SeedCS()
	engine := rag.NewEngine(kbPath)
	h := hub.New(st, engine)

	apiSrv := &api.Server{Hub: h, Store: st, RAG: engine, WebDir: *webDir}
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
