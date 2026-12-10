package replica

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/consensus"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/state"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

const bob = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"

type sent struct {
	to      string
	message wire.Message
}

type fakeTransport struct {
	peers []string
	mu    sync.Mutex
	sent  []sent
}

func (f *fakeTransport) Send(peerID string, message wire.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent{peerID, message})
	return nil
}

func (f *fakeTransport) Peers() []p2p.PeerStatus {
	var statuses []p2p.PeerStatus
	for _, id := range f.peers {
		statuses = append(statuses, p2p.PeerStatus{ID: id, State: p2p.Connected})
	}
	return statuses
}

func (f *fakeTransport) of(kind string) []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []sent
	for _, s := range f.sent {
		if s.message.Type == kind {
			found = append(found, s)
		}
	}
	return found
}

type fakePool struct {
	mu  sync.Mutex
	txs []chain.Tx
}

func (p *fakePool) Pending() []chain.Tx {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.txs)
}

func (p *fakePool) Remove(hashes ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.txs = slices.DeleteFunc(p.txs, func(tx chain.Tx) bool { return slices.Contains(hashes, tx.Hash) })
}

func faucetTx(t *testing.T, amount, nonce uint64) chain.Tx {
	t.Helper()
	key, _ := state.KeyFromSeed(state.FaucetSeed)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, bob)
	digest := sha256.Sum256(payload)
	signature, _ := ecdsa.SignASN1(rand.Reader, key, digest[:])
	tx, err := chain.Verify(chain.Envelope{Payload: payload, Signature: signature, PublicKey: der})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func newReplica(t *testing.T, id string, peers ...string) (*Replica, *fakeTransport, *fakePool) {
	t.Helper()
	transport := &fakeTransport{peers: peers}
	pool := &fakePool{}
	r, err := New(id, labValidators.VerifyCommit, state.DefaultGenesis(), transport, pool, DefaultOptions(),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return r, transport, pool
}

var labValidators, _ = consensus.LabValidatorSet([]string{"n1", "n2", "n3", "n4"})

// decided monta, com o que está pendente, o bloco que r proporia, com um
// certificado de laboratório (precommits de n1, n2 e n3).
func decided(t *testing.T, r *Replica) chain.Block {
	t.Helper()
	block, err := consensus.LabCommit(r.BuildProposal("n1", 1_800_000_000), 0, "n1", "n2", "n3")
	if err != nil {
		t.Fatal(err)
	}
	return block
}

// produce faz o papel do consenso: decide o bloco com o que está pendente.
func produce(t *testing.T, r *Replica) {
	t.Helper()
	if err := r.Decide(decided(t, r)); err != nil {
		t.Fatalf("Decide: %v", err)
	}
}

func blockMessage(t *testing.T, from string, block chain.Block) p2p.Envelope {
	t.Helper()
	payload, _ := json.Marshal(block)
	return p2p.Envelope{From: from, Message: wire.Message{Type: TypeBlock, Payload: payload}}
}

func decodeBlock(t *testing.T, message wire.Message) chain.Block {
	t.Helper()
	var block chain.Block
	if err := json.Unmarshal(message.Payload, &block); err != nil {
		t.Fatal(err)
	}
	return block
}

func TestBlocoDecididoEAplicadoEspalhadoELimpaOPool(t *testing.T) {
	r, transport, pool := newReplica(t, "n1", "n2", "n3")
	tx := faucetTx(t, 10, 0)
	pool.txs = []chain.Tx{tx}

	produce(t, r)

	if r.Height() != 1 || r.Account(bob).Balance != 10 {
		t.Errorf("altura %d, destino %d", r.Height(), r.Account(bob).Balance)
	}
	if len(pool.Pending()) != 0 {
		t.Error("a transação confirmada continuou no pool")
	}
	if got := len(transport.of(TypeBlock)); got != 2 {
		t.Errorf("bloco enviado %d vezes; esperado a n2 e n3", got)
	}
}

func TestSemTransacaoAplicavelNaoHaOQuePropor(t *testing.T) {
	r, _, pool := newReplica(t, "n1", "n2")
	if r.HasPending() || len(r.BuildProposal("n1", 1).Txs) != 0 {
		t.Error("pool vazio, mas há algo a propor")
	}

	pool.txs = []chain.Tx{faucetTx(t, 10, 1)} // nonce 1 sem o 0: ainda não entra em bloco
	if r.HasPending() {
		t.Error("uma transação à espera do nonce anterior acordou o consenso")
	}

	pool.txs = append(pool.txs, faucetTx(t, 10, 0))
	if !r.HasPending() || len(r.BuildProposal("n1", 1).Txs) != 2 {
		t.Error("com o nonce 0 chegando, as duas deveriam entrar")
	}
}

func TestReplicaAplicaRepassaELimpaOPool(t *testing.T) {
	producer, transport, pool := newReplica(t, "n1", "n2")
	tx := faucetTx(t, 10, 0)
	pool.txs = []chain.Tx{tx}
	produce(t, producer)
	block := decodeBlock(t, transport.of(TypeBlock)[0].message)

	replica, replicaTransport, replicaPool := newReplica(t, "n2", "n1", "n3", "n4")
	replicaPool.txs = []chain.Tx{tx}
	replica.Handle(blockMessage(t, "n1", block))

	if replica.TipHash() != producer.TipHash() || replica.Account(bob).Balance != 10 {
		t.Error("a réplica não chegou ao mesmo estado do produtor")
	}
	if len(replicaPool.Pending()) != 0 {
		t.Error("a transação confirmada continuou no pool da réplica")
	}
	var to []string
	for _, s := range replicaTransport.of(TypeBlock) {
		to = append(to, s.to)
	}
	slices.Sort(to)
	if !slices.Equal(to, []string{"n3", "n4"}) {
		t.Errorf("repassado para %v; quem mandou não recebe de volta", to)
	}

	replica.Handle(blockMessage(t, "n3", block))
	if got := len(replicaTransport.of(TypeBlock)); got != 2 {
		t.Errorf("o mesmo bloco foi repassado de novo (%d envios)", got)
	}
}

func TestBlocoSemCertificadoDeQuorumEIgnorado(t *testing.T) {
	source, _, pool := newReplica(t, "n3")
	pool.txs = []chain.Tx{faucetTx(t, 10, 0)}
	block := source.BuildProposal("n3", 1_800_000_000)

	twoSigners, _ := consensus.LabCommit(block, 0, "n3", "n4")
	forged, _ := consensus.LabCommit(block, 0, "n1", "n2", "n3")
	forged.Commit.Signatures[0].Validator = "n4" // assinatura de n1 apresentada como de n4

	cases := map[string]chain.Block{"sem certificado": block, "dois de quatro": twoSigners, "assinatura trocada": forged}
	for name, candidate := range cases {
		t.Run(name, func(t *testing.T) {
			replica, transport, _ := newReplica(t, "n2", "n1")
			replica.Handle(blockMessage(t, "n3", candidate))
			if replica.Height() != 0 || len(transport.of(TypeBlock)) != 0 {
				t.Error("aceitou ou repassou um bloco que nenhum quórum decidiu")
			}
		})
	}
}

func TestBuracoNaAlturaPedeOsBlocosQueFaltam(t *testing.T) {
	producer, transport, pool := newReplica(t, "n1", "n2")
	for nonce := range uint64(3) {
		pool.txs = []chain.Tx{faucetTx(t, 1, nonce)}
		produce(t, producer)
	}
	blocks := transport.of(TypeBlock)

	replica, replicaTransport, _ := newReplica(t, "n2", "n1")
	replica.Handle(blockMessage(t, "n1", decodeBlock(t, blocks[2].message)))

	requests := replicaTransport.of(TypeGetBlocks)
	if len(requests) != 1 || requests[0].to != "n1" || string(requests[0].message.Payload) != `{"from":1}` {
		t.Fatalf("pedidos = %+v", requests)
	}
	if replica.Height() != 0 {
		t.Error("aplicou um bloco fora de ordem")
	}

	producer.Handle(p2p.Envelope{From: "n2", Message: requests[0].message})
	answers := transport.of(TypeBlock)[3:]
	if len(answers) != 3 {
		t.Fatalf("%d blocos na resposta; esperados 3", len(answers))
	}
	for _, answer := range answers {
		replica.Handle(blockMessage(t, "n1", decodeBlock(t, answer.message)))
	}
	if replica.TipHash() != producer.TipHash() {
		t.Error("a réplica não alcançou o produtor")
	}
}

func TestTopoAFrentePedeSincronizacao(t *testing.T) {
	replica, transport, _ := newReplica(t, "n2", "n1")

	replica.Handle(p2p.Envelope{From: "n1", Message: wire.Message{Type: TypeTip, Payload: []byte(`{"height":7,"hash":"x"}`)}})
	replica.Handle(p2p.Envelope{From: "n3", Message: wire.Message{Type: TypeTip, Payload: []byte(`{"height":0,"hash":"x"}`)}})

	requests := transport.of(TypeGetBlocks)
	if len(requests) != 1 || requests[0].to != "n1" {
		t.Errorf("pedidos = %+v; só quem está à frente recebe pedido", requests)
	}
}
