package experiment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/chain"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

const (
	Confirmed   = "confirmada"
	Failed      = "falhou"
	Refused     = "recusada"
	Unconfirmed = "sem confirmação"
)

type Config struct {
	Nodes   []string
	Workers int
	// Duration é o tempo em que os workers começam transações novas; Drain é
	// quanto se espera, depois disso, pelas que ainda estão em voo.
	Duration time.Duration
	Drain    time.Duration
	Amount   uint64
	Funding  uint64
	Poll     time.Duration
	Sample   time.Duration
	// Total é a soma esperada dos saldos das contas do experimento.
	Total uint64
}

type TxRecord struct {
	Worker   int
	Hash     string
	Nonce    uint64
	Sent     time.Time
	Done     time.Time
	Outcome  string
	Detail   string
	Height   uint64
	Attempts int
	Node     string
}

func (r TxRecord) Latency() time.Duration {
	if r.Done.IsZero() {
		return 0
	}
	return r.Done.Sub(r.Sent)
}

type Run struct {
	Config   Config
	Start    time.Time
	LoadEnd  time.Time
	End      time.Time
	Funding  []TxRecord
	Records  []TxRecord
	Samples  []HeightSample
	Accounts []string
	Final    Final
	Checks   []Check
}

func SenderSeed(i int) string    { return fmt.Sprintf("coincoin/exp/remetente/%d", i) }
func RecipientSeed(i int) string { return fmt.Sprintf("coincoin/exp/destino/%d", i) }

type runner struct {
	cfg        Config
	client     *Client
	faucet     Wallet
	senders    []Wallet
	recipients []Wallet

	mu      sync.Mutex
	records []TxRecord
}

// Execute faz uma rodada completa: abastece as contas dos workers, gera carga
// por cfg.Duration, espera as transações em voo, coleta as cadeias e confere
// os invariantes.
func Execute(ctx context.Context, cfg Config, client *Client) (*Run, error) {
	if len(cfg.Nodes) == 0 || cfg.Workers < 1 {
		return nil, errors.New("é preciso pelo menos um nó e um worker")
	}
	r := &runner{cfg: cfg, client: client}
	var err error
	if r.faucet, err = NewWallet(state.FaucetSeed); err != nil {
		return nil, err
	}
	for i := range cfg.Workers {
		sender, err := NewWallet(SenderSeed(i))
		if err != nil {
			return nil, err
		}
		recipient, err := NewWallet(RecipientSeed(i))
		if err != nil {
			return nil, err
		}
		r.senders = append(r.senders, sender)
		r.recipients = append(r.recipients, recipient)
	}

	run := &Run{Config: cfg, Accounts: r.accounts()}
	funding, err := r.fund(ctx)
	run.Funding = funding
	if err != nil {
		return run, err
	}

	run.Start = time.Now()
	sampleCtx, stopSampling := context.WithCancel(ctx)
	sampled := make(chan []HeightSample, 1)
	go func() { sampled <- Sample(sampleCtx, client, cfg.Nodes, cfg.Sample) }()

	loadCtx, stopLoad := context.WithTimeout(ctx, cfg.Duration)
	drainCtx, stopDrain := context.WithTimeout(ctx, cfg.Duration+cfg.Drain)
	var workers sync.WaitGroup
	for i := range cfg.Workers {
		workers.Go(func() { r.worker(loadCtx, drainCtx, i) })
	}
	<-loadCtx.Done()
	run.LoadEnd = time.Now()
	workers.Wait()
	stopLoad()
	stopDrain()

	run.Final = Collect(ctx, client, cfg.Nodes, run.Accounts, cfg.Poll)
	stopSampling()
	run.Samples = <-sampled
	run.End = time.Now()
	run.Records = r.records
	run.Checks = Verify(run, cfg.Total)
	return run, nil
}

func (r *runner) accounts() []string {
	addresses := []string{r.faucet.Address}
	for i := range r.senders {
		addresses = append(addresses, r.senders[i].Address, r.recipients[i].Address)
	}
	return addresses
}

