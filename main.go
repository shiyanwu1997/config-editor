package main

import (
	"log"

	"config-editor/internal/app"
	"config-editor/internal/config"
	"config-editor/internal/server"
	"config-editor/internal/version"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	log.Printf("config-editor %s starting", version.String())
	cfg.LogSummary()

	application, err := app.New(cfg)
	if err != nil {
		log.Fatalf("init: %v", err)
	}

	srv := server.New(application.Routes(), cfg.Host, cfg.Port, cfg.TLSCert, cfg.TLSKey)
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			log.Fatalf("server: %v", err)
		}
	}()

	srv.WaitForSignal()
	log.Printf("shutdown complete")
}
