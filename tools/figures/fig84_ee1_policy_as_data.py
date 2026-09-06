#!/usr/bin/env python3
"""Σχήμα 84 — ΕΕ-1: η πολιτική ως δεδομένο στο ledger.

Πηγές (μόνο αποθηκευμένα artifacts, καμία νέα εκτέλεση):
  docs/benchmarks/ee1-policy-variation/data/ee1-field-consumers.csv
  docs/benchmarks/ee1-policy-variation/data/ee1-sensitivity.csv
  docs/benchmarks/ee1-policy-variation/data/ee1-entitlement-sensitivity.csv
  docs/benchmarks/ee1-policy-variation/data/ee1-policy-variation.json
  docs/benchmarks/ee1-policy-variation/data/ee1-live-readonly.json
"""

import csv
import sys
from collections import OrderedDict, defaultdict
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import matplotlib.pyplot as plt
import numpy as np

import thesis_fig_style as S

DATA = S.BENCH / "ee1-policy-variation" / "data"


def rows(name):
    with open(DATA / name, encoding="utf-8") as fh:
        return list(csv.DictReader(fh))


def wrap_field(name):
    """Σπάει τα μακριά ονόματα πεδίων ώστε να χωρούν στον άξονα."""
    if "]." in name:
        head, tail = name.split("].", 1)
        return head + "]\n." + tail
    return name


