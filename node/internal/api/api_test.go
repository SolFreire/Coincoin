package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/gossip"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

type fixedHeight uint64

func (h fixedHeight) Height() uint64 { return uint64(h) }

type noPeers struct{}

func (noPeers) Send(string, wire.Message) error { return nil }
func (noPeers) Peers() []p2p.PeerStatus         { return nil }

func newServer() *httptest.Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	txs := gossip.New(noPeers{}, gossip.DefaultOptions(), logger)
	return httptest.NewServer(New("n1", txs, fixedHeight(0), logger).Handler())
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

func post(t *testing.T, server *httptest.Server, body string) (int, map[string]any) {
	t.Helper()
	response, err := http.Post(server.URL+"/tx", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var decoded map[string]any
	json.NewDecoder(response.Body).Decode(&decoded)
	return response.StatusCode, decoded
}

func errorCode(body map[string]any) string {
	inner, _ := body["error"].(map[string]any)
	code, _ := inner["code"].(string)
	return code
}

func TestVetoresPelaAPIRespondemComOContrato(t *testing.T) {
	statusOf := map[string]int{"accepted": 202, "MALFORMED": 400, "INVALID_SIGNATURE": 422}

	for _, c := range vectorCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			server := newServer()
			defer server.Close()
			body, _ := json.Marshal(map[string]string{"payload": c.Payload, "signature": c.Signature, "publicKey": c.PublicKey})

			status, decoded := post(t, server, string(body))

			if status != statusOf[c.Expected] {
				t.Fatalf("status = %d; esperado %d", status, statusOf[c.Expected])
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
	server := newServer()
	defer server.Close()
	valid := vectorCases(t)[0]
	body, _ := json.Marshal(map[string]string{"payload": valid.Payload, "signature": valid.Signature, "publicKey": valid.PublicKey})

	first, _ := post(t, server, string(body))
	second, decoded := post(t, server, string(body))

	if first != 202 || second != 200 {
		t.Errorf("status = %d e %d; esperado 202 e 200", first, second)
	}
	if decoded["hash"] != valid.Hash {
		t.Errorf("hash = %v", decoded["hash"])
	}
}

func TestCorpoInvalidoEMalformed(t *testing.T) {
	server := newServer()
	defer server.Close()

	cases := map[string]string{
		"não é JSON":      "isto não é json",
		"base64 inválido": `{"payload":"%%%","signature":"","publicKey":""}`,
		"grande demais":   `{"payload":"` + strings.Repeat("A", maxBodySize) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			status, decoded := post(t, server, body)
			if status != 400 || errorCode(decoded) != "MALFORMED" {
				t.Errorf("status = %d, código = %q", status, errorCode(decoded))
			}
		})
	}
}

func TestHealthIdentificaONo(t *testing.T) {
	server := newServer()
	defer server.Close()

	response, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body health
	json.NewDecoder(response.Body).Decode(&body)

	if response.StatusCode != 200 || body.NodeID != "n1" || body.Status != "ok" {
		t.Errorf("health = %d %+v", response.StatusCode, body)
	}
}

func TestMetodoErradoNaoEAceito(t *testing.T) {
	server := newServer()
	defer server.Close()

	response, err := http.Get(server.URL + "/tx")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /tx = %d; esperado 405", response.StatusCode)
	}
}

var _ Submitter = (*gossip.Gossip)(nil)
