package state

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"

	"github.com/SolFreire/Coincoin/node/internal/chain"
)

const (
	FaucetSeed    = "coincoin/genesis/torneira"
	FaucetBalance = 1_000_000
)

type Genesis struct {
	Allocations map[string]uint64
}

func DefaultGenesis() Genesis {
	return Genesis{Allocations: map[string]uint64{FaucetAddress(): FaucetBalance}}
}

func (g Genesis) Fingerprint() string {
	digest := sha256.New()
	for _, address := range slices.Sorted(maps.Keys(g.Allocations)) {
		fmt.Fprintf(digest, "%s %d\n", address, g.Allocations[address])
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func FaucetAddress() string {
	key, err := KeyFromSeed(FaucetSeed)
	if err != nil {
		panic(fmt.Sprintf("chave da torneira: %v", err))
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		panic(fmt.Sprintf("chave da torneira: %v", err))
	}
	return chain.AddressOf(der)
}

func KeyFromSeed(seed string) (*ecdsa.PrivateKey, error) {
	digest := sha256.Sum256([]byte(seed))
	return ecdsa.ParseRawPrivateKey(elliptic.P256(), digest[:])
}
