package ledger

import (
	"errors"
	"fmt"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

type Receipt struct {
	Hash        string
	Height      uint64
	Confirmed   bool
	FailureCode string
	Tx          chain.Tx
	Timestamp   int64
}

type Ledger struct {
	blocks    []chain.Block
	hashes    []string
	state     *state.State
	receipts  map[string]Receipt
	byAccount map[string][]string
}

const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

func New(genesis state.Genesis) (*Ledger, error) {
	initial, err := state.New(genesis)
	if err != nil {
		return nil, err
	}
	block := chain.GenesisBlock()
	return &Ledger{
		blocks:    []chain.Block{block},
		hashes:    []string{block.Hash()},
		state:     initial,
		receipts:  map[string]Receipt{},
		byAccount: map[string][]string{},
	}, nil
}

func (l *Ledger) Height() uint64 {
	return uint64(len(l.blocks) - 1)
}

func (l *Ledger) Tip() chain.Block {
	return l.blocks[len(l.blocks)-1]
}

func (l *Ledger) TipHash() string {
	return l.hashes[len(l.hashes)-1]
}

func (l *Ledger) Block(height uint64) (chain.Block, bool) {
	if height >= uint64(len(l.blocks)) {
		return chain.Block{}, false
	}
	return l.blocks[height], true
}

func (l *Ledger) Account(address string) state.Account {
	return l.state.Account(address)
}

func (l *Ledger) Receipt(hash string) (Receipt, bool) {
	receipt, ok := l.receipts[hash]
	return receipt, ok
}

func (l *Ledger) Append(block chain.Block) error {
	tip := l.Tip()
	if err := block.CheckShape(); err != nil {
		return err
	}
	switch {
	case block.Height != tip.Height+1:
		return fmt.Errorf("%w: altura %d, esperada %d", chain.ErrInvalidBlock, block.Height, tip.Height+1)
	case block.Previous != l.TipHash():
		return fmt.Errorf("%w: não encadeia no bloco %d", chain.ErrInvalidBlock, tip.Height)
	case block.Timestamp < tip.Timestamp:
		return fmt.Errorf("%w: horário anterior ao do bloco %d", chain.ErrInvalidBlock, tip.Height)
	}

	next := l.state.Clone()
	receipts := make([]Receipt, 0, len(block.Txs))
	for i, envelope := range block.Txs {
		tx, err := chain.Verify(envelope)
		if err != nil {
			return fmt.Errorf("%w: transação %d: %v", chain.ErrInvalidBlock, i, err)
		}
		outcome, err := next.Apply(tx)
		if err != nil {
			return fmt.Errorf("%w: transação %d: %v", chain.ErrInvalidBlock, i, err)
		}
		receipts = append(receipts, Receipt{
			Hash: tx.Hash, Height: block.Height, Confirmed: outcome.Confirmed,
			FailureCode: outcome.FailureCode, Tx: tx, Timestamp: block.Timestamp,
		})
	}

	l.blocks = append(l.blocks, block)
	l.hashes = append(l.hashes, block.Hash())
	l.state = next
	for _, receipt := range receipts {
		l.receipts[receipt.Hash] = receipt
		if !receipt.Confirmed {
			continue
		}
		l.byAccount[receipt.Tx.From] = append(l.byAccount[receipt.Tx.From], receipt.Hash)
		if to := receipt.Tx.Transfer.To; to != receipt.Tx.From {
			l.byAccount[to] = append(l.byAccount[to], receipt.Hash)
		}
	}
	return nil
}

func (l *Ledger) History(address string, before *uint64, limit int) ([]Receipt, *uint64) {
	limit = min(max(limit, 1), MaxPageSize)
	hashes := l.byAccount[address]

	var page []Receipt
	index := len(hashes) - 1
	for ; index >= 0; index-- {
		receipt := l.receipts[hashes[index]]
		if before != nil && receipt.Height >= *before {
			continue
		}
		if len(page) >= limit && receipt.Height != page[len(page)-1].Height {
			break
		}
		page = append(page, receipt)
	}
	if index < 0 || len(page) == 0 {
		return page, nil
	}
	next := page[len(page)-1].Height
	return page, &next
}

func (l *Ledger) Build(producer string, timestamp int64, candidates []chain.Tx) chain.Block {
	tip := l.Tip()
	timestamp = max(timestamp, tip.Timestamp)
	draft := l.state.Clone()
	var included []chain.Envelope
	remaining := candidates

	for progress := true; progress && len(included) < chain.MaxBlockTxs; {
		progress = false
		var later []chain.Tx
		for _, tx := range remaining {
			if len(included) == chain.MaxBlockTxs {
				break
			}
			if _, done := l.receipts[tx.Hash]; done {
				continue
			}
			_, err := draft.Apply(tx)
			switch {
			case err == nil:
				included = append(included, tx.Envelope)
				progress = true
			case errors.Is(err, state.ErrInvalidNonce) && tx.Transfer.Nonce > draft.Account(tx.From).NextNonce:
				later = append(later, tx)
			}
		}
		remaining = later
	}
	return chain.NewBlock(tip, producer, timestamp, included)
}
