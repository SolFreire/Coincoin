package consensus

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/p2p"
	"github.com/SolFreire/Coincoin/node/internal/wire"
)

// Chain é o que o consenso precisa da cadeia local. A réplica implementa.
type Chain interface {
	// Height é a altura do último bloco decidido e aplicado.
	Height() uint64
	// BuildProposal monta um bloco com as transações pendentes.
	BuildProposal(producer string, timestamp int64) chain.Block
	// CheckProposal diz se o bloco encadeia no topo e todas as transações valem.
	CheckProposal(block chain.Block) error
	// Decide grava e aplica um bloco decidido (com certificado) e o espalha.
	Decide(block chain.Block) error
	// HasPending diz se há transações esperando bloco.
	HasPending() bool
}

// Transport é a parte da camada p2p que o consenso usa.
type Transport interface {
	Send(peerID string, message wire.Message) error
	Peers() []p2p.PeerStatus
}

// Behavior troca o comportamento honesto por um bizantino, para experimentos.
type Behavior string

const (
	Honest Behavior = ""
	// Silent nunca envia nada de consenso (como um validador caído que ainda
	// acompanha a cadeia).
	Silent Behavior = "silent"
	// Equivocate diz coisas diferentes a pares diferentes: duas propostas na
	// mesma rodada e, em cada voto, o voto de verdade para metade dos pares e
	// o contrário para a outra metade.
	Equivocate Behavior = "equivocate"
)

// ParseBehavior aceita "", "silent" e "equivocate".
func ParseBehavior(text string) (Behavior, error) {
	switch b := Behavior(text); b {
	case Honest, Silent, Equivocate:
		return b, nil
	}
	return "", fmt.Errorf("comportamento desconhecido %q (use silent ou equivocate)", text)
}

// Options são os prazos do protocolo. Cada prazo cresce Delta por rodada:
// sob sincronia parcial, em algum momento o prazo passa da demora real da
// rede, e a partir daí uma rodada com proponente honesto decide.
type Options struct {
	TimeoutPropose      time.Duration
	TimeoutPrevote      time.Duration
	TimeoutPrecommit    time.Duration
	Delta               time.Duration
	RebroadcastInterval time.Duration
	IdleCheckInterval   time.Duration
	MaxClockDrift       time.Duration
	MaxRoundsAhead      int64
	MaxFuture           int
}

func DefaultOptions() Options {
	return Options{
		TimeoutPropose:      2 * time.Second,
		TimeoutPrevote:      1 * time.Second,
		TimeoutPrecommit:    1 * time.Second,
		Delta:               500 * time.Millisecond,
		RebroadcastInterval: 1 * time.Second,
		IdleCheckInterval:   100 * time.Millisecond,
		MaxClockDrift:       30 * time.Second,
		MaxRoundsAhead:      10,
		MaxFuture:           1000,
	}
}

type step int

const (
	stepPropose step = iota
	stepPrevote
	stepPrecommit
)

func (s step) String() string {
	return [...]string{"propose", "prevote", "precommit"}[s]
}

type timeout struct {
	height uint64
	round  int64
	step   step
}

// Engine é a máquina de estados do consenso. Tudo o que muda o estado dela
// acontece numa única goroutine (Run): mensagens, prazos e ticks chegam por
// canais e são tratados um de cada vez, sem lock.
type Engine struct {
	self       string
	validators *ValidatorSet
	key        *ecdsa.PrivateKey
	chain      Chain
	transport  Transport
	options    Options
	behavior   Behavior
	logger     *slog.Logger
	now        func() time.Time
	timeouts   chan timeout
	evidence   atomic.Int64

	// Estado da altura atual. Zerado a cada nova altura.
	height      uint64
	round       int64
	step        step
	started     bool
	lockedBlock *chain.Block
	lockedRound int64
	validBlock  *chain.Block
	validRound  int64
	proposals   map[int64]Proposal               // a primeira proposta de cada rodada: é nela que se vota
	proposed    map[int64]map[string]chain.Block // todos os blocos assinados pelo proponente, por rodada
	prevotes    map[int64]*voteSet
	precommits  map[int64]*voteSet
	senders     map[int64]map[string]bool // quem mandou algo em cada rodada
	once        map[string]bool           // regras do tipo "pela primeira vez"
	validity    map[string]error          // resultado de CheckProposal por hash
	mine        []wire.Message            // o que este nó enviou nesta altura
	decideError bool

	future []p2p.Envelope // mensagens da altura seguinte, para depois
}

