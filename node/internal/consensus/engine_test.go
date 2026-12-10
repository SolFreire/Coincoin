package consensus

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

func fastOptions() Options {
	return Options{
		TimeoutPropose: 150 * time.Millisecond, TimeoutPrevote: 80 * time.Millisecond,
		TimeoutPrecommit: 80 * time.Millisecond, Delta: 40 * time.Millisecond,
		RebroadcastInterval: 100 * time.Millisecond, IdleCheckInterval: 10 * time.Millisecond,
		MaxClockDrift: 30 * time.Second, MaxRoundsAhead: 10, MaxFuture: 1000,
	}
}

// hub é uma rede em memória: entrega mensagens entre motores e deixa o teste
// cortar ligações e derrubar nós.
type hub struct {
	mu      sync.Mutex
	inboxes map[string]chan p2p.Envelope
	chains  map[string]*fakeChain
	cut     map[[2]string]bool
	down    map[string]bool
}

func newHub() *hub {
	return &hub{inboxes: map[string]chan p2p.Envelope{}, chains: map[string]*fakeChain{},
		cut: map[[2]string]bool{}, down: map[string]bool{}}
}

func (h *hub) linked(a, b string) bool {
	return !h.down[a] && !h.down[b] && !h.cut[[2]string{a, b}] && !h.cut[[2]string{b, a}]
}

func (h *hub) setCut(a, b string, cut bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cut[[2]string{a, b}] = cut
}

func (h *hub) setDown(id string, down bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.down[id] = down
}

type hubTransport struct {
	hub  *hub
	self string
}

func (t hubTransport) Send(peerID string, message wire.Message) error {
	t.hub.mu.Lock()
	inbox, ok := t.hub.inboxes[peerID]
	linked := t.hub.linked(t.self, peerID)
	t.hub.mu.Unlock()
	if !ok || !linked {
		return p2p.ErrNotConnected
	}
	select {
	case inbox <- p2p.Envelope{From: t.self, Message: message}:
	default: // fila cheia: a mensagem se perde, como numa rede de verdade
	}
	return nil
}

func (t hubTransport) Peers() []p2p.PeerStatus {
	t.hub.mu.Lock()
	defer t.hub.mu.Unlock()
	var list []p2p.PeerStatus
	for id := range t.hub.inboxes {
		if id == t.self {
			continue
		}
		state := p2p.Connected
		if !t.hub.linked(t.self, id) {
			state = p2p.Disconnected
		}
		list = append(list, p2p.PeerStatus{ID: id, State: state})
	}
	return list
}

// fakeChain é uma cadeia mínima: cada bloco tem uma transação inventada.
// Ao decidir, entrega o bloco certificado aos outros nós ligados, como a
// réplica faz de verdade; quem ficou para trás alcança por aí.
type fakeChain struct {
	self       string
	hub        *hub
	validators *ValidatorSet
	mu         sync.Mutex
	blocks     []chain.Block
	built      int
}

func newFakeChain(self string, h *hub, validators *ValidatorSet) *fakeChain {
	return &fakeChain{self: self, hub: h, validators: validators,
		blocks: []chain.Block{chain.GenesisBlock(fmt.Sprintf("%064x", 0))}}
}

// Height também faz o papel da sincronização da réplica: antes de responder,
// copia (conferindo o certificado) os blocos que um nó ligado tem e este não.
func (c *fakeChain) Height() uint64 {
	c.catchUp()
	c.mu.Lock()
	defer c.mu.Unlock()
	return uint64(len(c.blocks) - 1)
}

func (c *fakeChain) catchUp() {
	c.hub.mu.Lock()
	var others []*fakeChain
	for id, other := range c.hub.chains {
		if id != c.self && c.hub.linked(c.self, id) {
			others = append(others, other)
		}
	}
	c.hub.mu.Unlock()
	for _, other := range others {
		c.mu.Lock()
		next := len(c.blocks)
		c.mu.Unlock()
		other.mu.Lock()
		var missing []chain.Block
		if next < len(other.blocks) {
			missing = slices.Clone(other.blocks[next:])
		}
		other.mu.Unlock()
		for _, block := range missing {
			_ = c.apply(block)
		}
	}
}

func (c *fakeChain) tip() chain.Block { return c.blocks[len(c.blocks)-1] }

