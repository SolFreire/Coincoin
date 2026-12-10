package experiment

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeNode guarda as transações recebidas e responde como o contrato. forget
// faz o próximo GET /tx esquecer a transação, como um nó que reiniciou.
type fakeNode struct {
	mu      sync.Mutex
	posts   []string
	known   map[string]int
	forget  bool
	confirm int
}

func (f *fakeNode) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/tx":
		body, _ := io.ReadAll(r.Body)
		f.posts = append(f.posts, string(body))
		f.known["x"] = 0
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"hash":"x","status":"pending","height":null,"failureCode":null}`)
	case strings.HasPrefix(r.URL.Path, "/tx/"):
		hash := strings.TrimPrefix(r.URL.Path, "/tx/")
		polls, ok := f.known[hash]
		if !ok || f.forget {
			f.forget = false
			delete(f.known, hash)
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":"TX_NOT_FOUND"}`)
			return
		}
		f.known[hash] = polls + 1
		if polls+1 >= f.confirm {
			_ = json.NewEncoder(w).Encode(map[string]any{"hash": hash, "status": "confirmed", "height": 7})
			return
		}
		_, _ = io.WriteString(w, `{"hash":"x","status":"pending","height":null,"failureCode":null}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func testRunner(t *testing.T, nodes ...string) *runner {
	t.Helper()
	wallet, err := NewWallet(SenderSeed(0))
	if err != nil {
		t.Fatal(err)
	}
	return &runner{
		cfg:     Config{Nodes: nodes, Poll: time.Millisecond},
		client:  NewClient(time.Second),
		senders: []Wallet{wallet},
	}
}

func TestTrackReenviaOsMesmosBytesQuandoONoEsquece(t *testing.T) {
	fake := &fakeNode{known: map[string]int{}, forget: true, confirm: 2}
	server := httptest.NewServer(fake)
	defer server.Close()

	r := testRunner(t, server.URL)
	envelope, _, err := r.senders[0].Transfer(strings.Repeat("b", 40), 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	record := r.track(ctx, 0, envelope, "x", 0)

	if record.Outcome != Confirmed || record.Height != 7 {
		t.Fatalf("esperava confirmada na altura 7, veio %+v", record)
	}
	if len(fake.posts) != 2 || fake.posts[0] != fake.posts[1] {
		t.Fatalf("esperava dois envios com os mesmos bytes, veio %d", len(fake.posts))
	}
	if record.Attempts != 2 {
		t.Fatalf("tentativas = %d", record.Attempts)
	}
}

func TestTrackPassaParaOProximoNoQuandoUmEstaForaDoAr(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL
	down.Close()
	fake := &fakeNode{known: map[string]int{}, confirm: 1}
	up := httptest.NewServer(fake)
	defer up.Close()

	r := testRunner(t, downURL, up.URL)
	envelope, _, err := r.senders[0].Transfer(strings.Repeat("b", 40), 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	record := r.track(ctx, 0, envelope, "x", 0)

	if record.Outcome != Confirmed || record.Node != up.URL {
		t.Fatalf("esperava confirmada pelo nó no ar, veio %+v", record)
	}
}

func TestTrackDesisteQuandoOPrazoAcaba(t *testing.T) {
	fake := &fakeNode{known: map[string]int{}, confirm: 1 << 30}
	server := httptest.NewServer(fake)
	defer server.Close()

	r := testRunner(t, server.URL)
	envelope, _, _ := r.senders[0].Transfer(strings.Repeat("b", 40), 1, 0)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if record := r.track(ctx, 0, envelope, "x", 0); record.Outcome != Unconfirmed {
		t.Fatalf("esperava sem confirmação, veio %+v", record)
	}
}
