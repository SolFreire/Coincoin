package state

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"maps"
	"math"
	mathrand "math/rand/v2"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/chain"
)

const bob = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"

type wallet struct {
	key     *ecdsa.PrivateKey
	address string
	der     []byte
}

func walletFromSeed(t *testing.T, seed string) wallet {
	t.Helper()
	key, err := KeyFromSeed(seed)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return wallet{key: key, address: chain.AddressOf(der), der: der}
}

func (w wallet) transfer(t *testing.T, to string, amount, nonce uint64) chain.Tx {
	t.Helper()
	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, to)
	digest := sha256.Sum256(payload)
	signature, err := ecdsa.SignASN1(rand.Reader, w.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	tx, err := chain.Verify(chain.Envelope{Payload: payload, Signature: signature, PublicKey: w.der})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	return tx
}

func newState(t *testing.T) (*State, wallet) {
	t.Helper()
	s, err := New(DefaultGenesis())
	if err != nil {
		t.Fatal(err)
	}
	return s, walletFromSeed(t, FaucetSeed)
}

func TestGeneseDaTorneiraEContaDesconhecida(t *testing.T) {
	s, faucet := newState(t)

	if got := s.Account(faucet.address); got != (Account{Balance: FaucetBalance}) {
		t.Errorf("torneira = %+v", got)
	}
	if got := s.Account(bob); got != (Account{}) {
		t.Errorf("conta desconhecida = %+v; deveria ser zero", got)
	}
}

func TestTransferenciaMoveOSaldoEAvancaONonce(t *testing.T) {
	s, faucet := newState(t)

	outcome, err := s.Apply(faucet.transfer(t, bob, 300, 0))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if !outcome.Confirmed {
		t.Errorf("resultado = %+v", outcome)
	}
	if got := s.Account(faucet.address); got != (Account{Balance: FaucetBalance - 300, NextNonce: 1}) {
		t.Errorf("torneira = %+v", got)
	}
	if got := s.Account(bob); got != (Account{Balance: 300}) {
		t.Errorf("destino = %+v", got)
	}
}

func TestSaldoInsuficienteFalhaMasGastaONonce(t *testing.T) {
	s, faucet := newState(t)

	outcome, err := s.Apply(faucet.transfer(t, bob, FaucetBalance+1, 0))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if outcome.Confirmed || outcome.FailureCode != CodeInsufficientFunds {
		t.Errorf("resultado = %+v", outcome)
	}
	if got := s.Account(faucet.address); got != (Account{Balance: FaucetBalance, NextNonce: 1}) {
		t.Errorf("torneira = %+v; o saldo não muda, o nonce sim", got)
	}
	if got := s.Account(bob); got != (Account{}) {
		t.Errorf("destino = %+v; não deveria receber nada", got)
	}

	if _, err := s.Apply(faucet.transfer(t, bob, 10, 1)); err != nil {
		t.Errorf("a próxima transação, com nonce 1, deveria valer: %v", err)
	}
}

func TestNonceForaDeOrdemNaoMudaNada(t *testing.T) {
	s, faucet := newState(t)
	before := s.Clone()

	for _, nonce := range []uint64{1, 5} {
		if _, err := s.Apply(faucet.transfer(t, bob, 10, nonce)); !errors.Is(err, ErrInvalidNonce) {
			t.Errorf("nonce %d: erro = %v; esperado INVALID_NONCE", nonce, err)
		}
	}
	if !maps.Equal(s.accounts, before.accounts) {
		t.Error("uma transação recusada mudou o estado")
	}
}

func TestReaplicarAMesmaTransacaoERecusado(t *testing.T) {
	s, faucet := newState(t)
	tx := faucet.transfer(t, bob, 10, 0)

	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(tx); !errors.Is(err, ErrInvalidNonce) {
		t.Errorf("reaplicar = %v; o nonce já foi gasto", err)
	}
	if got := s.Account(bob).Balance; got != 10 {
		t.Errorf("destino = %d; debitado uma vez só", got)
	}
}

