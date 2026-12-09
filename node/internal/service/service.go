package service

import (
	"context"
	"log/slog"
	"net"
	"sync"

	"github.com/SolFreire/Coincoin/node/internal/api"
	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/gossip"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/replica"
	"github.com/SolFreire/Coincoin/node/internal/state"
	"github.com/SolFreire/Coincoin/node/internal/store"
)

type Options struct {
	P2P     p2p.Options
	Gossip  gossip.Options
	Replica replica.Options
	Genesis state.Genesis
}

func DefaultOptions() Options {
	return Options{
		P2P:     p2p.DefaultOptions(),
		Gossip:  gossip.DefaultOptions(),
		Replica: replica.DefaultOptions(),
		Genesis: state.DefaultGenesis(),
	}
}

type Node struct {
	Network *p2p.Node
	Txs     *gossip.Gossip
	Chain   *replica.Replica
	API     *api.Server
	storage *store.Store
}

func New(cfg config.Config, options Options, logger *slog.Logger) (*Node, error) {
	network, err := p2p.New(cfg, options.P2P, logger)
	if err != nil {
		return nil, err
	}
	txs := gossip.New(network, options.Gossip, logger)
	chain, err := replica.New(cfg.ID, cfg.Producer, options.Genesis, network, txs, options.Replica, logger)
	if err != nil {
		return nil, err
	}
	txs.SetSettled(chain.Settled)

	var storage *store.Store
	if cfg.Data != "" {
		opened, contents, err := store.Open(cfg.Data, options.Genesis.Fingerprint())
		if err != nil {
			return nil, err
		}
		if contents.Discarded > 0 {
			logger.Warn("fim do log incompleto descartado", "bytes", contents.Discarded)
		}
		if err := chain.Restore(contents.Blocks, opened); err != nil {
			opened.Close()
			return nil, err
		}
		storage = opened
		logger.Info("cadeia refeita do disco", "pasta", cfg.Data, "altura", chain.Height())
	}
	return &Node{
		Network: network,
		Txs:     txs,
		Chain:   chain,
		API:     api.New(cfg.ID, txs, chain, logger),
		storage: storage,
	}, nil
}

func (n *Node) Close() error {
	if n.storage == nil {
		return nil
	}
	return n.storage.Close()
}

func (n *Node) Serve(ctx context.Context, listener net.Listener) error {
	txsIn := make(chan p2p.Envelope, 256)
	chainIn := make(chan p2p.Envelope, 256)

	var wg sync.WaitGroup
	wg.Go(func() { n.Txs.Run(ctx, txsIn) })
	wg.Go(func() { n.Chain.Run(ctx, chainIn) })
	wg.Go(func() {
		defer close(txsIn)
		defer close(chainIn)
		for received := range n.Network.Inbox() {
			target := txsIn
			switch received.Message.Type {
			case replica.TypeBlock, replica.TypeGetBlocks, replica.TypeTip:
				target = chainIn
			}
			select {
			case target <- received:
			case <-ctx.Done():
			}
		}
	})

	err := n.Network.Serve(ctx, listener)
	wg.Wait()
	return err
}
