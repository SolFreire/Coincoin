package gossip

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

const bob = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"

type signer struct {
	key *ecdsa.PrivateKey
	der []byte
}

func newSigner(t *testing.T) signer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return signer{key: key, der: der}
}

func (s signer) transfer(t *testing.T, amount, nonce uint64) chain.Envelope {
	t.Helper()
	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, bob)
	digest := sha256.Sum256(payload)
	signature, err := ecdsa.SignASN1(rand.Reader, s.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return chain.Envelope{Payload: payload, Signature: signature, PublicKey: s.der}
}

type sentMessage struct {
	to      string
	message wire.Message
}

type fakeTransport struct {
	peers []string
	mu    sync.Mutex
	sent  []sentMessage
}

func (f *fakeTransport) Send(peerID string, message wire.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentMessage{to: peerID, message: message})
	return nil
}

func (f *fakeTransport) Peers() []p2p.PeerStatus {
	statuses := make([]p2p.PeerStatus, len(f.peers))
	for i, id := range f.peers {
		statuses[i] = p2p.PeerStatus{ID: id, State: p2p.Connected}
	}
	return statuses
}

func (f *fakeTransport) recipients() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	for _, s := range f.sent {
		ids = append(ids, s.to)
	}
	slices.Sort(ids)
	return ids
}

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func asMessage(t *testing.T, from string, envelope chain.Envelope) p2p.Envelope {
	t.Helper()
	payload, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return p2p.Envelope{From: from, Message: wire.Message{Type: TypeTx, Payload: payload}}
}

func TestTransacaoLocalVaiParaTodosOsPares(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n2", "n3", "n4"}}
	g := New(transport, DefaultMaxPool, quiet())

	tx, err := g.Submit(newSigner(t).transfer(t, 10, 0))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	if !g.Has(tx.Hash) {
		t.Error("a transação deveria estar no pool")
	}
	if got := transport.recipients(); !slices.Equal(got, []string{"n2", "n3", "n4"}) {
		t.Errorf("enviada para %v", got)
	}
}

func TestTransacaoRecebidaERepassadaMenosParaQuemMandou(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n3", "n4"}}
	g := New(transport, DefaultMaxPool, quiet())

	g.handle(asMessage(t, "n1", newSigner(t).transfer(t, 10, 0)))

	if got := transport.recipients(); !slices.Equal(got, []string{"n3", "n4"}) {
		t.Errorf("repassada para %v; n1 mandou, não deveria receber de volta", got)
	}
}

func TestDuplicadaNaoERepassadaDeNovo(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n2", "n4"}}
	g := New(transport, DefaultMaxPool, quiet())
	envelope := newSigner(t).transfer(t, 10, 0)

	g.handle(asMessage(t, "n1", envelope))
	g.handle(asMessage(t, "n2", envelope))
	g.handle(asMessage(t, "n4", envelope))

	if got := len(transport.recipients()); got != 2 {
		t.Errorf("%d repasses; a mesma transação deveria ser repassada uma vez só", got)
	}
	if _, err := g.Submit(envelope); !errors.Is(err, ErrDuplicate) {
		t.Errorf("Submit de novo = %v; esperado ErrDuplicate", err)
	}
}

func TestInvalidaNaoERepassadaNemGuardada(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n3"}}
	g := New(transport, DefaultMaxPool, quiet())
	forged := newSigner(t).transfer(t, 10, 0)
	forged.Signature = newSigner(t).transfer(t, 10, 0).Signature

	g.handle(asMessage(t, "n1", forged))

	if len(transport.recipients()) != 0 {
		t.Error("transação com assinatura inválida foi repassada")
	}
	if g.Has(chain.HashOf(forged.Payload)) {
		t.Error("transação inválida foi guardada")
	}
}

func TestVersaoFalsificadaNaoBloqueiaAVerdadeira(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n2", "n3"}}
	g := New(transport, DefaultMaxPool, quiet())
	alice := newSigner(t)
	genuine := alice.transfer(t, 10, 0)
	forged := genuine
	forged.Signature = newSigner(t).transfer(t, 10, 0).Signature

	g.handle(asMessage(t, "n3", forged))
	g.handle(asMessage(t, "n1", genuine))

	if !g.Has(chain.HashOf(genuine.Payload)) {
		t.Fatal("a versão verdadeira foi bloqueada pela falsificada que chegou antes")
	}
	if got := transport.recipients(); !slices.Equal(got, []string{"n2", "n3"}) {
		t.Errorf("verdadeira repassada para %v", got)
	}
}

func TestValorZeroNaoSeEspalha(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n3"}}
	g := New(transport, DefaultMaxPool, quiet())

	g.handle(asMessage(t, "n1", newSigner(t).transfer(t, 0, 0)))

	if len(transport.recipients()) != 0 {
		t.Error("transação de valor zero foi repassada")
	}
}

func TestLixoNaMensagemEIgnorado(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n3"}}
	g := New(transport, DefaultMaxPool, quiet())

	g.handle(p2p.Envelope{From: "n1", Message: wire.Message{Type: TypeTx, Payload: []byte(`{"payload":"não é base64"}`)}})
	g.handle(p2p.Envelope{From: "n1", Message: wire.Message{Type: "outro"}})

	if len(transport.recipients()) != 0 || len(g.Pending()) != 0 {
		t.Error("mensagem inválida produziu efeito")
	}
}

func TestPoolTemLimiteEDescartaAMaisAntiga(t *testing.T) {
	transport := &fakeTransport{}
	g := New(transport, 2, quiet())
	alice := newSigner(t)

	first, _ := g.Submit(alice.transfer(t, 1, 0))
	second, _ := g.Submit(alice.transfer(t, 1, 1))
	third, _ := g.Submit(alice.transfer(t, 1, 2))

	if g.Has(first.Hash) {
		t.Error("a mais antiga deveria ter saído do pool")
	}
	pending := g.Pending()
	if len(pending) != 2 || pending[0].Hash != second.Hash || pending[1].Hash != third.Hash {
		t.Errorf("pool = %v", pending)
	}
}
