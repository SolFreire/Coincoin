package state

import (
	"errors"
	"fmt"
	"maps"
	"math"

	"github.com/SolFreire/Coincoin/node/internal/chain"
)

var (
	ErrInvalidNonce   = errors.New("INVALID_NONCE")
	ErrInvalidGenesis = errors.New("gênese inválido")
)

const CodeInsufficientFunds = "INSUFFICIENT_FUNDS"

type Account struct {
	Balance   uint64
	NextNonce uint64
}

type Outcome struct {
	Hash        string
	Confirmed   bool
	FailureCode string
}

type State struct {
	accounts map[string]Account
}

func New(genesis Genesis) (*State, error) {
	var total uint64
	accounts := make(map[string]Account, len(genesis.Allocations))
	for address, balance := range genesis.Allocations {
		if !chain.IsAddress(address) {
			return nil, fmt.Errorf("%w: endereço %q", ErrInvalidGenesis, address)
		}
		if balance > math.MaxUint64-total {
			return nil, fmt.Errorf("%w: a soma dos saldos não cabe em uint64", ErrInvalidGenesis)
		}
		total += balance
		accounts[address] = Account{Balance: balance}
	}
	return &State{accounts: accounts}, nil
}

func (s *State) Account(address string) Account {
	return s.accounts[address]
}

func (s *State) Clone() *State {
	return &State{accounts: maps.Clone(s.accounts)}
}

func (s *State) Total() uint64 {
	var total uint64
	for _, account := range s.accounts {
		total += account.Balance
	}
	return total
}

func (s *State) Apply(tx chain.Tx) (Outcome, error) {
	sender := s.accounts[tx.From]
	if tx.Transfer.Nonce != sender.NextNonce {
		return Outcome{}, fmt.Errorf("%w: nonce %d, esperado %d", ErrInvalidNonce, tx.Transfer.Nonce, sender.NextNonce)
	}

	sender.NextNonce++
	if tx.Transfer.Amount > sender.Balance {
		s.accounts[tx.From] = sender
		return Outcome{Hash: tx.Hash, FailureCode: CodeInsufficientFunds}, nil
	}

	sender.Balance -= tx.Transfer.Amount
	s.accounts[tx.From] = sender
	recipient := s.accounts[tx.Transfer.To]
	recipient.Balance += tx.Transfer.Amount
	s.accounts[tx.Transfer.To] = recipient
	return Outcome{Hash: tx.Hash, Confirmed: true}, nil
}