// New cria o motor de consenso do validador self.
func New(self string, validators *ValidatorSet, key *ecdsa.PrivateKey, c Chain, transport Transport,
	options Options, behavior Behavior, logger *slog.Logger) (*Engine, error) {
	if !validators.Has(self) {
		return nil, fmt.Errorf("consenso: %q não está no conjunto de validadores %v", self, validators.IDs())
	}
	if public, _ := validators.key(self); !public.Equal(&key.PublicKey) {
		return nil, fmt.Errorf("consenso: a chave de %q não confere com a do conjunto", self)
	}
	if logger == nil {
		logger = slog.Default()
	}
	e := &Engine{
		self: self, validators: validators, key: key, chain: c, transport: transport,
		options: options, behavior: behavior, logger: logger, now: time.Now,
		timeouts: make(chan timeout, 64),
	}
	e.enterHeight(c.Height() + 1)
	return e, nil
}

// Evidence conta as equivocações vistas (duas mensagens assinadas e
// conflitantes do mesmo validador na mesma altura, rodada e etapa).
func (e *Engine) Evidence() int64 { return e.evidence.Load() }

// Run trata mensagens e prazos até ctx ser cancelado ou inbox fechar.
func (e *Engine) Run(ctx context.Context, inbox <-chan p2p.Envelope) {
	idle := time.NewTicker(e.options.IdleCheckInterval)
	defer idle.Stop()
	resend := time.NewTicker(e.options.RebroadcastInterval)
	defer resend.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case received, ok := <-inbox:
			if !ok {
				return
			}
			e.catchUp()
			e.handle(received)
		case t := <-e.timeouts:
			e.catchUp()
			e.onTimeout(t)
		case <-idle.C:
			e.catchUp()
			if !e.started && e.chain.HasPending() {
				e.start()
			}
		case <-resend.C:
			e.catchUp()
			e.rebroadcast()
			if e.decideError {
				e.decideError = false
				e.evaluate()
			}
		}
	}
}

// enterHeight zera o estado para decidir a altura h.
func (e *Engine) enterHeight(h uint64) {
	e.height, e.round, e.step, e.started = h, 0, stepPropose, false
	e.lockedBlock, e.lockedRound = nil, -1
	e.validBlock, e.validRound = nil, -1
	e.proposals = map[int64]Proposal{}
	e.proposed = map[int64]map[string]chain.Block{}
	e.prevotes = map[int64]*voteSet{}
	e.precommits = map[int64]*voteSet{}
	e.senders = map[int64]map[string]bool{}
	e.once = map[string]bool{}
	e.validity = map[string]error{}
	e.mine = nil
	e.decideError = false

	pending := e.future
	e.future = nil
	for _, received := range pending {
		e.handle(received)
	}
}

// catchUp acompanha a cadeia quando um bloco decidido chegou pela
// sincronização (este nó perdeu os votos, mas recebeu o bloco certificado).
func (e *Engine) catchUp() {
	if h := e.chain.Height(); h >= e.height {
		e.logger.Info("altura alcançada pela sincronização", "altura", h)
		e.enterHeight(h + 1)
	}
}

// start sai da espera: só se começa uma altura quando há transação pendente
// ou quando outro validador já começou. Sem isso, a cadeia teria um bloco
// vazio a cada poucos segundos.
func (e *Engine) start() {
	if e.started {
		return
	}
	e.started = true
	e.startRound(0)
}

func (e *Engine) startRound(r int64) {
	e.round, e.step = r, stepPropose
	if r > 0 {
		e.logger.Info("nova rodada", "altura", e.height, "rodada", r, "proponente", e.validators.Proposer(e.height, r))
	}
	if e.validators.Proposer(e.height, r) == e.self {
		e.propose()
	} else {
		e.schedule(stepPropose, e.options.TimeoutPropose)
	}
	e.evaluate()
}

