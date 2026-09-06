#!/usr/bin/env python3
"""Σχήμα 87 — ΕΕ-4: ρόλοι, μεταβάσεις και το στρώμα του endorsement.

Πηγές (αποθηκευμένα artifacts, καμία νέα εκτέλεση):
  docs/benchmarks/ee4-authorization/data/ee4-authorization-matrix.json
  docs/benchmarks/ee4-authorization/data/ee4-endorsement-policies.json
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import matplotlib.pyplot as plt
import numpy as np
from matplotlib.patches import FancyArrowPatch, FancyBboxPatch, Rectangle

import thesis_fig_style as S

STATES = ["SUBMITTED", "UNDER_VALIDATION", "VALIDATION_COMPLETE", "ELIGIBILITY_ASSESSED",
          "APPROVED", "PAYMENT_ORDERED", "PAYMENT_COMPLETE"]
# Πού καταλήγει κάθε λειτουργία που έγινε δεκτή — από τον κώδικα των συμβολαίων.
LANDS_IN = {
    "ApplicationContract.ValidateCompleteness": "UNDER_VALIDATION",
    "ValidationContract.RecordTaxValidation": "UNDER_VALIDATION",
    "ValidationContract.RecordRegionalLandValidation": "UNDER_VALIDATION",
    "ValidationContract.RecordLPISValidation": "UNDER_VALIDATION",
    "ValidationContract.CollectAuthorityValidations": "VALIDATION_COMPLETE",
    "EligibilityContract.AssessEligibility": "ELIGIBILITY_ASSESSED",
    "ApprovalContract.RecordMinistryDecision": "ELIGIBILITY_ASSESSED",
    "ApprovalContract.FinalizeApprovalDecision": "APPROVED",
    "PaymentContract.IssuePaymentOrder": "PAYMENT_ORDERED",
    "PaymentContract.RecordPaymentExecution": "PAYMENT_COMPLETE",
    "ApplicationContract.CancelApplication": "CANCELLED",
}
MSP_SHORT = {"OpekepeMSP": "ΟΠΕΚΕΠΕ", "AADEMSP": "ΑΑΔΕ", "RegionalMSP": "Περιφέρεια",
             "MinistryMSP": "Υπουργείο", "BankMSP": "Τράπεζα",
             "EUObserverMSP": "Παρατ. ΕΕ", "FarmersMSP": "Γεωργός"}
NUM_GEN = {2: "δύο", 3: "τριών", 4: "τεσσάρων", 5: "πέντε", 6: "έξι", 7: "επτά"}
MSP_COLOUR = {"OpekepeMSP": S.BLUE, "AADEMSP": S.TEAL, "RegionalMSP": S.GREEN,
              "MinistryMSP": S.VIOLET, "BankMSP": S.AMBER}


def short(op):
    return op.split(".", 1)[1]


def state_machine(ax, transitions, roles):
    """Σχεδιάζει την πραγματική μηχανή καταστάσεων από τις δεκτές μεταβάσεις.

    Οι ακμές αριθμούνται και εξηγούνται σε υπόμνημα, ώστε τα ονόματα των
    λειτουργιών να μη στριμώχνονται πάνω στα βέλη.
    """
    owner = {r["operation"]: r["msp"] for r in roles if r["outcome"] == "accepted"}
    accepted = [t for t in transitions if t["outcome"] == "accepted"]

    chain, loops, cancels = [], [], []
    for t in accepted:
        op, src, dst = t["operation"], t["fromState"], LANDS_IN[t["operation"]]
        if dst == "CANCELLED":
            cancels.append((op, src))
        elif dst == src:
            if op not in [o for o, _ in loops]:
                loops.append((op, src))
        else:
            chain.append((op, src, dst))

    xs = {s: 0.060 + i * 0.146 for i, s in enumerate(STATES)}
    ax.set_xlim(-0.005, 1.005)
    ax.set_ylim(0, 1)
    ax.axis("off")
    bw, by = 0.116, 0.80

    def box(name, x, y, w=bw, h=0.155, colour=S.INK, face="#f2f4f7"):
        ax.add_patch(FancyBboxPatch((x - w / 2, y - h / 2), w, h,
                                    boxstyle="round,pad=0.004,rounding_size=0.010",
                                    facecolor=face, edgecolor=colour, lw=1.0))
        ax.text(x, y, name.replace("_", "\n"), ha="center", va="center",
                fontsize=S.fs(6.6), color=S.INK)

    for st in STATES:
        box(st, xs[st], by)
    box("CANCELLED", xs["VALIDATION_COMPLETE"], 0.30, colour=S.RED, face="#fbf0ef")

    def badge(x, y, n, colour):
        ax.add_patch(plt.Circle((x, y), 0.0125, facecolor=S.PAPER, edgecolor=colour,
                                lw=0.9, zorder=5))
        ax.text(x, y, str(n), ha="center", va="center", fontsize=S.fs(6.5), color=colour,
                zorder=6, fontweight="bold")

    legend = []
    n = 0
    for op, src, dst in chain:
        n += 1
        msp = owner.get(op, "")
        colour = MSP_COLOUR.get(msp, S.GREY)
        x0, x1 = xs[src] + bw / 2, xs[dst] - bw / 2
        ax.add_patch(FancyArrowPatch((x0, by), (x1, by), arrowstyle="-|>",
                                     mutation_scale=8, color=colour, lw=1.1, zorder=2))
        badge((x0 + x1) / 2, by, n, colour)
        legend.append((n, short(op), MSP_SHORT[msp], colour, ""))

    per_state = {}
    for op, src in loops:
        per_state.setdefault(src, []).append(op)
    seen = {}
    for op, src in loops:
        n += 1
        msp = owner.get(op, "")
        colour = MSP_COLOUR.get(msp, S.GREY)
        k = seen.get(src, 0)
        seen[src] = k + 1
        # όταν πολλές καταγραφές γυρίζουν στην ίδια κατάσταση, οι βρόχοι ανοίγουν
        # πλάγια ώστε να μην πέφτει ο ένας πάνω στον άλλον
        span = len(per_state[src])
        x = xs[src] + (k - (span - 1) / 2) * 0.040
        ax.add_patch(FancyArrowPatch((x - 0.017, by + 0.078), (x + 0.017, by + 0.078),
                                     arrowstyle="-|>", mutation_scale=7, color=colour,
                                     lw=0.9, connectionstyle="arc3,rad=-0.95", zorder=2))
        badge(x, by + 0.150, n, colour)
        legend.append((n, short(op), MSP_SHORT[msp], colour,
                       "καταγραφή χωρίς αλλαγή κατάστασης"))

    n += 1
    cancel_op = cancels[0][0]
    cancel_msp = owner.get(cancel_op, "")
    for _, src in cancels:
        ax.add_patch(FancyArrowPatch((xs[src], by - 0.078),
                                     (xs["VALIDATION_COMPLETE"] - 0.03, 0.385),
                                     arrowstyle="-|>", mutation_scale=8, color=S.RED,
                                     lw=0.9, connectionstyle="arc3,rad=0.10", zorder=2))
    badge(xs["UNDER_VALIDATION"] + 0.012, 0.50, n, S.RED)
    legend.append((n, short(cancel_op), MSP_SHORT[cancel_msp], S.RED,
                   "μόνο από " + " και ".join(src for _, src in cancels)))

    # υπόμνημα ακμών, σε δύο στήλες
    half = (len(legend) + 1) // 2
    for k, (num, op, msp, colour, note) in enumerate(legend):
        col, row = k // half, k % half
        x = 0.52 + col * 0.245
        y = 0.53 - row * 0.104
        badge(x, y, num, colour)
        ax.text(x + 0.020, y, f"{op} · {msp}", fontsize=S.fs(6.9), va="center", color=S.INK)
        if note:
            ax.text(x + 0.020, y - 0.047, note, fontsize=S.fs(6.2), va="center", color=S.MUTED)


def main():
    S.apply_style()
    d = S.read_json("ee4-authorization/data/ee4-authorization-matrix.json")
    e = S.read_json("ee4-authorization/data/ee4-endorsement-policies.json")
    env, summary = d["environment"], d["summary"]
    orgs = d["organizations"]

    H = 11.30
    fig = plt.figure(figsize=(13.35, H))
    fy = lambda inches: inches / H

    # ── (α) η πραγματική μηχανή καταστάσεων ───────────────────────────────────
    a_top, a_h = fy(H - 1.686), fy(2.753)
    ax = fig.add_axes([0.028, a_top - a_h, 0.945, a_h])
    state_machine(ax, d["transitionMatrix"], d["roleMatrix"])
    ax.set_title("(α) Η πραγματική μηχανή καταστάσεων της αίτησης — "
                 f"{summary['transitionProbes']} δοκιμές μετάβασης, "
                 f"{summary['accepted']} δεκτές, {summary['denied']} απορρίψεις ρόλου, "
                 f"{summary['mismatchCount']} αναντιστοιχίες",
                 loc="left", fontsize=S.fs(9.5))

    # ── (β) ποιος φορέας επιτρέπεται σε κάθε λειτουργία ───────────────────────
    b_top, b_h = a_top - a_h - fy(0.50), fy(3.003)
    ax = fig.add_axes([0.155, b_top - b_h, 0.355, b_h])
    ops = []
    for r in d["roleMatrix"]:
        if r["operation"] not in ops:
            ops.append(r["operation"])
    cellmap = {(r["operation"], r["msp"]): r["outcome"] for r in d["roleMatrix"]}
    for i, op in enumerate(ops[::-1]):
        for j, msp in enumerate(orgs):
            ok = cellmap[(op, msp)] == "accepted"
            ax.add_patch(Rectangle((j - 0.46, i - 0.42), 0.92, 0.84,
                                   facecolor=S.OK_GREEN if ok else "#f4f4f7",
                                   edgecolor=S.PAPER, lw=1.2))
            ax.text(j, i, "✓" if ok else "·", ha="center", va="center",
                    fontsize=S.fs(8) if ok else S.fs(7), color=S.INK if ok else S.GREY)
    ax.set_xlim(-0.55, len(orgs) - 0.45)
    ax.set_ylim(-0.6, len(ops) - 0.4)
    ax.set_xticks(range(len(orgs)))
    ax.set_xticklabels([MSP_SHORT[m] for m in orgs], fontsize=S.fs(6.8), rotation=35, ha="right")
    ax.set_yticks(range(len(ops)))
    ax.set_yticklabels([short(o) for o in ops[::-1]], fontsize=S.fs(6.8))
    ax.tick_params(length=0)
    for sp in ax.spines.values():
        sp.set_visible(False)
    ax.set_title("(β) Έλεγχος ρόλου μέσα στον κώδικα του συμβολαίου\n"
                 f"{summary['roleProbes']} δοκιμές: κάθε λειτουργία από κάθε MSP, "
                 "στη σωστή κατάσταση",
                 loc="left", fontsize=S.fs(9.5))

    # ── (γ) το στρώμα του endorsement, που τα unit tests δεν φτάνουν ──────────
    gx = 0.585 * 13.35
    room = 13.35 - gx - 0.22          # ό,τι μένει ως τη δεξιά άκρη, σε ίντσες
    entries = [("Το δεύτερο στρώμα: endorsement policy στο ζωντανό κανάλι",
                S.fs(8.4), S.INK, True, 0)]
    for cc in e["chaincodes"]:
        entries.append((cc["chaincode"], S.fs(8), S.INK, True, 4, 0.10))
        for ln in S.wrap_to(cc["endorsementPolicy"], S.fs(7.2), room - 0.26):
            entries.append((ln, S.fs(7.2), S.BLUE, False, 0, 0.26))
        entries.append((f"sequence {cc['sequence']} · version {cc['version']} · "
                        f"εγκρίθηκε από {len(cc['approvedBy'])} από {len(orgs)} φορείς",
                        S.fs(7.2), S.MUTED, False, 0, 0.26))
    entries.append(("Κενό μεταξύ των δύο στρωμάτων", S.fs(8.4), S.RED, True, 9))

    # Κάθε λειτουργία χωρίς έλεγχο MSP κρίνεται από το endorsement ΤΟΥ ΔΙΚΟΥ ΤΗΣ
    # chaincode — γι' αυτό η πολιτική διαβάζεται ανά chaincode και δεν γράφεται
    # σταθερή μέσα στο σχήμα.
    cc_by_name = {c["chaincode"]: c for c in e["chaincodes"]}
    for w in d["unguardedWritePaths"]:
        op, cc_name = w["operation"], w["chaincode"]
        cc = cc_by_name.get(cc_name, {})
        principals = cc.get("principals", [])
        names = ", ".join(MSP_SHORT.get(pr.split(".")[0], pr) for pr in principals)
        n_gen = NUM_GEN.get(len(principals), str(len(principals)))
        needs_all = cc.get("endorsementPolicy", "").startswith("AND(")
        if needs_all:
            second = (f"endorsement του {cc_name}: AND({names}) — "
                      "χρειάζονται οι υπογραφές όλων")
            colour = S.INK
        else:
            second = (f"endorsement του {cc_name}: OR {n_gen} φορέων — "
                      "αρκεί η υπογραφή ενός")
            colour = S.RED
        entries.append((f"{op} — κανένας έλεγχος MSP στον κώδικα του συμβολαίου",
                        S.fs(6.8), colour, False, 4, 0.10))
        for ln in S.wrap_to(second, S.fs(6.8), room - 0.26):
            entries.append((ln, S.fs(6.8), colour, False, 0, 0.26))
    S.block(fig, gx, (b_top) * H, entries)

    # ── (δ) τι σημαίνει και τι δεν σημαίνει ───────────────────────────────────
    S.block(fig, 0.034 * 13.35, 1.90,
            [("Απάντηση", S.fs(8.8), S.INK, True, 0)] +
            [(t, S.fs(8), S.INK, False, 3 if i == 0 else 0) for i, t in enumerate([
                "Κάθε λειτουργία δέχεται ακριβώς έναν φορέα και ακριβώς τις",
                "καταστάσεις που ορίζει η ροή. Καμία από τις 165 δοκιμές δεν",
                "βρήκε αναντιστοιχία με το αναμενόμενο.",
            ])])

    S.block(fig, 0.526 * 13.35, 1.90,
            [("Περιορισμός", S.fs(8.8), S.RED, True, 0)] +
            [(t, S.fs(8), S.INK, False, 3 if i == 0 else 0) for i, t in enumerate([
                "Το mock stub δεν αποτιμά endorsement policy: ο πίνακας (β) αποδεικνύει",
                "τους ελέγχους του συμβολαίου, όχι το endorsement του Fabric. Το",
                "IssueEntitlements γράφει χωρίς έλεγχο MSP στον κώδικα, με OR τεσσάρων",
                "φορέων από κάτω — δεν είναι υλοποιημένη εγγύηση.",
            ])])

    fig.suptitle("Σχήμα 87 — ΕΕ-4: έλεγχος ρόλων και επιτρεπτών μεταβάσεων,\n"
                 "από την υποβολή ως την εντολή πληρωμής",
                 x=0.012, y=fy(H - 0.15), ha="left", va="top", fontsize=S.fs(13),
                 fontweight="bold")
    fig.text(0.012, fy(H - 0.80),
             "Πίνακες (α) και (β): in-process mock stub, χωρίς peer Fabric · "
             "πίνακας (γ): ανάγνωση του ορισμού των chaincodes στο κανάλι "
             f"{e['environment']['channel']} του δικτύου dev",
             fontsize=S.fs(8.2), color=S.MUTED, ha="left", va="top")

    S.provenance(
        fig,
        measured_at=env["runAt"],
        commit=env["gitCommit"],
        sample=f"n = {summary['roleProbes']} + {summary['transitionProbes']} δοκιμές, "
               f"seed: {env['seed']}",
        sources=["ee4-authorization-matrix.json", "ee4-endorsement-policies.json"],
    )
    S.save(fig, "F87-ee4-role-and-transition-control")


if __name__ == "__main__":
    main()
