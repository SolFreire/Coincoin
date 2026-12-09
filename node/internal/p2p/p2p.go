// Package p2p mantém as conexões TCP entre os nós: quem disca para quem, a
// apresentação (hello), os batimentos (ping/pong) e a detecção de falhas.
//
// Camadas acima (gossip, consenso) só veem duas coisas: Send/Broadcast para
// enviar e Inbox para receber. Quando um par cai e volta, a reconexão acontece
// aqui dentro, sem que elas precisem saber.
package p2p

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

// Tipos de mensagem usados só por esta camada. Não podem ser enviados por Send.
const (
	TypeHello = "hello"
	TypePing  = "ping"
	TypePong  = "pong"
)

var (
	ErrNotConnected = errors.New("par não conectado")
	ErrUnknownPeer  = errors.New("par desconhecido")
	ErrReservedType = errors.New("tipo reservado à camada p2p")
)

// Envelope é uma mensagem recebida, junto com o id de quem a entregou.
// O id é o que o par declarou na apresentação: ainda não é autenticado.
type Envelope struct {
	From    string
	Message wire.Message
}

// Node é a ponta de rede de um nó: escuta, disca e mantém um canal por par.
type Node struct {
	id     string
	opts   Options
	logger *slog.Logger
	inbox  chan Envelope
	start  time.Time // referência do relógio monotônico para medir RTT

	mu    sync.Mutex
	peers map[string]*peer
}

type peer struct {
	id        string
	address   string
	conn      *conn // nil enquanto desconectado
	lastSeen  time.Time
	rtt       time.Duration
	suspected bool
}

type conn struct {
	raw          net.Conn
	writeTimeout time.Duration
	writeMu      sync.Mutex // ping (batimento) e pong (leitura) escrevem em goroutines diferentes
}

func (c *conn) send(message wire.Message) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.raw.SetWriteDeadline(time.Now().Add(c.writeTimeout)); err != nil {
		return err
	}
	return wire.Send(c.raw, message)
}

type hello struct {
	Node string `json:"node"`
}

type ping struct {
	// Instante do envio, em nanossegundos desde o início deste nó, pelo relógio
	// monotônico. O par só devolve o número: quem compara é quem enviou, com o
	// próprio relógio. Relógios de máquinas diferentes nunca são comparados.
	Sent int64 `json:"sent"`
}

// New cria o nó de rede a partir da configuração. Não abre nenhuma conexão.
func New(cfg config.Config, opts Options, logger *slog.Logger) (*Node, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	n := &Node{
		id:     cfg.ID,
		opts:   opts,
		logger: logger,
		inbox:  make(chan Envelope, opts.InboxSize),
		start:  time.Now(),
		peers:  make(map[string]*peer, len(cfg.Peers)),
	}
	for _, p := range cfg.Peers {
		n.peers[p.ID] = &peer{id: p.ID, address: p.Address}
	}
	return n, nil
}

// ID devolve o identificador deste nó.
func (n *Node) ID() string { return n.id }

// Inbox entrega as mensagens recebidas dos pares, menos as de controle
// (hello, ping, pong). O canal é fechado quando Serve termina.
func (n *Node) Inbox() <-chan Envelope { return n.inbox }

// dials diz se este nó é quem abre a conexão com o par. Só um dos dois disca,
// e os dois chegam à mesma conclusão sem trocar mensagem: o de menor id disca.
// Assim existe exatamente uma conexão TCP por par.
func (n *Node) dials(peerID string) bool { return n.id < peerID }

// Run escuta em address e atende até ctx ser cancelado.
func (n *Node) Run(ctx context.Context, address string) error {
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("escutar em %s: %w", address, err)
	}
	return n.Serve(ctx, ln)
}

