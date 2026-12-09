package gossip

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

const (
	TypeTx         = "tx"
	DefaultMaxPool = 10_000
)

var ErrDuplicate = errors.New("transação já conhecida")

type Transport interface {
	Send(peerID string, message wire.Message) error
	Peers() []p2p.PeerStatus
}

type Gossip struct {
	transport Transport
	logger    *slog.Logger
	maxPool   int

	mu    sync.Mutex
	pool  map[string]chain.Tx
	order []string
}

func New(transport Transport, maxPool int, logger *slog.Logger) *Gossip {
	if logger == nil {
		logger = slog.Default()
	}
	return &Gossip{
		transport: transport,
		logger:    logger,
		maxPool:   maxPool,
		pool:      make(map[string]chain.Tx),
	}
}

func (g *Gossip) Submit(envelope chain.Envelope) (chain.Tx, error) {
	tx, err := g.accept(envelope)
	if err != nil {
		return tx, err
	}
	g.forward(tx, "")
	return tx, nil
}

func (g *Gossip) Run(ctx context.Context, inbox <-chan p2p.Envelope) {
	for {
		select {
		case <-ctx.Done():
			return
		case received, ok := <-inbox:
			if !ok {
				return
			}
			g.handle(received)
		}
	}
}

func (g *Gossip) Pending() []chain.Tx {
	g.mu.Lock()
	defer g.mu.Unlock()
	txs := make([]chain.Tx, 0, len(g.order))
	for _, hash := range g.order {
		txs = append(txs, g.pool[hash])
	}
	return txs
}

func (g *Gossip) Has(hash string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.pool[hash]
	return ok
}

func (g *Gossip) handle(received p2p.Envelope) {
	if received.Message.Type != TypeTx {
		g.logger.Debug("mensagem ignorada pelo gossip", "de", received.From, "tipo", received.Message.Type)
		return
	}
	var envelope chain.Envelope
	if err := json.Unmarshal(received.Message.Payload, &envelope); err != nil {
		g.logger.Warn("transação ilegível recebida", "de", received.From, "erro", err)
		return
	}

	tx, err := g.accept(envelope)
	switch {
	case errors.Is(err, ErrDuplicate):
		return
	case err != nil:
		g.logger.Warn("transação inválida recebida", "de", received.From, "erro", err)
		return
	}
	g.logger.Info("transação aceita", "hash", tx.Hash, "de", received.From)
	g.forward(tx, received.From)
}

func (g *Gossip) accept(envelope chain.Envelope) (chain.Tx, error) {
	if g.Has(chain.HashOf(envelope.Payload)) {
		return chain.Tx{}, ErrDuplicate
	}
	tx, err := chain.Verify(envelope)
	if err != nil {
		return chain.Tx{}, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.pool[tx.Hash]; ok {
		return chain.Tx{}, ErrDuplicate
	}
	if len(g.order) >= g.maxPool {
		oldest := g.order[0]
		g.order = g.order[1:]
		delete(g.pool, oldest)
	}
	g.pool[tx.Hash] = tx
	g.order = append(g.order, tx.Hash)
	return tx, nil
}

func (g *Gossip) forward(tx chain.Tx, except string) {
	payload, err := json.Marshal(tx.Envelope)
	if err != nil {
		g.logger.Error("não foi possível codificar a transação", "hash", tx.Hash, "erro", err)
		return
	}
	message := wire.Message{Type: TypeTx, Payload: payload}
	for _, status := range g.transport.Peers() {
		if status.ID == except || status.State == p2p.Disconnected {
			continue
		}
		if err := g.transport.Send(status.ID, message); err != nil {
			g.logger.Debug("repasse falhou", "par", status.ID, "hash", tx.Hash, "erro", fmt.Sprint(err))
		}
	}
}