func (e *Engine) propose() {
	block, validRound := e.validBlock, e.validRound
	if block == nil {
		built := e.chain.BuildProposal(e.self, e.now().Unix())
		if len(built.Txs) == 0 {
			// Nada a propor: os outros esgotam o prazo e a vez passa adiante.
			e.schedule(stepPropose, e.options.TimeoutPropose)
			return
		}
		block = &built
	}
	proposal, err := NewProposal(e.key, e.self, e.round, validRound, *block)
	if err != nil {
		e.logger.Error("não foi possível assinar a proposta", "erro", err)
		return
	}
	e.logger.Info("proposta enviada", "altura", e.height, "rodada", e.round,
		"bloco", short(proposal.Block.Hash()), "transações", len(block.Txs))
	e.storeProposal(proposal)
	if e.behavior == Equivocate {
		e.equivocateProposal(proposal)
		return
	}
	e.broadcastOwn(TypeProposal, proposal)
}

func (e *Engine) schedule(s step, base time.Duration) {
	t := timeout{height: e.height, round: e.round, step: s}
	wait := base + time.Duration(e.round)*e.options.Delta
	time.AfterFunc(wait, func() {
		select {
		case e.timeouts <- t:
		default: // canal cheio: o motor está parado ou atrasado; o prazo se perde
		}
	})
}

func (e *Engine) onTimeout(t timeout) {
	if t.height != e.height || t.round != e.round {
		return
	}
	switch {
	case t.step == stepPropose && e.step == stepPropose:
		e.logger.Info("prazo da proposta esgotado", "altura", e.height, "rodada", e.round,
			"proponente", e.validators.Proposer(e.height, e.round))
		e.castVote(TypePrevote, "")
	case t.step == stepPrevote && e.step == stepPrevote:
		e.castVote(TypePrecommit, "")
	case t.step == stepPrecommit:
		e.startRound(e.round + 1)
		return
	}
	e.evaluate()
}

// handle confere uma mensagem recebida e, se for nova e válida, a guarda,
// repassa aos outros pares e reavalia as regras.
func (e *Engine) handle(received p2p.Envelope) {
	var height uint64
	var round int64
	var signer string
	var added bool

	switch received.Message.Type {
	case TypeProposal:
		var p Proposal
		if err := json.Unmarshal(received.Message.Payload, &p); err != nil {
			return
		}
		height, round, signer = p.Height, p.Round, p.Validator
		if !e.relevant(received, height, round) {
			return
		}
		if err := e.validators.VerifyProposal(p); err != nil {
			e.logger.Warn("proposta recusada", "de", received.From, "erro", err)
			return
		}
		added = e.storeProposal(p)
	case TypePrevote, TypePrecommit:
		var v Vote
		if err := json.Unmarshal(received.Message.Payload, &v); err != nil || v.Type != received.Message.Type {
			return
		}
		height, round, signer = v.Height, v.Round, v.Validator
		if !e.relevant(received, height, round) {
			return
		}
		if err := e.validators.VerifyVote(v); err != nil {
			e.logger.Warn("voto recusado", "de", received.From, "erro", err)
			return
		}
		added = e.storeVote(v)
	default:
		return
	}
	if !added {
		return
	}
	e.relay(received, signer)
	if e.senders[round] == nil {
		e.senders[round] = map[string]bool{}
	}
	e.senders[round][signer] = true
	if !e.started {
		e.start()
	}
	e.evaluate()
}

// relevant separa o que é desta altura; guarda o da seguinte para depois.
func (e *Engine) relevant(received p2p.Envelope, height uint64, round int64) bool {
	switch {
	case height == e.height+1:
		if len(e.future) < e.options.MaxFuture {
			e.future = append(e.future, received)
		}
		return false
	case height != e.height:
		return false
	case round < 0 || round > e.round+e.options.MaxRoundsAhead:
		return false
	}
	return true
}

