package service

import (
	"context"
	"log/slog"
	"net"
	"sync"

	"github.com/SolFreire/Coincoin/node/internal/api"
	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/consensus"
	"github.com/SolFreire/Coincoin/node/internal/gossip"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/replica"
	"github.com/SolFreire/Coincoin/node/internal/state"
	"github.com/SolFreire/Coincoin/node/internal/store"
)

type Options struct {
	P2P       p2p.Options
	Gossip    gossip.Options
	Replica   replica.Options
	Consensus consensus.Options
	Genesis   state.Genesis
}

func DefaultOptions() Options {
	return Options{
		P2P:       p2p.DefaultOptions(),
		Gossip:    gossip.DefaultOptions(),
		Replica:   replica.DefaultOptions(),
		Consensus: consensus.DefaultOptions(),
		Genesis:   state.DefaultGenesis(),
	}
}

type Node struct {
	Network *p2p.Node
	Txs     *gossip.Gossip
	Chain   *replica.Replica
	// Consensus é nil quando este nó não é validador: ele só acompanha a cadeia.
	Consensus *consensus.Engine
	API       *api.Server
	storage   *store.Store
}

func New(cfg config.Config, options Options, logger *slog.Logger) (*Node, error) {
	network, err := p2p.New(cfg, options.P2P, logger)
	if err != nil {
		return nil, err
	}
	validators, err := consensus.LabValidatorSet(cfg.Validators)
	if err != nil {
		return nil, err
	}
	txs := gossip.New(network, options.Gossip, logger)
	chain, err := replica.New(cfg.ID, validators.VerifyCommit, options.Genesis, network, txs, options.Replica, logger)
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

	// O motor começa depois de refeita a cadeia: ele parte da altura do disco.
	var engine *consensus.Engine
	if validators.Has(cfg.ID) {
		engine, err = newEngine(cfg, validators, chain, network, options.Consensus, logger)
		if err != nil {
			if storage != nil {
				storage.Close()
			}
			return nil, err
		}
	} else {
		logger.Info("este nó não é validador: só acompanha a cadeia", "validadores", validators.IDs())
	}

	return &Node{
		Network:   network,
		Txs:       txs,
		Chain:     chain,
		Consensus: engine,
		API:       api.New(cfg.ID, txs, chain, logger),
		storage:   storage,
	}, nil
}

func newEngine(cfg config.Config, validators *consensus.ValidatorSet, chain *replica.Replica, network *p2p.Node,
	options consensus.Options, logger *slog.Logger) (*consensus.Engine, error) {
	behavior, err := consensus.ParseBehavior(cfg.Byzantine)
	if err != nil {
		return nil, err
	}
	key, err := consensus.LabKey(cfg.ID)
	if err != nil {
		return nil, err
	}
	if behavior != consensus.Honest {
		logger.Warn("MODO BIZANTINO LIGADO: este nó vai violar o protocolo", "comportamento", string(behavior))
	}
	return consensus.New(cfg.ID, validators, key, chain, network, options, behavior, logger)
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
	votesIn := make(chan p2p.Envelope, 1024)

	var wg sync.WaitGroup
	wg.Go(func() { n.Txs.Run(ctx, txsIn) })
	wg.Go(func() { n.Chain.Run(ctx, chainIn) })
	if n.Consensus != nil {
		wg.Go(func() { n.Consensus.Run(ctx, votesIn) })
	}
	wg.Go(func() {
		defer close(txsIn)
		defer close(chainIn)
		defer close(votesIn)
		for received := range n.Network.Inbox() {
			target := txsIn
			switch received.Message.Type {
			case replica.TypeBlock, replica.TypeGetBlocks, replica.TypeTip:
				target = chainIn
			case consensus.TypeProposal, consensus.TypePrevote, consensus.TypePrecommit:
				if n.Consensus == nil {
					continue
				}
				target = votesIn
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
