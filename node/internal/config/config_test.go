package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseAceitaConfiguracaoCompleta(t *testing.T) {
	cfg, err := Parse([]string{
		"-id", "n1",
		"-listen", "127.0.0.1:7001",
		"-api", "127.0.0.1:8081",
		"-peers", "n2@127.0.0.1:7002, n3@127.0.0.1:7003,,n4@127.0.0.1:7004",
	})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	want := Config{
		ID:     "n1",
		Listen: "127.0.0.1:7001",
		API:    "127.0.0.1:8081",
		Data:   "data/n1",
		Peers: []Peer{
			{ID: "n2", Address: "127.0.0.1:7002"},
			{ID: "n3", Address: "127.0.0.1:7003"},
			{ID: "n4", Address: "127.0.0.1:7004"},
		},
		Validators: []string{"n1", "n2", "n3", "n4"},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("config = %+v; esperado %+v", cfg, want)
	}
}

func TestParseUsaLoopbackPorPadrao(t *testing.T) {
	cfg, err := Parse([]string{"-id", "n1"})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if cfg.Listen != "127.0.0.1:7001" {
		t.Errorf("listen = %q; o padrão deve ser loopback", cfg.Listen)
	}
	if cfg.API != "127.0.0.1:8081" {
		t.Errorf("api = %q; o padrão deve ser loopback", cfg.API)
	}
}

func TestDadosFicamNaPastaDoNo(t *testing.T) {
	cases := map[string]struct {
		args []string
		want string
	}{
		"padrão":      {[]string{"-id", "n2"}, "data/n2"},
		"outra pasta": {[]string{"-id", "n2", "-data", "/var/coincoin"}, "/var/coincoin/n2"},
		"só memória":  {[]string{"-id", "n2", "-data", ""}, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := Parse(c.args)
			if err != nil || cfg.Data != c.want {
				t.Errorf("data = %q, err = %v; esperado %q", cfg.Data, err, c.want)
			}
		})
	}
	if _, err := Parse([]string{"-id", "../fora"}); err == nil {
		t.Error("aceitou um id que sai da pasta de dados")
	}
}

func TestParseRecusaConfiguracaoInvalida(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"sem id", []string{"-listen", "127.0.0.1:7001"}, "-id"},
		{"listen sem porta", []string{"-id", "n1", "-listen", "127.0.0.1"}, "-listen"},
		{"listen sem host", []string{"-id", "n1", "-listen", ":7001"}, "-listen"},
		{"api sem porta", []string{"-id", "n1", "-api", "127.0.0.1"}, "-api"},
		{"comportamento bizantino desconhecido", []string{"-id", "n1", "-byzantine", "mentir"}, "-byzantine"},
		{"validador repetido", []string{"-id", "n1", "-validators", "n1,n2,n1"}, "repetido"},
		{"par sem id", []string{"-id", "n1", "-peers", "127.0.0.1:7002"}, "-peers"},
		{"par com endereço inválido", []string{"-id", "n1", "-peers", "n2@localhost"}, "-peers"},
		{"par repetido", []string{"-id", "n1", "-peers", "n2@127.0.0.1:7002,n2@127.0.0.1:7003"}, "repetido"},
		{"par com o próprio id", []string{"-id", "n1", "-peers", "n1@127.0.0.1:7002"}, "repetido"},
		{"flag desconhecida", []string{"-id", "n1", "-porta", "7001"}, "porta"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(c.args)
			if err == nil {
				t.Fatalf("esperava erro para %v", c.args)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("erro %q não menciona %q", err, c.want)
			}
		})
	}
}

func TestValidadoresPadraoSaoONoEOsPares(t *testing.T) {
	cfg, err := Parse([]string{"-id", "n3", "-peers", "n4@127.0.0.1:7004,n1@127.0.0.1:7001"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Validators, []string{"n1", "n3", "n4"}) {
		t.Errorf("validadores = %v", cfg.Validators)
	}

	cfg, err = Parse([]string{"-id", "obs", "-validators", "n2,n1", "-peers", "n1@127.0.0.1:7001"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Validators, []string{"n1", "n2"}) {
		t.Errorf("validadores explícitos = %v", cfg.Validators)
	}
}