func (r *runner) fund(ctx context.Context) ([]TxRecord, error) {
	need := r.cfg.Funding
	var missing []int
	for i, sender := range r.senders {
		account, _, err := r.account(ctx, sender.Address)
		if err != nil {
			return nil, err
		}
		if account.Balance < need/2 {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		return nil, nil
	}
	faucet, _, err := r.account(ctx, r.faucet.Address)
	if err != nil {
		return nil, err
	}

	fundCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	records := make([]TxRecord, len(missing))
	var wait sync.WaitGroup
	for k, i := range missing {
		envelope, hash, err := r.faucet.Transfer(r.senders[i].Address, need, faucet.NextNonce+uint64(k))
		if err != nil {
			return nil, err
		}
		wait.Go(func() { records[k] = r.track(fundCtx, -1, envelope, hash, 0) })
	}
	wait.Wait()
	for _, record := range records {
		if record.Outcome != Confirmed {
			return records, fmt.Errorf("abastecimento não confirmou (%s %s): a rede está decidindo blocos?", record.Outcome, record.Detail)
		}
	}
	return records, nil
}

func (r *runner) account(ctx context.Context, address string) (Account, string, error) {
	var last error
	for _, node := range r.cfg.Nodes {
		account, err := r.client.Account(ctx, node, address)
		if err == nil {
			return account, node, nil
		}
		last = err
	}
	return Account{}, "", fmt.Errorf("nenhum nó respondeu /accounts: %w", last)
}

func (r *runner) worker(loadCtx, drainCtx context.Context, i int) {
	account, _, err := r.account(loadCtx, r.senders[i].Address)
	if err != nil {
		return
	}
	nonce := account.NextNonce
	start := i % len(r.cfg.Nodes)
	for loadCtx.Err() == nil {
		envelope, hash, err := r.senders[i].Transfer(r.recipients[i].Address, r.cfg.Amount, nonce)
		if err != nil {
			return
		}
		record := r.track(drainCtx, i, envelope, hash, start)
		record.Nonce = nonce
		if found := slices.Index(r.cfg.Nodes, record.Node); found >= 0 {
			start = found
		}
		r.mu.Lock()
		r.records = append(r.records, record)
		r.mu.Unlock()
		if record.Outcome != Confirmed && record.Outcome != Failed {
			return
		}
		nonce++
	}
}

// track envia o envelope e espera o resultado. Qualquer falha de rede leva ao
// próximo nó; um nó que não conhece a transação recebe os mesmos bytes de novo.
// Só é seguro porque o envio é idempotente pelo hash.
func (r *runner) track(ctx context.Context, worker int, envelope chain.Envelope, hash string, start int) TxRecord {
	record := TxRecord{Worker: worker, Hash: hash, Sent: time.Now()}
	nodes := r.cfg.Nodes
	node := start
	submitted := false
	for {
		if ctx.Err() != nil {
			record.Outcome = Unconfirmed
			return record
		}
		if !submitted {
			record.Attempts++
			_, err := r.client.Submit(ctx, nodes[node], envelope)
			var rejected *RejectedError
			switch {
			case err == nil:
				submitted = true
			case errors.As(err, &rejected) && rejected.Definitive():
				record.Outcome, record.Detail, record.Done = Refused, rejected.Code, time.Now()
				return record
			default:
				node = (node + 1) % len(nodes)
				sleep(ctx, r.cfg.Poll)
				continue
			}
		}

		status, err := r.client.Status(ctx, nodes[node], hash)
		switch {
		case err == nil && status.Status == "confirmed" && status.Height != nil:
			record.Outcome, record.Height, record.Node, record.Done = Confirmed, *status.Height, nodes[node], time.Now()
			return record
		case err == nil && status.Status == "failed":
			record.Outcome, record.Node, record.Done = Failed, nodes[node], time.Now()
			if status.FailureCode != nil {
				record.Detail = *status.FailureCode
			}
			return record
		case err == nil:
		case isNotFound(err):
			submitted = false
		default:
			node = (node + 1) % len(nodes)
		}
		sleep(ctx, r.cfg.Poll)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
