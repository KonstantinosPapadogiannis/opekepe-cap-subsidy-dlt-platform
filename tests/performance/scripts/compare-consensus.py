#!/usr/bin/env python3
"""Μ-3 — η αντιπαραβολή SmartBFT ↔ Raft (ΕΕ-2).

Παράγει τον Π10.4 και τα δεδομένα του Σ10.3. Δεν «υπολογίζει» τίποτα νέο: παίρνει
τα δύο αρχεία αλήθειας και βγάζει τη ΔΙΑΦΟΡΑ, με τρεις κανόνες που δεν
παραβιάζονται:

1. ΣΥΓΚΡΙΝΕΙ ΜΟΝΟ ΤΑ ΣΥΓΚΡΙΣΙΜΑ. Αν τα δύο τρεξίματα έγιναν σε άλλο μηχάνημα, με
   άλλο BatchTimeout ή με άλλο πλήθος δειγμάτων, η σύγκριση ΑΚΥΡΩΝΕΤΑΙ αντί να
   παραχθεί ένας ωραίος πίνακας που δεν σημαίνει τίποτα.

2. ΔΗΛΩΝΕΙ ΑΝ Η ΔΙΑΦΟΡΑ ΕΙΝΑΙ ΣΤΑΤΙΣΤΙΚΑ ΟΡΑΤΗ. Δύο διάμεσοι με επικαλυπτόμενα
   διαστήματα εμπιστοσύνης 95% δεν στοιχειοθετούν διαφορά, όσο κι αν διαφέρουν
   τα νούμερα. Στην έκθεση γράφεται «δεν διακρίθηκε διαφορά», όχι το ποσοστό.

3. ΜΕΤΑΦΕΡΕΙ ΤΗΝ ΠΑΡΑΔΟΧΗ ΜΑΖΙ ΜΕ ΤΟΝ ΑΡΙΘΜΟ. Αν οι μετρήσεις έγιναν σε ένα
   μηχάνημα, η καθυστέρηση δικτύου είναι ~0 και αυτό ΕΥΝΟΕΙ ΣΥΣΤΗΜΑΤΙΚΑ το
   SmartBFT, που ανταλλάσσει O(n²) μηνύματα. Η πραγματική διαφορά θα ήταν
   ΜΕΓΑΛΥΤΕΡΗ. Το συμπέρασμα φέρει τη σημείωση, πάντα.
"""
import argparse
import json
import os
import sys


def load(path):
    if not path or not os.path.exists(path):
        return None
    with open(path, encoding="utf-8") as fh:
        return json.load(fh)


def points_by_key(run):
    """Χαρτογραφεί κάθε σημείο σε κλειδί «όνομα|καθεστώς», για ασφαλές ταίριασμα."""
    out = {}
    for p in run.get("points", []):
        regime = (p.get("params") or {}).get("regime", "")
        offered = (p.get("params") or {}).get("offeredTps", "")
        key = f"{p['name']}|{regime}{offered}"
        out[key] = p
    return out


def comparable_meta(a_meta, b_meta):
    """Οι δύο εκτελέσεις ξεκίνησαν από τις ΙΔΙΕΣ αρχικές συνθήκες;

    ΤΟ ΚΕΝΟ ΠΟΥ ΕΚΛΕΙΣΕ ΕΔΩ (05-09-2026). Η πύλη έλεγχε μόνο το περιβάλλον —
    επεξεργαστή, μηχάνημα, παραμέτρους παρτίδας. Πέρασε έτσι μια σύγκριση που
    ΔΕΝ έπρεπε: τα δύο σκέλη του Μ-3 διάβασαν ΑΛΛΟΝ γεωργό αναφοράς (900000030
    έναντι 449470347, γιατί το DiscoverFarmerID παίρνει τον πρώτο του καθολικού)
    και έτρεξαν σε ΑΛΛΟ ύψος καθολικού. Και τα δύο αλλάζουν το αποτέλεσμα, και
    κανένα δεν ελεγχόταν (docs/28 §3.2β, docs/29 §5.6).
    """
    problems = []
    a_farmer, b_farmer = a_meta.get("referenceFarmerId"), b_meta.get("referenceFarmerId")
    if a_farmer != b_farmer:
        problems.append(
            f"γεωργός αναφοράς: BFT={a_farmer!r} vs Raft={b_farmer!r} — "
            "τα δύο σκέλη διάβασαν ΑΛΛΟ κλειδί· δήλωσέ τον ρητά με BENCH_FARMER_ID"
        )
    a_h, b_h = a_meta.get("ledgerHeightAtStart"), b_meta.get("ledgerHeightAtStart")
    if a_h is None or b_h is None:
        problems.append(
            "ύψος καθολικού στην έναρξη: λείπει από τουλάχιστον ένα αρχείο — "
            "παλιό binary· ξανατρέξε με το τρέχον bench"
        )
    elif a_h and b_h and abs(a_h - b_h) > max(50, 0.05 * max(a_h, b_h)):
        problems.append(
            f"ύψος καθολικού στην έναρξη: BFT={a_h} vs Raft={b_h} — "
            "άνισες αρχικές συνθήκες· η διαφορά μπορεί να είναι της ΒΑΣΗΣ, όχι του πρωτοκόλλου"
        )
    return problems


