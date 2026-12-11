#!/usr/bin/env python3
"""Junta os lotes da fase 8 numa tabela só, para o relatório.

Lê rodadas.csv (e janela.csv, quando existe) do lote mais recente de cada experimento e grava:
  resultados/consolidado.csv  uma linha por rodada, com o experimento, o cenário e se é válida
  resultados/resumo.csv       média, mínimo e máximo por cenário, só das rodadas válidas

Uso: python3 experiments/consolidar.py
"""
import csv
import statistics
from pathlib import Path

RESULTS = Path(__file__).resolve().parent / "resultados"
EXPERIMENTS = [
    ("8b", "linha-de-base"),
    ("8c", "quedas"),
    ("8d", "particoes"),
    ("8e", "rede-lenta"),
    ("8f", "bizantino"),
]
DISCARDED = {
    ("rede-lenta", "lento-r3"): "o Mac dormiu aos 16 s; a falha não seguiu o plano (ver analise.md)",
}
SUMMARY = [
    "confirmadas_por_s", "p50_ms", "p95_ms", "max_ms", "maior_parada_ms",
    "conf_por_s_janela", "p95_janela_ms", "max_janela_ms", "blocos_na_janela",
]


def latest(prefix):
    batches = sorted(p for p in RESULTS.glob(prefix + "-2*") if p.is_dir())
    return batches[-1] if batches else None


def read(path):
    with open(path) as f:
        return list(csv.DictReader(f))


def rows():
    for exp, prefix in EXPERIMENTS:
        batch = latest(prefix)
        if batch is None:
            continue
        window = {}
        if (batch / "janela.csv").exists():
            window = {r["rodada"]: r for r in read(batch / "janela.csv")}
        for run in read(batch / "rodadas.csv"):
            label = run["rotulo"]
            scenario, rep = label.rsplit("-r", 1)
            reason = DISCARDED.get((prefix, label), "")
            extra = {k: v for k, v in window.get(label, {}).items() if k != "rodada"}
            yield {
                "experimento": exp, "lote": batch.name, "cenario": scenario, "repeticao": rep,
                "valida": "nao" if reason else "sim", "motivo": reason, **run, **extra,
            }


def summarize(all_rows):
    groups = {}
    for r in all_rows:
        if r["valida"] == "sim":
            groups.setdefault((r["experimento"], r["cenario"]), []).append(r)
    for (exp, scenario), group in groups.items():
        out = {"experimento": exp, "cenario": scenario, "rodadas": len(group)}
        for col in SUMMARY:
            values = [float(r[col]) for r in group if r.get(col) not in (None, "")]
            for stat, fn in (("media", statistics.mean), ("min", min), ("max", max)):
                out[f"{col}_{stat}"] = f"{fn(values):.2f}" if values else ""
        yield out


def write(path, data):
    fields = []
    for r in data:
        fields += [k for k in r if k not in fields]
    with open(path, "w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=fields)
        writer.writeheader()
        writer.writerows(data)


def main():
    all_rows = list(rows())
    write(RESULTS / "consolidado.csv", all_rows)
    summary = list(summarize(all_rows))
    write(RESULTS / "resumo.csv", summary)
    print(f"{len(all_rows)} rodadas ({sum(r['valida'] == 'sim' for r in all_rows)} válidas), "
          f"{len(summary)} cenários")


if __name__ == "__main__":
    main()
