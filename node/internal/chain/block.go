package chain

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	MaxBlockTxs     = 1000
	MaxProducerSize = 64
)

var ErrInvalidBlock = errors.New("bloco inválido")

type Block struct {
	Height    uint64     `json:"height"`
	Previous  string     `json:"previous"`
	Timestamp int64      `json:"timestamp"`
	Producer  string     `json:"producer"`
	TxRoot    string     `json:"txRoot"`
	Txs       []Envelope `json:"txs"`
	// Commit é o certificado de que o bloco foi decidido: os precommits de um
	// quórum de validadores. Fica fora do hash, como as assinaturas das
	// transações: o hash identifica o conteúdo, o certificado prova a decisão.
	// O gênese não tem; um bloco proposto e ainda não decidido também não.
	Commit *Commit `json:"commit,omitempty"`
}

// Commit reúne os precommits que decidiram um bloco numa rodada.
type Commit struct {
	Round      int64       `json:"round"`
	Signatures []CommitSig `json:"signatures"`
}

// CommitSig é o precommit de um validador: a assinatura sobre (altura,
// rodada, hash do bloco), no formato do pacote consensus.
type CommitSig struct {
	Validator string `json:"validator"`
	Signature []byte `json:"signature"`
}

func GenesisBlock(initialState string) Block {
	return Block{Previous: initialState, TxRoot: MerkleRoot(nil)}
}

func NewBlock(previous Block, producer string, timestamp int64, txs []Envelope) Block {
	hashes := make([]string, len(txs))
	for i, tx := range txs {
		hashes[i] = HashOf(tx.PublicKey, tx.Payload)
	}
	return Block{
		Height:    previous.Height + 1,
		Previous:  previous.Hash(),
		Timestamp: timestamp,
		Producer:  producer,
		TxRoot:    MerkleRoot(hashes),
		Txs:       txs,
	}
}

func (b Block) Hash() string {
	header := make([]byte, 0, 8+32+8+1+len(b.Producer)+32)
	header = binary.BigEndian.AppendUint64(header, b.Height)
	header = append(header, mustDecode(b.Previous)...)
	header = binary.BigEndian.AppendUint64(header, uint64(b.Timestamp))
	header = append(header, byte(len(b.Producer)))
	header = append(header, b.Producer...)
	header = append(header, mustDecode(b.TxRoot)...)
	digest := sha256.Sum256(header)
	return hex.EncodeToString(digest[:])
}

func (b Block) TxHashes() []string {
	hashes := make([]string, len(b.Txs))
	for i, tx := range b.Txs {
		hashes[i] = HashOf(tx.PublicKey, tx.Payload)
	}
	return hashes
}

func (b Block) CheckShape() error {
	switch {
	case !isHash(b.Previous):
		return fmt.Errorf("%w: hash anterior malformado", ErrInvalidBlock)
	case !isHash(b.TxRoot):
		return fmt.Errorf("%w: txRoot malformada", ErrInvalidBlock)
	case b.Producer == "" || len(b.Producer) > MaxProducerSize:
		return fmt.Errorf("%w: produtor vazio ou longo demais", ErrInvalidBlock)
	case len(b.Txs) > MaxBlockTxs:
		return fmt.Errorf("%w: %d transações, máximo %d", ErrInvalidBlock, len(b.Txs), MaxBlockTxs)
	case MerkleRoot(b.TxHashes()) != b.TxRoot:
		return fmt.Errorf("%w: txRoot não confere com as transações", ErrInvalidBlock)
	}
	return nil
}

func MerkleRoot(txHashes []string) string {
	if len(txHashes) == 0 {
		empty := sha256.Sum256(nil)
		return hex.EncodeToString(empty[:])
	}
	level := make([][32]byte, len(txHashes))
	for i, hash := range txHashes {
		level[i] = sha256.Sum256(append([]byte{0x00}, mustDecode(hash)...))
	}
	for len(level) > 1 {
		next := make([][32]byte, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			if i+1 == len(level) {
				next = append(next, level[i])
				continue
			}
			node := make([]byte, 0, 65)
			node = append(node, 0x01)
			node = append(node, level[i][:]...)
			node = append(node, level[i+1][:]...)
			next = append(next, sha256.Sum256(node))
		}
		level = next
	}
	return hex.EncodeToString(level[0][:])
}

func isHash(text string) bool {
	if len(text) != 64 {
		return false
	}
	_, err := hex.DecodeString(text)
	return err == nil && strings.ToLower(text) == text
}

func mustDecode(hash string) []byte {
	decoded, err := hex.DecodeString(hash)
	if err != nil || len(decoded) != 32 {
		return make([]byte, 32)
	}
	return decoded
}
