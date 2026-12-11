#!/usr/bin/env python3
"""Gráficos do relatório da fase 8 (PDF vetorial para o LaTeX).

Lê resultados/resumo.csv (rode antes consolidar.py) e os CSVs das rodadas.
Uso: experiments/.venv/bin/python experiments/graficos.py [pasta de saída]
Padrão da saída: docs/relatorio-fase8/figuras/
"""
import csv
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

ROOT = Path(__file__).resolve().parent
RESULTS = ROOT / "resultados"
OUT = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT.parent / "docs" / "relatorio-fase8" / "figuras"

BLUE, ORANGE, AQUA, YELLOW, MAGENTA = "#257de0", "#f47230", "#00b894", "#f2a600", "#ee7fac"
INK, MUTED, GRID, BAND = "#1f1f1f", "#6b6b6b", "#e6e6e6", "#ececec"
PORTS = {"8081": "n1", "8082": "n2", "8083": "n3", "8084": "n4"}

plt.rcParams.update({
    "font.family": "serif", "font.size": 8, "axes.titlesize": 8, "axes.labelsize": 8,
    "xtick.labelsize": 7, "ytick.labelsize": 7, "legend.fontsize": 7,
    "axes.edgecolor": MUTED, "axes.labelcolor": INK, "xtick.color": MUTED, "ytick.color": MUTED,
    "axes.spines.top": False, "axes.spines.right": False, "axes.grid": True,
    "grid.color": GRID, "grid.linewidth": 0.6, "axes.axisbelow": True,
    "lines.linewidth": 1.4, "pdf.fonttype": 42, "legend.frameon": False,
})
SINGLE, DOUBLE = 3.5, 7.16


def read(path):
    with open(path) as f:
        return list(csv.DictReader(f))


def batch(prefix):
    return sorted(p for p in RESULTS.glob(prefix + "-2*") if p.is_dir())[-1]


def run_dir(prefix, label):
    return next(p for p in batch(prefix).rglob(label + "-2*") if p.is_dir())


def summary():
    return {(r["experimento"], r["cenario"]): r for r in read(RESULTS / "resumo.csv")}


def save(fig, name):
    OUT.mkdir(parents=True, exist_ok=True)
    fig.savefig(OUT / name, bbox_inches="tight")
    plt.close(fig)


def baseline(s):
    workers = [1, 2, 4, 8, 16]
    rows = [s[("8b", f"w{w}")] for w in workers]
    fig, (top, bottom) = plt.subplots(2, 1, figsize=(SINGLE, 3.6), sharex=True)
    mean = [float(r["confirmadas_por_s_media"]) for r in rows]
    low = [m - float(r["confirmadas_por_s_min"]) for m, r in zip(mean, rows)]
    high = [float(r["confirmadas_por_s_max"]) - m for m, r in zip(mean, rows)]
    top.plot(workers, [mean[0] * w for w in workers], color=MUTED, linestyle="--", linewidth=1)
    top.text(11, mean[0] * 16, "linear (12,8/s por worker)", color=MUTED, ha="right", va="center", fontsize=6.5)
    top.errorbar(workers, mean, yerr=[low, high], color=BLUE, marker="o", markersize=4, capsize=2)
    top.set_ylabel("confirmadas/s")
    for col, color, style, label in (("p50_ms", BLUE, "-", "p50"), ("p95_ms", ORANGE, "--", "p95")):
        values = [float(r[col + "_media"]) for r in rows]
        bottom.plot(workers, values, color=color, linestyle=style, marker="o", markersize=4, label=label)
    bottom.set_ylim(0, 150)
    bottom.set_ylabel("latência (ms)")
    bottom.set_xlabel("workers (clientes em laço fechado)")
    bottom.set_xscale("log", base=2)
    bottom.set_xticks(workers, [str(w) for w in workers])
    bottom.legend(loc="lower right")
    save(fig, "linha-de-base.pdf")


WINDOW = [
    ("8c", "um", "queda de 1 validador"), ("8c", "dois", "queda de 2 validadores"),
    ("8d", "meio", "partição 2×2"), ("8d", "isolado", "partição 3×1"),
    ("8e", "atraso", "atraso 100 ms"), ("8e", "perda", "perda 10%"),
    ("8e", "extremo", "atraso 2,5 s"), ("8e", "lento", "n4 com atraso 2,5 s"),
    ("8f", "calado", "n4 calado"), ("8f", "equivoca", "n4 equivocador"),
    ("8f", "dois", "2 equivocadores"),
]


