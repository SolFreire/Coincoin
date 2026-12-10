package api

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/consensus"
	"github.com/SolFreire/Coincoin/node/internal/gossip"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/replica"
	"github.com/SolFreire/Coincoin/node/internal/state"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

const bob = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"

var (
	_ Pool  = (*gossip.Gossip)(nil)
	_ Chain = (*replica.Replica)(nil)
)

var labValidators, _ = consensus.LabValidatorSet([]string{"n1", "n2", "n3", "n4"})

// produce faz o papel do consenso: monta um bloco com o que está pendente e o
// decide com um certificado de laboratório.
func produce(t *testing.T, r *replica.Replica) {
	t.Helper()
	block := r.BuildProposal("n1", time.Now().Unix())
	if len(block.Txs) == 0 {
		return
	}
	decided, err := consensus.LabCommit(block, 0, "n1", "n2", "n3")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Decide(decided); err != nil {
		t.Fatalf("Decide: %v", err)
	}
}

type noPeers struct{}

func (noPeers) Send(string, wire.Message) error { return nil }
func (noPeers) Peers() []p2p.PeerStatus         { return nil }

type harness struct {
	server *httptest.Server
	chain  *replica.Replica
}

func newHarness(t *testing.T, funded ...string) harness {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	genesis := state.DefaultGenesis()
	for _, address := range funded {
		genesis.Allocations[address] = 1_000
	}
	txs := gossip.New(noPeers{}, gossip.DefaultOptions(), logger)
	r, err := replica.New("n1", labValidators.VerifyCommit, genesis, noPeers{}, txs, replica.DefaultOptions(), logger)
	if err != nil {
		t.Fatal(err)
	}
	txs.SetSettled(r.Settled)
	server := httptest.NewServer(New("n1", txs, r, logger).Handler())
	t.Cleanup(server.Close)
	return harness{server: server, chain: r}
}

func decode(t *testing.T, response *http.Response) map[string]any {
	t.Helper()
	defer response.Body.Close()
	var body map[string]any
	json.NewDecoder(response.Body).Decode(&body)
	return body
}

func (h harness) get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	response, err := http.Get(h.server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, decode(t, response)
}

func (h harness) post(t *testing.T, body string) (int, map[string]any) {
	t.Helper()
	response, err := http.Post(h.server.URL+"/tx", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, decode(t, response)
}

func errorCode(body map[string]any) string {
	inner, _ := body["error"].(map[string]any)
	code, _ := inner["code"].(string)
	return code
}

func faucetBody(t *testing.T, amount, nonce uint64) (string, string) {
	t.Helper()
	key, err := state.KeyFromSeed(state.FaucetSeed)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, bob)
	digest := sha256.Sum256(payload)
	signature, _ := ecdsa.SignASN1(rand.Reader, key, digest[:])
	body, _ := json.Marshal(chain.Envelope{Payload: payload, Signature: signature, PublicKey: der})
	return string(body), chain.HashOf(der, payload)
}

type vectorCase struct {
	Name      string `json:"name"`
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
	PublicKey string `json:"publicKey"`
	Expected  string `json:"expected"`
	Hash      string `json:"hash"`
}

func vectorCases(t *testing.T) []vectorCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testvectors", "assinatura.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []vectorCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	return file.Cases
}

func vectorBody(c vectorCase) string {
	body, _ := json.Marshal(map[string]string{"payload": c.Payload, "signature": c.Signature, "publicKey": c.PublicKey})
	return string(body)
}

func funderOf(c vectorCase) string {
	key, _ := base64.StdEncoding.DecodeString(c.PublicKey)
	return chain.AddressOf(key)
}

func TestVetoresPelaAPIRespondemComOContrato(t *testing.T) {
	statusOf := map[string]int{"accepted": 202, "MALFORMED": 400, "INVALID_SIGNATURE": 422}

	for _, c := range vectorCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			h := newHarness(t, funderOf(c))

			status, decoded := h.post(t, vectorBody(c))

			if status != statusOf[c.Expected] {
				t.Fatalf("status = %d; esperado %d (%v)", status, statusOf[c.Expected], decoded)
			}
			if c.Expected == "accepted" {
				if decoded["hash"] != c.Hash || decoded["status"] != "pending" {
					t.Errorf("corpo = %v", decoded)
				}
				return
			}
			if code := errorCode(decoded); code != c.Expected {
				t.Errorf("código = %q; esperado %q", code, c.Expected)
			}
		})
	}
}

