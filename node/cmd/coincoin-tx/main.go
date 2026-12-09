package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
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
)

func main() {
	node := flag.String("node", "http://127.0.0.1:8081", "URL da API do nó")
	seed := flag.String("seed", "coincoin/testvectors/alice", "semente da chave de TESTE (pública de propósito)")
	to := flag.String("to", "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0", "endereço de destino")
	amount := flag.Uint64("amount", 1, "valor em CC")
	nonce := flag.Uint64("nonce", uint64(time.Now().UnixNano()), "nonce (por padrão, um número novo a cada execução)")
	flag.Parse()

	if err := run(*node, *seed, *to, *amount, *nonce); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(node, seed, to string, amount, nonce uint64) error {
	digestOfSeed := sha256.Sum256([]byte(seed))
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), digestOfSeed[:])
	if err != nil {
		return fmt.Errorf("chave da semente: %w", err)
	}
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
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
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Post(node+"/tx", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("enviar para %s: %w", node, err)
	}
	defer response.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(response.Body, 4096))

	fmt.Printf("de %s\nhash %s\n%s %s", chain.AddressOf(publicKey), chain.HashOf(payload), response.Status, answer)
	return nil
}
