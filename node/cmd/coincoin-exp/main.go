// coincoin-exp gera carga contra a rede, mede a confirmação das transações e
// confere os invariantes da cadeia no fim (fase 8). As falhas (queda,
// partição, bizantino) são injetadas por fora, enquanto ele roda.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/SolFreire/Coincoin/node/internal/experiment"
	"github.com/SolFreire/Coincoin/node/internal/state"
)

func main() {
	nodes := flag.String("nodes", "http://127.0.0.1:8081,http://127.0.0.1:8082,http://127.0.0.1:8083,http://127.0.0.1:8084", "URLs das APIs, separadas por vírgula")
	label := flag.String("label", "base", "nome do experimento (vai no nome da pasta e no resumo)")
	out := flag.String("out", "../experiments/resultados", "pasta onde criar <label>-<data> com os resultados")
	workers := flag.Int("workers", 4, "clientes em laço fechado, cada um com a própria conta")
	duration := flag.Duration("duration", 30*time.Second, "tempo em que transações novas são enviadas")
	drain := flag.Duration("drain", 20*time.Second, "espera extra pelas transações em voo")
	amount := flag.Uint64("amount", 1, "CC por transferência")
	funding := flag.Uint64("funding", 10_000, "CC que a torneira manda a cada worker sem saldo")
	poll := flag.Duration("poll", 100*time.Millisecond, "intervalo entre consultas de GET /tx/{hash}")
	sample := flag.Duration("sample", 250*time.Millisecond, "intervalo entre leituras de /health")
	total := flag.Uint64("total", state.FaucetBalance, "soma esperada dos saldos (gênese padrão)")
	summary := flag.String("summary", "", "CSV onde acrescentar uma linha com os números desta rodada")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cfg := experiment.Config{
		Nodes: splitList(*nodes), Workers: *workers, Duration: *duration, Drain: *drain,
		Amount: *amount, Funding: *funding, Poll: *poll, Sample: *sample, Total: *total,
	}
	fmt.Printf("experimento %q: %d workers por %s contra %d nós\n", *label, cfg.Workers, cfg.Duration, len(cfg.Nodes))
	run, err := experiment.Execute(ctx, cfg, experiment.NewClient(2*time.Second))
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(2)
	}

	dir := filepath.Join(*out, fmt.Sprintf("%s-%s", *label, run.Start.Format("20060102-150405")))
	if err := experiment.Write(dir, *label, run); err != nil {
		fmt.Fprintln(os.Stderr, "erro ao gravar:", err)
		os.Exit(2)
	}
	fmt.Print(experiment.Markdown(*label, run))
	if *summary != "" {
		if err := experiment.AppendSummary(*summary, *label, run); err != nil {
			fmt.Fprintln(os.Stderr, "erro ao gravar o resumo:", err)
			os.Exit(2)
		}
	}
	fmt.Println("\nresultados em", dir)
	if experiment.Violated(run.Checks) {
		os.Exit(1)
	}
}

func splitList(text string) []string {
	var items []string
	for item := range strings.SplitSeq(text, ",") {
		if item = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(item), "/")); item != "" {
			items = append(items, item)
		}
	}
	return items
}