def main():
    S.apply_style()
    consumers = rows("ee1-field-consumers.csv")
    sens = rows("ee1-sensitivity.csv")
    ent = rows("ee1-entitlement-sensitivity.csv")
    meta = S.read_json("ee1-policy-variation/data/ee1-policy-variation.json")
    live = S.read_json("ee1-policy-variation/data/ee1-live-readonly.json")

    fig = plt.figure(figsize=(12.77, 9.43))

    # ── (α) πεδίο πολιτικής → chaincode που το διαβάζει ────────────────────────
    ax = fig.add_axes([0.250, 0.548, 0.132, 0.252])
    ccs = ["subsidy-chaincode", "entitlement-chaincode"]
    counts = defaultdict(int)
    for r in consumers:
        counts[(r["policyField"], r["chaincode"])] += 1
    fields = sorted({f for f, _ in counts}, reverse=True)
    grid = np.array([[counts.get((f, c), 0) for c in ccs] for f in fields], float)

    ax.imshow(np.where(grid > 0, grid, np.nan), cmap="Blues", vmin=0, vmax=5, aspect="auto")
    for i in range(len(fields)):
        for j in range(len(ccs)):
            v = int(grid[i, j])
            ax.text(j, i, str(v) if v else "–", ha="center", va="center", fontsize=S.fs(8),
                    color=S.PAPER if v >= 3 else (S.INK if v else S.GREY))
    ax.set_xticks(range(len(ccs)))
    ax.set_xticklabels(["subsidy-\nchaincode", "entitlement-\nchaincode"], fontsize=S.fs(6.9))
    ax.set_yticks(range(len(fields)))
    ax.set_yticklabels(fields, fontsize=S.fs(7))
    ax.set_xticks(np.arange(-0.5, len(ccs)), minor=True)
    ax.set_yticks(np.arange(-0.5, len(fields)), minor=True)
    ax.grid(which="minor", color=S.PAPER, linewidth=1.4)
    ax.tick_params(which="minor", length=0)
    for sp in ax.spines.values():
        sp.set_visible(False)
    ax.set_title("(α) Πού διαβάζεται κάθε πεδίο\n"
                 f"{len(consumers)} σημεία ανάγνωσης στον κώδικα", loc="left", fontsize=S.fs(9.5))
    ax.set_xlabel("σημεία ανάγνωσης ανά chaincode", fontsize=S.fs(8))

    # ── (β) ευαισθησία του ποσού ΕΑΕ ανά πεδίο ────────────────────────────────
    ax = fig.add_axes([0.565, 0.505, 0.405, 0.295])
    per_field = OrderedDict()
    for r in sens:
        per_field.setdefault(r["policyField"], []).append(
            (float(r["parameterValue"]), int(r["amountCents"]) / 100.0)
        )
    ref = 16400.0
    names = list(per_field)[::-1]
    for i, name in enumerate(names):
        vals = [v for _, v in per_field[name]]
        lo, hi = min(vals), max(vals)
        moved = hi - lo > 0.005
        colour = S.BLUE if moved else S.GREY
        ax.plot([lo, hi], [i, i], color=colour, lw=2.4, solid_capstyle="round",
                zorder=2, alpha=0.85)
        ax.scatter(vals, [i] * len(vals), s=26, color=colour, zorder=3,
                   edgecolor=S.PAPER, linewidth=0.6)
        if not moved:
            ax.annotate("ίδιο ποσό — γυρίζει όμως τη σημαία escalation",
                        xy=(lo, i), xytext=(-10, 0), textcoords="offset points",
                        fontsize=S.fs(7), color=S.AMBER, va="center", ha="right")
    ax.axvline(ref, color=S.RED, ls="--", lw=1.0, zorder=1)
    ax.text(ref + 250, -0.62, "ποσό αναφοράς 16.400 €", fontsize=S.fs(7), color=S.RED, va="center")
    ax.set_yticks(range(len(names)))
    ax.set_yticklabels([wrap_field(n) for n in names], fontsize=S.fs(7))
    ax.set_ylim(-1.0, len(names) - 0.4)
    ax.set_xlabel("ποσό ενίσχυσης (€), άθροισμα καθεστώτων — μία μεταβολή τη φορά", fontsize=S.fs(8))
    ax.set_xlim(-700, 24000)
    ax.grid(axis="x", zorder=0)
    ax.set_axisbelow(True)
    for sp in ("top", "right", "left"):
        ax.spines[sp].set_visible(False)
    ax.set_title("(β) Πόσο μετακινεί το ποσό η αλλαγή ενός μόνο πεδίου\n"
                 f"{meta['summary']['measurements']} μετρήσεις σε "
                 f"{meta['summary']['sweptFields']} πεδία, 3 περιπτώσεις αναφοράς",
                 loc="left", fontsize=S.fs(9.5))

    # ── (γ) ευαισθησία της κατανομής δικαιωμάτων ──────────────────────────────
    ax = fig.add_axes([0.190, 0.095, 0.29, 0.315])
    labels, values, colours = [], [], []
    palette = {"entitlementRules.baseValuePerHectare": S.GREY,
               "entitlementRules.maxEntitlementsPerFarmer": S.TEAL,
               "entitlementRules.youngFarmerBonusFactor": S.VIOLET,
               "youngFarmerBonus.maxHectares": S.AMBER}
    for r in ent[::-1]:
        labels.append(f"{r['policyField'].split('.')[-1]} = {r['parameterValue']}")
        values.append(int(r["allocatedCount"]))
        colours.append(palette[r["policyField"]])
    ypos = np.arange(len(labels))
    ax.barh(ypos, values, color=colours, height=0.68, zorder=2)
    for i, v in enumerate(values):
        ax.text(v + 1.5, i, str(v), va="center", fontsize=S.fs(7.2), color=S.INK)
    ax.axvline(75, color=S.RED, ls="--", lw=1.0, zorder=3)
    ax.text(76.5, -1.05, "αναφορά 75", fontsize=S.fs(7), color=S.RED, va="center")
    ax.set_yticks(ypos)
    ax.set_yticklabels(labels, fontsize=S.fs(7))
    ax.set_ylim(-1.5, len(labels) - 0.4)
    ax.set_xlabel("δικαιώματα που κατανεμήθηκαν (60 ha, νέος γεωργός)", fontsize=S.fs(8))
    ax.set_xlim(0, 105)
    ax.grid(axis="x", zorder=0)
    ax.set_axisbelow(True)
    for sp in ("top", "right", "left"):
        ax.spines[sp].set_visible(False)
    ax.set_title("(γ) Το ίδιο ισχύει στην αλυσίδα των δικαιωμάτων\n"
                 f"{len(ent)} μετρήσεις σε 4 πεδία", loc="left", fontsize=S.fs(9.5))

    # ── (δ) τι έδειξε το ζωντανό δίκτυο ───────────────────────────────────────
    ax = fig.add_axes([0.565, 0.095, 0.405, 0.315])
    ax.axis("off")
    cc = {d["chaincode"]: d for d in live["chaincodeDefinitions"]}
    n_total = meta["summary"]["measurements"] + len(ent)
    blocks = [
        ("Πόρισμα", [
            (f"Καμία από τις {n_total} μετρήσεις δεν απαίτησε νέα έκδοση chaincode.", S.INK),
            (f"{len(meta['summary']['fieldsThatChangedTheAmount'])} από τα 9 πεδία "
             "μετακίνησαν το ποσό· το escalation.thresholdEuros", S.INK),
            ("γύρισε τη σημαία κλιμάκωσης μεταξύ 16.400 € και 16.399 €.", S.INK),
        ]),
        ("Ζωντανό δίκτυο dev — έλεγχος μόνο ανάγνωσης, 0 εγγραφές", [
            (f"ύψος block: {live['environment']['blockHeight']}   ·   "
             f"ενεργή πολιτική: {live['activePolicy']['version']}", S.MUTED),
        ] + [
            (f"{n}: sequence {cc[n]['sequence']}, version {cc[n]['version']}", S.MUTED)
            for n in ("policy-chaincode", "subsidy-chaincode", "entitlement-chaincode")
        ]),
        ("Περιορισμός", [
            ("Το policy-chaincode δεν εκθέτει λειτουργία επαναφοράς: το CreatePolicy", S.RED),
            ("απορρίπτει υπάρχουσα έκδοση και το UpdatePolicy απαιτεί νέα.", S.RED),
            ("Η αλλαγή της ενεργής πολιτικής στο ledger θα ήταν μη αναστρέψιμη", S.RED),
            ("χωρίς πλήρη επαναφορά του δικτύου, γι' αυτό το ledger ΔΕΝ", S.RED),
            ("μεταβλήθηκε.", S.RED),
        ]),
    ]
    y = 0.94
    for heading, lines in blocks:
        ax.text(0.0, y, heading, fontsize=S.fs(8.6), fontweight="bold", va="top",
                transform=ax.transAxes, color=S.INK)
        y -= 0.078
        for text, colour in lines:
            ax.text(0.015, y, text, fontsize=S.fs(7.9), va="top", transform=ax.transAxes, color=colour)
            y -= 0.064
        y -= 0.040
    ax.set_title("(δ) Το αποτέλεσμα και το όριό του", loc="left", fontsize=S.fs(9.5))

    fig.suptitle("Σχήμα 84 — ΕΕ-1: αλλαγή παραμέτρων της πολιτικής επιδοτήσεων ως δεδομένων\n"
                 "στο ledger, χωρίς νέα έκδοση chaincode",
                 x=0.012, y=0.985, ha="left", va="top", fontsize=S.fs(13), fontweight="bold")
    fig.text(0.012, 0.900,
             "Ενεργή δοκιμαστική πολιτική CAP-2026-v1 · δίκτυο dev σε ένα μηχάνημα, όχι το "
             "production mesh ·\nκάθε σάρωση αλλάζει ΕΝΑ πεδίο και ξαναεκτελεί την ίδια "
             "περίπτωση αναφοράς",
             fontsize=S.fs(8.2), color=S.MUTED, ha="left", va="top", linespacing=1.45)

    S.provenance(
        fig,
        measured_at=meta["environment"]["runAt"],
        commit=meta["environment"]["gitCommit"],
        sample=f"n = {meta['summary']['measurements']} + {len(ent)} μετρήσεις, "
               f"seed: {meta['environment']['seed']}",
        sources=["ee1-sensitivity.csv", "ee1-entitlement-sensitivity.csv",
                 "ee1-field-consumers.csv", "ee1-live-readonly.json"],
    )
    S.save(fig, "F84-ee1-policy-as-ledger-data")


if __name__ == "__main__":
    main()