// Serve aceita conexões em ln, disca para os pares que lhe cabem e só retorna
// depois que ctx é cancelado e todas as goroutines deste nó terminaram.
func (n *Node) Serve(ctx context.Context, ln net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { ln.Close() }) // destrava o Accept
	defer stop()

	var wg sync.WaitGroup
	for _, p := range n.peerList() {
		if n.dials(p.id) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				n.dialLoop(ctx, p.id, p.address)
			}()
		}
	}

	var serveErr error
	for {
		raw, err := ln.Accept()
		if err != nil {
			if ctx.Err() == nil {
				serveErr = fmt.Errorf("aceitar conexões: %w", err)
				cancel()
			}
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			n.handleIncoming(ctx, raw)
		}()
	}

	wg.Wait()
	close(n.inbox)
	return serveErr
}

func (n *Node) peerList() []*peer {
	n.mu.Lock()
	defer n.mu.Unlock()
	list := make([]*peer, 0, len(n.peers))
	for _, p := range n.peers {
		list = append(list, p)
	}
	return list
}

// handleIncoming faz a apresentação do lado de quem recebe a conexão:
// lê o hello, confere se o par é conhecido e se é ele quem deveria discar,
// e responde com o próprio hello.
func (n *Node) handleIncoming(ctx context.Context, raw net.Conn) {
	remote := raw.RemoteAddr().String()
	peerID, err := n.acceptHandshake(raw)
	if err != nil {
		n.logger.Warn("apresentação recusada", "de", remote, "motivo", err)
		raw.Close()
		return
	}
	n.run(ctx, peerID, raw)
}

func (n *Node) acceptHandshake(raw net.Conn) (string, error) {
	if err := raw.SetDeadline(time.Now().Add(n.opts.HandshakeTimeout)); err != nil {
		return "", err
	}
	claimed, err := receiveHello(raw)
	if err != nil {
		return "", err
	}
	n.mu.Lock()
	_, known := n.peers[claimed]
	n.mu.Unlock()
	switch {
	case !known:
		return "", fmt.Errorf("%w: %q", ErrUnknownPeer, claimed)
	case n.dials(claimed):
		return "", fmt.Errorf("%q deveria esperar a conexão, não discar", claimed)
	}
	if err := sendHello(raw, n.id); err != nil {
		return "", err
	}
	return claimed, raw.SetDeadline(time.Time{})
}

// dialLoop mantém a conexão com um par: disca, apresenta-se e, quando a
// conexão cai, tenta de novo com espera crescente (backoff exponencial).
func (n *Node) dialLoop(ctx context.Context, peerID, address string) {
	dialer := net.Dialer{Timeout: n.opts.DialTimeout}
	backoff := n.opts.MinBackoff
	for ctx.Err() == nil {
		raw, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			err = n.dialHandshake(raw, peerID)
			if err == nil {
				n.run(ctx, peerID, raw)
				backoff = n.opts.MinBackoff
			} else {
				raw.Close()
			}
		}
		if err != nil && ctx.Err() == nil {
			n.logger.Debug("falha ao conectar", "par", peerID, "endereço", address,
				"erro", err, "nova tentativa em", backoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, n.opts.MaxBackoff)
	}
}

func (n *Node) dialHandshake(raw net.Conn, expected string) error {
	if err := raw.SetDeadline(time.Now().Add(n.opts.HandshakeTimeout)); err != nil {
		return err
	}
	if err := sendHello(raw, n.id); err != nil {
		return err
	}
	answered, err := receiveHello(raw)
	if err != nil {
		return err
	}
	if answered != expected {
		return fmt.Errorf("o endereço de %q respondeu como %q", expected, answered)
	}
	return raw.SetDeadline(time.Time{})
}

func sendHello(raw net.Conn, id string) error {
	payload, err := json.Marshal(hello{Node: id})
	if err != nil {
		return err
	}
	return wire.Send(raw, wire.Message{Type: TypeHello, Payload: payload})
}

func receiveHello(raw net.Conn) (string, error) {
	message, err := wire.Receive(raw)
	if err != nil {
		return "", err
	}
	if message.Type != TypeHello {
		return "", fmt.Errorf("esperava hello, chegou %q", message.Type)
	}
	var h hello
	if err := json.Unmarshal(message.Payload, &h); err != nil || h.Node == "" {
		return "", fmt.Errorf("%w: hello sem id", wire.ErrMalformed)
	}
	return h.Node, nil
}

