package experiment

import (
	"strings"
	"testing"
	"time"
)

func chainOf(node string, hashes ...string) NodeFinal {
	final := NodeFinal{Node: node, Up: true, Blocks: map[uint64]BlockInfo{}, Total: 100}
	for i, hash := range hashes {
		height := uint64(i + 1)
		final.Blocks[height] = BlockInfo{Height: height, Hash: hash, Txs: []string{"tx-" + hash}}
		final.Height = height
	}
	return final
}

func TestAgreementAceitaPrefixoComum(t *testing.T) {
	check := Agreement([]NodeFinal{chainOf("n1", "a", "b", "c"), chainOf("n2", "a", "b")})
	if !check.OK {
		t.Fatalf("nó atrasado com o mesmo prefixo não é divergência: %s", check.Detail)
	}
}

func TestAgreementDetectaBlocosDiferentes(t *testing.T) {
	check := Agreement([]NodeFinal{chainOf("n1", "a", "b"), chainOf("n2", "a", "x")})
	if check.OK || !strings.Contains(check.Detail, "altura 2") {
		t.Fatalf("esperava divergência na altura 2, veio %+v", check)
	}
}

func TestNoDuplicatesDetectaTransacaoRepetida(t *testing.T) {
	node := chainOf("n1", "a", "b")
	node.Blocks[2] = BlockInfo{Height: 2, Hash: "b", Txs: []string{"tx-a"}}
	if check := NoDuplicates([]NodeFinal{node}); check.OK {
		t.Fatal("a mesma transação em duas alturas passou")
	}
	if check := NoDuplicates([]NodeFinal{chainOf("n1", "a", "b")}); !check.OK {
		t.Fatalf("cadeia sem repetição recusada: %s", check.Detail)
	}
}

func TestRecordsInChain(t *testing.T) {
	nodes := []NodeFinal{chainOf("n1", "a", "b"), chainOf("n2", "a")}
	ok := []TxRecord{{Hash: "tx-b", Outcome: Confirmed, Height: 2}, {Hash: "perdida", Outcome: Unconfirmed}}
	if check := RecordsInChain(ok, nodes); !check.OK {
		t.Fatalf("n2 não tem a altura 2, então não deveria ser cobrado: %s", check.Detail)
	}
	wrong := []TxRecord{{Hash: "tx-b", Outcome: Confirmed, Height: 1}}
	if check := RecordsInChain(wrong, nodes); check.OK {
		t.Fatal("confirmada numa altura que não a contém passou")
	}
}

func TestConservation(t *testing.T) {
	nodes := []NodeFinal{chainOf("n1", "a"), chainOf("n2", "a")}
	if check := Conservation(nodes, 100); !check.OK {
		t.Fatal(check.Detail)
	}
	nodes[1].Total = 99
	if check := Conservation(nodes, 100); check.OK {
		t.Fatal("soma diferente passou")
	}
}

func TestVerifyIgnoraNoForaDoArMasAvisa(t *testing.T) {
	down := NodeFinal{Node: "n3", Err: "fora do ar no fim"}
	run := &Run{Final: Final{Settled: true, Nodes: []NodeFinal{chainOf("n1", "a"), chainOf("n2", "a"), down}}}
	checks := Verify(run, 100)
	if Violated(checks) {
		t.Fatalf("nó fora do ar não deve violar invariante: %+v", checks)
	}
	if checks[0].OK {
		t.Fatal("a coleta deveria avisar que n3 não foi conferido")
	}
}

func TestPercentile(t *testing.T) {
	values := []time.Duration{}
	for i := 1; i <= 100; i++ {
		values = append(values, time.Duration(i)*time.Millisecond)
	}
	if got := Percentile(values, 50); got != 50*time.Millisecond {
		t.Fatalf("p50 = %s", got)
	}
	if got := Percentile(values, 95); got != 95*time.Millisecond {
		t.Fatalf("p95 = %s", got)
	}
	if got := Percentile([]time.Duration{7}, 95); got != 7 {
		t.Fatalf("um valor só: %s", got)
	}
	if got := Percentile(nil, 50); got != 0 {
		t.Fatalf("vazio: %s", got)
	}
}

func TestLongestStall(t *testing.T) {
	start := time.Unix(1000, 0)
	at := func(s int, height uint64) HeightSample {
		return HeightSample{At: start.Add(time.Duration(s) * time.Second), Up: true, Height: height}
	}
	samples := []HeightSample{at(0, 5), at(1, 6), at(2, 7), at(9, 8), at(10, 9)}
	stall, from := LongestStall(samples, start, start.Add(12*time.Second))
	if stall != 7*time.Second || from != 2*time.Second {
		t.Fatalf("esperava 7s a partir de 2s, veio %s a partir de %s", stall, from)
	}

	stopped := []HeightSample{at(0, 5), at(1, 6), at(5, 6)}
	stall, from = LongestStall(stopped, start, start.Add(20*time.Second))
	if stall != 19*time.Second || from != time.Second {
		t.Fatalf("cadeia parada até o fim: esperava 19s a partir de 1s, veio %s a partir de %s", stall, from)
	}
}
