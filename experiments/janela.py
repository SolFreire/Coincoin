#!/usr/bin/env python3
"""Métricas da janela de falha de cada rodada de um lote (8c em diante).

A janela vai do fim da aplicação do primeiro evento (t_ms + levou_ms: só então a falha vale em
todos os nós) ao início do último evento de eventos.csv. Para cada rodada: blocos e
transações confirmadas antes, durante e depois da janela, latência das transações enviadas
dentro dela e contagem dos eventos de consenso e do detector de falhas nos logs dos nós (estes contados do
início da injeção até 1 s depois do último evento).

Uso: python3 experiments/janela.py experiments/resultados/<lote>
Grava <lote>/janela.csv e imprime a mesma tabela em Markdown.
"""
import csv
import gzip
import re
import sys
from datetime import datetime
from pathlib import Path

LOG_EVENTS = {
    "prazo_proposta": "prazo da proposta esgotado",
    "nova_rodada": "nova rodada",
    "suspeitas": "par suspeito",
    "suspeitas_falsas": "a suspeita era falsa",
    "desconectados": "par desconectado",
    "equivocacoes_detectadas": "equivocação detectada",
}
LINE = re.compile(r'time=(\S+) level=\S+ msg="([^"]+)"')


def percentile(values, p):
    if not values:
        return ""
    values = sorted(values)
    rank = max(1, -(-len(values) * p // 100))
    return values[int(rank) - 1]


def heights(path):
    by_time = {}
    with open(path) as f:
        for row in csv.DictReader(f):
            if row["altura"]:
                t = int(row["t_ms"])
                by_time[t] = max(by_time.get(t, 0), int(row["altura"]))
    return sorted(by_time.items())


def height_at(series, t):
    h = 0
    for ts, value in series:
        if ts > t:
            break
        h = value
    return h


def log_counts(path, start_ms, begin, end):
    counts = dict.fromkeys(LOG_EVENTS, 0)
    with gzip.open(path, "rt", errors="replace") as f:
        for line in f:
            m = LINE.search(line)
            if not m:
                continue
            t = datetime.fromisoformat(m.group(1).replace("Z", "+00:00")).timestamp() * 1000 - start_ms
            if not begin <= t <= end:
                continue
            for key, text in LOG_EVENTS.items():
                if text in m.group(2):
                    counts[key] += 1
    return counts


def analyze(run_dir):
    inner = next(p for p in run_dir.iterdir() if p.is_dir())
    events = list(csv.DictReader(open(run_dir / "eventos.csv")))
    begin = int(events[0]["t_ms"]) + int(events[0].get("levou_ms") or 0)
    end = int(events[-1]["t_ms"])
    start_ms = int(re.search(r"unix ms (\d+)", (inner / "resumo.md").read_text()).group(1))
    series = heights(inner / "alturas.csv")
    txs = list(csv.DictReader(open(inner / "txs.csv")))
    duration = max(int(t["enviada_ms"]) for t in txs)

    def confirmed(a, b):
        return [t for t in txs if t["resultado"] == "confirmada" and a <= int(t["enviada_ms"]) < b]

    before, during, after = confirmed(0, begin), confirmed(begin, end), confirmed(end, duration + 1)
    lat = [int(t["latencia_ms"]) for t in during]
    first_after = next((ts for ts, h in series if ts > end and h > height_at(series, end)), None)
    row = {
        "rodada": run_dir.name,
        "janela_s": f"{begin / 1000:.1f}-{end / 1000:.1f}",
        "blocos_antes_por_s": f"{height_at(series, begin) / (begin / 1000):.1f}",
        "blocos_na_janela": height_at(series, end) - height_at(series, begin),
        "conf_por_s_antes": f"{len(before) / (begin / 1000):.1f}",
        "conf_por_s_janela": f"{len(during) / ((end - begin) / 1000):.1f}",
        "conf_por_s_depois": f"{len(after) / max(1, (duration - end) / 1000):.1f}",
        "p50_janela_ms": percentile(lat, 50),
        "p95_janela_ms": percentile(lat, 95),
        "max_janela_ms": max(lat, default=""),
        "primeiro_bloco_apos_fim_ms": "" if first_after is None else first_after - end,
    }
    row.update(log_counts(run_dir / "nos.log.gz", start_ms, int(events[0]["t_ms"]), end + 1000))
    return row


def main():
    batch = Path(sys.argv[1])
    rows = [analyze(d) for d in sorted(batch.iterdir()) if (d / "eventos.csv").exists()]
    if not rows:
        sys.exit("nenhuma rodada com eventos.csv em " + str(batch))
    with open(batch / "janela.csv", "w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)
    print("| " + " | ".join(rows[0]) + " |")
    print("|" + "---|" * len(rows[0]))
    for row in rows:
        print("| " + " | ".join(str(v) for v in row.values()) + " |")


if __name__ == "__main__":
    main()
