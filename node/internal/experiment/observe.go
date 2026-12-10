package experiment

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type HeightSample struct {
	At     time.Time
	Node   string
	Up     bool
	Height uint64
	Status string
}

// Sample lê o /health de todos os nós a cada intervalo até ctx acabar.
func Sample(ctx context.Context, client *Client, nodes []string, every time.Duration) []HeightSample {
	var samples []HeightSample
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		samples = append(samples, sampleOnce(ctx, client, nodes)...)
		select {
		case <-ctx.Done():
			return samples
		case <-ticker.C:
		}
	}
}

func sampleOnce(ctx context.Context, client *Client, nodes []string) []HeightSample {
	round := make([]HeightSample, len(nodes))
	var wait sync.WaitGroup
	for i, node := range nodes {
		wait.Go(func() {
			at := time.Now()
			health, err := client.Health(ctx, node)
			round[i] = HeightSample{At: at, Node: node, Up: err == nil, Height: health.Height, Status: health.Status}
		})
	}
	wait.Wait()
	return round
}

type NodeFinal struct {
	Node   string
	Up     bool
	Height uint64
	Blocks map[uint64]BlockInfo
	Total  uint64
	Err    string
}

type Final struct {
	Settled bool
	Nodes   []NodeFinal
}

const settleLimit = 30 * time.Second

// Collect espera os nós que respondem chegarem à mesma altura (até 30 s) e lê
// de cada um a cadeia inteira e os saldos das contas do experimento.
func Collect(ctx context.Context, client *Client, nodes, accounts []string, poll time.Duration) Final {
	final := Final{}
	deadline := time.Now().Add(settleLimit)
	var previous uint64
	for time.Now().Before(deadline) && ctx.Err() == nil {
		height, agreed := commonHeight(sampleOnce(ctx, client, nodes))
		if agreed && height == previous {
			final.Settled = true
			break
		}
		previous = height
		sleep(ctx, 5*poll)
	}

	final.Nodes = make([]NodeFinal, len(nodes))
	var wait sync.WaitGroup
	for i, node := range nodes {
		wait.Go(func() { final.Nodes[i] = readNode(ctx, client, node, accounts) })
	}
	wait.Wait()
	return final
}

func commonHeight(round []HeightSample) (uint64, bool) {
	var height uint64
	seen := false
	for _, sample := range round {
		if !sample.Up {
			continue
		}
		if seen && sample.Height != height {
			return 0, false
		}
		height, seen = sample.Height, true
	}
	return height, seen
}

func readNode(ctx context.Context, client *Client, node string, accounts []string) NodeFinal {
	result := NodeFinal{Node: node, Blocks: map[uint64]BlockInfo{}}
	health, err := client.Health(ctx, node)
	if err != nil {
		result.Err = "fora do ar no fim"
		return result
	}
	result.Up, result.Height = true, health.Height
	for height := uint64(1); height <= health.Height; height++ {
		block, err := client.Block(ctx, node, height)
		if err != nil {
			result.Err = fmt.Sprintf("bloco %d: %v", height, err)
			return result
		}
		result.Blocks[height] = block
	}
	for _, address := range accounts {
		account, err := client.Account(ctx, node, address)
		if err != nil {
			result.Err = fmt.Sprintf("conta %s: %v", address, err)
			return result
		}
		result.Total += account.Balance
	}
	return result
}