// storeProposal guarda a proposta. Uma segunda proposta diferente na mesma
// rodada é equivocação do proponente: não muda o voto deste nó (que vale para
// a primeira), mas o bloco fica guardado, porque os outros podem decidi-lo.
func (e *Engine) storeProposal(p Proposal) bool {
	hash := p.Block.Hash()
	if e.proposed[p.Round] == nil {
		e.proposed[p.Round] = map[string]chain.Block{}
	}
	if _, seen := e.proposed[p.Round][hash]; seen {
		return false
	}
	e.proposed[p.Round][hash] = p.Block
	if first, ok := e.proposals[p.Round]; ok {
		e.reportEquivocation(TypeProposal, p.Validator, p.Round, first.Block.Hash(), hash)
		return true
	}
	e.proposals[p.Round] = p
	return true
}

func (e *Engine) storeVote(v Vote) bool {
	sets := e.prevotes
	if v.Type == TypePrecommit {
		sets = e.precommits
	}
	if sets[v.Round] == nil {
		sets[v.Round] = newVoteSet()
	}
	added, conflict := sets[v.Round].add(v)
	if conflict != nil {
		e.reportEquivocation(v.Type, v.Validator, v.Round, conflict.BlockHash, v.BlockHash)
	}
	return added
}

func (e *Engine) reportEquivocation(kind, validator string, round int64, first, second string) {
	e.evidence.Add(1)
	e.logger.Warn("equivocação detectada: duas mensagens assinadas e conflitantes",
		"validador", validator, "tipo", kind, "altura", e.height, "rodada", round,
		"primeira", short(first), "segunda", short(second))
}

// evaluate aplica as regras do Tendermint (algoritmo 1 do artigo) até nenhuma
// mudar mais nada. Os comentários citam as linhas do algoritmo.
func (e *Engine) evaluate() {
	for e.started && e.evaluateOnce() {
	}
}

func (e *Engine) evaluateOnce() bool {
	h, r, q := e.height, e.round, e.validators.Quorum()

	// Linhas 49–54: um bloco com 2f+1 precommits em qualquer rodada está
	// decidido. Basta ter a proposta desse bloco para aplicá-lo.
	if !e.decideError {
		for round, set := range e.precommits {
			hash, ok := set.quorumBlock(q)
			if !ok {
				continue
			}
			block, have := e.proposedBlock(hash)
			if !have || e.valid(block) != nil {
				continue // sem a proposta, o bloco chega pela sincronização
			}
			e.decide(block, round, set)
			return true
		}
	}

	// Linhas 55–56: f+1 validadores numa rodada à frente garantem que pelo
	// menos um honesto já está lá; ir junto não depende de ninguém mentir.
	for round, who := range e.senders {
		if round > r && len(who) >= e.validators.MaxFaulty()+1 {
			e.startRound(round)
			return true
		}
	}

	proposal, haveProposal := e.proposals[r]

	if e.step == stepPropose && haveProposal {
		hash := proposal.Block.Hash()
		switch vr := proposal.ValidRound; {
		case vr == -1:
			// Linhas 22–27: proposta nova. Voto nela se for válida e se não
			// estou travado em outro bloco.
			if e.valid(proposal.Block) == nil && (e.lockedRound == -1 || e.lockedHash() == hash) {
				e.castVote(TypePrevote, hash)
			} else {
				e.castVote(TypePrevote, "")
			}
			return true
		case vr < r && e.prevoteCount(vr, hash) >= q:
			// Linhas 28–33: proposta de um bloco que já teve 2f+1 prevotes na
			// rodada vr. Posso destravar se travei antes de vr.
			if e.valid(proposal.Block) == nil && (e.lockedRound <= vr || e.lockedHash() == hash) {
				e.castVote(TypePrevote, hash)
			} else {
				e.castVote(TypePrevote, "")
			}
			return true
		}
	}

	prevotes := e.prevotes[r]
	if e.step == stepPrevote && prevotes != nil && prevotes.total() >= q && e.first(fmt.Sprintf("prevote-timeout/%d", r)) {
		// Linhas 34–35: 2f+1 prevotes quaisquer: dá mais um prazo para fechar.
		e.schedule(stepPrevote, e.options.TimeoutPrevote)
	}

	if e.step >= stepPrevote && prevotes != nil {
		hash, ok := prevotes.quorumBlock(q)
		block, proposed := e.proposed[r][hash]
		if ok && proposed && e.valid(block) == nil && e.first(fmt.Sprintf("lock/%d", r)) {
			// Linhas 36–43: 2f+1 prevotes num bloco proposto nesta rodada.
			// Travo nele e faço o precommit; quem já passou do prevote só
			// registra o bloco como válido.
			if e.step == stepPrevote {
				e.lockedBlock, e.lockedRound = &block, r
				e.logger.Info("travado no bloco", "altura", h, "rodada", r, "bloco", short(hash))
				e.castVote(TypePrecommit, hash)
			}
			e.validBlock, e.validRound = &block, r
			return true
		}
	}

	if e.step == stepPrevote && prevotes != nil && prevotes.count("") >= q {
		// Linhas 44–46: 2f+1 prevotes nil: esta rodada não vai dar bloco.
		e.castVote(TypePrecommit, "")
		return true
	}

	if precommits := e.precommits[r]; precommits != nil && precommits.total() >= q && e.first(fmt.Sprintf("precommit-timeout/%d", r)) {
		// Linhas 47–48: 2f+1 precommits quaisquer, sem decisão: prazo e próxima rodada.
		e.schedule(stepPrecommit, e.options.TimeoutPrecommit)
	}
	return false
}

