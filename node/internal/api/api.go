package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/gossip"
	"github.com/SolFreire/Coincoin/node/internal/ledger"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

const maxBodySize = 64 << 10

type Pool interface {
	Submit(envelope chain.Envelope) (chain.Tx, error)
	Has(hash string) bool
	Pending() []chain.Tx
}

type Chain interface {
	Height() uint64
	Account(address string) state.Account
	Receipt(hash string) (ledger.Receipt, bool)
	Block(height uint64) (chain.Block, bool)
	Latest() chain.Block
	History(address string, before *uint64, limit int) ([]ledger.Receipt, *uint64)
}

type Server struct {
	nodeID string
	pool   Pool
	chain  Chain
	logger *slog.Logger
}

type txStatus struct {
	Hash        string  `json:"hash"`
	Status      string  `json:"status"`
	Height      *uint64 `json:"height"`
	FailureCode *string `json:"failureCode"`
}

type txRecord struct {
	Hash        string  `json:"hash"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	Amount      uint64  `json:"amount"`
	Nonce       uint64  `json:"nonce"`
	Status      string  `json:"status"`
	Height      *uint64 `json:"height"`
	FailureCode *string `json:"failureCode"`
	Timestamp   int64   `json:"timestamp"`
}

type txList struct {
	Items      []txRecord `json:"items"`
	NextBefore *uint64    `json:"nextBefore"`
}

type account struct {
	Address   string `json:"address"`
	Balance   uint64 `json:"balance"`
	NextNonce uint64 `json:"nextNonce"`
	Height    uint64 `json:"height"`
}

type block struct {
	Height    uint64   `json:"height"`
	Hash      string   `json:"hash"`
	Previous  string   `json:"previous"`
	Timestamp int64    `json:"timestamp"`
	Producer  string   `json:"producer"`
	TxRoot    string   `json:"txRoot"`
	Txs       []string `json:"txs"`
}

type health struct {
	NodeID string `json:"nodeId"`
	Status string `json:"status"`
	Height uint64 `json:"height"`
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func New(nodeID string, pool Pool, chain Chain, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{nodeID: nodeID, pool: pool, chain: chain, logger: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tx", s.postTx)
	mux.HandleFunc("GET /tx/{hash}", s.getTx)
	mux.HandleFunc("GET /accounts/{address}", s.getAccount)
	mux.HandleFunc("GET /accounts/{address}/txs", s.getHistory)
	mux.HandleFunc("GET /blocks/latest", s.getLatest)
	mux.HandleFunc("GET /blocks/{height}", s.getBlock)
	mux.HandleFunc("GET /health", s.getHealth)
	return mux
}

func (s *Server) Run(ctx context.Context, address string) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	stop := context.AfterFunc(ctx, func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	})
	defer stop()

	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) postTx(w http.ResponseWriter, r *http.Request) {
	var envelope chain.Envelope
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodySize))
	if err := decoder.Decode(&envelope); err != nil {
		writeError(w, http.StatusBadRequest, "MALFORMED", "corpo não é um envelope válido")
		return
	}

	tx, err := chain.Verify(envelope)
	switch {
	case errors.Is(err, chain.ErrInvalidSignature):
		writeError(w, http.StatusUnprocessableEntity, "INVALID_SIGNATURE", err.Error())
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, "MALFORMED", err.Error())
		return
	}

	if status, known := s.status(tx.Hash); known {
		writeJSON(w, http.StatusOK, status)
		return
	}

	sender := s.chain.Account(tx.From)
	expected := sender.NextNonce + s.pendingFrom(tx.From)
	if tx.Transfer.Nonce != expected {
		writeError(w, http.StatusConflict, "INVALID_NONCE",
			"nonce "+strconv.FormatUint(tx.Transfer.Nonce, 10)+", esperado "+strconv.FormatUint(expected, 10))
		return
	}
	if tx.Transfer.Amount > sender.Balance {
		writeError(w, http.StatusUnprocessableEntity, "INSUFFICIENT_FUNDS", "saldo insuficiente no estado confirmado")
		return
	}

	if _, err := s.pool.Submit(envelope); err != nil && !errors.Is(err, gossip.ErrDuplicate) && !errors.Is(err, gossip.ErrSettled) {
		s.logger.Error("falha ao aceitar transação", "erro", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL", "erro interno")
		return
	}
	s.logger.Info("transação recebida pela API", "hash", tx.Hash)
	status, _ := s.status(tx.Hash)
	writeJSON(w, http.StatusAccepted, status)
}

func (s *Server) getTx(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if !isHex(hash, 64) {
		writeError(w, http.StatusBadRequest, "MALFORMED", "hash deve ter 64 hex minúsculos")
		return
	}
	status, known := s.status(hash)
	if !known {
		writeError(w, http.StatusNotFound, "TX_NOT_FOUND", "transação desconhecida")
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	address := r.PathValue("address")
	if !chain.IsAddress(address) {
		writeError(w, http.StatusBadRequest, "MALFORMED", "endereço deve ter 40 hex minúsculos")
		return
	}
	height := s.chain.Height()
	current := s.chain.Account(address)
	writeJSON(w, http.StatusOK, account{Address: address, Balance: current.Balance, NextNonce: current.NextNonce, Height: height})
}

func (s *Server) getHistory(w http.ResponseWriter, r *http.Request) {
	address := r.PathValue("address")
	if !chain.IsAddress(address) {
		writeError(w, http.StatusBadRequest, "MALFORMED", "endereço deve ter 40 hex minúsculos")
		return
	}
	limit := ledger.DefaultPageSize
	if text := r.URL.Query().Get("limit"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || parsed > ledger.MaxPageSize {
			writeError(w, http.StatusBadRequest, "MALFORMED", "limit deve ser de 1 a 100")
			return
		}
		limit = parsed
	}
	var before *uint64
	if text := r.URL.Query().Get("before"); text != "" {
		parsed, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "MALFORMED", "before deve ser uma altura")
			return
		}
		before = &parsed
	}

	receipts, next := s.chain.History(address, before, limit)
	items := make([]txRecord, len(receipts))
	for i, receipt := range receipts {
		height := receipt.Height
		items[i] = txRecord{
			Hash: receipt.Hash, From: receipt.Tx.From, To: receipt.Tx.Transfer.To,
			Amount: receipt.Tx.Transfer.Amount, Nonce: receipt.Tx.Transfer.Nonce,
			Status: "confirmed", Height: &height, Timestamp: receipt.Timestamp,
		}
	}
	writeJSON(w, http.StatusOK, txList{Items: items, NextBefore: next})
}

func (s *Server) getLatest(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, toBlock(s.chain.Latest()))
}

func (s *Server) getBlock(w http.ResponseWriter, r *http.Request) {
	height, err := strconv.ParseUint(r.PathValue("height"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MALFORMED", "altura deve ser um inteiro")
		return
	}
	found, ok := s.chain.Block(height)
	if !ok {
		writeError(w, http.StatusNotFound, "BLOCK_NOT_FOUND", "altura ainda não existe")
		return
	}
	writeJSON(w, http.StatusOK, toBlock(found))
}

func (s *Server) getHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, health{NodeID: s.nodeID, Status: "ok", Height: s.chain.Height()})
}

func (s *Server) status(hash string) (txStatus, bool) {
	if receipt, ok := s.chain.Receipt(hash); ok {
		if receipt.Confirmed {
			height := receipt.Height
			return txStatus{Hash: hash, Status: "confirmed", Height: &height}, true
		}
		code := receipt.FailureCode
		return txStatus{Hash: hash, Status: "failed", FailureCode: &code}, true
	}
	if s.pool.Has(hash) {
		return txStatus{Hash: hash, Status: "pending"}, true
	}
	return txStatus{}, false
}

func (s *Server) pendingFrom(address string) uint64 {
	var count uint64
	for _, tx := range s.pool.Pending() {
		if tx.From == address {
			count++
		}
	}
	return count
}

func toBlock(b chain.Block) block {
	return block{
		Height: b.Height, Hash: b.Hash(), Previous: b.Previous, Timestamp: b.Timestamp,
		Producer: b.Producer, TxRoot: b.TxRoot, Txs: b.TxHashes(),
	}
}

func isHex(text string, length int) bool {
	if len(text) != length {
		return false
	}
	for _, r := range text {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}
