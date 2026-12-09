package gossip

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

const (
	TypeTx      = "tx"
	TypeInv     = "inv"
	TypeGetData = "getdata"
)

var (
	ErrDuplicate = errors.New("transação já conhecida")
	ErrSettled   = errors.New("transação já está num bloco")
)

type Options struct {
	MaxPool           int
	MaxInventory      int
	CheckInterval     time.Duration
	InventoryInterval time.Duration
}

func DefaultOptions() Options {
	return Options{
		MaxPool:           10_000,
		MaxInventory:      500,
		CheckInterval:     time.Second,
		InventoryInterval: 10 * time.Second,
	}
}

type Transport interface {
	Send(peerID string, message wire.Message) error
	Peers() []p2p.PeerStatus
}

type Gossip struct {
	transport Transport
	options   Options
	logger    *slog.Logger

	mu      sync.Mutex
	pool    map[string]chain.Tx
	order   []string
	settled func(hash string) bool
}

type hashList struct {
	Hashes []string `json:"hashes"`
}

func New(transport Transport, options Options, logger *slog.Logger) *Gossip {
	if logger == nil {
		logger = slog.Default()
	}
	return &Gossip{
		transport: transport,
		options:   options,
		logger:    logger,
		pool:      make(map[string]chain.Tx),
	}
}

func (g *Gossip) SetSettled(settled func(hash string) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.settled = settled
}

func (g *Gossip) Remove(hashes ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, hash := range hashes {
		delete(g.pool, hash)
	}
	g.order = slices.DeleteFunc(g.order, func(hash string) bool {
		_, kept := g.pool[hash]
		return !kept
	})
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
	check := time.NewTicker(g.options.CheckInterval)
	defer check.Stop()
	connected := map[string]bool{}
	lastFull := time.Now()

	for {
		select {
		case <-ctx.Done():
			return
		case received, ok := <-inbox:
			if !ok {
				return
			}
			g.handle(received)
		case <-check.C:
			full := time.Since(lastFull) >= g.options.InventoryInterval
			if full {
				lastFull = time.Now()
			}
			current := map[string]bool{}
			for _, status := range g.transport.Peers() {
				if status.State == p2p.Disconnected {
					continue
				}
				current[status.ID] = true
				if full || !connected[status.ID] {
					g.announce(status.ID)
				}
			}
			connected = current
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
	switch received.Message.Type {
	case TypeTx:
		g.handleTx(received)
	case TypeInv:
		g.handleInv(received)
	case TypeGetData:
		g.handleGetData(received)
	default:
		g.logger.Debug("mensagem ignorada pelo gossip", "de", received.From, "tipo", received.Message.Type)
	}
}

func (g *Gossip) handleTx(received p2p.Envelope) {
	var envelope chain.Envelope
	if err := json.Unmarshal(received.Message.Payload, &envelope); err != nil {
		g.logger.Warn("transação ilegível recebida", "de", received.From, "erro", err)
		return
	}

	tx, err := g.accept(envelope)
	switch {
	case errors.Is(err, ErrDuplicate), errors.Is(err, ErrSettled):
		return
	case err != nil:
		g.logger.Warn("transação inválida recebida", "de", received.From, "erro", err)
		return
	}
	g.logger.Info("transação aceita", "hash", tx.Hash, "de", received.From)
	g.forward(tx, received.From)
}

func (g *Gossip) handleInv(received p2p.Envelope) {
	hashes, ok := g.readHashes(received)
	if !ok {
		return
	}
	var missing []string
	for _, hash := range hashes {
		if !g.Has(hash) {
			missing = append(missing, hash)
		}
	}
	if len(missing) == 0 {
		return
	}
	g.logger.Info("pedindo transações que faltam", "par", received.From, "quantidade", len(missing))
	g.sendHashes(received.From, TypeGetData, missing)
}

func (g *Gossip) handleGetData(received p2p.Envelope) {
	hashes, ok := g.readHashes(received)
	if !ok {
		return
	}
	for _, hash := range hashes {
		g.mu.Lock()
		tx, found := g.pool[hash]
		g.mu.Unlock()
		if found {
			g.sendTx(received.From, tx)
		}
	}
}

func (g *Gossip) readHashes(received p2p.Envelope) ([]string, bool) {
	var list hashList
	if err := json.Unmarshal(received.Message.Payload, &list); err != nil {
		g.logger.Warn("lista de hashes ilegível", "de", received.From, "tipo", received.Message.Type)
		return nil, false
	}
	if len(list.Hashes) > g.options.MaxInventory {
		g.logger.Warn("lista de hashes grande demais", "de", received.From, "quantidade", len(list.Hashes))
		return nil, false
	}
	for _, hash := range list.Hashes {
		if !isHash(hash) {
			g.logger.Warn("hash inválido na lista", "de", received.From)
			return nil, false
		}
	}
	return list.Hashes, true
}

func (g *Gossip) announce(peerID string) {
	g.mu.Lock()
	hashes := make([]string, len(g.order))
	copy(hashes, g.order)
	g.mu.Unlock()

	for start := 0; start < len(hashes); start += g.options.MaxInventory {
		end := min(start+g.options.MaxInventory, len(hashes))
		g.sendHashes(peerID, TypeInv, hashes[start:end])
	}
}

func (g *Gossip) sendHashes(peerID, kind string, hashes []string) {
	payload, err := json.Marshal(hashList{Hashes: hashes})
	if err != nil {
		return
	}
	if err := g.transport.Send(peerID, wire.Message{Type: kind, Payload: payload}); err != nil {
		g.logger.Debug("envio falhou", "par", peerID, "tipo", kind, "erro", err)
	}
}

func (g *Gossip) accept(envelope chain.Envelope) (chain.Tx, error) {
	hash := chain.HashOf(envelope.PublicKey, envelope.Payload)
	if g.Has(hash) {
		return chain.Tx{}, ErrDuplicate
	}
	g.mu.Lock()
	settled := g.settled
	g.mu.Unlock()
	if settled != nil && settled(hash) {
		return chain.Tx{}, ErrSettled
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
	if len(g.order) >= g.options.MaxPool {
		oldest := g.order[0]
		g.order = g.order[1:]
		delete(g.pool, oldest)
	}
	g.pool[tx.Hash] = tx
	g.order = append(g.order, tx.Hash)
	return tx, nil
}

func (g *Gossip) forward(tx chain.Tx, except string) {
	for _, status := range g.transport.Peers() {
		if status.ID == except || status.State == p2p.Disconnected {
			continue
		}
		g.sendTx(status.ID, tx)
	}
}

func (g *Gossip) sendTx(peerID string, tx chain.Tx) {
	payload, err := json.Marshal(tx.Envelope)
	if err != nil {
		g.logger.Error("não foi possível codificar a transação", "hash", tx.Hash, "erro", err)
		return
	}
	if err := g.transport.Send(peerID, wire.Message{Type: TypeTx, Payload: payload}); err != nil {
		g.logger.Debug("repasse falhou", "par", peerID, "hash", tx.Hash, "erro", err)
	}
}

func isHash(text string) bool {
	if len(text) != 64 {
		return false
	}
	for _, r := range text {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
