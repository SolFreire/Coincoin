package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/service"
)

func main() {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil)).With("node", cfg.ID)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	node, err := service.New(cfg, service.DefaultOptions(), logger)
	if err != nil {
		logger.Error("não foi possível iniciar o nó", "erro", err)
		os.Exit(2)
	}
	defer node.Close()
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		logger.Error("não foi possível escutar", "endereço", cfg.Listen, "erro", err)
		node.Close()
		os.Exit(1)
	}

	go func() {
		if err := node.API.Run(ctx, cfg.API); err != nil {
			logger.Error("API encerrada com erro", "erro", err)
			stop()
		}
	}()

	logger.Info("nó iniciado", "listen", cfg.Listen, "api", cfg.API, "validadores", cfg.Validators, "peers", len(cfg.Peers))
	if err := node.Serve(ctx, listener); err != nil {
		logger.Error("rede encerrada com erro", "erro", err)
		node.Close()
		os.Exit(1)
	}
	logger.Info("nó encerrado")
}
