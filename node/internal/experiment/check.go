package experiment

import (
	"fmt"
	"slices"
	"time"
)

type Check struct {
	Name   string
	OK     bool
	Detail string
	// Invariant separa o que a rede promete (falhar é bug) do que só
	// descreve a coleta.
	Invariant bool
}

func Verify(run *Run, total uint64) []Check {
	up := upNodes(run.Final)
	return []Check{
		collection(run.Final),
		Agreement(up),
		NoDuplicates(up),
		RecordsInChain(run.Records, up),
		Conservation(up, total),
	}
}

func upNodes(final Final) []NodeFinal {
	var up []NodeFinal
	for _, node := range final.Nodes {
		if node.Up && node.Err == "" {
			up = append(up, node)
		}
	}
	return up
}

func collection(final Final) Check {
	check := Check{Name: "Coleta", OK: final.Settled}
	var notes []string
	for _, node := range final.Nodes {
		if node.Err != "" {
			notes = append(notes, fmt.Sprintf("%s: %s (não conferido)", node.Node, node.Err))
		}
	}
	if !final.Settled {
		notes = append(notes, "os nós não chegaram à mesma altura em 30 s; conferido o prefixo comum")
	}
	if len(notes) == 0 {
		check.Detail = "todos os nós na mesma altura"
	} else {
		check.OK = false
		check.Detail = fmt.Sprint(notes)
	}
	return check
}

// Agreement: em cada altura, todo nó que tem o bloco tem o mesmo hash.
func Agreement(nodes []NodeFinal) Check {
	check := Check{Name: "Acordo (mesmo bloco em cada altura)", OK: true, Invariant: true}
	if len(nodes) < 2 {
		check.Detail = "menos de dois nós para comparar"
		return check
	}
	var top uint64
	for _, node := range nodes {
		top = max(top, node.Height)
	}
	compared := 0
	for height := uint64(1); height <= top; height++ {
		first := ""
		for _, node := range nodes {
			block, ok := node.Blocks[height]
			if !ok {
				continue
			}
			if first == "" {
				first = block.Hash
				continue
			}
			if block.Hash != first {
				check.OK = false
				check.Detail = fmt.Sprintf("altura %d: %s em um nó, %s em %s", height, short(first), short(block.Hash), node.Node)
				return check
			}
			compared++
		}
	}
	check.Detail = fmt.Sprintf("%d alturas, %d comparações", top, compared)
	return check
}

// NoDuplicates: nenhuma transação aparece duas vezes na cadeia de um nó.
func NoDuplicates(nodes []NodeFinal) Check {
	check := Check{Name: "Sem duplicação", OK: true, Invariant: true}
	total := 0
	for _, node := range nodes {
		seen := map[string]uint64{}
		for _, height := range sortedHeights(node.Blocks) {
			for _, hash := range node.Blocks[height].Txs {
				if previous, ok := seen[hash]; ok {
					check.OK = false
					check.Detail = fmt.Sprintf("%s: transação %s nas alturas %d e %d", node.Node, short(hash), previous, height)
					return check
				}
				seen[hash] = height
			}
		}
		total = max(total, len(seen))
	}
	check.Detail = fmt.Sprintf("%d transações distintas", total)
	return check
}

// RecordsInChain: toda transação que o cliente viu confirmada está na cadeia,
// na altura informada, em todos os nós que chegaram lá.
func RecordsInChain(records []TxRecord, nodes []NodeFinal) Check {
	check := Check{Name: "Confirmadas estão na cadeia", OK: true, Invariant: true}
	confirmed := 0
	for _, record := range records {
		if record.Outcome != Confirmed {
			continue
		}
		confirmed++
		for _, node := range nodes {
			block, ok := node.Blocks[record.Height]
			if !ok {
				continue
			}
			if !slices.Contains(block.Txs, record.Hash) {
				check.OK = false
				check.Detail = fmt.Sprintf("%s confirmada na altura %d, mas %s não a tem nesse bloco", short(record.Hash), record.Height, node.Node)
				return check
			}
		}
	}
	check.Detail = fmt.Sprintf("%d confirmadas conferidas", confirmed)
	return check
}

// Conservation: a soma dos saldos das contas do experimento é a do gênese.
func Conservation(nodes []NodeFinal, want uint64) Check {
	check := Check{Name: "Conservação dos saldos", OK: true, Invariant: true}
	for _, node := range nodes {
		if node.Total != want {
			check.OK = false
			check.Detail = fmt.Sprintf("%s soma %d, esperado %d", node.Node, node.Total, want)
			return check
		}
	}
	check.Detail = fmt.Sprintf("soma %d em %d nós", want, len(nodes))
	return check
}

type Summary struct {
	Sent, Confirmed, Failed, Refused, Unconfirmed int
	PerSecond                                     float64
	P50, P95, Max                                 time.Duration
	LongestStall                                  time.Duration
	StallFrom                                     time.Duration
	Blocks                                        uint64
}

func Summarize(run *Run) Summary {
	summary := Summary{Sent: len(run.Records)}
	var latencies []time.Duration
	for _, record := range run.Records {
		switch record.Outcome {
		case Confirmed:
			summary.Confirmed++
			latencies = append(latencies, record.Latency())
		case Failed:
			summary.Failed++
		case Refused:
			summary.Refused++
		default:
			summary.Unconfirmed++
		}
	}
	slices.Sort(latencies)
	summary.P50 = Percentile(latencies, 50)
	summary.P95 = Percentile(latencies, 95)
	if len(latencies) > 0 {
		summary.Max = latencies[len(latencies)-1]
	}
	if window := run.LoadEnd.Sub(run.Start).Seconds(); window > 0 {
		summary.PerSecond = float64(summary.Confirmed) / window
	}
	summary.LongestStall, summary.StallFrom = LongestStall(run.Samples, run.Start, run.LoadEnd)
	first, last, ok := heightRange(run.Samples)
	if ok {
		summary.Blocks = last - first
	}
	return summary
}

// Percentile usa o método do posto mais próximo sobre valores já ordenados.
func Percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := (p*len(sorted) + 99) / 100
	return sorted[max(rank, 1)-1]
}

// LongestStall é o maior intervalo, dentro da janela, em que a maior altura
// vista em qualquer nó não subiu. Devolve também quando ele começou.
func LongestStall(samples []HeightSample, from, to time.Time) (time.Duration, time.Duration) {
	var best, bestStart time.Duration
	lastRise := from
	var top uint64
	started := false
	for _, sample := range samples {
		if !sample.Up {
			continue
		}
		if !started {
			top, started = sample.Height, true
			continue
		}
		if sample.Height <= top {
			continue
		}
		top = sample.Height
		if sample.At.After(from) && !sample.At.After(to) {
			if gap := sample.At.Sub(lastRise); gap > best {
				best, bestStart = gap, lastRise.Sub(from)
			}
			lastRise = sample.At
		}
	}
	if gap := to.Sub(lastRise); gap > best {
		best, bestStart = gap, lastRise.Sub(from)
	}
	return best, bestStart
}

func heightRange(samples []HeightSample) (uint64, uint64, bool) {
	var first, last uint64
	found := false
	for _, sample := range samples {
		if !sample.Up {
			continue
		}
		if !found {
			first, found = sample.Height, true
		}
		last = max(last, sample.Height)
	}
	return first, last, found
}

func sortedHeights(blocks map[uint64]BlockInfo) []uint64 {
	heights := make([]uint64, 0, len(blocks))
	for height := range blocks {
		heights = append(heights, height)
	}
	slices.Sort(heights)
	return heights
}

func short(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}
