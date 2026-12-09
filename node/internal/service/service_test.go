package service

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/gossip"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/replica"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

const bob = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"

func fastOptions() Options {
	return Options{
		P2P: p2p.Options{
			HeartbeatInterval: 20 * time.Millisecond, SuspectAfter: 80 * time.Millisecond,
			DeadAfter: 250 * time.Millisecond, HandshakeTimeout: 500 * time.Millisecond,
			DialTimeout: 500 * time.Millisecond, WriteTimeout: 500 * time.Millisecond,
			MinBackoff: 10 * time.Millisecond, MaxBackoff: 50 * time.Millisecond, InboxSize: 256,
		},
		Gossip: gossip.Options{
			MaxPool: 10_000, MaxInventory: 500,
			CheckInterval: 20 * time.Millisecond, InventoryInterval: 200 * time.Millisecond,
		},
		Replica: replica.Options{BlockInterval: 50 * time.Millisecond, StatusInterval: 100 * time.Millisecond, MaxBatch: 50},
		Genesis: state.DefaultGenesis(),
	}
}

func faucetEnvelope(t *testing.T, amount, nonce uint64) chain.Envelope {
	t.Helper()
	key, _ := state.KeyFromSeed(state.FaucetSeed)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, bob)
	digest := sha256.Sum256(payload)
	signature, _ := ecdsa.SignASN1(rand.Reader, key, digest[:])
	return chain.Envelope{Payload: payload, Signature: signature, PublicKey: der}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("não aconteceu a tempo: %s", what)
}

type cluster struct {
	ids       []string
	addresses map[string]string
	nodes     map[string]*Node
	cancels   map[string]context.CancelFunc
	done      map[string]chan struct{}
}

func newCluster(t *testing.T, ids ...string) *cluster {
	t.Helper()
	c := &cluster{ids: ids, addresses: map[string]string{}, nodes: map[string]*Node{},
		cancels: map[string]context.CancelFunc{}, done: map[string]chan struct{}{}}
	for _, id := range ids {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		c.addresses[id] = ln.Addr().String()
		ln.Close()
	}
	t.Cleanup(func() {
		for id := range c.nodes {
			c.stop(id)
		}
	})
	return c
}

func (c *cluster) start(t *testing.T, id string) *Node {
	t.Helper()
	cfg := config.Config{ID: id, Listen: c.addresses[id], Producer: "n1"}
	for _, other := range c.ids {
		if other != id {
			cfg.Peers = append(cfg.Peers, config.Peer{ID: other, Address: c.addresses[other]})
		}
	}
	node, err := New(cfg, fastOptions(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", c.addresses[id])
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		node.Serve(ctx, ln)
		close(done)
	}()
	c.nodes[id], c.cancels[id], c.done[id] = node, cancel, done
	return node
}

func (c *cluster) stop(id string) {
	if cancel, ok := c.cancels[id]; ok {
		cancel()
		<-c.done[id]
		delete(c.cancels, id)
	}
}

func TestTransacaoEnviadaAQualquerNoConfirmaEmTodos(t *testing.T) {
	c := newCluster(t, "n1", "n2", "n3", "n4")
	for _, id := range c.ids {
		c.start(t, id)
	}

	tx, err := c.nodes["n3"].Txs.Submit(faucetEnvelope(t, 25, 0))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	for _, id := range c.ids {
		node := c.nodes[id]
		eventually(t, id+" confirma a transação", func() bool {
			receipt, ok := node.Chain.Receipt(tx.Hash)
			return ok && receipt.Confirmed
		})
	}
	tip := c.nodes["n1"].Chain.TipHash()
	for _, id := range c.ids {
		if c.nodes[id].Chain.TipHash() != tip || c.nodes[id].Chain.Account(bob).Balance != 25 {
			t.Errorf("%s divergiu: topo %s, destino %d", id, c.nodes[id].Chain.TipHash(), c.nodes[id].Chain.Account(bob).Balance)
		}
	}
}

func TestNoQueChegaDepoisAlcancaACadeia(t *testing.T) {
	c := newCluster(t, "n1", "n2", "n3", "n4")
	for _, id := range []string{"n1", "n2", "n3"} {
		c.start(t, id)
	}
	for nonce := range uint64(3) {
		tx, err := c.nodes["n2"].Txs.Submit(faucetEnvelope(t, 1, nonce))
		if err != nil {
			t.Fatal(err)
		}
		eventually(t, "confirmar a transação", func() bool { return c.nodes["n1"].Chain.Settled(tx.Hash) })
	}

	late := c.start(t, "n4")

	eventually(t, "n4 alcança o topo de n1", func() bool {
		return late.Chain.TipHash() == c.nodes["n1"].Chain.TipHash()
	})
	if late.Chain.Account(bob).Balance != 3 {
		t.Errorf("n4 calculou destino = %d", late.Chain.Account(bob).Balance)
	}
}