def _duration_ms(text):
    """«50ms» / «2s» / «1m» → χιλιοστά του δευτερολέπτου, για σύγκριση τιμών.

    Χωρίς αυτό, «2s» και «2000ms» θα φαίνονταν διαφορετικά παράθυρα ενώ είναι
    το ίδιο — και η πύλη θα έκοβε μια απολύτως έγκυρη σύγκριση.
    """
    t = (text or "").strip().lower()
    for suffix, factor in (("ms", 1.0), ("s", 1000.0), ("m", 60000.0)):
        if t.endswith(suffix):
            try:
                return float(t[: -len(suffix)]) * factor
            except ValueError:
                return None
    return None


def comparable(a_env, b_env):
    """Οι δύο εκτελέσεις μιλούν για το ίδιο πείραμα;

    ΤΟ ΚΕΝΟ ΠΟΥ ΕΚΛΕΙΣΕ ΕΔΩ (05-09-2026, δεύτερο). Η πύλη απαιτούσε ΙΔΙΟ
    `BatchTimeout` — και αυτό είναι λάθος και προς τις δύο κατευθύνσεις. Το
    `BatchTimeout` κόβει την παρτίδα ΜΟΝΟ στο etcdraft· στο SmartBFT την κόβει
    το `RequestBatchMaxInterval`. Έτσι η σύγκριση της 17-08 ΠΕΡΑΣΕ την πύλη με
    «BatchTimeout: 2s» και στα δύο σκέλη ενώ τα ενεργά παράθυρα ήταν 50 ms και
    2 s — η διαφορά των 17 φορών που δεν ήταν διαφορά συναίνεσης (docs/30 §1).
    Και αντίστροφα: η ΣΩΣΤΗ επανάληψη, που εξισώνει τα ενεργά παράθυρα βάζοντας
    `BatchTimeout: 50ms` μόνο στο Raft, θα ΚΟΠΤΟΤΑΝ από την παλιά πύλη.

    Συγκρίνεται λοιπόν το ΕΝΕΡΓΟ παράθυρο. Το ονομαστικό `BatchTimeout` μένει
    στο αρχείο ως προέλευση, αλλά δεν είναι πια αυτό που κρίνει.
    """
    problems = []
    for field, label in (
        ("cpuModel", "επεξεργαστής"),
        ("hostname", "μηχάνημα"),
        ("maxMessageCount", "MaxMessageCount"),
        ("consenters", "πλήθος consenters"),
        ("mode", "mode"),
    ):
        if a_env.get(field) != b_env.get(field):
            problems.append(f"{label}: BFT={a_env.get(field)!r} vs Raft={b_env.get(field)!r}")
    a_w, b_w = a_env.get("effectiveBatchWindow"), b_env.get("effectiveBatchWindow")
    if not a_w or not b_w or "unknown" in (a_w, b_w):
        problems.append(
            "ενεργό παράθυρο παρτίδας: λείπει από τουλάχιστον ένα αρχείο "
            f"(BFT={a_w!r} vs Raft={b_w!r}) — παλιό binary· ξανατρέξε με το τρέχον bench"
        )
    elif _duration_ms(a_w) != _duration_ms(b_w):
        problems.append(
            f"ενεργό παράθυρο παρτίδας: BFT={a_w} vs Raft={b_w} — "
            "συγκρίνονται ΔΥΟ ΡΥΘΜΙΣΕΙΣ ΠΑΡΤΙΔΑΣ, όχι δύο πρωτόκολλα· "
            "εξίσωσέ τα (OPEKEPE_BATCH_TIMEOUT στο σκέλος Raft)"
        )
    if a_env.get("ordererType") == b_env.get("ordererType"):
        problems.append(
            f"ΚΑΙ ΤΑ ΔΥΟ τρέξιμα δηλώνουν ordererType={a_env.get('ordererType')!r} — "
            "δεν συγκρίνεται τίποτα"
        )
    return problems


