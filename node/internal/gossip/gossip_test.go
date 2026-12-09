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
	"time"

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
	g := New(transport, DefaultOptions(), quiet())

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
	g := New(transport, DefaultOptions(), quiet())

	g.handle(asMessage(t, "n1", newSigner(t).transfer(t, 10, 0)))

	if got := transport.recipients(); !slices.Equal(got, []string{"n3", "n4"}) {
		t.Errorf("repassada para %v; n1 mandou, não deveria receber de volta", got)
	}
}

func TestDuplicadaNaoERepassadaDeNovo(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n2", "n4"}}
	g := New(transport, DefaultOptions(), quiet())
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
	g := New(transport, DefaultOptions(), quiet())
	forged := newSigner(t).transfer(t, 10, 0)
	forged.Signature = newSigner(t).transfer(t, 10, 0).Signature

	g.handle(asMessage(t, "n1", forged))

	if len(transport.recipients()) != 0 {
		t.Error("transação com assinatura inválida foi repassada")
	}
	if g.Has(chain.HashOf(forged.PublicKey, forged.Payload)) {
		t.Error("transação inválida foi guardada")
	}
}

func TestVersaoFalsificadaNaoBloqueiaAVerdadeira(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n2", "n3"}}
	g := New(transport, DefaultOptions(), quiet())
	alice := newSigner(t)
	genuine := alice.transfer(t, 10, 0)
	forged := genuine
	forged.Signature = newSigner(t).transfer(t, 10, 0).Signature

	g.handle(asMessage(t, "n3", forged))
	g.handle(asMessage(t, "n1", genuine))

	if !g.Has(chain.HashOf(genuine.PublicKey, genuine.Payload)) {
		t.Fatal("a versão verdadeira foi bloqueada pela falsificada que chegou antes")
	}
	if got := transport.recipients(); !slices.Equal(got, []string{"n2", "n3"}) {
		t.Errorf("verdadeira repassada para %v", got)
	}
}

func TestValorZeroNaoSeEspalha(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n3"}}
	g := New(transport, DefaultOptions(), quiet())

	g.handle(asMessage(t, "n1", newSigner(t).transfer(t, 0, 0)))

	if len(transport.recipients()) != 0 {
		t.Error("transação de valor zero foi repassada")
	}
}

func TestLixoNaMensagemEIgnorado(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n3"}}
	g := New(transport, DefaultOptions(), quiet())

	g.handle(p2p.Envelope{From: "n1", Message: wire.Message{Type: TypeTx, Payload: []byte(`{"payload":"não é base64"}`)}})
	g.handle(p2p.Envelope{From: "n1", Message: wire.Message{Type: "outro"}})

	if len(transport.recipients()) != 0 || len(g.Pending()) != 0 {
		t.Error("mensagem inválida produziu efeito")
	}
}

func TestPoolTemLimiteEDescartaAMaisAntiga(t *testing.T) {
	transport := &fakeTransport{}
	g := New(transport, Options{MaxPool: 2, MaxInventory: 500, CheckInterval: time.Second, InventoryInterval: time.Second}, quiet())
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

func hashes(t *testing.T, kind string, list ...string) wire.Message {
	t.Helper()
	payload, err := json.Marshal(hashList{Hashes: list})
	if err != nil {
		t.Fatal(err)
	}
	return wire.Message{Type: kind, Payload: payload}
}

func (f *fakeTransport) messages(kind string) []sentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []sentMessage
	for _, s := range f.sent {
		if s.message.Type == kind {
			found = append(found, s)
		}
	}
	return found
}

func TestInventarioPedeSoOQueFalta(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1"}}
	g := New(transport, DefaultOptions(), quiet())
	known, _ := g.Submit(newSigner(t).transfer(t, 10, 0))
	unknown := chain.HashOf(nil, []byte("outra transação"))

	g.handle(p2p.Envelope{From: "n1", Message: hashes(t, TypeInv, known.Hash, unknown)})

	requests := transport.messages(TypeGetData)
	if len(requests) != 1 || requests[0].to != "n1" {
		t.Fatalf("pedidos = %+v", requests)
	}
	var asked hashList
	json.Unmarshal(requests[0].message.Payload, &asked)
	if !slices.Equal(asked.Hashes, []string{unknown}) {
		t.Errorf("pediu %v; deveria pedir só a que falta", asked.Hashes)
	}
}

