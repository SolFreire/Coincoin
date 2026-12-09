package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"

	"github.com/SolFreire/Coincoin/node/internal/chain"
)

const (
	FileName    = "blocks.log"
	GenesisFile = "genesis"
)

var (
	ErrCorrupt = errors.New("registro corrompido no meio do log")
	ErrBroken  = errors.New("log inutilizável depois de uma falha de escrita")
	ErrGenesis = errors.New("os dados em disco são de outro gênese")
	ErrLocked  = errors.New("a pasta de dados já está em uso por outro processo")
)

var table = crc32.MakeTable(crc32.Castagnoli)

type Store struct {
	mu     sync.Mutex
	file   *os.File
	size   int64
	broken bool
}

type Contents struct {
	Blocks    []chain.Block
	Discarded int64
}

func Open(dir, genesis string) (*Store, Contents, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, Contents{}, err
	}
	path := filepath.Join(dir, FileName)
	_, statErr := os.Stat(path)
	created := errors.Is(statErr, os.ErrNotExist)

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, Contents{}, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, Contents{}, fmt.Errorf("%w: %s", ErrLocked, dir)
	}
	if err := checkGenesis(dir, genesis); err != nil {
		file.Close()
		return nil, Contents{}, err
	}
	if created {
		if err := syncDir(dir); err != nil {
			file.Close()
			return nil, Contents{}, err
		}
	}

	contents, good, err := read(file)
	if err != nil {
		file.Close()
		return nil, Contents{}, fmt.Errorf("%s: %w", path, err)
	}
	if contents.Discarded > 0 {
		if err := file.Truncate(good); err != nil {
			file.Close()
			return nil, Contents{}, err
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return nil, Contents{}, err
		}
	}
	return &Store{file: file, size: good}, contents, nil
}

func read(file *os.File) (Contents, int64, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Contents{}, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		return Contents{}, 0, err
	}
	reader := bufio.NewReader(file)

	var contents Contents
	var offset int64
	for record := 1; ; record++ {
		line, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			contents.Discarded = int64(len(line))
			return contents, offset, nil
		}
		if err != nil {
			return Contents{}, 0, err
		}
		block, ok := decode(line)
		if !ok {
			if offset+int64(len(line)) == info.Size() {
				contents.Discarded = int64(len(line))
				return contents, offset, nil
			}
			return Contents{}, 0, fmt.Errorf("%w: registro %d", ErrCorrupt, record)
		}
		contents.Blocks = append(contents.Blocks, block)
		offset += int64(len(line))
	}
}

func encode(block chain.Block) ([]byte, error) {
	body, err := json.Marshal(block)
	if err != nil {
		return nil, err
	}
	line := fmt.Appendf(nil, "%08x ", crc32.Checksum(body, table))
	line = append(line, body...)
	return append(line, '\n'), nil
}

func decode(line []byte) (chain.Block, bool) {
	prefix, body, found := bytes.Cut(bytes.TrimSuffix(line, []byte("\n")), []byte(" "))
	if !found || len(prefix) != 8 {
		return chain.Block{}, false
	}
	want, err := strconv.ParseUint(string(prefix), 16, 32)
	if err != nil || crc32.Checksum(body, table) != uint32(want) {
		return chain.Block{}, false
	}
	var block chain.Block
	if err := json.Unmarshal(body, &block); err != nil {
		return chain.Block{}, false
	}
	return block, true
}

func (s *Store) Append(block chain.Block) error {
	line, err := encode(block)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broken {
		return ErrBroken
	}
	if _, err := s.file.Write(line); err != nil {
		if truncErr := s.file.Truncate(s.size); truncErr != nil {
			s.broken = true
		}
		return err
	}
	if err := s.file.Sync(); err != nil {
		s.broken = true
		return err
	}
	s.size += int64(len(line))
	return nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.file.Close()
}

func checkGenesis(dir, genesis string) error {
	path := filepath.Join(dir, GenesisFile)
	recorded, err := os.ReadFile(path)
	if err == nil {
		if string(bytes.TrimSpace(recorded)) != genesis {
			return fmt.Errorf("%w: %s", ErrGenesis, dir)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(genesis + "\n"); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer handle.Close()
	return handle.Sync()
}