def window(s):
    fig, ax = plt.subplots(figsize=(SINGLE, 3.4))
    base = s[("8b", "w4")]
    ax.axvspan(float(base["confirmadas_por_s_min"]), float(base["confirmadas_por_s_max"]), color=BAND, lw=0)
    ax.axvline(float(base["confirmadas_por_s_media"]), color=MUTED, linestyle="--", linewidth=1)
    ax.text(float(base["confirmadas_por_s_media"]), len(WINDOW) - 0.3, "linha de base\n(4 workers)",
            color=MUTED, fontsize=6.5, ha="center", va="bottom")
    for i, (exp, scenario, label) in enumerate(reversed(WINDOW)):
        r = s[(exp, scenario)]
        mean, low, high = (float(r[f"conf_por_s_janela_{k}"]) for k in ("media", "min", "max"))
        text = f"{mean:.1f}".replace(".", ",") if mean > 0 else "0 (nenhuma)"
        mean, low, high = (max(v, 0.06) for v in (mean, low, high))
        ax.plot([low, high], [i, i], color=BLUE, linewidth=1)
        ax.plot(mean, i, "o", color=BLUE, markersize=4)
        ax.text(high * 1.15, i, text, va="center", fontsize=6.5, color=INK)
    ax.set_yticks(range(len(WINDOW)), [f"{e} {lab}" for e, _, lab in reversed(WINDOW)])
    ax.set_xscale("log")
    ax.set_xlim(0.05, 200)
    ax.set_xlabel("confirmadas/s na janela de falha\n(ponto = média; traço = mín–máx; escala log)")
    ax.grid(axis="y", visible=False)
    save(fig, "vazao-na-falha.pdf")


TIMELINES = [
    ("quedas", "dois-r1", "(a) 8c: queda de n3 e n4"),
    ("particoes", "meio-r1", "(b) 8d: partição 2×2"),
    ("particoes", "isolado-r1", "(c) 8d: partição 3×1"),
    ("rede-lenta", "atraso-r1", "(d) 8e: atraso de 100 ms"),
    ("rede-lenta", "extremo-r2", "(e) 8e: atraso de 2,5 s"),
    ("rede-lenta", "lento-r1", "(f) 8e: n4 com atraso de 2,5 s"),
]


def heights_by_node(path):
    series = {}
    for r in read(path):
        if r["altura"]:
            node = PORTS[r["no"].rsplit(":", 1)[1]]
            series.setdefault(node, []).append((int(r["t_ms"]) / 1000, int(r["altura"])))
    return series


def timelines():
    fig, axes = plt.subplots(2, 3, figsize=(DOUBLE, 3.6))
    for ax, (prefix, label, title) in zip(axes.flat, TIMELINES):
        run = run_dir(prefix, label)
        events = read(run.parent / "eventos.csv")
        times = [int(e["t_ms"]) / 1000 for e in events]
        ax.axvspan(times[0], times[-1], color=BAND, lw=0)
        for t in times:
            ax.axvline(t, color=MUTED, linewidth=0.6, linestyle=":")
        series = heights_by_node(run / "alturas.csv")
        n1 = series["n1"]
        ax.plot([t for t, _ in n1], [h for _, h in n1], color=BLUE, label="n1")
        if label.startswith(("isolado", "lento")):
            n4 = series.get("n4", [])
            ax.plot([t for t, _ in n4], [h for _, h in n4], color=ORANGE, linestyle="--", label="n4")
            ax.legend(loc="lower right")
        ax.set_xlim(0, max(t for t, _ in n1))
        ax.set_title(title, loc="left")
    for ax in axes[1]:
        ax.set_xlabel("tempo desde o início da carga (s)")
    for ax in axes[:, 0]:
        ax.set_ylabel("altura da cadeia")
    fig.tight_layout()
    save(fig, "linhas-do-tempo.pdf")


CDF = [
    ("linha-de-base", "w4", None, "linha de base", BLUE, "-"),
    ("quedas", "um", "8c", "queda de 1", ORANGE, "--"),
    ("particoes", "isolado", "8d", "partição 3×1", AQUA, "-."),
    ("rede-lenta", "atraso", "8e", "atraso 100 ms", YELLOW, ":"),
    ("bizantino", "equivoca", "8f", "n4 equivocador", MAGENTA, (0, (5, 1, 1, 1))),
]


def latencies(prefix, scenario):
    valid = {(r["lote"], r["rotulo"]) for r in read(RESULTS / "consolidado.csv") if r["valida"] == "sim"}
    b = batch(prefix)
    windows = {}
    if (b / "janela.csv").exists():
        for r in read(b / "janela.csv"):
            start, end = r["janela_s"].split("-")
            windows[r["rodada"]] = (float(start) * 1000, float(end) * 1000)
    values = []
    for path in b.rglob("txs.csv"):
        label = path.parent.name.rsplit("-", 2)[0]
        if not label.startswith(scenario + "-r") or (b.name, label) not in valid:
            continue
        start, end = windows.get(label, (0, float("inf")))
        for t in read(path):
            if t["resultado"] == "confirmada" and start <= int(t["enviada_ms"]) < end:
                values.append(int(t["latencia_ms"]))
    return sorted(values)


def cdf():
    fig, ax = plt.subplots(figsize=(SINGLE, 2.4))
    for prefix, scenario, _, label, color, style in CDF:
        values = latencies(prefix, scenario)
        n = len(values)
        ax.step(values, [(i + 1) / n for i in range(n)], where="post", color=color, linestyle=style,
                label=f"{label} (n={n})")
    ax.set_xscale("log")
    ax.set_xlim(20, 40000)
    ax.set_ylim(0, 1.01)
    ax.set_xlabel("latência de confirmação (ms, escala log)")
    ax.set_ylabel("fração das transações")
    ax.legend(loc="upper center", bbox_to_anchor=(0.5, -0.3), ncol=2)
    save(fig, "latencia-cdf.pdf")


def main():
    s = summary()
    baseline(s)
    window(s)
    timelines()
    cdf()
    print("figuras em", OUT)


if __name__ == "__main__":
    main()