// proposedBlock procura, entre os blocos propostos nesta altura, o do hash dado.
func (e *Engine) proposedBlock(hash string) (chain.Block, bool) {
	for _, blocks := range e.proposed {
		if block, ok := blocks[hash]; ok {
			return block, true
		}
	}
	return chain.Block{}, false
}

func (e *Engine) first(key string) bool {
	if e.once[key] {
		return false
	}
	e.once[key] = true
	return true
}

func (e *Engine) lockedHash() string {
	if e.lockedBlock == nil {
		return ""
	}
	return e.lockedBlock.Hash()
}

func (e *Engine) prevoteCount(round int64, hash string) int {
	if set := e.prevotes[round]; set != nil {
		return set.count(hash)
	}
	return 0
}

// valid é a regra de validade de um bloco proposto. O horário é conferido só
// aqui, no voto: um bloco já decidido é aceito pelo certificado, sem depender
// do relógio de quem o recebe depois.
func (e *Engine) valid(block chain.Block) error {
	hash := block.Hash()
	err, known := e.validity[hash]
	if !known {
		switch {
		case block.Height != e.height:
			err = fmt.Errorf("altura %d, esperada %d", block.Height, e.height)
		case !e.validators.Has(block.Producer):
			err = fmt.Errorf("produtor %q não é validador", block.Producer)
		default:
			err = e.chain.CheckProposal(block)
		}
		e.validity[hash] = err
	}
	if err != nil {
		return err
	}
	if limit := e.now().Add(e.options.MaxClockDrift).Unix(); block.Timestamp > limit {
		return fmt.Errorf("horário %d no futuro", block.Timestamp)
	}
	return nil
}

func (e *Engine) castVote(kind, hash string) {
	if kind == TypePrevote {
		e.step = stepPrevote
	} else {
		e.step = stepPrecommit
	}
	vote, err := NewVote(e.key, e.self, kind, e.height, e.round, hash)
	if err != nil {
		e.logger.Error("não foi possível assinar o voto", "erro", err)
		return
	}
	e.storeVote(vote)
	e.markSender(e.round)
	if e.behavior == Equivocate {
		e.equivocateVote(vote)
		return
	}
	e.broadcastOwn(kind, vote)
}

func (e *Engine) markSender(round int64) {
	if e.senders[round] == nil {
		e.senders[round] = map[string]bool{}
	}
	e.senders[round][e.self] = true
}