func (c *fakeChain) BuildProposal(producer string, timestamp int64) chain.Block {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.built++
	tx := chain.Envelope{Payload: fmt.Appendf(nil, "tx %s %d", producer, c.built), PublicKey: []byte("k")}
	return chain.NewBlock(c.tip(), producer, timestamp, []chain.Envelope{tx})
}

func (c *fakeChain) CheckProposal(block chain.Block) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	tip := c.tip()
	if block.Height != tip.Height+1 || block.Previous != tip.Hash() {
		return fmt.Errorf("não encadeia")
	}
	return block.CheckShape()
}

func (c *fakeChain) Decide(block chain.Block) error {
	if err := c.apply(block); err != nil {
		return err
	}
	c.hub.mu.Lock()
	var others []*fakeChain
	for id, other := range c.hub.chains {
		if id != c.self && c.hub.linked(c.self, id) {
			others = append(others, other)
		}
	}
	c.hub.mu.Unlock()
	for _, other := range others {
		_ = other.apply(block)
	}
	return nil
}

func (c *fakeChain) apply(block chain.Block) error {
	c.mu.Lock()
	known := block.Height < uint64(len(c.blocks)) && c.blocks[block.Height].Hash() == block.Hash()
	c.mu.Unlock()
	if known {
		return nil
	}
	if err := c.validators.VerifyCommit(block); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tip := c.tip()
	switch {
	case block.Height <= tip.Height:
		if c.blocks[block.Height].Hash() != block.Hash() {
			panic(fmt.Sprintf("%s: dois blocos certificados na altura %d", c.self, block.Height))
		}
		return nil
	case block.Height != tip.Height+1 || block.Previous != tip.Hash():
		return fmt.Errorf("fora de ordem")
	}
	c.blocks = append(c.blocks, block)
	return nil
}

func (c *fakeChain) HasPending() bool { return true }

func (c *fakeChain) hashAt(height uint64) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if height >= uint64(len(c.blocks)) {
		return "", false
	}
	return c.blocks[height].Hash(), true
}

func (c *fakeChain) commitRounds() []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var rounds []int64
	for _, b := range c.blocks[1:] {
		rounds = append(rounds, b.Commit.Round)
	}
	return rounds
}

type net4 struct {
	hub        *hub
	ids        []string
	validators *ValidatorSet
	engines    map[string]*Engine
	cancels    map[string]context.CancelFunc
	wg         sync.WaitGroup
}

func newNet(t *testing.T, ids ...string) *net4 {
	t.Helper()
	validators, err := LabValidatorSet(ids)
	if err != nil {
		t.Fatal(err)
	}
	n := &net4{hub: newHub(), ids: ids, validators: validators,
		engines: map[string]*Engine{}, cancels: map[string]context.CancelFunc{}}
	for _, id := range ids {
		n.hub.inboxes[id] = make(chan p2p.Envelope, 10_000)
		n.hub.chains[id] = newFakeChain(id, n.hub, validators)
	}
	t.Cleanup(n.stopAll)
	return n
}

func (n *net4) start(t *testing.T, id string, behavior Behavior) {
	t.Helper()
	key, _ := LabKey(id)
	engine, err := New(id, n.validators, key, n.hub.chains[id], hubTransport{n.hub, id},
		fastOptions(), behavior, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	n.engines[id], n.cancels[id] = engine, cancel
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		engine.Run(ctx, n.hub.inboxes[id])
	}()
}

func (n *net4) stopAll() {
	for _, cancel := range n.cancels {
		cancel()
	}
	n.wg.Wait()
}

func (n *net4) height(id string) uint64 { return n.hub.chains[id].Height() }

