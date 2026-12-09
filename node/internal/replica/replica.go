package replica

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/ledger"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/state"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

const (
	TypeBlock     = "block"
	TypeGetBlocks = "getblocks"
	TypeTip       = "tip"
)

var ErrStorage = errors.New("falha ao gravar o bloco em disco")

type Options struct {
	BlockInterval  time.Duration
	StatusInterval time.Duration
	MaxBatch       int
}

func DefaultOptions() Options {
	return Options{BlockInterval: 2 * time.Second, StatusInterval: 5 * time.Second, MaxBatch: 50}
}

type Transport interface {
	Send(peerID string, message wire.Message) error
	Peers() []p2p.PeerStatus
}

type Pool interface {
	Pending() []chain.Tx
	Remove(hashes ...string)
}

type Storage interface {
	Append(block chain.Block) error
}

type Replica struct {
	id        string
	producer  string
	transport Transport
	pool      Pool
	options   Options
	logger    *slog.Logger
	now       func() time.Time

	mu      sync.Mutex
	ledger  *ledger.Ledger
	storage Storage
}

type tip struct {
	Height uint64 `json:"height"`
	Hash   string `json:"hash"`
}

type getBlocks struct {
	From uint64 `json:"from"`
}

func New(id, producer string, genesis state.Genesis, transport Transport, pool Pool, options Options, logger *slog.Logger) (*Replica, error) {
	l, err := ledger.New(genesis)
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Replica{
		id: id, producer: producer, transport: transport, pool: pool,
		options: options, logger: logger, now: time.Now, ledger: l,
	}, nil
}

func (r *Replica) Restore(blocks []chain.Block, storage Storage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, block := range blocks {
		if err := r.ledger.Append(block); err != nil {
			return fmt.Errorf("refazer o bloco %d do disco: %w", block.Height, err)
		}
	}
	r.storage = storage
	return nil
}

func (r *Replica) commit(block chain.Block) error {
	staged, err := r.ledger.Check(block)
	if err != nil {
		return err
	}
	if r.storage != nil {
		if err := r.storage.Append(block); err != nil {
			return fmt.Errorf("%w: %v", ErrStorage, err)
		}
	}
	return r.ledger.Commit(staged)
}

func (r *Replica) Height() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger.Height()
}

func (r *Replica) TipHash() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger.TipHash()
}

func (r *Replica) Account(address string) state.Account {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger.Account(address)
}

func (r *Replica) Receipt(hash string) (ledger.Receipt, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger.Receipt(hash)
}

func (r *Replica) Block(height uint64) (chain.Block, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger.Block(height)
}

func (r *Replica) Latest() chain.Block {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger.Tip()
}

func (r *Replica) History(address string, before *uint64, limit int) ([]ledger.Receipt, *uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger.History(address, before, limit)
}

func (r *Replica) Settled(hash string) bool {
	_, ok := r.Receipt(hash)
	return ok
}

func (r *Replica) Run(ctx context.Context, inbox <-chan p2p.Envelope) {
	produce := time.NewTicker(r.options.BlockInterval)
	defer produce.Stop()
	status := time.NewTicker(r.options.StatusInterval)
	defer status.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case received, ok := <-inbox:
			if !ok {
				return
			}
			r.Handle(received)
		case <-produce.C:
			if r.id == r.producer {
				r.Produce()
			}
		case <-status.C:
			r.announceTip()
		}
	}
}

func (r *Replica) Produce() {
	candidates := r.pool.Pending()
	if len(candidates) == 0 {
		return
	}
	r.mu.Lock()
	block := r.ledger.Build(r.id, r.now().Unix(), candidates)
	if len(block.Txs) == 0 {
		r.mu.Unlock()
		r.prune(candidates)
		return
	}
	if err := r.commit(block); err != nil {
		r.mu.Unlock()
		r.logger.Error("bloco produzido não foi aceito; nada foi anunciado", "erro", err)
		return
	}
	r.mu.Unlock()

	r.logger.Info("bloco produzido", "altura", block.Height, "transações", len(block.Txs))
	r.pool.Remove(block.TxHashes()...)
	r.prune(r.pool.Pending())
	r.broadcast(block, "")
}

