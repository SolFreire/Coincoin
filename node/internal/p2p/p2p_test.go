package p2p

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/config"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

// Prazos curtos para os testes não demorarem. A proporção entre eles é a
// mesma dos valores padrão.
func fastOptions() Options {
	return Options{
		HeartbeatInterval: 20 * time.Millisecond,
		SuspectAfter:      80 * time.Millisecond,
		DeadAfter:         250 * time.Millisecond,
		HandshakeTimeout:  500 * time.Millisecond,
		DialTimeout:       500 * time.Millisecond,
		WriteTimeout:      500 * time.Millisecond,
		MinBackoff:        10 * time.Millisecond,
		MaxBackoff:        50 * time.Millisecond,
		InboxSize:         16,
	}
}

type running struct {
	node   *Node
	cancel context.CancelFunc
	done   chan struct{} // fechado quando Serve retorna; pode ser esperado várias vezes
}

func (r *running) stop(t *testing.T) {
	t.Helper()
	r.cancel()
	select {
	case <-r.done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s não encerrou: alguma goroutine ficou presa", r.node.ID())
	}
}

func listen(t *testing.T, address string) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	return ln
}

func start(t *testing.T, cfg config.Config, ln net.Listener) *running {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	node, err := New(cfg, fastOptions(), logger)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{node: node, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(r.done)
		if err := node.Serve(ctx, ln); err != nil {
			t.Errorf("Serve(%s): %v", cfg.ID, err)
		}
	}()
	t.Cleanup(func() { r.cancel(); <-r.done })
	return r
}

// cluster sobe uma malha de nós em portas livres do loopback.
func cluster(t *testing.T, ids ...string) (map[string]*running, map[string]string) {
	t.Helper()
	listeners := map[string]net.Listener{}
	addresses := map[string]string{}
	for _, id := range ids {
		listeners[id] = listen(t, "127.0.0.1:0")
		addresses[id] = listeners[id].Addr().String()
	}
	nodes := map[string]*running{}
	for _, id := range ids {
		cfg := config.Config{ID: id, Listen: addresses[id]}
		for _, other := range ids {
			if other != id {
				cfg.Peers = append(cfg.Peers, config.Peer{ID: other, Address: addresses[other]})
			}
		}
		nodes[id] = start(t, cfg, listeners[id])
	}
	return nodes, addresses
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("tempo esgotado esperando: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func stateOf(n *Node, peerID string) State {
	for _, s := range n.Peers() {
		if s.ID == peerID {
			return s.State
		}
	}
	return Disconnected
}

func allConnected(n *Node) bool {
	for _, s := range n.Peers() {
		if s.State != Connected {
			return false
		}
	}
	return true
}

func receive(t *testing.T, n *Node) Envelope {
	t.Helper()
	select {
	case env := <-n.Inbox():
		return env
	case <-time.After(2 * time.Second):
		t.Fatalf("%s não recebeu nada", n.ID())
		return Envelope{}
	}
}

func TestQuatroNosFormamMalhaCompleta(t *testing.T) {
	nodes, _ := cluster(t, "n1", "n2", "n3", "n4")
	for id, r := range nodes {
		waitFor(t, id+" conectado a todos", func() bool { return allConnected(r.node) })
	}
	waitFor(t, "RTT medido pelo ping", func() bool {
		for _, s := range nodes["n1"].node.Peers() {
			if s.RTT <= 0 {
				return false
			}
		}
		return true
	})
}

func TestMensagemChegaComORemetente(t *testing.T) {
	nodes, _ := cluster(t, "n1", "n2", "n3")
	for id, r := range nodes {
		waitFor(t, id+" conectado", func() bool { return allConnected(r.node) })
	}

	sent := wire.Message{Type: "teste", Payload: json.RawMessage(`{"n":1}`)}
	if err := nodes["n1"].node.Send("n2", sent); err != nil {
		t.Fatalf("Send: %v", err)
	}
	got := receive(t, nodes["n2"].node)
	if got.From != "n1" || got.Message.Type != "teste" || string(got.Message.Payload) != `{"n":1}` {
		t.Errorf("recebido %+v", got)
	}

	reached := nodes["n3"].node.Broadcast(wire.Message{Type: "aviso"})
	if len(reached) != 2 {
		t.Fatalf("broadcast alcançou %v; esperado n1 e n2", reached)
	}
	for _, id := range []string{"n1", "n2"} {
		if env := receive(t, nodes[id].node); env.From != "n3" || env.Message.Type != "aviso" {
			t.Errorf("%s recebeu %+v", id, env)
		}
	}
}

func TestEnvioRecusadoAntesDaRede(t *testing.T) {
	ln := listen(t, "127.0.0.1:0")
	r := start(t, config.Config{ID: "n1", Peers: []config.Peer{{ID: "n2", Address: "127.0.0.1:1"}}}, ln)

	cases := map[string]struct {
		to   string
		msg  wire.Message
		want error
	}{
		"tipo reservado":   {"n2", wire.Message{Type: TypePing}, ErrReservedType},
		"par desconhecido": {"n9", wire.Message{Type: "x"}, ErrUnknownPeer},
		"par desconectado": {"n2", wire.Message{Type: "x"}, ErrNotConnected},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if err := r.node.Send(c.to, c.msg); !errors.Is(err, c.want) {
				t.Errorf("erro = %v; esperado %v", err, c.want)
			}
		})
	}
}

