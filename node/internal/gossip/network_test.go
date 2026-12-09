package gossip

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
)

func fastOptions() p2p.Options {
	return p2p.Options{
		HeartbeatInterval: 20 * time.Millisecond,
		SuspectAfter:      80 * time.Millisecond,
		DeadAfter:         250 * time.Millisecond,
		HandshakeTimeout:  500 * time.Millisecond,
		DialTimeout:       500 * time.Millisecond,
		WriteTimeout:      500 * time.Millisecond,
		MinBackoff:        10 * time.Millisecond,
		MaxBackoff:        50 * time.Millisecond,
		InboxSize:         64,
	}
}

func startNetwork(t *testing.T, links map[string][]string) map[string]*Gossip {
	t.Helper()
	listeners := map[string]net.Listener{}
	for id := range links {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners[id] = ln
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, len(links))
	nodes := map[string]*Gossip{}
	networks := map[string]*p2p.Node{}
	for id, peers := range links {
		cfg := config.Config{ID: id, Listen: listeners[id].Addr().String()}
		for _, peer := range peers {
			cfg.Peers = append(cfg.Peers, config.Peer{ID: peer, Address: listeners[peer].Addr().String()})
		}
		network, err := p2p.New(cfg, fastOptions(), quiet())
		if err != nil {
			t.Fatal(err)
		}
		g := New(network, fastGossip(), quiet())
		nodes[id] = g
		networks[id] = network
		go g.Run(ctx, network.Inbox())
		go func() {
			network.Serve(ctx, listeners[id])
			done <- struct{}{}
		}()
	}
	t.Cleanup(func() {
		cancel()
		for range links {
			<-done
		}
	})
	for id, network := range networks {
		eventually(t, id+" conectado aos seus pares", func() bool {
			for _, status := range network.Peers() {
				if status.State != p2p.Connected {
					return false
				}
			}
			return true
		})
	}
	return nodes
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("não aconteceu a tempo: %s", what)
}

func TestTransacaoChegaATodosNaMalhaCompleta(t *testing.T) {
	nodes := startNetwork(t, map[string][]string{
		"n1": {"n2", "n3", "n4"},
		"n2": {"n1", "n3", "n4"},
		"n3": {"n1", "n2", "n4"},
		"n4": {"n1", "n2", "n3"},
	})
	tx, err := nodes["n1"].Submit(newSigner(t).transfer(t, 10, 0))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	for id, g := range nodes {
		eventually(t, id+" recebe a transação", func() bool { return g.Has(tx.Hash) })
	}
}

func TestTransacaoAtravessaQuemNaoTemLigacaoDireta(t *testing.T) {
	nodes := startNetwork(t, map[string][]string{
		"n1": {"n2"},
		"n2": {"n1", "n3"},
		"n3": {"n2", "n4"},
		"n4": {"n3"},
	})
	tx, err := nodes["n1"].Submit(newSigner(t).transfer(t, 10, 0))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	eventually(t, "n4 recebe pela corrente n1→n2→n3→n4", func() bool { return nodes["n4"].Has(tx.Hash) })
}

func fastGossip() Options {
	return Options{
		MaxPool:           DefaultOptions().MaxPool,
		MaxInventory:      DefaultOptions().MaxInventory,
		CheckInterval:     20 * time.Millisecond,
		InventoryInterval: 200 * time.Millisecond,
	}
}

func TestNoQueVoltaRecebeOQuePerdeu(t *testing.T) {
	ln1, _ := net.Listen("tcp", "127.0.0.1:0")
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	address2 := ln2.Addr().String()
	ln2.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg1 := config.Config{ID: "n1", Listen: ln1.Addr().String(), Peers: []config.Peer{{ID: "n2", Address: address2}}}
	network1, _ := p2p.New(cfg1, fastOptions(), quiet())
	g1 := New(network1, fastGossip(), quiet())
	go g1.Run(ctx, network1.Inbox())
	go network1.Serve(ctx, ln1)

	tx, err := g1.Submit(newSigner(t).transfer(t, 10, 0))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	ln2, err = net.Listen("tcp", address2)
	if err != nil {
		t.Fatalf("reabrir a porta de n2: %v", err)
	}
	cfg2 := config.Config{ID: "n2", Listen: address2, Peers: []config.Peer{{ID: "n1", Address: ln1.Addr().String()}}}
	network2, _ := p2p.New(cfg2, fastOptions(), quiet())
	g2 := New(network2, fastGossip(), quiet())
	go g2.Run(ctx, network2.Inbox())
	go network2.Serve(ctx, ln2)

	eventually(t, "n2, que estava fora do ar, recebe a transação", func() bool { return g2.Has(tx.Hash) })
}