func (r *Replica) Handle(received p2p.Envelope) {
	switch received.Message.Type {
	case TypeBlock:
		r.handleBlock(received)
	case TypeGetBlocks:
		r.handleGetBlocks(received)
	case TypeTip:
		r.handleTip(received)
	}
}

func (r *Replica) handleBlock(received p2p.Envelope) {
	var block chain.Block
	if err := json.Unmarshal(received.Message.Payload, &block); err != nil {
		r.logger.Warn("bloco ilegível", "de", received.From)
		return
	}
	if block.Producer != r.producer {
		r.logger.Warn("bloco de produtor não autorizado", "de", received.From, "produtor", block.Producer)
		return
	}

	r.mu.Lock()
	height := r.ledger.Height()
	switch {
	case block.Height <= height:
		r.mu.Unlock()
		return
	case block.Height > height+1:
		r.mu.Unlock()
		r.request(received.From, height+1)
		return
	}
	err := r.commit(block)
	r.mu.Unlock()

	if errors.Is(err, ErrStorage) {
		r.logger.Error("bloco válido não foi gravado; será pedido de novo", "altura", block.Height, "erro", err)
		return
	}
	if err != nil {
		r.logger.Warn("bloco recusado", "de", received.From, "altura", block.Height, "erro", err)
		return
	}
	r.logger.Info("bloco aplicado", "altura", block.Height, "transações", len(block.Txs), "de", received.From)
	r.pool.Remove(block.TxHashes()...)
	r.prune(r.pool.Pending())
	r.broadcast(block, received.From)
}

func (r *Replica) handleGetBlocks(received p2p.Envelope) {
	var request getBlocks
	if err := json.Unmarshal(received.Message.Payload, &request); err != nil {
		return
	}
	r.mu.Lock()
	var blocks []chain.Block
	for height := max(request.From, 1); len(blocks) < r.options.MaxBatch; height++ {
		block, ok := r.ledger.Block(height)
		if !ok {
			break
		}
		blocks = append(blocks, block)
	}
	r.mu.Unlock()

	for _, block := range blocks {
		r.send(received.From, TypeBlock, block)
	}
}

func (r *Replica) handleTip(received p2p.Envelope) {
	var remote tip
	if err := json.Unmarshal(received.Message.Payload, &remote); err != nil {
		return
	}
	if height := r.Height(); remote.Height > height {
		r.request(received.From, height+1)
	}
}

func (r *Replica) announceTip() {
	r.mu.Lock()
	current := tip{Height: r.ledger.Height(), Hash: r.ledger.TipHash()}
	r.mu.Unlock()
	for _, status := range r.transport.Peers() {
		if status.State != p2p.Disconnected {
			r.send(status.ID, TypeTip, current)
		}
	}
}

func (r *Replica) request(peerID string, from uint64) {
	r.send(peerID, TypeGetBlocks, getBlocks{From: from})
}

func (r *Replica) broadcast(block chain.Block, except string) {
	for _, status := range r.transport.Peers() {
		if status.ID != except && status.State != p2p.Disconnected {
			r.send(status.ID, TypeBlock, block)
		}
	}
}

func (r *Replica) send(peerID, kind string, body any) {
	payload, err := json.Marshal(body)
	if err != nil {
		r.logger.Error("não foi possível codificar", "tipo", kind, "erro", err)
		return
	}
	if err := r.transport.Send(peerID, wire.Message{Type: kind, Payload: payload}); err != nil && !errors.Is(err, p2p.ErrNotConnected) {
		r.logger.Debug("envio falhou", "par", peerID, "tipo", kind, "erro", err)
	}
}

func (r *Replica) prune(pending []chain.Tx) {
	var stale []string
	r.mu.Lock()
	for _, tx := range pending {
		if tx.Transfer.Nonce < r.ledger.Account(tx.From).NextNonce {
			stale = append(stale, tx.Hash)
		}
	}
	r.mu.Unlock()
	if len(stale) > 0 {
		r.pool.Remove(stale...)
	}
}