func TestReenvioDosMesmosBytesResponde200(t *testing.T) {
	valid := vectorCases(t)[0]
	h := newHarness(t, funderOf(valid))

	first, _ := h.post(t, vectorBody(valid))
	second, decoded := h.post(t, vectorBody(valid))

	if first != 202 || second != 200 {
		t.Errorf("status = %d e %d; esperado 202 e 200", first, second)
	}
	if decoded["hash"] != valid.Hash || decoded["status"] != "pending" {
		t.Errorf("reenvio = %v", decoded)
	}
}

func TestTransacaoPassaDePendenteAConfirmada(t *testing.T) {
	h := newHarness(t)
	body, hash := faucetBody(t, 25, 0)

	if status, _ := h.post(t, body); status != 202 {
		t.Fatalf("POST = %d", status)
	}
	if _, tx := h.get(t, "/tx/"+hash); tx["status"] != "pending" || tx["height"] != nil {
		t.Errorf("antes do bloco = %v", tx)
	}

	produce(t, h.chain)

	if _, tx := h.get(t, "/tx/"+hash); tx["status"] != "confirmed" || tx["height"] != 1.0 {
		t.Errorf("depois do bloco = %v", tx)
	}
	if status, again := h.post(t, body); status != 200 || again["status"] != "confirmed" {
		t.Errorf("reenvio = %d %v; esperado 200 confirmed", status, again)
	}
	if _, account := h.get(t, "/accounts/"+bob); account["balance"] != 25.0 || account["nextNonce"] != 0.0 || account["height"] != 1.0 {
		t.Errorf("conta = %v", account)
	}
}

func TestNonceESaldoSaoConferidosNoEnvio(t *testing.T) {
	h := newHarness(t)

	first, _ := faucetBody(t, 10, 0)
	second, _ := faucetBody(t, 10, 1)
	if status, _ := h.post(t, first); status != 202 {
		t.Fatalf("nonce 0 = %d", status)
	}
	if status, _ := h.post(t, second); status != 202 {
		t.Errorf("nonce 1 com o 0 pendente = %d; esperado 202", status)
	}

	skipped, _ := faucetBody(t, 10, 5)
	if status, body := h.post(t, skipped); status != 409 || errorCode(body) != "INVALID_NONCE" {
		t.Errorf("nonce pulado = %d %v", status, body)
	}
	tooMuch, _ := faucetBody(t, state.FaucetBalance+1, 2)
	if status, body := h.post(t, tooMuch); status != 422 || errorCode(body) != "INSUFFICIENT_FUNDS" {
		t.Errorf("saldo insuficiente = %d %v", status, body)
	}
}

func TestGastoDuploFalhaNoBlocoEApareceComoFailed(t *testing.T) {
	h := newHarness(t)
	first, firstHash := faucetBody(t, 600_000, 0)
	second, secondHash := faucetBody(t, 600_000, 1)
	h.post(t, first)
	h.post(t, second)

	produce(t, h.chain)

	if _, tx := h.get(t, "/tx/"+firstHash); tx["status"] != "confirmed" {
		t.Errorf("primeira = %v", tx)
	}
	if _, tx := h.get(t, "/tx/"+secondHash); tx["status"] != "failed" || tx["failureCode"] != "INSUFFICIENT_FUNDS" || tx["height"] != nil {
		t.Errorf("segunda = %v", tx)
	}
	_, history := h.get(t, "/accounts/"+bob+"/txs")
	if items, _ := history["items"].([]any); len(items) != 1 {
		t.Errorf("histórico = %v; só a confirmada aparece", history)
	}
}

func TestHistoricoNaoCortaBlocoAoMeio(t *testing.T) {
	h := newHarness(t)
	block := func(nonces ...uint64) {
		for _, nonce := range nonces {
			body, _ := faucetBody(t, 1, nonce)
			if status, _ := h.post(t, body); status != 202 {
				t.Fatalf("nonce %d = %d", nonce, status)
			}
		}
		produce(t, h.chain)
	}
	block(0)
	block(1, 2, 3)
	block(4)

	_, first := h.get(t, "/accounts/"+bob+"/txs?limit=2")
	items, _ := first["items"].([]any)
	if len(items) != 4 || first["nextBefore"] != 2.0 {
		t.Fatalf("primeira página = %d itens, nextBefore %v; esperado 4 (o bloco 2 inteiro) e 2", len(items), first["nextBefore"])
	}
	newest, _ := items[0].(map[string]any)
	if newest["height"] != 3.0 || newest["from"] != state.FaucetAddress() || newest["timestamp"] == nil {
		t.Errorf("item mais novo = %v", newest)
	}

	_, last := h.get(t, "/accounts/"+bob+"/txs?limit=2&before=2")
	items, _ = last["items"].([]any)
	if len(items) != 1 || last["nextBefore"] != nil {
		t.Errorf("última página = %v", last)
	}
}

