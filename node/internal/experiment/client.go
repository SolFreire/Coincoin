// Package experiment gera carga contra a rede, mede a confirmação das
// transações e confere, no fim, os invariantes da cadeia (fase 8).
package experiment

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

type Health struct {
	NodeID string `json:"nodeId"`
	Status string `json:"status"`
	Height uint64 `json:"height"`
}

type Account struct {
	Balance   uint64 `json:"balance"`
	NextNonce uint64 `json:"nextNonce"`
	Height    uint64 `json:"height"`
}

type TxStatus struct {
	Hash        string  `json:"hash"`
	Status      string  `json:"status"`
	Height      *uint64 `json:"height"`
	FailureCode *string `json:"failureCode"`
}

type BlockInfo struct {
	Height   uint64   `json:"height"`
	Hash     string   `json:"hash"`
	Producer string   `json:"producer"`
	Txs      []string `json:"txs"`
}

// RejectedError é uma resposta 4xx/5xx com o código de erro do contrato.
type RejectedError struct {
	HTTP int
	Code string
}

func (e *RejectedError) Error() string { return fmt.Sprintf("%d %s", e.HTTP, e.Code) }

// Definitive diz se a recusa vale em qualquer nó: reenviar não adianta.
func (e *RejectedError) Definitive() bool {
	switch e.Code {
	case "MALFORMED", "INVALID_SIGNATURE", "INSUFFICIENT_FUNDS":
		return true
	}
	return false
}

func isNotFound(err error) bool {
	var rejected *RejectedError
	return errors.As(err, &rejected) && rejected.HTTP == http.StatusNotFound
}

type Client struct {
	http *http.Client
}

func NewClient(timeout time.Duration) *Client {
	return &Client{http: &http.Client{Timeout: timeout}}
}

func (c *Client) Health(ctx context.Context, node string) (Health, error) {
	var health Health
	return health, c.do(ctx, http.MethodGet, node+"/health", nil, &health)
}

func (c *Client) Account(ctx context.Context, node, address string) (Account, error) {
	var account Account
	return account, c.do(ctx, http.MethodGet, node+"/accounts/"+address, nil, &account)
}

func (c *Client) Status(ctx context.Context, node, hash string) (TxStatus, error) {
	var status TxStatus
	return status, c.do(ctx, http.MethodGet, node+"/tx/"+hash, nil, &status)
}

func (c *Client) Block(ctx context.Context, node string, height uint64) (BlockInfo, error) {
	var block BlockInfo
	return block, c.do(ctx, http.MethodGet, fmt.Sprintf("%s/blocks/%d", node, height), nil, &block)
}

func (c *Client) Submit(ctx context.Context, node string, envelope chain.Envelope) (TxStatus, error) {
	body, err := json.Marshal(envelope)
	if err != nil {
		return TxStatus{}, err
	}
	var status TxStatus
	return status, c.do(ctx, http.MethodPost, node+"/tx", body, &status)
}

func (c *Client) do(ctx context.Context, method, url string, body []byte, out any) error {
	request, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode >= 300 {
		var problem struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(data, &problem)
		return &RejectedError{HTTP: response.StatusCode, Code: problem.Code}
	}
	return json.Unmarshal(data, out)
}

// Wallet é uma conta de laboratório derivada de uma semente pública.
type Wallet struct {
	key       *ecdsa.PrivateKey
	publicKey []byte
	Address   string
}

func NewWallet(seed string) (Wallet, error) {
	key, err := state.KeyFromSeed(seed)
	if err != nil {
		return Wallet{}, err
	}
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return Wallet{}, err
	}
	return Wallet{key: key, publicKey: publicKey, Address: chain.AddressOf(publicKey)}, nil
}

func (w Wallet) Transfer(to string, amount, nonce uint64) (chain.Envelope, string, error) {
	payload := fmt.Appendf(nil, `{"amount":%d,"nonce":%d,"to":"%s","type":"transfer"}`, amount, nonce, to)
	digest := sha256.Sum256(payload)
	signature, err := ecdsa.SignASN1(rand.Reader, w.key, digest[:])
	if err != nil {
		return chain.Envelope{}, "", err
	}
	envelope := chain.Envelope{Payload: payload, Signature: signature, PublicKey: w.publicKey}
	return envelope, chain.HashOf(w.publicKey, payload), nil
}
