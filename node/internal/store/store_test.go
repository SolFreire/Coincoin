package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/chain"
)

var testGenesis = strings.Repeat("e", 64)

func blocks(n int) []chain.Block {
	previous := chain.GenesisBlock(testGenesis)
	var out []chain.Block
	for i := range n {
		block := chain.NewBlock(previous, "n1", int64(100+i), nil)
		out = append(out, block)
		previous = block
	}
	return out
}

func write(t *testing.T, dir string, list []chain.Block) {
	t.Helper()
	s, _, err := Open(dir, testGenesis)
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range list {
		if err := s.Append(block); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
}

func reopen(t *testing.T, dir string) (Contents, error) {
	t.Helper()
	s, contents, err := Open(dir, testGenesis)
	if err == nil {
		s.Close()
	}
	return contents, err
}

func TestBlocosVoltamDepoisDeReabrir(t *testing.T) {
	dir := t.TempDir()
	want := blocks(3)
	write(t, dir, want)

	contents, err := reopen(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(contents.Blocks) != 3 || contents.Discarded != 0 {
		t.Fatalf("lidos %d blocos, %d bytes descartados", len(contents.Blocks), contents.Discarded)
	}
	for i := range want {
		if contents.Blocks[i].Hash() != want[i].Hash() {
			t.Errorf("bloco %d mudou ao ir e voltar do disco", i+1)
		}
	}
}

func TestDiretorioNovoComecaVazio(t *testing.T) {
	contents, err := reopen(t, filepath.Join(t.TempDir(), "n1"))
	if err != nil || len(contents.Blocks) != 0 {
		t.Fatalf("contents = %+v, err = %v", contents, err)
	}
}

func TestEscritaRasgadaNoFimEDescartada(t *testing.T) {
	cases := map[string]func(line []byte) []byte{
		"sem quebra de linha": func(line []byte) []byte { return line[:len(line)/2] },
		"CRC não confere":     func(line []byte) []byte { return append([]byte("00000000"), line[8:]...) },
	}
	for name, tear := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, blocks(2))
			path := filepath.Join(dir, FileName)
			before, _ := os.ReadFile(path)
			line, _ := encode(blocks(3)[2])
			os.WriteFile(path, append(before, tear(line)...), 0o600)

			contents, err := reopen(t, dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(contents.Blocks) != 2 || contents.Discarded == 0 {
				t.Errorf("lidos %d blocos, %d bytes descartados", len(contents.Blocks), contents.Discarded)
			}
			if after, _ := os.ReadFile(path); !bytes.Equal(after, before) {
				t.Error("o arquivo não voltou ao último registro bom")
			}
		})
	}
}

func TestDepoisDaRecuperacaoAEscritaContinua(t *testing.T) {
	dir := t.TempDir()
	all := blocks(3)
	write(t, dir, all[:2])
	path := filepath.Join(dir, FileName)
	file, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	file.WriteString("pela met")
	file.Close()

	write(t, dir, all[2:])

	contents, err := reopen(t, dir)
	if err != nil || len(contents.Blocks) != 3 || contents.Discarded != 0 {
		t.Fatalf("contents = %d blocos, %d descartados, err = %v", len(contents.Blocks), contents.Discarded, err)
	}
}

func TestCorrupcaoNoMeioImpedeAbrir(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, blocks(3))
	path := filepath.Join(dir, FileName)
	data, _ := os.ReadFile(path)
	index := bytes.Index(data, []byte(`"producer":"n1"`))
	data[index+12] = 'X'
	os.WriteFile(path, data, 0o600)

	if _, err := reopen(t, dir); !errors.Is(err, ErrCorrupt) {
		t.Errorf("erro = %v; esperado ErrCorrupt", err)
	}
}

func TestDadosDeOutroGeneseImpedemAbrir(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, blocks(1))

	if _, _, err := Open(dir, "outro-genese"); !errors.Is(err, ErrGenesis) {
		t.Errorf("erro = %v; esperado ErrGenesis", err)
	}
}

func TestSegundoProcessoNaoAbreAMesmaPasta(t *testing.T) {
	dir := t.TempDir()
	first, _, err := Open(dir, testGenesis)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := Open(dir, testGenesis); !errors.Is(err, ErrLocked) {
		t.Errorf("erro = %v; esperado ErrLocked", err)
	}
	first.Close()
	if _, err := reopen(t, dir); err != nil {
		t.Errorf("depois de fechar, não abriu: %v", err)
	}
}