func TestEnviarTudoEParaSiMesmo(t *testing.T) {
	s, faucet := newState(t)

	if outcome, _ := s.Apply(faucet.transfer(t, faucet.address, 50, 0)); !outcome.Confirmed {
		t.Errorf("para si mesmo = %+v", outcome)
	}
	if got := s.Account(faucet.address); got != (Account{Balance: FaucetBalance, NextNonce: 1}) {
		t.Errorf("torneira = %+v; o saldo volta para ela", got)
	}

	if outcome, _ := s.Apply(faucet.transfer(t, bob, FaucetBalance, 1)); !outcome.Confirmed {
		t.Errorf("enviar tudo = %+v", outcome)
	}
	if got := s.Account(faucet.address).Balance; got != 0 {
		t.Errorf("torneira ficou com %d", got)
	}
}

func TestCopiaNaoAfetaOOriginal(t *testing.T) {
	s, faucet := newState(t)
	copied := s.Clone()

	copied.Apply(faucet.transfer(t, bob, 10, 0))

	if s.Account(bob).Balance != 0 {
		t.Error("aplicar na cópia mudou o original")
	}
}

func TestGeneseInvalidoERecusado(t *testing.T) {
	cases := map[string]Genesis{
		"endereço inválido": {Allocations: map[string]uint64{"torneira": 10}},
		"soma estoura":      {Allocations: map[string]uint64{bob: math.MaxUint64, FaucetAddress(): 1}},
	}
	for name, genesis := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(genesis); !errors.Is(err, ErrInvalidGenesis) {
				t.Errorf("erro = %v; esperado gênese inválido", err)
			}
		})
	}
}

func TestSomaDosSaldosNuncaMuda(t *testing.T) {
	s, faucet := newState(t)
	wallets := []wallet{faucet}
	for i := range 3 {
		wallets = append(wallets, walletFromSeed(t, fmt.Sprintf("teste/%d", i)))
	}
	for i, w := range wallets[1:] {
		if _, err := s.Apply(faucet.transfer(t, w.address, 1000, uint64(i))); err != nil {
			t.Fatal(err)
		}
	}

	random := mathrand.New(mathrand.NewPCG(1, 2))
	for range 200 {
		from := wallets[random.IntN(len(wallets))]
		to := wallets[random.IntN(len(wallets))]
		amount := 1 + random.Uint64N(1500)
		tx := from.transfer(t, to.address, amount, s.Account(from.address).NextNonce)
		if _, err := s.Apply(tx); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if s.Total() != FaucetBalance {
			t.Fatalf("soma = %d; dinheiro foi criado ou destruído", s.Total())
		}
	}
}

func TestMesmasTransacoesNaMesmaOrdemDaoOMesmoEstado(t *testing.T) {
	first, faucet := newState(t)
	second, _ := newState(t)
	txs := []chain.Tx{
		faucet.transfer(t, bob, 10, 0),
		faucet.transfer(t, bob, FaucetBalance, 1),
		faucet.transfer(t, bob, 5, 2),
	}

	for _, tx := range txs {
		a, errA := first.Apply(tx)
		b, errB := second.Apply(tx)
		if a != b || (errA == nil) != (errB == nil) {
			t.Fatalf("réplicas divergiram em %s: %+v/%v e %+v/%v", tx.Hash, a, errA, b, errB)
		}
	}
	if !maps.Equal(first.accounts, second.accounts) {
		t.Error("os estados finais diferem")
	}
}

func TestImpressaoDoGeneseMudaComOsSaldos(t *testing.T) {
	a := Genesis{Allocations: map[string]uint64{"aa": 1, "bb": 2}}
	b := Genesis{Allocations: map[string]uint64{"bb": 2, "aa": 1}}
	c := Genesis{Allocations: map[string]uint64{"aa": 1, "bb": 3}}

	if a.Fingerprint() != b.Fingerprint() {
		t.Error("a ordem do mapa mudou a impressão")
	}
	if a.Fingerprint() == c.Fingerprint() {
		t.Error("saldos diferentes têm a mesma impressão")
	}
}

func TestImpressaoSegueOFormatoDoContrato(t *testing.T) {
	genesis := Genesis{Allocations: map[string]uint64{"bb": 2, "aa": 1_000_000}}
	digest := sha256.Sum256([]byte("aa 1000000\nbb 2\n"))

	if got, want := genesis.Fingerprint(), fmt.Sprintf("%x", digest); got != want {
		t.Errorf("impressão = %s; esperado %s", got, want)
	}
}