// Um par que se apresenta e depois fica calado, sem fechar a conexão. Do lado
// de cá não dá para saber se ele morreu ou só está lento: primeiro vem a
// suspeita, depois a desistência.
func TestParCaladoFicaSuspeitoEDepoisCai(t *testing.T) {
	fake := listen(t, "127.0.0.1:0")
	defer fake.Close()
	held := make(chan net.Conn, 1)
	go func() {
		raw, err := fake.Accept()
		if err != nil {
			return
		}
		if _, err := receiveHello(raw); err != nil {
			raw.Close()
			return
		}
		_ = sendHello(raw, "n2")
		held <- raw // segura a conexão aberta e não manda mais nada
	}()

	r := start(t, config.Config{ID: "n1", Peers: []config.Peer{{ID: "n2", Address: fake.Addr().String()}}}, listen(t, "127.0.0.1:0"))
	defer func() {
		select {
		case raw := <-held:
			raw.Close()
		default:
		}
	}()

	waitFor(t, "n2 conectado", func() bool { return stateOf(r.node, "n2") == Connected })
	waitFor(t, "n2 suspeito", func() bool { return stateOf(r.node, "n2") == Suspected })
	waitFor(t, "n2 derrubado", func() bool { return stateOf(r.node, "n2") == Disconnected })
}

func TestParQueReiniciaEReconectado(t *testing.T) {
	nodes, addresses := cluster(t, "n1", "n2")
	waitFor(t, "n1 vê n2", func() bool { return stateOf(nodes["n1"].node, "n2") == Connected })

	nodes["n2"].stop(t)
	waitFor(t, "n1 percebe a queda", func() bool { return stateOf(nodes["n1"].node, "n2") == Disconnected })

	cfg := config.Config{ID: "n2", Peers: []config.Peer{{ID: "n1", Address: addresses["n1"]}}}
	restarted := start(t, cfg, listen(t, addresses["n2"]))
	waitFor(t, "n1 reconecta", func() bool { return stateOf(nodes["n1"].node, "n2") == Connected })
	waitFor(t, "n2 vê n1", func() bool { return stateOf(restarted.node, "n1") == Connected })
}

func TestApresentacaoConfereQuemChega(t *testing.T) {
	ln := listen(t, "127.0.0.1:0")
	cfg := config.Config{ID: "n2", Peers: []config.Peer{
		{ID: "n1", Address: "127.0.0.1:1"}, // n1 < n2: é n1 quem disca para n2
		{ID: "n3", Address: "127.0.0.1:1"}, // n3 > n2: n2 disca para n3, nunca o contrário
	}}
	start(t, cfg, ln)

	handshake := func(claimed string) (string, error) {
		raw, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(time.Second))
		if err := sendHello(raw, claimed); err != nil {
			return "", err
		}
		return receiveHello(raw)
	}

	if answer, err := handshake("n1"); err != nil || answer != "n2" {
		t.Errorf("n1 legítimo: resposta %q, erro %v", answer, err)
	}
	if _, err := handshake("intruso"); err == nil {
		t.Error("id desconhecido foi aceito")
	}
	if _, err := handshake("n3"); err == nil {
		t.Error("n3 discou para n2, mas pela regra é n2 quem disca para n3")
	}
}

func TestEnderecoQueRespondeComOutroIdNaoConecta(t *testing.T) {
	fake := listen(t, "127.0.0.1:0")
	defer fake.Close()
	go func() {
		for {
			raw, err := fake.Accept()
			if err != nil {
				return
			}
			_, _ = receiveHello(raw)
			_ = sendHello(raw, "n7")
			raw.Close()
		}
	}()

	r := start(t, config.Config{ID: "n1", Peers: []config.Peer{{ID: "n2", Address: fake.Addr().String()}}}, listen(t, "127.0.0.1:0"))
	time.Sleep(200 * time.Millisecond)
	if s := stateOf(r.node, "n2"); s != Disconnected {
		t.Errorf("estado = %v; o endereço configurado para n2 respondeu como n7", s)
	}
}

func TestEncerrarFechaAInbox(t *testing.T) {
	nodes, _ := cluster(t, "n1", "n2")
	waitFor(t, "conectados", func() bool { return allConnected(nodes["n1"].node) })
	nodes["n1"].stop(t)
	if _, open := <-nodes["n1"].node.Inbox(); open {
		t.Error("inbox continuou aberta depois do encerramento")
	}
}

func TestOpcoesIncoerentesSaoRecusadas(t *testing.T) {
	bad := fastOptions()
	bad.DeadAfter = bad.SuspectAfter
	if _, err := New(config.Config{ID: "n1"}, bad, nil); err == nil {
		t.Error("DeadAfter igual a SuspectAfter foi aceito")
	}
	if err := DefaultOptions().validate(); err != nil {
		t.Errorf("valores padrão inválidos: %v", err)
	}
}

func TestMotivoDaQuedaDistingueQuemCaiu(t *testing.T) {
	alive := context.Background()
	stopped, cancel := context.WithCancel(context.Background())
	cancel()

	cases := []struct {
		name   string
		err    error
		parent context.Context
		want   string
	}{
		{"par fechou", io.EOF, alive, "o par fechou a conexão"},
		{"silêncio", timeoutError{}, alive, "silêncio além do limite: par declarado falho"},
		{"lixo na rede", wire.ErrMalformed, alive, "mensagem inválida: mensagem malformada"},
		{"este nó desligando", io.EOF, stopped, "nó encerrando"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := describe(c.err, c.parent); got != c.want {
				t.Errorf("motivo = %q; esperado %q", got, c.want)
			}
		})
	}
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }
