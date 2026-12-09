package chain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

var zeroHash = strings.Repeat("0", 64)

func hashOf(text string) string {
	digest := sha256.Sum256([]byte(text))
	return hex.EncodeToString(digest[:])
}

func leaf(hash string) [32]byte {
	raw, _ := hex.DecodeString(hash)
	return sha256.Sum256(append([]byte{0x00}, raw...))
}

func node(left, right [32]byte) [32]byte {
	return sha256.Sum256(append(append([]byte{0x01}, left[:]...), right[:]...))
}

func TestRaizMerkleSegueOContrato(t *testing.T) {
	a, b, c := hashOf("a"), hashOf("b"), hashOf("c")
	empty := sha256.Sum256(nil)
	ab := node(leaf(a), leaf(b))
	abc := node(ab, leaf(c))

	cases := map[string]struct {
		hashes []string
		want   [32]byte
	}{
		"vazia":                   {nil, empty},
		"uma folha":               {[]string{a}, leaf(a)},
		"duas folhas":             {[]string{a, b}, ab},
		"três, sobe sem duplicar": {[]string{a, b, c}, abc},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := MerkleRoot(c.hashes); got != hex.EncodeToString(c.want[:]) {
				t.Errorf("raiz = %s", got)
			}
		})
	}
}

func TestRaizMudaComQualquerAlteracao(t *testing.T) {
	a, b, c := hashOf("a"), hashOf("b"), hashOf("c")
	original := MerkleRoot([]string{a, b, c})

	variants := map[string][]string{
		"ordem trocada":         {b, a, c},
		"transação a menos":     {a, b},
		"transação a mais":      {a, b, c, hashOf("d")},
		"última duplicada":      {a, b, c, c},
		"transação substituída": {a, b, hashOf("x")},
	}
	for name, hashes := range variants {
		if MerkleRoot(hashes) == original {
			t.Errorf("%s: a raiz não mudou", name)
		}
	}
}

func TestHashDoBlocoCobreTodoOCabecalho(t *testing.T) {
	block := NewBlock(GenesisBlock(zeroHash), "n1", 1_800_000_000, nil)
	original := block.Hash()

	changes := map[string]func(*Block){
		"altura":   func(b *Block) { b.Height++ },
		"anterior": func(b *Block) { b.Previous = hashOf("outro") },
		"horário":  func(b *Block) { b.Timestamp++ },
		"produtor": func(b *Block) { b.Producer = "n2" },
		"raiz":     func(b *Block) { b.TxRoot = hashOf("outra") },
	}
	for name, change := range changes {
		changed := block
		change(&changed)
		if changed.Hash() == original {
			t.Errorf("mudar %s não mudou o hash", name)
		}
	}
	if block.Hash() != original {
		t.Error("o hash não é determinístico")
	}
}

func TestFormaDoBlocoEConferida(t *testing.T) {
	valid := NewBlock(GenesisBlock(zeroHash), "n1", 1, nil)
	if err := valid.CheckShape(); err != nil {
		t.Fatalf("bloco válido recusado: %v", err)
	}

	cases := map[string]func(*Block){
		"raiz que não confere": func(b *Block) { b.TxRoot = hashOf("x") },
		"anterior malformado":  func(b *Block) { b.Previous = "abc" },
		"raiz maiúscula":       func(b *Block) { b.TxRoot = "E3B0C44298FC1C149AFBF4C8996FB92427AE41E4649B934CA495991B7852B855" },
		"sem produtor":         func(b *Block) { b.Producer = "" },
		"transações demais":    func(b *Block) { b.Txs = make([]Envelope, MaxBlockTxs+1) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			changed := valid
			change(&changed)
			if err := changed.CheckShape(); !errors.Is(err, ErrInvalidBlock) {
				t.Errorf("erro = %v; esperado bloco inválido", err)
			}
		})
	}
}
