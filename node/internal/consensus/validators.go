// Package consensus decide, altura a altura, qual bloco entra na cadeia, por
// votação entre validadores que podem ser bizantinos (ADR 0020).
//
// O protocolo segue o Tendermint (Buchman, Kwon e Milosevic, 2018): em cada
// rodada, um proponente propõe um bloco; os validadores votam duas vezes
// (prevote e precommit); um bloco com 2f+1 precommits está decidido.
package consensus

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"slices"

	"github.com/SolFreire/Coincoin/node/internal/state"
)

// ValidatorSeedPrefix gera as chaves de laboratório: a chave de "n1" vem da
// semente "coincoin/validador/n1". É pública de propósito, como a da torneira:
// numa rede real cada validador gera a própria chave e publica só a pública.
const ValidatorSeedPrefix = "coincoin/validador/"

// ValidatorSet é o conjunto fixo de quem vota, com as chaves públicas.
type ValidatorSet struct {
	ids  []string
	keys map[string]*ecdsa.PublicKey
}

// NewValidatorSet monta o conjunto a partir das chaves públicas de cada id.
func NewValidatorSet(keys map[string]*ecdsa.PublicKey) (*ValidatorSet, error) {
	if len(keys) == 0 {
		return nil, errors.New("consenso: conjunto de validadores vazio")
	}
	ids := make([]string, 0, len(keys))
	for id, key := range keys {
		if id == "" || key == nil {
			return nil, errors.New("consenso: validador sem id ou sem chave")
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return &ValidatorSet{ids: ids, keys: keys}, nil
}

// LabValidatorSet monta o conjunto com as chaves de laboratório dos ids dados.
func LabValidatorSet(ids []string) (*ValidatorSet, error) {
	keys := make(map[string]*ecdsa.PublicKey, len(ids))
	for _, id := range ids {
		key, err := LabKey(id)
		if err != nil {
			return nil, err
		}
		keys[id] = &key.PublicKey
	}
	return NewValidatorSet(keys)
}

// LabKey devolve a chave privada de laboratório de um validador.
func LabKey(id string) (*ecdsa.PrivateKey, error) {
	key, err := state.KeyFromSeed(ValidatorSeedPrefix + id)
	if err != nil {
		return nil, fmt.Errorf("consenso: chave de %q: %w", id, err)
	}
	return key, nil
}

// IDs devolve os validadores em ordem.
func (v *ValidatorSet) IDs() []string { return slices.Clone(v.ids) }

// Size é n, o número de validadores.
func (v *ValidatorSet) Size() int { return len(v.ids) }

// Has diz se id é um validador.
func (v *ValidatorSet) Has(id string) bool { _, ok := v.keys[id]; return ok }

// MaxFaulty é f, o maior número de bizantinos tolerado: n ≥ 3f + 1.
func (v *ValidatorSet) MaxFaulty() int { return (len(v.ids) - 1) / 3 }

// Quorum é n − f, o maior quórum que os honestos alcançam sozinhos (os f
// bizantinos podem ficar calados). Dois quóruns quaisquer se cruzam em
// 2(n−f) − n = n − 2f ≥ f + 1 validadores, e pelo menos um deles é honesto:
// é isso que impede duas decisões diferentes. Com n = 3f + 1, n − f = 2f + 1.
func (v *ValidatorSet) Quorum() int { return len(v.ids) - v.MaxFaulty() }

// Proposer é quem propõe na altura e rodada dadas. Todos calculam igual, sem
// trocar mensagem; a rodada entra na conta para trocar de proponente quando o
// atual falha.
func (v *ValidatorSet) Proposer(height uint64, round int64) string {
	n := uint64(len(v.ids))
	return v.ids[(height+uint64(round))%n]
}

func (v *ValidatorSet) key(id string) (*ecdsa.PublicKey, bool) {
	key, ok := v.keys[id]
	return key, ok
}
