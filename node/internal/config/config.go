package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strings"
)

type Peer struct {
	ID      string
	Address string
}

type Config struct {
	ID     string
	Listen string
	API    string
	Data   string
	Peers  []Peer
	// Validators são os ids que votam no consenso, em ordem. Por padrão, este
	// nó e todos os pares. Um nó fora da lista só acompanha a cadeia.
	Validators []string
	// Byzantine liga um comportamento bizantino para experimentos: "silent"
	// ou "equivocate". Vazio é o honesto.
	Byzantine string
}

func Parse(args []string) (Config, error) {
	flags := flag.NewFlagSet("coincoin-node", flag.ContinueOnError)
	id := flags.String("id", "", "identificador deste nó (ex.: n1)")
	listen := flags.String("listen", "127.0.0.1:7001", "endereço TCP onde este nó escuta")
	api := flags.String("api", "127.0.0.1:8081", "endereço HTTP da API do contrato")
	validators := flags.String("validators", "", "ids que votam no consenso, separados por vírgula (padrão: este nó e os pares)")
	byzantine := flags.String("byzantine", "", "SÓ PARA EXPERIMENTOS: silent (não vota) ou equivocate (diz coisas diferentes a pares diferentes)")
	data := flags.String("data", "data", "pasta dos dados; cada nó usa a subpasta com o seu id (vazio: só memória)")
	peers := flags.String("peers", "", "outros nós, separados por vírgula (ex.: n2@127.0.0.1:7002,n3@127.0.0.1:7003)")
	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}

	cfg := Config{ID: *id, Listen: *listen, API: *api, Byzantine: *byzantine}
	if cfg.ID == "" {
		return Config{}, errors.New("-id é obrigatório")
	}
	if err := checkAddress(cfg.Listen); err != nil {
		return Config{}, fmt.Errorf("-listen: %w", err)
	}
	if err := checkAddress(cfg.API); err != nil {
		return Config{}, fmt.Errorf("-api: %w", err)
	}
	switch cfg.Byzantine {
	case "", "silent", "equivocate":
	default:
		return Config{}, fmt.Errorf("-byzantine: %q desconhecido (use silent ou equivocate)", cfg.Byzantine)
	}
	if *data != "" {
		if !filepath.IsLocal(cfg.ID) {
			return Config{}, fmt.Errorf("-id %q não serve como nome de pasta", cfg.ID)
		}
		cfg.Data = filepath.Join(*data, cfg.ID)
	}

	seen := map[string]bool{cfg.ID: true}
	for _, entry := range splitList(*peers) {
		peer, err := parsePeer(entry)
		if err != nil {
			return Config{}, fmt.Errorf("-peers: %w", err)
		}
		if seen[peer.ID] {
			return Config{}, fmt.Errorf("-peers: id repetido ou igual ao deste nó: %q", peer.ID)
		}
		seen[peer.ID] = true
		cfg.Peers = append(cfg.Peers, peer)
	}

	if *validators == "" {
		cfg.Validators = append(cfg.Validators, cfg.ID)
		for _, peer := range cfg.Peers {
			cfg.Validators = append(cfg.Validators, peer.ID)
		}
	} else {
		cfg.Validators = splitList(*validators)
	}
	slices.Sort(cfg.Validators)
	if len(slices.Compact(slices.Clone(cfg.Validators))) != len(cfg.Validators) {
		return Config{}, errors.New("-validators: id repetido")
	}
	return cfg, nil
}

func splitList(text string) []string {
	var items []string
	for item := range strings.SplitSeq(text, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func parsePeer(entry string) (Peer, error) {
	id, address, found := strings.Cut(entry, "@")
	if !found || id == "" {
		return Peer{}, fmt.Errorf("%q deveria ser id@host:porta", entry)
	}
	if err := checkAddress(address); err != nil {
		return Peer{}, fmt.Errorf("%q: %w", entry, err)
	}
	return Peer{ID: id, Address: address}, nil
}

func checkAddress(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("endereço inválido %q", address)
	}
	if host == "" || port == "" {
		return fmt.Errorf("endereço %q precisa de host e porta", address)
	}
	return nil
}
