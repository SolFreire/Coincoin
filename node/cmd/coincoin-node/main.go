package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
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

	network, err := p2p.New(cfg, p2p.DefaultOptions(), logger)
	if err != nil {
		logger.Error("configuração da rede inválida", "erro", err)
		os.Exit(2)
	}

	// Por enquanto ninguém consome as mensagens: só registramos que chegaram.
	// Na fase 4, o gossip passa a ler daqui.
	go func() {
		for env := range network.Inbox() {
			logger.Info("mensagem recebida", "de", env.From, "tipo", env.Message.Type)
		}
	}()

	logger.Info("nó iniciado", "listen", cfg.Listen, "peers", len(cfg.Peers))
	if err := network.Run(ctx, cfg.Listen); err != nil {
		logger.Error("rede encerrada com erro", "erro", err)
		os.Exit(1)
	}
	logger.Info("nó encerrado")
}
