#!/usr/bin/env python3
"""Σχήμα 86 — ΕΕ-3: ποιος βλέπει τα ιδιωτικά δεδομένα των ενεργών ροών.

Πηγή (αποθηκευμένο artifact, καμία νέα εκτέλεση):
  docs/benchmarks/ee3-visibility/data/ee3-visibility-matrix.json
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import matplotlib.pyplot as plt
import numpy as np
from matplotlib.patches import Rectangle

import thesis_fig_style as S

# Οι τέσσερις κατηγορίες του πειράματος. Οι δύο τελευταίες ΔΕΝ είναι απόφαση PDC:
# είναι όριο εγκατάστασης και όριο τοπολογίας, και χρωματίζονται διαφορετικά.
CAT = {
    "read": ("διάβασε", S.OK_GREEN, S.INK),
    "pdc-denied": ("άρνηση από την πολιτική της συλλογής", S.DENY_RED, S.INK),
    "not-approved": ("δεν ενέκρινε τον ορισμό του chaincode", S.WARN_AMBER, S.INK),
    "no-peer": ("δεν έχει peer (client-only)", S.NEUTRAL, S.MUTED),
}
ORG_LABEL = {
    "opekepe": "ΟΠΕΚΕΠΕ", "aade": "ΑΑΔΕ", "regional": "Περιφέρεια",
    "ministry": "Υπουργείο", "bank": "Τράπεζα", "euobserver": "Παρατηρητής ΕΕ",
    "farmers": "Γεωργός",
}


def col_label(collection):
    """Δύο γραμμές: chaincode από πάνω, ζεύγος φορέων από κάτω."""
    name = collection.replace("-collection", "")
    if name.startswith("entitlement-"):
        return "entitlement-\n" + name[len("entitlement-"):]
    return "subsidy-\n" + name


def main():
    S.apply_style()
    d = S.read_json("ee3-visibility/data/ee3-visibility-matrix.json")
    env, scope = d["environment"], d["scope"]
    layer_a = d["layerA_chaincodeRead"]
    layer_b = d["layerB_dissemination"]

    fig = plt.figure(figsize=(12.77, 8.74))

    # ── (α) Στρώμα Α: ερώτημα μέσω chaincode ──────────────────────────────────
    ax = fig.add_axes([0.135, 0.495, 0.315, 0.325])
    labels, colours, texts = [], [], []
    for r in layer_a:
        name = ORG_LABEL[r["org"]]
        if r.get("viaPeerOf"):
            name = f"Γεωργός μέσω\npeer ΟΠΕΚΕΠΕ"
        labels.append(name)
        colours.append(CAT[r["actual"]][1])
        texts.append(f"{r['payloadBytes']} bytes" if r["payloadBytes"] else CAT[r["actual"]][0])
    y = np.arange(len(labels))[::-1]
    for i, (yy, c, t) in enumerate(zip(y, colours, texts)):
        ax.add_patch(Rectangle((0, yy - 0.38), 1, 0.76, facecolor=c, edgecolor=S.PAPER, lw=1.4))
        ax.text(0.5, yy, t, ha="center", va="center", fontsize=S.fs(7.6), color=S.INK)
    ax.set_xlim(0, 1)
    ax.set_ylim(-0.6, len(labels) - 0.4)
    ax.set_yticks(y)
    ax.set_yticklabels(labels, fontsize=S.fs(7.6))
    ax.set_xticks([])
    for sp in ax.spines.values():
        sp.set_visible(False)
    ax.set_title("(α) Ίδιο ερώτημα, ίδια ορίσματα, από κάθε φορέα\n"
                 "GetFarmerParcels στο\n"
                 "entitlement-opekepe-regional-collection",
                 loc="left", fontsize=S.fs(9.5))
    ax.set_xlabel("πολιτική συλλογής: OR('OpekepeMSP.member','RegionalMSP.member')",
                  fontsize=S.fs(7.6), color=S.MUTED)

    # ── (β) Στρώμα Β: τι κρατά η βάση κάθε φορέα ──────────────────────────────
    ax = fig.add_axes([0.545, 0.495, 0.435, 0.325])
    cols = [c["collection"] for c in d["collections"]]
    usage = {c["collection"]: c["usage"] for c in d["collections"]}
    orgs = [r["org"] for r in layer_a if not r.get("viaPeerOf")]
    cell = {(r["org"], r["collection"]): r for r in layer_b}
    for j, col in enumerate(cols):
        for i, org in enumerate(orgs[::-1]):
            r = cell.get((org, col))
            if r is None:
                face, txt, colour = S.NEUTRAL, "δεν έχει peer", S.MUTED
            elif r["storesContent"] == "yes":
                face, txt, colour = S.OK_GREEN, f"περιεχόμενο\n({r['privateDocs']} εγγραφή)", S.INK
            elif r["storesHashes"] == "yes":
                face, txt, colour = S.WARN_AMBER, "μόνο hashes", S.INK
            else:
                face, txt, colour = S.NEUTRAL, "—", S.MUTED
            ax.add_patch(Rectangle((j - 0.46, i - 0.42), 0.92, 0.84,
                                   facecolor=face, edgecolor=S.PAPER, lw=1.4))
            ax.text(j, i, txt, ha="center", va="center", fontsize=S.fs(6.6), color=colour)
    ax.set_xlim(-0.55, len(cols) - 0.45)
    ax.set_ylim(-0.6, len(orgs) - 0.4)
    ax.set_xticks(range(len(cols)))
    ax.set_xticklabels(
        [col_label(c) + ("\n(δηλωμένη, ανενεργή)" if usage[c] == "declared-only" else "")
         for c in cols], fontsize=S.fs(6.6))
    ax.set_yticks(range(len(orgs)))
    ax.set_yticklabels([ORG_LABEL[o] for o in orgs[::-1]], fontsize=S.fs(7.6))
    ax.tick_params(length=0)
    for sp in ax.spines.values():
        sp.set_visible(False)
    ax.set_title("(β) Τι κρατά πραγματικά η CouchDB κάθε φορέα\n"
                 "απευθείας ανάγνωση των βάσεων ιδιωτικών\n"
                 "δεδομένων, χωρίς chaincode",
                 loc="left", fontsize=S.fs(9.5))

    # ── (γ) εμβέλεια και όρια της μέτρησης ────────────────────────────────────
    ax = fig.add_axes([0.045, 0.075, 0.44, 0.36])
    ax.axis("off")
    ax.text(0, 1.0, "Απάντηση", fontsize=S.fs(8.8), fontweight="bold", va="top", color=S.INK)
    answer = [
        "Οι δύο φορείς που ονομάζει η πολιτική της συλλογής διάβασαν το ιδιωτικό",
        "περιεχόμενο· κανένας άλλος δεν το πήρε. Η άρνηση έρχεται από το Fabric,",
        "όχι από τον κώδικα του συμβολαίου.",
        "",
        "Η CouchDB επιβεβαιώνει το ίδιο ένα στρώμα πιο κάτω: οι μη-μέλη φορείς",
        "κρατούν μόνο τα hashes της συλλογής, ώστε να επικυρώνουν χωρίς να βλέπουν.",
    ]
    for i, line in enumerate(answer):
        ax.text(0.012, 0.90 - i * 0.105, line, fontsize=S.fs(8), va="top", color=S.INK)

    ax = fig.add_axes([0.525, 0.075, 0.455, 0.36])
    ax.axis("off")
    ax.text(0, 1.0, "Τι ΔΕΝ αποδεικνύει αυτή η μέτρηση", fontsize=S.fs(8.8), fontweight="bold",
            va="top", color=S.RED)
    limits = [
        "Οι δύο τελευταίες κατηγορίες δεν είναι απόφαση PDC: το «δεν ενέκρινε τον",
        "ορισμό» είναι όριο εγκατάστασης και το «δεν έχει peer» όριο τοπολογίας.",
        "Οι φορείς αυτοί δεν φτάνουν ποτέ στον έλεγχο της συλλογής.",
        "",
        "Οι τρεις συλλογές του subsidy-chaincode δεν έχουν δεδομένα στο σημερινό",
        "ledger: η αίτηση του σεναρίου είναι ακόμη σε SUBMITTED. Η διαδρομή",
        "εγγραφής υπάρχει στον κώδικα και καλύπτεται από unit tests, αλλά εδώ",
        "ΔΕΝ μετρήθηκε ζωντανή απομόνωση γι' αυτές.",
        "",
        "Η opekepe-bank-collection δηλώνεται αλλά δεν έχει κανένα σημείο κλήσης:",
        "δεν είναι ενεργή ιδιωτική ροή και δεν παρουσιάζεται ως τέτοια.",
        "",
        "Ιδιωτικά είναι μόνο το φορολογικό στοιχείο της ΑΑΔΕ και το στοιχείο γης",
        "της Περιφέρειας. Η ίδια η αίτηση, η κατάστασή της, τα αγροτεμάχια, η",
        "καμπάνια και η πολιτική ζουν στο κοινό world state.",
    ]
    for i, line in enumerate(limits):
        ax.text(0.012, 0.92 - i * 0.0625, line, fontsize=S.fs(8), va="top", color=S.INK)

    fig.suptitle("Σχήμα 86 — ΕΕ-3: επιλεκτική πρόσβαση στα ιδιωτικά δεδομένα των ενεργών ροών",
                 x=0.012, y=0.982, ha="left", va="top", fontsize=S.fs(13), fontweight="bold")
    fig.text(0.012, 0.945,
             f"Κανάλι {env['channel']} · δίκτυο dev, όλοι οι φορείς σε ένα μηχάνημα — "
             "όχι το production mesh · έλεγχος μόνο ανάγνωσης",
             fontsize=S.fs(8.2), color=S.MUTED, ha="left", va="top")

    S.provenance(
        fig,
        measured_at=env["runAt"],
        commit=env["gitCommit"],
        sample=f"{len(layer_a)} ερωτήματα στρώματος Α + {len(layer_b)} κελιά στρώματος Β, "
               f"seed: {env['seed']}",
        sources=["ee3-visibility-matrix.json", "ee3-visibility-matrix.csv"],
    )
    S.save(fig, "F86-ee3-private-data-access")


if __name__ == "__main__":
    main()