func (e *Engine) decide(block chain.Block, round int64, set *voteSet) {
	signatures := set.signatures(block.Hash())
	ids := slices.Sorted(maps.Keys(signatures))
	commit := &chain.Commit{Round: round}
	for _, id := range ids {
		commit.Signatures = append(commit.Signatures, chain.CommitSig{Validator: id, Signature: signatures[id]})
	}
	block.Commit = commit
	if err := e.validators.VerifyCommit(block); err != nil {
		e.logger.Error("certificado montado não confere", "erro", err)
		e.decideError = true
		return
	}
	if err := e.chain.Decide(block); err != nil {
		e.logger.Error("bloco decidido não foi aplicado; nova tentativa em seguida", "altura", block.Height, "erro", err)
		e.decideError = true
		return
	}
	e.logger.Info("bloco decidido", "altura", block.Height, "rodada", round, "bloco", short(block.Hash()),
		"transações", len(block.Txs), "precommits", len(ids))
	e.enterHeight(e.chain.Height() + 1)
}

// broadcastOwn envia uma mensagem deste nó a todos e a guarda para reenvio.
func (e *Engine) broadcastOwn(kind string, body any) {
	if e.behavior == Silent {
		return
	}
	message, ok := encode(kind, body)
	if !ok {
		return
	}
	e.mine = append(e.mine, message)
	for _, id := range e.connected() {
		_ = e.transport.Send(id, message)
	}
}

// relay repassa uma mensagem nova de outro validador. Assim um voto contorna
// uma ligação cortada, e duas versões de um equivocador acabam se encontrando.
func (e *Engine) relay(received p2p.Envelope, signer string) {
	if e.behavior == Silent {
		return
	}
	for _, id := range e.connected() {
		if id != received.From && id != signer {
			_ = e.transport.Send(id, received.Message)
		}
	}
}

// rebroadcast reenvia o que este nó disse nesta altura: um par que estava
// desconectado na hora recebe agora (a camada p2p não guarda nada).
func (e *Engine) rebroadcast() {
	if e.behavior == Silent || e.behavior == Equivocate {
		return
	}
	for _, message := range e.mine {
		for _, id := range e.connected() {
			_ = e.transport.Send(id, message)
		}
	}
}

func (e *Engine) connected() []string {
	var ids []string
	for _, status := range e.transport.Peers() {
		if status.State != p2p.Disconnected {
			ids = append(ids, status.ID)
		}
	}
	return ids
}

// equivocateProposal manda uma proposta a metade dos pares e outra, com
// horário diferente (logo outro hash), à outra metade.
func (e *Engine) equivocateProposal(p Proposal) {
	other := p.Block
	other.Timestamp++
	twin, err := NewProposal(e.key, e.self, p.Round, p.ValidRound, other)
	if err != nil {
		return
	}
	e.logger.Warn("BIZANTINO: duas propostas na mesma rodada", "altura", e.height, "rodada", e.round,
		"a", short(p.Block.Hash()), "b", short(twin.Block.Hash()))
	e.split(TypeProposal, p, twin)
}

// equivocateVote vota de verdade para metade dos pares e o oposto (nil, ou o
// bloco da proposta, se o voto era nil) para a outra metade.
func (e *Engine) equivocateVote(v Vote) {
	opposite := ""
	if v.BlockHash == "" {
		if p, ok := e.proposals[v.Round]; ok {
			opposite = p.Block.Hash()
		}
	}
	twin, err := NewVote(e.key, e.self, v.Type, v.Height, v.Round, opposite)
	if err != nil || twin.BlockHash == v.BlockHash {
		e.broadcastOwn(v.Type, v)
		return
	}
	e.split(v.Type, v, twin)
}

func (e *Engine) split(kind string, a, b any) {
	first, ok1 := encode(kind, a)
	second, ok2 := encode(kind, b)
	if !ok1 || !ok2 {
		return
	}
	for i, id := range e.connected() {
		message := first
		if i%2 == 1 {
			message = second
		}
		_ = e.transport.Send(id, message)
	}
}

func encode(kind string, body any) (wire.Message, bool) {
	payload, err := json.Marshal(body)
	if err != nil {
		return wire.Message{}, false
	}
	return wire.Message{Type: kind, Payload: payload}, true
}

func short(hash string) string {
	if hash == "" {
		return "nil"
	}
	return hash[:min(8, len(hash))]
}
