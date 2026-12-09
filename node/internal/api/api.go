package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/gossip"
)

const maxBodySize = 64 << 10

type Submitter interface {
	Submit(envelope chain.Envelope) (chain.Tx, error)
}

type Chain interface {
	Height() uint64
}

type Server struct {
	nodeID string
	txs    Submitter
	chain  Chain
	logger *slog.Logger
}

type txStatus struct {
	Hash        string  `json:"hash"`
	Status      string  `json:"status"`
	Height      *uint64 `json:"height"`
	FailureCode *string `json:"failureCode"`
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

func New(nodeID string, txs Submitter, chain Chain, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{nodeID: nodeID, txs: txs, chain: chain, logger: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tx", s.postTx)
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

	tx, err := s.txs.Submit(envelope)
	switch {
	case err == nil:
		s.logger.Info("transação recebida pela API", "hash", tx.Hash)
		writeJSON(w, http.StatusAccepted, txStatus{Hash: tx.Hash, Status: "pending"})
	case errors.Is(err, gossip.ErrDuplicate), errors.Is(err, gossip.ErrSettled):
		writeJSON(w, http.StatusOK, txStatus{Hash: chain.HashOf(envelope.PublicKey, envelope.Payload), Status: "pending"})
	case errors.Is(err, chain.ErrInvalidSignature):
		writeError(w, http.StatusUnprocessableEntity, "INVALID_SIGNATURE", err.Error())
	case errors.Is(err, chain.ErrMalformed):
		writeError(w, http.StatusBadRequest, "MALFORMED", err.Error())
	default:
		s.logger.Error("falha ao aceitar transação", "erro", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL", "erro interno")
	}
}

func (s *Server) getHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, health{NodeID: s.nodeID, Status: "ok", Height: s.chain.Height()})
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
