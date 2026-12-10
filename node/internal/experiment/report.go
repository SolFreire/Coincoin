package experiment

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Write grava txs.csv, alturas.csv e resumo.md em dir. Os tempos dos CSVs são
// milissegundos desde o início da carga.
func Write(dir, label string, run *Run) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeTxs(filepath.Join(dir, "txs.csv"), run); err != nil {
		return err
	}
	if err := writeHeights(filepath.Join(dir, "alturas.csv"), run); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "resumo.md"), []byte(Markdown(label, run)), 0o644)
}

func millis(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) }

func writeTxs(path string, run *Run) error {
	rows := [][]string{{"worker", "hash", "nonce", "enviada_ms", "concluida_ms", "latencia_ms", "resultado", "detalhe", "altura", "tentativas", "no"}}
	for _, r := range run.Records {
		done, latency, height := "", "", ""
		if !r.Done.IsZero() {
			done, latency = millis(r.Done.Sub(run.Start)), millis(r.Latency())
		}
		if r.Outcome == Confirmed {
			height = strconv.FormatUint(r.Height, 10)
		}
		rows = append(rows, []string{
			strconv.Itoa(r.Worker), r.Hash, strconv.FormatUint(r.Nonce, 10), millis(r.Sent.Sub(run.Start)),
			done, latency, r.Outcome, r.Detail, height, strconv.Itoa(r.Attempts), r.Node,
		})
	}
	return writeCSV(path, rows)
}

func writeHeights(path string, run *Run) error {
	rows := [][]string{{"t_ms", "no", "no_ar", "altura", "status"}}
	for _, s := range run.Samples {
		rows = append(rows, []string{
			millis(s.At.Sub(run.Start)), s.Node, strconv.FormatBool(s.Up), strconv.FormatUint(s.Height, 10), s.Status,
		})
	}
	return writeCSV(path, rows)
}

func writeCSV(path string, rows [][]string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	writer := csv.NewWriter(file)
	if err := writer.WriteAll(rows); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func Markdown(label string, run *Run) string {
	s := Summarize(run)
	var b strings.Builder
	cfg := run.Config
	fmt.Fprintf(&b, "# Experimento: %s\n\n", label)
	fmt.Fprintf(&b, "- Início: %s (unix ms %d; os tempos dos CSVs contam daqui)\n", run.Start.Format(time.RFC3339), run.Start.UnixMilli())
	fmt.Fprintf(&b, "- Nós: %s\n", strings.Join(cfg.Nodes, ", "))
	fmt.Fprintf(&b, "- Carga: %d workers em laço fechado, %s de carga + até %s de espera, %d CC por transferência\n\n",
		cfg.Workers, cfg.Duration, cfg.Drain, cfg.Amount)

	b.WriteString("## Transações\n\n| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |\n|---|---|---|---|---|---|\n")
	fmt.Fprintf(&b, "| %d | %d | %d | %d | %d | %.2f |\n\n", s.Sent, s.Confirmed, s.Failed, s.Refused, s.Unconfirmed, s.PerSecond)

	b.WriteString("## Latência de confirmação (envio → confirmada)\n\n| p50 | p95 | máxima |\n|---|---|---|\n")
	fmt.Fprintf(&b, "| %s | %s | %s |\n\n", round(s.P50), round(s.P95), round(s.Max))

	b.WriteString("## Vivacidade\n\n")
	fmt.Fprintf(&b, "- Blocos durante o experimento: %d\n", s.Blocks)
	fmt.Fprintf(&b, "- Maior tempo sem bloco novo durante a carga: %s (a partir de %s)\n\n", round(s.LongestStall), round(s.StallFrom))

	b.WriteString("## Conferência\n\n| Verificação | Resultado | Detalhe |\n|---|---|---|\n")
	for _, check := range run.Checks {
		result := "ok"
		switch {
		case !check.OK && check.Invariant:
			result = "**VIOLADA**"
		case !check.OK:
			result = "atenção"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", check.Name, result, check.Detail)
	}
	b.WriteString("\nA conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.\n")
	return b.String()
}

func round(d time.Duration) time.Duration { return d.Round(time.Millisecond) }

// AppendSummary acrescenta uma linha com os números da rodada a um CSV
// compartilhado por várias rodadas (cria o arquivo com cabeçalho se faltar).
func AppendSummary(path, label string, run *Run) error {
	s := Summarize(run)
	_, err := os.Stat(path)
	fresh := os.IsNotExist(err)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	writer := csv.NewWriter(file)
	if fresh {
		_ = writer.Write([]string{"rotulo", "workers", "duracao_s", "enviadas", "confirmadas", "falharam", "recusadas",
			"sem_confirmacao", "confirmadas_por_s", "p50_ms", "p95_ms", "max_ms", "blocos", "maior_parada_ms", "invariantes"})
	}
	invariants := "ok"
	if Violated(run.Checks) {
		invariants = "VIOLADO"
	}
	_ = writer.Write([]string{
		label, strconv.Itoa(run.Config.Workers), strconv.FormatFloat(run.LoadEnd.Sub(run.Start).Seconds(), 'f', 1, 64),
		strconv.Itoa(s.Sent), strconv.Itoa(s.Confirmed), strconv.Itoa(s.Failed), strconv.Itoa(s.Refused),
		strconv.Itoa(s.Unconfirmed), strconv.FormatFloat(s.PerSecond, 'f', 2, 64),
		millis(s.P50), millis(s.P95), millis(s.Max), strconv.FormatUint(s.Blocks, 10), millis(s.LongestStall), invariants,
	})
	writer.Flush()
	if err := writer.Error(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// Violated diz se algum invariante falhou.
func Violated(checks []Check) bool {
	for _, check := range checks {
		if check.Invariant && !check.OK {
			return true
		}
	}
	return false
}
