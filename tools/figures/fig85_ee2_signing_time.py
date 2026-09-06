#!/usr/bin/env python3
"""Σχήμα 85 — ΕΕ-2: κόστος της self-custody υπογραφής στον περιηγητή.

Δεν εκτελείται καμία νέα μέτρηση. Το σχήμα διαβάζει τα αποθηκευμένα αποτελέσματα
της μέτρησης Μ-7 από τα δύο μηχανήματα:
  docs/benchmarks/m7-signing-time/data/{desktop,oldpc}-{node,chromium}-summary.json
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import matplotlib.pyplot as plt
import numpy as np
from matplotlib.ticker import FuncFormatter
from matplotlib.lines import Line2D
from matplotlib.patches import Patch

import thesis_fig_style as S

STAGES = ["decode", "verify", "ecdsa", "der", "total", "signFabric"]
STAGE_LABELS = {
    "decode": "decode\nαποκωδικο-\nποίηση\nπρότασης",
    "verify": "verify\nέλεγχος\nπεδίων",
    "ecdsa": "ecdsa\nυπογραφή\nP-256",
    "der": "der\nκωδικο-\nποίηση\nυπογραφής",
    "total": "total\nσύνολο\nσταδίων",
    "signFabric": "signFabric\nσυνάρτηση\nπορτοφολιού",
}
SERIES = [
    ("desktop-chromium", "Chromium · μηχάνημα 2022", S.BLUE),
    ("oldpc-chromium", "Chromium · μηχάνημα 2011", S.AMBER),
    ("desktop-node", "Node.js · μηχάνημα 2022", "#9fb8cf"),
    ("oldpc-node", "Node.js · μηχάνημα 2011", "#e3c894"),
]


def gr(value, decimals=3):
    """Ελληνική γραφή δεκαδικού: υποδιαστολή κόμμα."""
    return f"{value:.{decimals}f}".replace(".", ",")


def panel(ax, data, mode, title):
    x = np.arange(len(STAGES))
    width = 0.2
    for k, (key, _label, colour) in enumerate(SERIES):
        stats = data[key]["modes"][mode]
        med = [stats[s]["median"] for s in STAGES]
        p95 = [stats[s]["p95"] for s in STAGES]
        pos = x + (k - 1.5) * width
        ax.bar(pos, med, width * 0.9, color=colour, zorder=2)
        ax.vlines(pos, med, p95, color=S.INK, lw=0.8, zorder=3)
        ax.hlines(p95, pos - width * 0.28, pos + width * 0.28, color=S.INK, lw=0.8, zorder=3)
    ax.set_xticks(x)
    ax.set_xticklabels([STAGE_LABELS[s] for s in STAGES], fontsize=S.fs(7.2))
    ax.set_ylabel("χρόνος (ms)")
    ax.yaxis.set_major_formatter(FuncFormatter(lambda v, _: gr(v, 2)))
    ax.set_ylim(0, 0.37)
    ax.grid(axis="y", zorder=0)
    ax.set_axisbelow(True)
    for sp in ("top", "right"):
        ax.spines[sp].set_visible(False)
    ax.set_title(title, loc="left", fontsize=S.fs(9.5))


def main():
    S.apply_style()
    data = {
        f"{label}-{runner}": S.read_json(f"m7-signing-time/data/{label}-{runner}-summary.json")
        for label in ("desktop", "oldpc")
        for runner in ("node", "chromium")
    }
    ref = data["desktop-chromium"]
    n_iter = ref["meta"]["iterations"]
    n_batch, batch_size = ref["meta"]["batches"], ref["meta"]["batchSize"]

    fig = plt.figure(figsize=(11.34, 8.80))
    ax1 = fig.add_axes([0.062, 0.500, 0.435, 0.301])
    ax2 = fig.add_axes([0.555, 0.500, 0.425, 0.301])
    panel(ax1, data, "per-iteration",
          f"(α) Μία υπογραφή τη φορά\nn = {n_iter} επαναλήψεις ανά στάδιο")
    panel(ax2, data, "batched",
          f"(β) Μέσος όρος παρτίδας\n{n_batch} παρτίδες × {batch_size} υπογραφές")
    ax2.set_ylabel("")

    handles = [Patch(facecolor=c, label=l) for _, l, c in SERIES]
    handles.append(Line2D([0], [0], color=S.INK, lw=0.8, label="διάμεσος → p95"))
    fig.legend(handles=handles, loc="upper center", bbox_to_anchor=(0.5, 0.420),
               ncol=3, fontsize=S.fs(8), frameon=False)

    # ── κείμενο πορίσματος και περιορισμών ────────────────────────────────────
    dc = data["desktop-chromium"]["modes"]["per-iteration"]
    oc = data["oldpc-chromium"]["modes"]["per-iteration"]
    res = data["desktop-chromium"]["meta"]["clockResolutionMs"] * 1000
    body, head = S.fs(8), S.fs(8.8)
    top = 0.352 * fig.get_figheight()

    S.block(fig, 0.062 * fig.get_figwidth(), top,
            [("Απάντηση", head, S.INK, True, 0)] +
            [(t, body, S.INK, False, 2 if i == 0 else 0) for i, t in enumerate([
                f"Στον περιηγητή η πλήρης υπογραφή κρατά "
                f"{gr(dc['total']['median'])} ms (διάμεσος) στο",
                f"μηχάνημα του 2022 και {gr(oc['total']['median'])} ms στο μηχάνημα "
                "του 2011,",
                f"με p95 {gr(oc['total']['p95'])} ms. Το ιδιωτικό κλειδί δεν φεύγει "
                "από τον",
                "περιηγητή· το κόστος αυτής της επιλογής είναι κλάσμα του",
                "χιλιοστού του δευτερολέπτου, ακόμη και σε υλικό 15 ετών.",
            ])])

    S.block(fig, 0.560 * fig.get_figwidth(), top,
            [("Περιορισμοί", head, S.INK, True, 0)] +
            [(t, body, S.RED if red else S.INK, False, 2 if i == 0 else 0)
             for i, (t, red) in enumerate([
                ("Ο Chromium χοντραίνει το performance.now(): η μετρημένη", False),
                (f"ανάλυση ρολογιού είναι {gr(res, 0)} μs, γι' αυτό οι τιμές του",
                 False),
                ("πίνακα (α) πέφτουν σε βήματα. Ο μέσος όρος παρτίδας (β)", False),
                ("παρακάμπτει το πρόβλημα και δίνει τη σωστή τάξη μεγέθους.", False),
                ("Η μέτρηση αφορά ΜΟΝΟ την υπογραφή στον πελάτη: δεν", True),
                ("απομονώνει backend, Gateway, εκτέλεση chaincode,", True),
                ("serialization, ordering και commit.", True),
            ])])

    fig.suptitle("Σχήμα 85 — ΕΕ-2: χρόνος υπογραφής συναλλαγής Fabric στον πελάτη,\n"
                 "ανά στάδιο και ανά μηχάνημα (Μ-7)",
                 x=0.012, y=0.988, ha="left", va="top", fontsize=S.fs(13), fontweight="bold")
    fig.text(0.012, 0.905,
             "Ίδιο fixture πρότασης (signBytes "
             f"{ref['meta']['signBytesLength']} bytes, subsidy-chaincode:RegisterApplication) "
             "και στα τέσσερα περιβάλλοντα ·\nη στήλη δείχνει τη διάμεσο, η κάθετη γραμμή "
             "φτάνει ως το p95",
             fontsize=S.fs(8.2), color=S.MUTED, ha="left", va="top", linespacing=1.45)

    S.provenance(
        fig,
        measured_at="2026-08-05",
        commit=S.git_commit(),
        sample=f"n = {n_iter} επαναλήψεις + {n_batch}×{batch_size} παρτίδες, ανά περιβάλλον",
        sources=["desktop-node-summary.json", "desktop-chromium-summary.json",
                 "oldpc-node-summary.json", "oldpc-chromium-summary.json"],
    )
    S.save(fig, "F85-ee2-client-signing-time")


if __name__ == "__main__":
    main()