// run cuida de uma conexão já apresentada até ela cair. Bloqueia.
func (n *Node) run(parent context.Context, peerID string, raw net.Conn) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()

	c := &conn{raw: raw, writeTimeout: n.opts.WriteTimeout}
	if old := n.attach(peerID, c); old != nil {
		// O par reconectou enquanto a conexão antiga ainda parecia aberta
		// (meio-aberta: o outro lado já tinha morrido). Fica a mais nova.
		old.raw.Close()
		n.logger.Info("conexão anterior substituída", "par", peerID)
	}
	n.logger.Info("par conectado", "par", peerID, "endereço", raw.RemoteAddr().String())

	beats := make(chan struct{})
	go func() {
		defer close(beats)
		n.heartbeat(ctx, peerID, c)
	}()

	err := n.readLoop(ctx, peerID, c)
	reason := describe(err, parent) // antes do cancel: depois dele, todo motivo pareceria "encerrando"
	cancel()
	raw.Close()
	<-beats

	if n.detach(peerID, c) {
		n.logger.Info("par desconectado", "par", peerID, "motivo", reason)
	}
}

// describe traduz o erro que encerrou a conexão no motivo que vai para o log.
// parent é o contexto do nó: cancelado só quando este nó está desligando.
func describe(err error, parent context.Context) string {
	var netErr net.Error
	switch {
	case parent.Err() != nil:
		return "nó encerrando"
	case errors.Is(err, io.EOF):
		return "o par fechou a conexão"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "silêncio além do limite: par declarado falho"
	case errors.Is(err, wire.ErrMalformed), errors.Is(err, wire.ErrFrameTooLarge):
		return "mensagem inválida: " + err.Error()
	default:
		return "conexão encerrada: " + err.Error()
	}
}

