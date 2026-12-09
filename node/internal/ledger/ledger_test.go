package ledger

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

const bob = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"

type wallet struct {
	key *ecdsa.PrivateKey
	der []byte
}

func faucet(t *testing.T) wallet {
	t.Helper()
	key, err := state.KeyFromSeed(state.FaucetSeed)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	return wallet{key: key, der: der}
}

func (w wallet) tx(t *testing.T, amount, nonce uint64) chain.Tx {
	t.Helper()
	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, bob)
	digest := sha256.Sum256(payload)
	signature, _ := ecdsa.SignASN1(rand.Reader, w.key, digest[:])
	tx, err := chain.Verify(chain.Envelope{Payload: payload, Signature: signature, PublicKey: w.der})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func newLedger(t *testing.T) *Ledger {
	t.Helper()
	l, err := New(state.DefaultGenesis())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestBlocoValidoEAplicado(t *testing.T) {
	l := newLedger(t)
	f := faucet(t)
	first := f.tx(t, 300, 0)
	second := f.tx(t, state.FaucetBalance, 1)

	block := l.Build("n1", 1_800_000_000, []chain.Tx{first, second})
	if err := l.Append(block); err != nil {
		t.Fatalf("Append: %v", err)
	}

	if l.Height() != 1 || l.TipHash() != block.Hash() {
		t.Errorf("altura %d, topo %s", l.Height(), l.TipHash())
	}
	if got := l.Account(bob).Balance; got != 300 {
		t.Errorf("destino = %d", got)
	}
	if r, _ := l.Receipt(first.Hash); !r.Confirmed || r.Height != 1 {
		t.Errorf("recibo da primeira = %+v", r)
	}
	if r, _ := l.Receipt(second.Hash); r.Confirmed || r.FailureCode != state.CodeInsufficientFunds {
		t.Errorf("recibo da segunda = %+v; deveria falhar sem invalidar o bloco", r)
	}
}

func TestMontagemOrdenaNoncesESkipaVelhas(t *testing.T) {
	l := newLedger(t)
	f := faucet(t)
	zero, one, two := f.tx(t, 1, 0), f.tx(t, 1, 1), f.tx(t, 1, 2)
	gap := f.tx(t, 1, 5)

	block := l.Build("n1", 1, []chain.Tx{two, gap, zero, one})

	if got := len(block.Txs); got != 3 {
		t.Fatalf("%d transações; esperadas as de nonce 0, 1 e 2", got)
	}
	if err := l.Append(block); err != nil {
		t.Fatalf("o bloco montado deveria ser válido: %v", err)
	}
	if again := l.Build("n1", 2, []chain.Tx{zero, one}); len(again.Txs) != 0 {
		t.Error("transações já confirmadas foram incluídas de novo")
	}
}

func TestBlocoAdulteradoERecusadoSemMudarNada(t *testing.T) {
	f := faucet(t)
	valid := newLedger(t).Build("n1", 10, []chain.Tx{f.tx(t, 10, 0)})
	forged := f.tx(t, 999, 0)

	cases := map[string]func(*chain.Block){
		"altura pulada":     func(b *chain.Block) { b.Height = 2 },
		"não encadeia":      func(b *chain.Block) { b.Previous = chain.MerkleRoot([]string{chain.HashOf(nil, []byte("x"))}) },
		"transação trocada": func(b *chain.Block) { b.Txs = []chain.Envelope{forged.Envelope} },
		"assinatura adulterada": func(b *chain.Block) {
			tx := b.Txs[0]
			tx.Signature = forged.Envelope.Signature
			b.Txs = []chain.Envelope{tx}
		},
		"nonce fora de ordem": func(b *chain.Block) {
			b.Txs = []chain.Envelope{f.tx(t, 10, 3).Envelope}
			b.TxRoot = chain.MerkleRoot(b.TxHashes())
		},
		"horário voltou": func(b *chain.Block) { b.Timestamp = -1 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			l := newLedger(t)
			block := valid
			block.Txs = append([]chain.Envelope(nil), valid.Txs...)
			change(&block)

			if err := l.Append(block); !errors.Is(err, chain.ErrInvalidBlock) {
				t.Fatalf("erro = %v; esperado bloco inválido", err)
			}
			if l.Height() != 0 || l.Account(bob).Balance != 0 {
				t.Error("um bloco recusado mudou a cadeia ou o estado")
			}
		})
	}
}

func TestReplicasComOsMesmosBlocosConcordam(t *testing.T) {
	producer := newLedger(t)
	replica := newLedger(t)
	f := faucet(t)

	for round := range uint64(5) {
		block := producer.Build("n1", int64(round), []chain.Tx{f.tx(t, 10+round, round)})
		if err := producer.Append(block); err != nil {
			t.Fatal(err)
		}
		if err := replica.Append(block); err != nil {
			t.Fatalf("a réplica recusou o bloco %d: %v", block.Height, err)
		}
	}

	if producer.TipHash() != replica.TipHash() {
		t.Error("as cadeias divergiram")
	}
	if producer.Account(bob) != replica.Account(bob) {
		t.Error("os estados divergiram")
	}
}

func TestMesmoBlocoDuasVezesERecusado(t *testing.T) {
	l := newLedger(t)
	block := l.Build("n1", 1, []chain.Tx{faucet(t).tx(t, 10, 0)})

	if err := l.Append(block); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(block); !errors.Is(err, chain.ErrInvalidBlock) {
		t.Errorf("reaplicar = %v; a altura já passou", err)
	}
	if l.Account(bob).Balance != 10 {
		t.Error("o bloco foi aplicado duas vezes")
	}
}

func TestOutroGeneseRecusaOsBlocosDestaCadeia(t *testing.T) {
	ours := newLedger(t)
	block := ours.Build("n1", 100, []chain.Tx{faucet(t).tx(t, 10, 0)})
	if err := ours.Append(block); err != nil {
		t.Fatal(err)
	}

	richer := state.DefaultGenesis()
	richer.Allocations[state.FaucetAddress()]++
	theirs, err := New(richer)
	if err != nil {
		t.Fatal(err)
	}

	if ours.hashes[0] == theirs.hashes[0] {
		t.Fatal("gêneses diferentes têm o mesmo bloco 0")
	}
	if err := theirs.Append(block); !errors.Is(err, chain.ErrInvalidBlock) {
		t.Errorf("erro = %v; esperado recusar o bloco 1 de outra cadeia", err)
	}
	if theirs.Height() != 0 {
		t.Error("aplicou bloco de outro gênese")
	}
}
