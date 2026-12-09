package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

func main() {
	node := flag.String("node", "http://127.0.0.1:8081", "URL da API do nó")
	seed := flag.String("seed", state.FaucetSeed, "semente da chave de TESTE (pública de propósito); padrão: a torneira do gênese")
	to := flag.String("to", "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0", "endereço de destino")
	amount := flag.Uint64("amount", 1, "valor em CC")
	nonce := flag.Uint64("nonce", 0, "nonce a usar; sem a flag, consulta o próximo em GET /accounts")
	flag.Parse()

	var explicit *uint64
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "nonce" {
			explicit = nonce
		}
	})
	if err := run(*node, *seed, *to, *amount, explicit); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(node, seed, to string, amount uint64, explicit *uint64) error {
	key, err := state.KeyFromSeed(seed)
	if err != nil {
		return fmt.Errorf("chave da semente: %w", err)
	}
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return err
	}

	client := http.Client{Timeout: 5 * time.Second}
	from := chain.AddressOf(publicKey)
	nonce, err := chooseNonce(client, node, from, explicit)
	if err != nil {
		return err
	}

	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, to)
	digest := sha256.Sum256(payload)
	signature, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		return err
	}

	body, err := json.Marshal(chain.Envelope{Payload: payload, Signature: signature, PublicKey: publicKey})
	if err != nil {
		return err
	}
	response, err := client.Post(node+"/tx", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("enviar para %s: %w", node, err)
	}
	defer response.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(response.Body, 4096))

	fmt.Printf("de %s\nnonce %d\nhash %s\n%s %s", from, nonce, chain.HashOf(publicKey, payload), response.Status, answer)
	return nil
}

func chooseNonce(client http.Client, node, from string, explicit *uint64) (uint64, error) {
	if explicit != nil {
		return *explicit, nil
	}
	response, err := client.Get(node + "/accounts/" + from)
	if err != nil {
		return 0, fmt.Errorf("consultar o nonce em %s: %w", node, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("consultar o nonce: %s", response.Status)
	}
	var account struct {
		NextNonce uint64 `json:"nextNonce"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&account); err != nil {
		return 0, fmt.Errorf("resposta de /accounts: %w", err)
	}
	return account.NextNonce, nil
}