// readLoop lê mensagens até um erro. O prazo de leitura é o detector de
// falhas: se nada chegar em DeadAfter, a leitura expira e a conexão cai.
func (n *Node) readLoop(ctx context.Context, peerID string, c *conn) error {
	for {
		if err := c.raw.SetReadDeadline(time.Now().Add(n.opts.DeadAfter)); err != nil {
			return err
		}
		message, err := wire.Receive(c.raw)
		if err != nil {
			return err
		}
		n.touch(peerID, c)

		switch message.Type {
		case TypePing:
			if err := c.send(wire.Message{Type: TypePong, Payload: message.Payload}); err != nil {
				return err
			}
		case TypePong:
			n.recordRTT(peerID, c, message.Payload)
		case TypeHello:
			return fmt.Errorf("%w: hello repetido", wire.ErrMalformed)
		default:
			select {
			case n.inbox <- Envelope{From: peerID, Message: message}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

// heartbeat manda um ping a cada intervalo e, no mesmo ritmo, confere se o par
// está calado há tempo demais para levantar a suspeita.
func (n *Node) heartbeat(ctx context.Context, peerID string, c *conn) {
	ticker := time.NewTicker(n.opts.HeartbeatInterval)
	defer ticker.Stop()
	for {
		payload, _ := json.Marshal(ping{Sent: int64(time.Since(n.start))})
		if err := c.send(wire.Message{Type: TypePing, Payload: payload}); err != nil {
			c.raw.Close() // a leitura percebe e encerra a conexão
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n.checkSuspicion(peerID, c)
		}
	}
}

func (n *Node) attach(peerID string, c *conn) (old *conn) {
	n.mu.Lock()
	defer n.mu.Unlock()
	p := n.peers[peerID]
	old, p.conn = p.conn, c
	p.lastSeen = time.Now()
	p.rtt = 0
	p.suspected = false
	return old
}

// detach só desliga se c ainda for a conexão atual: uma conexão substituída
// não pode apagar a que tomou o lugar dela.
func (n *Node) detach(peerID string, c *conn) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	p := n.peers[peerID]
	if p.conn != c {
		return false
	}
	p.conn = nil
	p.suspected = false
	return true
}

func (n *Node) touch(peerID string, c *conn) {
	n.mu.Lock()
	p := n.peers[peerID]
	if p.conn != c {
		n.mu.Unlock()
		return
	}
	p.lastSeen = time.Now()
	recovered := p.suspected
	p.suspected = false
	n.mu.Unlock()
	if recovered {
		n.logger.Info("par voltou a responder: a suspeita era falsa", "par", peerID)
	}
}

func (n *Node) checkSuspicion(peerID string, c *conn) {
	n.mu.Lock()
	p := n.peers[peerID]
	silence := time.Since(p.lastSeen)
	raise := p.conn == c && !p.suspected && silence > n.opts.SuspectAfter
	if raise {
		p.suspected = true
	}
	n.mu.Unlock()
	if raise {
		n.logger.Warn("par suspeito", "par", peerID, "silêncio", silence.Round(time.Millisecond))
	}
}

func (n *Node) recordRTT(peerID string, c *conn, payload []byte) {
	var p ping
	if err := json.Unmarshal(payload, &p); err != nil {
		return
	}
	rtt := time.Since(n.start) - time.Duration(p.Sent)
	if rtt < 0 {
		return // o par devolveu um número que não mandamos
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if pr := n.peers[peerID]; pr.conn == c {
		pr.rtt = rtt
	}
}

// Send entrega uma mensagem a um par conectado. Não espera resposta nem
// confirmação: se a conexão cair logo depois, a mensagem pode se perder.
func (n *Node) Send(peerID string, message wire.Message) error {
	switch message.Type {
	case TypeHello, TypePing, TypePong:
		return fmt.Errorf("%w: %q", ErrReservedType, message.Type)
	}
	n.mu.Lock()
	p, known := n.peers[peerID]
	var c *conn
	if known {
		c = p.conn
	}
	n.mu.Unlock()
	switch {
	case !known:
		return fmt.Errorf("%w: %q", ErrUnknownPeer, peerID)
	case c == nil:
		return fmt.Errorf("%w: %q", ErrNotConnected, peerID)
	}
	if err := c.send(message); err != nil {
		c.raw.Close()
		return fmt.Errorf("enviar para %q: %w", peerID, err)
	}
	return nil
}

// Broadcast envia a mensagem a todos os pares conectados e devolve para quais
// conseguiu. Pares desconectados ficam de fora: repassar o que eles perderam
// é papel do gossip, na camada de cima.
func (n *Node) Broadcast(message wire.Message) (sent []string) {
	for _, status := range n.Peers() {
		if status.State == Disconnected {
			continue
		}
		if err := n.Send(status.ID, message); err != nil {
			n.logger.Warn("falha no envio", "par", status.ID, "tipo", message.Type, "erro", err)
			continue
		}
		sent = append(sent, status.ID)
	}
	return sent
}

// State é o que este nó acha do par. É uma opinião local: outro nó pode
// achar diferente ao mesmo tempo.
type State int

const (
	Disconnected State = iota
	Connected
	Suspected
)

func (s State) String() string {
	switch s {
	case Connected:
		return "conectado"
	case Suspected:
		return "suspeito"
	default:
		return "desconectado"
	}
}

// PeerStatus é uma foto do estado de um par.
type PeerStatus struct {
	ID       string
	Address  string
	State    State
	LastSeen time.Time
	RTT      time.Duration
}

// Peers devolve o estado de todos os pares configurados, ordenados por id.
func (n *Node) Peers() []PeerStatus {
	n.mu.Lock()
	defer n.mu.Unlock()
	list := make([]PeerStatus, 0, len(n.peers))
	for _, p := range n.peers {
		state := Disconnected
		if p.conn != nil {
			state = Connected
			if time.Since(p.lastSeen) > n.opts.SuspectAfter {
				state = Suspected
			}
		}
		list = append(list, PeerStatus{
			ID: p.id, Address: p.address, State: state, LastSeen: p.lastSeen, RTT: p.rtt,
		})
	}
	slices.SortFunc(list, func(a, b PeerStatus) int { return cmp.Compare(a.ID, b.ID) })
	return list
}