func TestInventarioCompletoNaoPedeNada(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1"}}
	g := New(transport, DefaultOptions(), quiet())
	known, _ := g.Submit(newSigner(t).transfer(t, 10, 0))

	g.handle(p2p.Envelope{From: "n1", Message: hashes(t, TypeInv, known.Hash)})

	if len(transport.messages(TypeGetData)) != 0 {
		t.Error("pediu uma transação que já tinha")
	}
}

func TestPedidoDevolveSoOQueTem(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1"}}
	g := New(transport, DefaultOptions(), quiet())
	known, _ := g.Submit(newSigner(t).transfer(t, 10, 0))
	transport.sent = nil

	g.handle(p2p.Envelope{From: "n1", Message: hashes(t, TypeGetData, known.Hash, chain.HashOf(nil, []byte("não tenho")))})

	sent := transport.messages(TypeTx)
	if len(sent) != 1 || sent[0].to != "n1" {
		t.Fatalf("enviadas = %+v", sent)
	}
	var envelope chain.Envelope
	json.Unmarshal(sent[0].message.Payload, &envelope)
	if chain.HashOf(envelope.PublicKey, envelope.Payload) != known.Hash {
		t.Error("enviou a transação errada")
	}
}

func TestListaDeHashesSuspeitaEIgnorada(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1"}}
	options := DefaultOptions()
	options.MaxInventory = 2
	g := New(transport, options, quiet())
	h := func(s string) string { return chain.HashOf(nil, []byte(s)) }

	cases := map[string]wire.Message{
		"grande demais":  hashes(t, TypeInv, h("a"), h("b"), h("c")),
		"hash inválido":  hashes(t, TypeInv, "não é hash"),
		"hash maiúsculo": hashes(t, TypeInv, "AB"+h("a")[2:]),
		"não é JSON":     {Type: TypeInv, Payload: []byte("lixo")},
	}
	for name, message := range cases {
		t.Run(name, func(t *testing.T) {
			g.handle(p2p.Envelope{From: "n1", Message: message})
			if len(transport.messages(TypeGetData)) != 0 {
				t.Error("uma lista suspeita gerou pedido")
			}
		})
	}
}

func TestAnuncioDivideOInventarioEmPartes(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1"}}
	options := DefaultOptions()
	options.MaxInventory = 2
	g := New(transport, options, quiet())
	alice := newSigner(t)
	for nonce := range uint64(5) {
		g.Submit(alice.transfer(t, 1, nonce))
	}
	transport.sent = nil

	g.announce("n1")

	parts := transport.messages(TypeInv)
	if len(parts) != 3 {
		t.Fatalf("%d mensagens inv; 5 hashes em partes de 2 deveriam dar 3", len(parts))
	}
}

func TestRemoverTiraDoPoolSemMexerNoResto(t *testing.T) {
	g := New(&fakeTransport{}, DefaultOptions(), quiet())
	alice := newSigner(t)
	first, _ := g.Submit(alice.transfer(t, 1, 0))
	second, _ := g.Submit(alice.transfer(t, 1, 1))

	g.Remove(first.Hash)

	if g.Has(first.Hash) || !g.Has(second.Hash) || len(g.Pending()) != 1 {
		t.Errorf("pool = %v", g.Pending())
	}
}

func TestTransacaoJaConfirmadaNaoVoltaAoPool(t *testing.T) {
	transport := &fakeTransport{peers: []string{"n1", "n3"}}
	g := New(transport, DefaultOptions(), quiet())
	envelope := newSigner(t).transfer(t, 1, 0)
	confirmed := chain.HashOf(envelope.PublicKey, envelope.Payload)
	g.SetSettled(func(hash string) bool { return hash == confirmed })

	g.handle(asMessage(t, "n1", envelope))
	_, err := g.Submit(envelope)

	if g.Has(confirmed) || len(transport.recipients()) != 0 {
		t.Error("uma transação já num bloco voltou a circular")
	}
	if !errors.Is(err, ErrSettled) {
		t.Errorf("Submit = %v; esperado ErrSettled", err)
	}
}