func TestBlocos(t *testing.T) {
	h := newHarness(t)
	body, hash := faucetBody(t, 5, 0)
	h.post(t, body)
	produce(t, h.chain)

	_, latest := h.get(t, "/blocks/latest")
	_, first := h.get(t, "/blocks/1")
	if latest["height"] != 1.0 || latest["hash"] != first["hash"] || latest["producer"] != "n1" {
		t.Errorf("latest = %v", latest)
	}
	if txs, _ := first["txs"].([]any); len(txs) != 1 || txs[0] != hash {
		t.Errorf("transações do bloco = %v", first["txs"])
	}
	if _, genesis := h.get(t, "/blocks/0"); genesis["hash"] != first["previous"] {
		t.Error("o bloco 1 não aponta para o gênese")
	}
	if status, missing := h.get(t, "/blocks/99"); status != 404 || errorCode(missing) != "BLOCK_NOT_FOUND" {
		t.Errorf("/blocks/99 = %d %v", status, missing)
	}
}

func TestEntradasInvalidas(t *testing.T) {
	h := newHarness(t)
	cases := map[string]struct {
		path   string
		status int
		code   string
	}{
		"hash curto":            {"/tx/abc", 400, "MALFORMED"},
		"hash maiúsculo":        {"/tx/" + strings.Repeat("A", 64), 400, "MALFORMED"},
		"hash desconhecido":     {"/tx/" + strings.Repeat("a", 64), 404, "TX_NOT_FOUND"},
		"endereço inválido":     {"/accounts/xyz", 400, "MALFORMED"},
		"histórico de inválido": {"/accounts/xyz/txs", 400, "MALFORMED"},
		"limit zero":            {"/accounts/" + bob + "/txs?limit=0", 400, "MALFORMED"},
		"limit grande":          {"/accounts/" + bob + "/txs?limit=101", 400, "MALFORMED"},
		"before texto":          {"/accounts/" + bob + "/txs?before=ontem", 400, "MALFORMED"},
		"altura texto":          {"/blocks/topo", 400, "MALFORMED"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			status, body := h.get(t, c.path)
			if status != c.status || errorCode(body) != c.code {
				t.Errorf("%s = %d %v", c.path, status, body)
			}
		})
	}

	status, unknown := h.get(t, "/accounts/"+bob)
	if status != 200 || unknown["balance"] != 0.0 || unknown["nextNonce"] != 0.0 {
		t.Errorf("conta desconhecida = %d %v; deveria ser 200 com zeros", status, unknown)
	}
}

func TestCorpoInvalidoEMalformed(t *testing.T) {
	h := newHarness(t)
	cases := map[string]string{
		"não é JSON":      "isto não é json",
		"base64 inválido": `{"payload":"%%%","signature":"","publicKey":""}`,
		"grande demais":   `{"payload":"` + strings.Repeat("A", maxBodySize) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			status, decoded := h.post(t, body)
			if status != 400 || errorCode(decoded) != "MALFORMED" {
				t.Errorf("status = %d, código = %q", status, errorCode(decoded))
			}
		})
	}
}

func TestHealthIdentificaONoEAAltura(t *testing.T) {
	h := newHarness(t)
	body, _ := faucetBody(t, 1, 0)
	h.post(t, body)
	produce(t, h.chain)

	status, health := h.get(t, "/health")
	if status != 200 || health["nodeId"] != "n1" || health["status"] != "ok" || health["height"] != 1.0 {
		t.Errorf("health = %d %v", status, health)
	}
}

func TestMetodoErradoNaoEAceito(t *testing.T) {
	h := newHarness(t)
	response, err := http.Get(h.server.URL + "/tx")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /tx = %d; esperado 405", response.StatusCode)
	}
}
