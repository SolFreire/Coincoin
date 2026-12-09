package chain

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

const publicKeySize = 91

var (
	ErrMalformed        = errors.New("MALFORMED")
	ErrInvalidSignature = errors.New("INVALID_SIGNATURE")
)

type Envelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
	PublicKey []byte `json:"publicKey"`
}

type Transfer struct {
	Type   string `json:"type"`
	To     string `json:"to"`
	Amount uint64 `json:"amount"`
	Nonce  uint64 `json:"nonce"`
}

type Tx struct {
	Envelope Envelope
	Transfer Transfer
	Hash     string
	From     string
}

func Verify(envelope Envelope) (Tx, error) {
	publicKey, err := parsePublicKey(envelope.PublicKey)
	if err != nil {
		return Tx{}, err
	}

	digest := sha256.Sum256(envelope.Payload)
	if !ecdsa.VerifyASN1(publicKey, digest[:], envelope.Signature) {
		return Tx{}, fmt.Errorf("%w: assinatura não confere", ErrInvalidSignature)
	}

	transfer, err := parseTransfer(envelope.Payload)
	if err != nil {
		return Tx{}, err
	}

	return Tx{
		Envelope: envelope,
		Transfer: transfer,
		Hash:     HashOf(envelope.PublicKey, envelope.Payload),
		From:     AddressOf(envelope.PublicKey),
	}, nil
}

func HashOf(publicKey, payload []byte) string {
	hasher := sha256.New()
	hasher.Write(publicKey)
	hasher.Write(payload)
	digest := hasher.Sum(nil)
	return hex.EncodeToString(digest[:])
}

func AddressOf(publicKeyDER []byte) string {
	digest := sha256.Sum256(publicKeyDER)
	return hex.EncodeToString(digest[:20])
}

func parsePublicKey(der []byte) (*ecdsa.PublicKey, error) {
	if len(der) != publicKeySize {
		return nil, fmt.Errorf("%w: chave pública com %d bytes, esperados %d", ErrMalformed, len(der), publicKeySize)
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("%w: chave pública ilegível", ErrMalformed)
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%w: chave pública não é P-256", ErrMalformed)
	}
	return key, nil
}

func parseTransfer(payload []byte) (Transfer, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	var transfer Transfer
	if err := decoder.Decode(&transfer); err != nil {
		return Transfer{}, fmt.Errorf("%w: payload não é JSON válido", ErrMalformed)
	}
	if decoder.More() {
		return Transfer{}, fmt.Errorf("%w: sobra conteúdo depois do JSON", ErrMalformed)
	}
	if transfer.Type != "transfer" {
		return Transfer{}, fmt.Errorf("%w: tipo %q", ErrMalformed, transfer.Type)
	}
	if !IsAddress(transfer.To) {
		return Transfer{}, fmt.Errorf("%w: destino %q", ErrMalformed, transfer.To)
	}
	if transfer.Amount == 0 {
		return Transfer{}, fmt.Errorf("%w: valor zero", ErrMalformed)
	}
	return transfer, nil
}

func IsAddress(text string) bool {
	if len(text) != 40 {
		return false
	}
	for _, r := range text {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
