package consensus

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/SolFreire/Coincoin/node/internal/chain"
)

// Tipos de mensagem entre nós.
const (
	TypeProposal  = "proposal"
	TypePrevote   = "prevote"
	TypePrecommit = "precommit"
)

var (
	ErrBadSignature = errors.New("assinatura de consenso inválida")
	ErrNotValidator = errors.New("não é validador")
	ErrBadMessage   = errors.New("mensagem de consenso malformada")
	ErrNoQuorum     = errors.New("certificado sem quórum")
)

// Vote é um prevote ou precommit. BlockHash vazio é o voto "nil": "não vi um
// bloco válido a tempo nesta rodada".
type Vote struct {
	Type      string `json:"type"`
	Height    uint64 `json:"height"`
	Round     int64  `json:"round"`
	BlockHash string `json:"blockHash"`
	Validator string `json:"validator"`
	Signature []byte `json:"signature"`
}

// Proposal é o bloco que o proponente da rodada sugere. ValidRound diz em que
// rodada anterior esse mesmo bloco já teve 2f+1 prevotes (-1 se nenhuma): é o
// que permite a um validador travado em outro bloco destravar com segurança.
type Proposal struct {
	Height     uint64      `json:"height"`
	Round      int64       `json:"round"`
	ValidRound int64       `json:"validRound"`
	Block      chain.Block `json:"block"`
	Validator  string      `json:"validator"`
	Signature  []byte      `json:"signature"`
}

// voteBytes são os bytes assinados de um voto. O prefixo separa os tipos: um
// prevote assinado nunca pode ser apresentado como precommit.
func voteBytes(kind string, height uint64, round int64, blockHash string) []byte {
	out := make([]byte, 0, 64+len(kind))
	out = append(out, "coincoin/v1/"+kind...)
	out = append(out, 0)
	out = binary.BigEndian.AppendUint64(out, height)
	out = binary.BigEndian.AppendUint64(out, uint64(round))
	if blockHash == "" {
		return append(out, 0)
	}
	raw, _ := hex.DecodeString(blockHash)
	out = append(out, 1)
	return append(out, raw...)
}

func proposalBytes(height uint64, round, validRound int64, blockHash string) []byte {
	out := voteBytes(TypeProposal, height, round, blockHash)
	return binary.BigEndian.AppendUint64(out, uint64(validRound))
}

func sign(key *ecdsa.PrivateKey, message []byte) ([]byte, error) {
	digest := sha256.Sum256(message)
	return ecdsa.SignASN1(rand.Reader, key, digest[:])
}

func verify(key *ecdsa.PublicKey, message, signature []byte) bool {
	digest := sha256.Sum256(message)
	return ecdsa.VerifyASN1(key, digest[:], signature)
}

// NewVote cria e assina um voto.
func NewVote(key *ecdsa.PrivateKey, validator, kind string, height uint64, round int64, blockHash string) (Vote, error) {
	signature, err := sign(key, voteBytes(kind, height, round, blockHash))
	if err != nil {
		return Vote{}, err
	}
	return Vote{Type: kind, Height: height, Round: round, BlockHash: blockHash, Validator: validator, Signature: signature}, nil
}

// NewProposal cria e assina uma proposta.
func NewProposal(key *ecdsa.PrivateKey, validator string, round, validRound int64, block chain.Block) (Proposal, error) {
	block.Commit = nil
	signature, err := sign(key, proposalBytes(block.Height, round, validRound, block.Hash()))
	if err != nil {
		return Proposal{}, err
	}
	return Proposal{Height: block.Height, Round: round, ValidRound: validRound, Block: block,
		Validator: validator, Signature: signature}, nil
}

// VerifyVote confere forma, validador e assinatura. Não diz nada sobre o bloco.
func (v *ValidatorSet) VerifyVote(vote Vote) error {
	switch {
	case vote.Type != TypePrevote && vote.Type != TypePrecommit:
		return fmt.Errorf("%w: tipo %q", ErrBadMessage, vote.Type)
	case vote.Round < 0:
		return fmt.Errorf("%w: rodada negativa", ErrBadMessage)
	case vote.BlockHash != "" && !isHash(vote.BlockHash):
		return fmt.Errorf("%w: hash do bloco", ErrBadMessage)
	}
	key, ok := v.key(vote.Validator)
	if !ok {
		return fmt.Errorf("%w: %q", ErrNotValidator, vote.Validator)
	}
	if !verify(key, voteBytes(vote.Type, vote.Height, vote.Round, vote.BlockHash), vote.Signature) {
		return fmt.Errorf("%w: %s de %q", ErrBadSignature, vote.Type, vote.Validator)
	}
	return nil
}

// VerifyProposal confere que a proposta veio do proponente certo da rodada e
// que a assinatura cobre exatamente esse bloco. A validade do bloco em si
// (transações, encadeamento) é conferida por quem vota.
func (v *ValidatorSet) VerifyProposal(p Proposal) error {
	switch {
	case p.Round < 0 || p.ValidRound < -1 || p.ValidRound >= p.Round:
		return fmt.Errorf("%w: rodada %d, rodada válida %d", ErrBadMessage, p.Round, p.ValidRound)
	case p.Block.Height != p.Height:
		return fmt.Errorf("%w: altura da proposta e do bloco diferem", ErrBadMessage)
	case p.Block.Commit != nil:
		return fmt.Errorf("%w: proposta com certificado", ErrBadMessage)
	case p.Validator != v.Proposer(p.Height, p.Round):
		return fmt.Errorf("%w: %q não é o proponente da altura %d, rodada %d", ErrNotValidator, p.Validator, p.Height, p.Round)
	}
	key, _ := v.key(p.Validator)
	if !verify(key, proposalBytes(p.Height, p.Round, p.ValidRound, p.Block.Hash()), p.Signature) {
		return fmt.Errorf("%w: proposta de %q", ErrBadSignature, p.Validator)
	}
	return nil
}

// VerifyCommit confere o certificado de um bloco decidido: precommits de
// validadores distintos, todos para (altura, rodada, hash deste bloco), em
// número de um quórum. É o que permite aceitar um bloco de qualquer par, sem
// confiar em quem o entregou.
func (v *ValidatorSet) VerifyCommit(block chain.Block) error {
	commit := block.Commit
	if commit == nil {
		return fmt.Errorf("%w: bloco %d sem certificado", ErrNoQuorum, block.Height)
	}
	if commit.Round < 0 || len(commit.Signatures) > v.Size() {
		return fmt.Errorf("%w: certificado malformado", ErrBadMessage)
	}
	hash := block.Hash()
	signed := map[string]bool{}
	for _, s := range commit.Signatures {
		key, ok := v.key(s.Validator)
		if !ok || signed[s.Validator] {
			return fmt.Errorf("%w: assinante %q repetido ou desconhecido", ErrBadMessage, s.Validator)
		}
		if !verify(key, voteBytes(TypePrecommit, block.Height, commit.Round, hash), s.Signature) {
			return fmt.Errorf("%w: precommit de %q no certificado", ErrBadSignature, s.Validator)
		}
		signed[s.Validator] = true
	}
	if len(signed) < v.Quorum() {
		return fmt.Errorf("%w: %d de %d precommits", ErrNoQuorum, len(signed), v.Quorum())
	}
	return nil
}

func isHash(text string) bool {
	if len(text) != 64 {
		return false
	}
	raw, err := hex.DecodeString(text)
	return err == nil && len(raw) == 32 && hex.EncodeToString(raw) == text
}
