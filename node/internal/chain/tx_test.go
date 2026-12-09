package chain

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type signatureVectors struct {
	Keys   map[string]string `json:"keys"`
	Sender struct {
		PublicKey []byte `json:"publicKey"`
		Address   string `json:"address"`
	} `json:"sender"`
	Cases []struct {
		Name      string `json:"name"`
		Payload   []byte `json:"payload"`
		Signature []byte `json:"signature"`
		PublicKey []byte `json:"publicKey"`
		Expected  string `json:"expected"`
		Hash      string `json:"hash"`
	} `json:"cases"`
}

func loadVectors(t *testing.T) signatureVectors {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testvectors", "assinatura.json"))
	if err != nil {
		t.Fatalf("ler os vetores: %v", err)
	}
	var vectors signatureVectors
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatalf("decodificar os vetores: %v", err)
	}
	return vectors
}

func TestVetoresDeAssinatura(t *testing.T) {
	vectors := loadVectors(t)
	if len(vectors.Cases) == 0 {
		t.Fatal("nenhum caso nos vetores")
	}
	expected := map[string]error{
		"MALFORMED":         ErrMalformed,
		"INVALID_SIGNATURE": ErrInvalidSignature,
	}

	for _, c := range vectors.Cases {
		t.Run(c.Name, func(t *testing.T) {
			tx, err := Verify(Envelope{Payload: c.Payload, Signature: c.Signature, PublicKey: c.PublicKey})

			if c.Expected == "accepted" {
				if err != nil {
					t.Fatalf("esperava aceitar, veio %v", err)
				}
				if tx.Hash != c.Hash {
					t.Errorf("hash = %s; esperado %s", tx.Hash, c.Hash)
				}
				if tx.From != AddressOf(c.PublicKey) {
					t.Errorf("remetente = %s; esperado o dono da chave %s", tx.From, AddressOf(c.PublicKey))
				}
				return
			}

			want, known := expected[c.Expected]
			if !known {
				t.Fatalf("código %q desconhecido pelo teste", c.Expected)
			}
			if !errors.Is(err, want) {
				t.Errorf("erro = %v; esperado %s", err, c.Expected)
			}
		})
	}
}

func TestMesmoPayloadDeContasDiferentesTemHashesDiferentes(t *testing.T) {
	alice, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	mallory, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	aliceDER, _ := x509.MarshalPKIXPublicKey(&alice.PublicKey)
	malloryDER, _ := x509.MarshalPKIXPublicKey(&mallory.PublicKey)
	payload := []byte(`{"amount":10,"nonce":0,"to":"b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0","type":"transfer"}`)

	if HashOf(aliceDER, payload) == HashOf(malloryDER, payload) {
		t.Error("duas contas com o mesmo payload têm o mesmo hash")
	}
	if HashOf(aliceDER, payload) != HashOf(aliceDER, payload) {
		t.Error("o hash não é determinístico")
	}
}

func TestChaveDaSementeChegaAoMesmoEndereco(t *testing.T) {
	vectors := loadVectors(t)
	seed := sha256.Sum256([]byte(vectors.Keys["aliceSeed"]))

	privateKey, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), seed[:])
	if err != nil {
		t.Fatalf("chave da semente: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}

	if string(der) != string(vectors.Sender.PublicKey) {
		t.Error("a chave pública derivada em Go difere da do app")
	}
	if AddressOf(der) != vectors.Sender.Address {
		t.Errorf("endereço = %s; esperado %s", AddressOf(der), vectors.Sender.Address)
	}
}

func TestAssinaturaFeitaEmGoTambemConfere(t *testing.T) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	payload := []byte(`{"amount":5,"nonce":0,"to":"b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0","type":"transfer"}`)
	digest := sha256.Sum256(payload)
	signature, err := ecdsa.SignASN1(rand.Reader, privateKey, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	tx, err := Verify(Envelope{Payload: payload, Signature: signature, PublicKey: der})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if tx.Transfer.Amount != 5 || tx.Transfer.To != "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0" {
		t.Errorf("transferência = %+v", tx.Transfer)
	}
}

func TestPayloadAssinadoMasInvalidoEMalformed(t *testing.T) {
	privateKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	sign := func(payload string) Envelope {
		digest := sha256.Sum256([]byte(payload))
		signature, _ := ecdsa.SignASN1(rand.Reader, privateKey, digest[:])
		return Envelope{Payload: []byte(payload), Signature: signature, PublicKey: der}
	}
	to := "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"

	cases := map[string]string{
		"tipo errado":          `{"type":"mint","to":"` + to + `","amount":5,"nonce":0}`,
		"destino maiúsculo":    `{"type":"transfer","to":"B0B0B0B0B0B0B0B0B0B0B0B0B0B0B0B0B0B0B0B0","amount":5,"nonce":0}`,
		"destino curto":        `{"type":"transfer","to":"b0b0","amount":5,"nonce":0}`,
		"valor zero":           `{"type":"transfer","to":"` + to + `","amount":0,"nonce":0}`,
		"valor ausente":        `{"type":"transfer","to":"` + to + `","nonce":0}`,
		"valor negativo":       `{"type":"transfer","to":"` + to + `","amount":-5,"nonce":0}`,
		"valor fracionado":     `{"type":"transfer","to":"` + to + `","amount":1.5,"nonce":0}`,
		"valor estoura uint64": `{"type":"transfer","to":"` + to + `","amount":18446744073709551616,"nonce":0}`,
		"valor como texto":     `{"type":"transfer","to":"` + to + `","amount":"5","nonce":0}`,
		"dois objetos":         `{"type":"transfer","to":"` + to + `","amount":5,"nonce":0}{}`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Verify(sign(payload)); !errors.Is(err, ErrMalformed) {
				t.Errorf("erro = %v; esperado MALFORMED", err)
			}
		})
	}
}

func FuzzVerify(f *testing.F) {
	f.Add([]byte(`{"type":"transfer"}`), []byte{0x30, 0x00}, make([]byte, publicKeySize))
	f.Fuzz(func(t *testing.T, payload, signature, publicKey []byte) {
		tx, err := Verify(Envelope{Payload: payload, Signature: signature, PublicKey: publicKey})
		if err == nil && tx.Hash == "" {
			t.Fatal("transação aceita sem hash")
		}
		if err != nil && !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("erro fora do contrato: %v", err)
		}
	})
}