func (n *net4) waitHeight(t *testing.T, target uint64, ids ...string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for _, id := range ids {
		for n.height(id) < target {
			if time.Now().After(deadline) {
				t.Fatalf("%s parou na altura %d; esperava %d", id, n.height(id), target)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
}

// sameChain confere a segurança: em toda altura que dois nós têm, o bloco é o mesmo.
func (n *net4) sameChain(t *testing.T, ids ...string) {
	t.Helper()
	for height := uint64(1); ; height++ {
		var seen string
		any := false
		for _, id := range ids {
			hash, ok := n.hub.chains[id].hashAt(height)
			if !ok {
				continue
			}
			any = true
			if seen == "" {
				seen = hash
			} else if hash != seen {
				t.Fatalf("altura %d: %s tem %s, outro nó tem %s", height, id, short(hash), short(seen))
			}
		}
		if !any {
			return
		}
	}
}

func TestQuatroHonestosDecidemOsMesmosBlocos(t *testing.T) {
	n := newNet(t, "n1", "n2", "n3", "n4")
	for _, id := range n.ids {
		n.start(t, id, Honest)
	}
	n.waitHeight(t, 6, n.ids...)
	n.sameChain(t, n.ids...)
}

func TestValidadorCaidoNaoParaARede(t *testing.T) {
	n := newNet(t, "n1", "n2", "n3", "n4")
	for _, id := range []string{"n1", "n2", "n3"} {
		n.start(t, id, Honest)
	}
	n.waitHeight(t, 6, "n1", "n2", "n3")
	n.sameChain(t, "n1", "n2", "n3")

	if !slices.ContainsFunc(n.hub.chains["n1"].commitRounds(), func(r int64) bool { return r > 0 }) {
		t.Error("nenhum bloco precisou de segunda rodada, mas n4 era proponente de algumas alturas")
	}
}

func TestSemQuorumNadaEDecididoAteOQuorumVoltar(t *testing.T) {
	n := newNet(t, "n1", "n2", "n3", "n4")
	n.start(t, "n1", Honest)
	n.start(t, "n2", Honest)

	time.Sleep(700 * time.Millisecond)
	if n.height("n1") != 0 || n.height("n2") != 0 {
		t.Fatal("dois de quatro validadores decidiram um bloco sem quórum")
	}

	n.start(t, "n3", Honest)
	n.waitHeight(t, 3, "n1", "n2", "n3")
	n.sameChain(t, "n1", "n2", "n3")
}

func TestEquivocadorNaoSeparaOsHonestos(t *testing.T) {
	n := newNet(t, "n1", "n2", "n3", "n4")
	for _, id := range []string{"n1", "n2", "n3"} {
		n.start(t, id, Honest)
	}
	n.start(t, "n4", Equivocate)

	n.waitHeight(t, 8, "n1", "n2", "n3")
	n.sameChain(t, n.ids...)

	var evidence int64
	for _, id := range []string{"n1", "n2", "n3"} {
		evidence += n.engines[id].Evidence()
	}
	if evidence == 0 {
		t.Error("os honestos não perceberam nenhuma equivocação de n4")
	}
}

func TestParticaoDoisContraDoisParaSemBifurcar(t *testing.T) {
	n := newNet(t, "n1", "n2", "n3", "n4")
	for _, id := range n.ids {
		n.start(t, id, Honest)
	}
	n.waitHeight(t, 2, n.ids...)

	for _, a := range []string{"n1", "n2"} {
		for _, b := range []string{"n3", "n4"} {
			n.hub.setCut(a, b, true)
		}
	}
	time.Sleep(300 * time.Millisecond) // deixa terminar o que já estava em voo
	frozen := map[string]uint64{}
	for _, id := range n.ids {
		frozen[id] = n.height(id)
	}
	time.Sleep(800 * time.Millisecond)
	for _, id := range n.ids {
		if n.height(id) != frozen[id] {
			t.Errorf("%s decidiu durante a partição (altura %d → %d): um lado sozinho não tem quórum",
				id, frozen[id], n.height(id))
		}
	}

	for _, a := range []string{"n1", "n2"} {
		for _, b := range []string{"n3", "n4"} {
			n.hub.setCut(a, b, false)
		}
	}
	top := max(frozen["n1"], frozen["n3"]) + 3
	n.waitHeight(t, top, n.ids...)
	n.sameChain(t, n.ids...)
}

func TestNoQueFicaDeForaAlcancaPelosBlocosCertificados(t *testing.T) {
	n := newNet(t, "n1", "n2", "n3", "n4")
	for _, id := range n.ids {
		n.start(t, id, Honest)
	}
	n.hub.setDown("n4", true)
	n.waitHeight(t, 4, "n1", "n2", "n3")
	n.hub.setDown("n4", false)
	n.waitHeight(t, n.height("n1")+2, n.ids...)
	n.sameChain(t, n.ids...)
}

func TestSilenciosoContaComoCaido(t *testing.T) {
	n := newNet(t, "n1", "n2", "n3", "n4")
	for _, id := range []string{"n1", "n2", "n3"} {
		n.start(t, id, Honest)
	}
	n.start(t, "n4", Silent)
	n.waitHeight(t, 5, "n1", "n2", "n3")
	n.sameChain(t, n.ids...)
}
