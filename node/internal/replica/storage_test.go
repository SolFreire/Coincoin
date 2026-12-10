package replica

import (
	"errors"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/state"
	"github.com/SolFreire/Coincoin/node/internal/store"
)

type failingStorage struct{ calls int }

func (f *failingStorage) Append(chain.Block) error {
	f.calls++
	return errors.New("disco cheio")
}

func openStore(t *testing.T, dir string) (*store.Store, []chain.Block) {
	t.Helper()
	s, contents, err := store.Open(dir, state.DefaultGenesis().Fingerprint())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, contents.Blocks
}

func TestDecisaoNaoAnunciaBlocoQueNaoGravou(t *testing.T) {
	r, transport, pool := newReplica(t, "n1", "n2")
	storage := &failingStorage{}
	if err := r.Restore(nil, storage); err != nil {
		t.Fatal(err)
	}
	pool.txs = []chain.Tx{faucetTx(t, 10, 0)}

	if err := r.Decide(decided(t, r)); err == nil {
		t.Error("Decide não avisou a falha de gravação (o consenso precisa tentar de novo)")
	}

	if storage.calls != 1 {
		t.Fatalf("gravação tentada %d vezes", storage.calls)
	}
	if r.Height() != 0 || len(transport.of(TypeBlock)) != 0 {
		t.Errorf("altura %d, blocos anunciados %d; esperado nada", r.Height(), len(transport.of(TypeBlock)))
	}
	if len(pool.Pending()) != 1 {
		t.Error("a transação saiu do pool sem bloco gravado")
	}
}

func TestReplicaNaoRepassaBlocoQueNaoGravou(t *testing.T) {
	producer, _, producerPool := newReplica(t, "n1")
	producerPool.txs = []chain.Tx{faucetTx(t, 10, 0)}
	produce(t, producer)
	block, _ := producer.Block(1)

	follower, transport, _ := newReplica(t, "n2", "n3")
	follower.Restore(nil, &failingStorage{})
	follower.Handle(blockMessage(t, "n1", block))

	if follower.Height() != 0 || len(transport.of(TypeBlock)) != 0 {
		t.Errorf("altura %d, repassado %d vezes; esperado nada", follower.Height(), len(transport.of(TypeBlock)))
	}
}

func TestReinicioRefazACadeiaDoDisco(t *testing.T) {
	dir := t.TempDir()
	first, _, pool := newReplica(t, "n1")
	s, _ := openStore(t, dir)
	first.Restore(nil, s)
	pool.txs = []chain.Tx{faucetTx(t, 10, 0)}
	produce(t, first)
	second := faucetTx(t, 5, 1)
	pool.txs = []chain.Tx{second}
	produce(t, first)
	s.Close()

	restarted, _, _ := newReplica(t, "n1")
	again, blocks := openStore(t, dir)
	if err := restarted.Restore(blocks, again); err != nil {
		t.Fatal(err)
	}

	if restarted.Height() != 2 || restarted.TipHash() != first.TipHash() {
		t.Errorf("altura %d; esperada 2 com o mesmo topo", restarted.Height())
	}
	if restarted.Account(bob) != first.Account(bob) || restarted.Account(state.FaucetAddress()) != first.Account(state.FaucetAddress()) {
		t.Error("os saldos refeitos diferem dos de antes do reinício")
	}
	if receipt, ok := restarted.Receipt(second.Hash); !ok || receipt.Height != 2 {
		t.Errorf("recibo da segunda transação = %+v, %v", receipt, ok)
	}
}

func TestBlocoAdulteradoNoDiscoImpedeOInicio(t *testing.T) {
	r, _, _ := newReplica(t, "n1")
	forged := chain.NewBlock(chain.GenesisBlock(state.DefaultGenesis().Fingerprint()), "n1", 100, nil)
	forged.Height = 2

	if err := r.Restore([]chain.Block{forged}, &failingStorage{}); err == nil || r.Height() != 0 {
		t.Errorf("err = %v, altura %d; esperado recusar e ficar no gênese", err, r.Height())
	}
}

func TestCadeiaDeOutroGeneseNaoERefeita(t *testing.T) {
	r, _, pool := newReplica(t, "n1")
	pool.txs = []chain.Tx{faucetTx(t, 10, 0)}
	produce(t, r)
	block, _ := r.Block(1)

	empty := state.Genesis{Allocations: map[string]uint64{}}
	other, err := New("n1", labValidators.VerifyCommit, empty, &fakeTransport{}, &fakePool{}, DefaultOptions(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Restore([]chain.Block{block}, &failingStorage{}); err == nil || other.Height() != 0 {
		t.Errorf("err = %v, altura %d; esperado recusar", err, other.Height())
	}
}
