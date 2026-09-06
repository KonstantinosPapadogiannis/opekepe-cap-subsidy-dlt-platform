#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Σχήμα 88 — ΕΕ-5: ανεξάρτητη επαλήθευση του ποσού της ενίσχυσης.

Πηγές δεδομένων (μόνο αποθηκευμένα artifacts, καμία νέα εκτέλεση):
  docs/benchmarks/ee5-amount-oracle/data/ee5-amount-curves.csv
  docs/benchmarks/ee5-amount-oracle/data/ee5-amount-oracle.csv
  docs/benchmarks/ee5-amount-oracle/data/ee5-amount-oracle.json
"""
import csv
import json
import sys
from pathlib import Path

import matplotlib.pyplot as plt

sys.path.insert(0, str(Path(__file__).resolve().parent))
import thesis_fig_style as S

DATA = S.BENCH / "ee5-amount-oracle" / "data"


def gr(value, decimals=2):
    """Ελληνική γραφή αριθμού: τελεία για χιλιάδες, κόμμα για δεκαδικά."""
    text = f"{value:,.{decimals}f}"
    return text.replace(",", "\x00").replace(".", ",").replace("\x00", ".")


def euro(cents, decimals=2):
    return gr(cents / 100.0, decimals) + " €"


def read_curves():
    rows = list(csv.DictReader((DATA / "ee5-amount-curves.csv").open(encoding="utf-8")))
    out = {}
    for r in rows:
        out.setdefault(r["curve"], []).append(
            (float(r["x"]), int(r["contractCents"]), int(r["oracleCents"]),
             r["agree"] == "true", r["divergence"]))
    for k in out:
        out[k].sort(key=lambda t: t[0])
    return out


# Η μία απόκλιση είναι αριθμητική (το κατώφλι του 3%) και η άλλη είναι απόκλιση
# ερμηνείας: ο oracle εφάρμοσε ένα πεδίο του JSON που ο κώδικας σκόπιμα δεν
# εφαρμόζει. Τα δύο δεν μπαίνουν στο ίδιο χρώμα.
INTERPRETATION_CASE = "πλαφόν ευρώ καθεστώτος που δαγκώνει"


def curve_panel(ax, points, xlabel, title, annotate, legend_loc="upper right",
                mark_colour=None, mark_label="αριθμητική απόκλιση oracle ↔ chaincode"):
    xs = [p[0] for p in points]
    contract = [p[1] / 100.0 for p in points]
    oracle = [p[2] / 100.0 for p in points]

    ax.step(xs, oracle, where="post", color=S.TEAL, lw=3.2, alpha=0.45,
            label="ανεξάρτητος oracle (ακέραια λεπτά, από το γραπτό κείμενο)")
    ax.step(xs, contract, where="post", color=S.BLUE, lw=1.3, ls="--",
            label="eligibility_contract.go (μετρημένο)")

    bad = [p for p in points if not p[3]]
    ax.plot([p[0] for p in bad], [p[1] / 100.0 for p in bad], "o", ms=5.5,
            mfc=S.PAPER, mec=mark_colour or S.RED, mew=1.4, zorder=6,
            label=mark_label)

    ax.set_xlabel(xlabel, fontsize=S.fs(7.4))
    ax.set_ylabel("πληρωτέο ποσό (€)", fontsize=S.fs(7.4))
    ax.set_title(title, fontsize=S.fs(8.6), loc="left", pad=7)
    ax.yaxis.set_major_formatter(plt.FuncFormatter(lambda v, _: gr(v, 0)))
    ax.tick_params(labelsize=6.8)
    ax.grid(True, color=S.GRID, lw=0.5, alpha=0.7)
    for side in ("top", "right"):
        ax.spines[side].set_visible(False)
    ax.legend(fontsize=S.fs(6.3), frameon=False, loc=legend_loc)
    annotate(ax)


def main():
    S.apply_style()
    curves = read_curves()
    meta = json.loads((DATA / "ee5-amount-oracle.json").read_text(encoding="utf-8"))
    cases = list(csv.DictReader((DATA / "ee5-amount-oracle.csv").open(encoding="utf-8")))
    env, summ = meta["environment"], meta["summary"]

    H = 9.10
    fig = plt.figure(figsize=(11.70, H), facecolor=S.PAPER)
    fy = lambda inches: inches / H
    top_row, row_h = fy(H - 1.41), fy(2.623)      # (α) και (β)
    low_y, low_h = fy(0.85), fy(3.342)            # (γ) και (δ)
    fig.suptitle("Σχήμα 88 — ΕΕ-5: ανεξάρτητη επαλήθευση του ποσού\n"
                 "πριν από την εντολή πληρωμής",
                 fontsize=S.fs(13.5), fontweight="bold", x=0.012, ha="left",
                 y=fy(H - 0.15), va="top")
    fig.text(0.012, fy(H - 0.90),
             "ο oracle γράφτηκε χωριστά από το eligibility_contract.go, δουλεύει σε ακέραια "
             "λεπτά και διαβάζει το γραπτό αρχείο πολιτικής cap-2026-v1.json",
             fontsize=S.fs(8.2), color=S.MUTED, ha="left")

    # (α) καμπύλη υπερδήλωσης
    def note_a(ax):
        ax.annotate("3,00% ακριβώς: ο oracle δεν επιβάλλει ποινή,\n"
                    "το chaincode κόβει 50% (float64: 0,030000000000000072)",
                    xy=(3, 4200), xytext=(11, 6350), fontsize=S.fs(6.6), color=S.RED,
                    arrowprops=dict(arrowstyle="->", color=S.RED, lw=0.9))
        ax.text(23, 1050, "> 50%: αποκλεισμός, μηδέν πληρωτέο", fontsize=S.fs(6.6),
                color=S.MUTED)
        ax.set_ylim(0, 11000)

    ax_a = fig.add_axes([0.068, top_row - row_h, 0.395, row_h])
    curve_panel(ax_a, curves["over-declaration"], "υπερδήλωση έκτασης (%)",
                "(α) Ποινή υπερδήλωσης · 61 σημεία, 0–60%", note_a)

    # (β) καμπύλη έκτασης
    def note_b(ax):
        ax.axvspan(600, 1200, color=S.WARN_AMBER, alpha=0.45, zorder=0)
        ax.annotate("από 600 ha και πάνω: το maxPaymentEuros του BISS το εφαρμόζει\n"
                    "ο oracle, όχι ο κώδικας — η βάση είναι εκτάρια × αξία δικαιώματος",
                    xy=(760, 159600), xytext=(20, 58000), fontsize=S.fs(6.6), color=S.AMBER,
                    arrowprops=dict(arrowstyle="->", color=S.AMBER, lw=0.9))
        ax.text(1010, 20000, "από 1.000 ha κόβουν\nτα ενεργά δικαιώματα",
                fontsize=S.fs(6.4), color=S.MUTED, ha="center")

    ax_b = fig.add_axes([0.575, top_row - row_h, 0.395, row_h])
    curve_panel(ax_b, curves["area"], "επαληθευμένη έκταση (εκτάρια)",
                "(β) Κλιμάκωση με την έκταση · 19 σημεία, 0,2–1.200 ha", note_b,
                legend_loc="upper left", mark_colour=S.AMBER,
                mark_label="απόκλιση ερμηνείας oracle ↔ chaincode")

    # (γ) οι 17 αριθμητικές περιπτώσεις
    ax_c = fig.add_axes([0.045, low_y, 0.510, low_h])
    ax_c.axis("off")
    ax_c.set_xlim(0, 1)
    ax_c.set_ylim(0, 1)
    ax_c.text(0, 1.045, f"(γ) Οι {summ['cases']} αριθμητικές περιπτώσεις, "
                        "σε ακέραια λεπτά του ευρώ",
              fontsize=S.fs(8.6), fontweight="bold", ha="left", va="bottom")

    cols = [(0.610, "με το χέρι"), (0.762, "oracle"), (0.918, "chaincode")]
    for x, label in cols:
        ax_c.text(x, 0.965, label, fontsize=S.fs(6.6), color=S.MUTED, ha="right")
    ax_c.plot([0, 0.985], [0.945, 0.945], color=S.GRID, lw=0.7)

    step = 0.930 / len(cases)
    for i, c in enumerate(cases):
        y = 0.915 - i * step
        agree = c["agree"] == "true"
        interp = c["case"] == INTERPRETATION_CASE
        colour = S.INK if agree else (S.AMBER if interp else S.RED)
        if not agree:
            ax_c.add_patch(plt.Rectangle((-0.005, y - 0.021), 0.995, 0.042,
                                         facecolor=S.WARN_AMBER if interp else S.DENY_RED,
                                         alpha=0.5, lw=0))
        ax_c.text(0.0, y, c["case"], fontsize=S.fs(6.5), va="center", color=colour)
        for (x, _), key in zip(cols, ("handCents", "oracleCents", "contractCents")):
            ax_c.text(x, y, euro(int(c[key])), fontsize=S.fs(6.5), va="center",
                      ha="right", color=colour)
        mark = "✓" if agree else ("≠" if interp else "✗")
        ax_c.text(0.962, y, mark, fontsize=S.fs(7.2), va="center",
                  ha="center", color=colour if not agree else S.GREEN)

    ax_c.text(0, -0.035,
              f"{summ['agreements']} συμφωνίες · 1 αριθμητική απόκλιση (✗) · "
              "1 απόκλιση ερμηνείας (≠) — και οι δύο τεκμηριωμένες, καμία δεν κρύφτηκε",
              fontsize=S.fs(6.8), color=S.MUTED, ha="left", va="top")

    # (δ) απάντηση και περιορισμοί
    ax_d = fig.add_axes([0.575, low_y, 0.400, low_h])
    ax_d.axis("off")
    ax_d.set_xlim(0, 1)
    ax_d.set_ylim(0, 1)

    blocks = [
        ("Άμεση απάντηση", S.INK, [
            "Οι δύο ανεξάρτητοι έλεγχοι — ο oracle σε ακέραια λεπτά και οι",
            "αριθμητικές περιπτώσεις με το χέρι — έβγαλαν 1 αριθμητική απόκλιση",
            "και 1 απόκλιση ερμηνείας, σε 17 περιπτώσεις και 80 σημεία καμπύλης.",
            "Ο έλεγχος με μία μόνο υλοποίηση δεν θα τις έβρισκε.",
        ]),
        ("Απόκλιση ερμηνείας — το πεδίο maxPaymentEuros του BISS", S.AMBER, [
            "Ο oracle διάβασε το πεδίο του JSON ως κόφτη πληρωμής. Ο κώδικας",
            "υπολογίζει τη βάση επίτηδες ως επιλέξιμα εκτάρια × αξία δικαιώματος",
            "και δεν περνά το BISS από τον πίνακα πλαφόν — ίδια επιλογή με τα",
            "σκόπιμα ανενεργά πεδία του CIS-YF. Τα 100.000 € που μετρούν στο",
            "σύστημα είναι το escalation.thresholdEuros, δηλαδή κλιμάκωση στο",
            "Υπουργείο, όχι πλαφόν πληρωμής. Δεν είναι λάθος του chaincode.",
        ]),
        ("Αριθμητική απόκλιση — το κατώφλι του 3%", S.RED, [
            "Η απόκλιση υπολογίζεται σε float64: το (10,3−10)/10 δίνει",
            "0,030000000000000072, οριακά πάνω από το 0,03 της πολιτικής, και",
            "επιβάλλεται ποινή 50% αντί για καμία. Στα κατώφλια 20% και 50% οι",
            "ίδιες πράξεις βγαίνουν ακριβείς και το όριο τηρείται.",
        ]),
        ("Περιορισμοί", S.MUTED, [
            "Ο oracle ελέγχει ΜΟΝΟ το υπολογισμένο ποσό· είναι ερευνητικό",
            "εργαλείο και δεν τρέχει στην παραγωγή.",
            "Το RecordPaymentExecution δεν συγκρίνει το εκτελεσμένο ποσό με το",
            "ποσό της εντολής — το κενό παραμένει ανοιχτό.",
        ]),
    ]
    y = 1.0
    for title, colour, lines in blocks:
        ax_d.text(0, y, title, fontsize=S.fs(7.8), fontweight="bold", color=colour,
                  va="top")
        y -= 0.046
        for line in lines:
            ax_d.text(0, y, line, fontsize=S.fs(6.6), color=S.INK, va="top")
            y -= 0.038
        y -= 0.022

    S.provenance(fig, measured_at=env["runAt"], commit=env["gitCommit"],
                 sample=f"n = {summ['cases']} περιπτώσεις + 80 σημεία καμπύλης, "
                        f"seed: {env['seed']}",
                 sources=["ee5-amount-oracle.json", "ee5-amount-oracle.csv",
                          "ee5-amount-curves.csv"])
    S.save(fig, "F88-ee5-amount-oracle")


if __name__ == "__main__":
    main()