def ci_overlap(a, b):
    """Επικαλύπτονται τα 95% διαστήματα εμπιστοσύνης των δύο διαμέσων;"""
    return not (a["medianCi95Hi"] < b["medianCi95Lo"] or b["medianCi95Hi"] < a["medianCi95Lo"])


def pct(bft, raft):
    if raft == 0:
        return None
    return round((bft - raft) / raft * 100, 1)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bft-latency", required=True)
    ap.add_argument("--raft-latency", required=True)
    ap.add_argument("--bft-throughput")
    ap.add_argument("--raft-throughput")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    bft, raft = load(args.bft_latency), load(args.raft_latency)
    if not bft or not raft:
        sys.exit("λείπει αρχείο αλήθειας")

    problems = comparable(bft["environment"], raft["environment"])
    problems += comparable_meta(bft.get("meta") or {}, raft.get("meta") or {})
    print("── Μ-3 · SmartBFT ↔ Raft ─────────────────────────────────────────")
    if problems:
        print("\n✗ ΟΙ ΔΥΟ ΕΚΤΕΛΕΣΕΙΣ ΔΕΝ ΕΙΝΑΙ ΣΥΓΚΡΙΣΙΜΕΣ:")
        for p in problems:
            print(f"    · {p}")
        print("\n  Η σύγκριση δεν παράγεται. Ξανατρέξε τις δύο φάσεις στο ΙΔΙΟ")
        print("  μηχάνημα με τις ΙΔΙΕΣ παραμέτρους (docs/19 §4).")
        sys.exit(1)

    env = bft["environment"]
    print(f"   μηχάνημα      {env.get('cpuModel')} · {env.get('cpuCores')} πυρήνες")
    print(f"   consenters    {env.get('consenters')}   ·  ενεργό παράθυρο παρτίδας "
          f"{env.get('effectiveBatchWindow')} (BFT: RequestBatchMaxInterval · Raft: BatchTimeout)")
    print(f"   ονομαστικά    BatchTimeout BFT={bft['environment'].get('batchTimeout')} "
          f"· Raft={raft['environment'].get('batchTimeout')}   ·  MaxMessageCount {env.get('maxMessageCount')}")
    print(f"   BFT tolerance f=⌊(n−1)/3⌋   ·   Raft tolerance f=⌊(n−1)/2⌋")
    single_host = env.get("singleHost", True)
    print()

    bmap, rmap = points_by_key(bft), points_by_key(raft)
    rows = []
    print(f"   {'σημείο':<28}{'BFT p50':>10}{'Raft p50':>10}{'διαφορά':>12}   ένδειξη")
    for key in sorted(set(bmap) & set(rmap)):
        b, r = bmap[key], rmap[key]
        bt, rt = b["legs"]["total"], r["legs"]["total"]
        if bt["n"] == 0 or rt["n"] == 0:
            continue
        overlap = ci_overlap(bt, rt)
        delta = pct(bt["p50"], rt["p50"])
        verdict = "δεν διακρίνεται" if overlap else ("BFT ακριβότερο" if bt["p50"] > rt["p50"] else "BFT φθηνότερο")
        print(f"   {key:<28}{bt['p50']:>10.1f}{rt['p50']:>10.1f}{(f'{delta:+.1f}%' if delta is not None else '—'):>12}   {verdict}")
        rows.append({
            "point": key,
            "bft": {"p50": bt["p50"], "p95": bt["p95"], "ci95": [bt["medianCi95Lo"], bt["medianCi95Hi"]], "n": bt["n"]},
            "raft": {"p50": rt["p50"], "p95": rt["p95"], "ci95": [rt["medianCi95Lo"], rt["medianCi95Hi"]], "n": rt["n"]},
            "deltaPct": delta,
            "confidenceIntervalsOverlap": overlap,
            "verdict": verdict,
            # Το σκέλος commit είναι εκείνο που περιέχει τη ΣΥΝΑΙΝΕΣΗ. Αν η διαφορά
            # BFT↔Raft υπάρχει κάπου, εδώ πρέπει να φαίνεται — και αν ΔΕΝ φαίνεται
            # εδώ, τότε το κόστος της βυζαντινής ανοχής δεν είναι στην καθυστέρηση.
            "commitLeg": {"bftP50": b["legs"]["commit"]["p50"], "raftP50": r["legs"]["commit"]["p50"]},
        })

    tp_rows = []
    btp, rtp = load(args.bft_throughput), load(args.raft_throughput)
    if btp and rtp:
        print(f"\n   {'προσφ. tx/s':<28}{'BFT επιτ.':>10}{'Raft επιτ.':>12}")
        bm, rm = points_by_key(btp), points_by_key(rtp)
        for key in sorted(set(bm) & set(rm), key=lambda k: float(k.split("|")[1] or 0)):
            b, r = bm[key], rm[key]
            if not b.get("throughput") or not r.get("throughput"):
                continue
            offered = b["throughput"]["offeredTps"]
            ba, ra = b["throughput"]["achievedTps"], r["throughput"]["achievedTps"]
            flag = ""
            if b["throughput"].get("clientSaturated") or r["throughput"].get("clientSaturated"):
                flag = "  ⚠ πελάτης κορεσμένος — ΑΚΥΡΟ σημείο"
            print(f"   {offered:<28.1f}{ba:>10.2f}{ra:>12.2f}{flag}")
            tp_rows.append({
                "offeredTps": offered, "bftAchieved": ba, "raftAchieved": ra,
                "invalid": bool(flag),
            })

    out = {
        "measurement": "M-3 SmartBFT vs Raft",
        "answers": ["EE-2"],
        "environment": env,
        "effectiveBatchWindow": {
            "bft": bft["environment"].get("effectiveBatchWindow"),
            "raft": raft["environment"].get("effectiveBatchWindow"),
            "note": (
                "ΕΞΙΣΩΜΕΝΟ ΕΠΙΤΗΔΕΣ. Το ονομαστικό BatchTimeout διαφέρει "
                f"(BFT={bft['environment'].get('batchTimeout')} · "
                f"Raft={raft['environment'].get('batchTimeout')}) ακριβώς ΓΙΑ ΝΑ "
                "συμπέσει το ενεργό παράθυρο, ώστε ό,τι μένει στη διαφορά να "
                "είναι το πρωτόκολλο και όχι η ρύθμιση παρτίδας."
            ),
        },
        "assumption": (
            "ΟΛΟΙ οι φορείς σε ΕΝΑ μηχάνημα: η καθυστέρηση δικτύου είναι ~0, γεγονός που "
            "ΕΥΝΟΕΙ ΣΥΣΤΗΜΑΤΙΚΑ το SmartBFT (O(n²) μηνύματα). Η πραγματική διαφορά σε "
            "κατανεμημένη ανάπτυξη θα ήταν ΜΕΓΑΛΥΤΕΡΗ."
            if single_host else
            "Οι φορείς τρέχουν σε ΞΕΧΩΡΙΣΤΑ μηχανήματα πάνω από πραγματικό δίκτυο: η "
            "παραδοχή του «ενός μηχανήματος» ΔΕΝ ισχύει εδώ και η σύγκριση έχει "
            "εξωτερική εγκυρότητα που η βιβλιογραφία σπάνια πετυχαίνει."
        ),
        "latency": rows,
        "throughput": tp_rows,
    }
    os.makedirs(os.path.dirname(args.out), exist_ok=True)
    with open(args.out, "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, indent=2)
    print(f"\n✓ σύγκριση → {args.out}")
    print(f"\n   ΠΑΡΑΔΟΧΗ: {out['assumption']}")


if __name__ == "__main__":
    main()
