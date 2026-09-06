"""Κοινό ύφος και υποσέλιδο προέλευσης για τα σχήματα 84–88 του Μέρους Β.

Κάθε σχήμα παράγεται ΜΟΝΟ από αποθηκευμένα artifacts (CSV/JSON) του καταλόγου
`docs/benchmarks/`. Το υποσέλιδο κάθε εικόνας καταγράφει το commit, την ημερομηνία
εκτέλεσης της μέτρησης, το μέγεθος δείγματος ή τον seed και το αρχείο δεδομένων,
ώστε η εικόνα να μην μπορεί να αποσυνδεθεί από την πηγή της.
"""

from __future__ import annotations

import json
import os
import subprocess
from datetime import datetime, timezone
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
BENCH = ROOT / "docs" / "benchmarks"
OUT = ROOT / "docs" / "figures" / "part-b"

# Παλέτα «Χαρτί & Μελάνι»: ουδέτερο φόντο, σκούρο μελάνι, λίγα κορεσμένα χρώματα.
INK = "#1b1b1f"
MUTED = "#6b6b73"
GRID = "#d8d8dd"
PAPER = "#ffffff"

BLUE = "#2f5d8a"
TEAL = "#2a7f7a"
AMBER = "#c9821b"
RED = "#b3352c"
GREEN = "#3f7d3a"
GREY = "#9a9aa2"
VIOLET = "#6a4d8f"

OK_GREEN = "#cfe3cb"
WARN_AMBER = "#f2ddb6"
DENY_RED = "#eecfcc"
NEUTRAL = "#e8e8ec"


# Κλίμακα για ανάγνωση στο PDF στο 100%, χωρίς zoom (παρατήρηση Τσαδήμα).
SCALE = 1.32


def fs(pt: float) -> float:
    """Μεγέθυνση pt ώστε τα πυκνά πάνελ να διαβάζονται στο πλάτος κειμένου."""
    return round(pt * SCALE, 1)


def apply_style() -> None:
    plt.rcParams.update(
        {
            "font.family": "DejaVu Sans",
            "font.size": fs(9),
            "axes.titlesize": fs(10),
            "axes.titleweight": "bold",
            "axes.labelsize": fs(9),
            "axes.edgecolor": MUTED,
            "axes.labelcolor": INK,
            "axes.facecolor": PAPER,
            "figure.facecolor": PAPER,
            "text.color": INK,
            "xtick.color": INK,
            "ytick.color": INK,
            "xtick.labelsize": fs(8),
            "ytick.labelsize": fs(8),
            "legend.fontsize": fs(8),
            "legend.frameon": False,
            "grid.color": GRID,
            "grid.linewidth": 0.6,
            "savefig.dpi": 300,
            "svg.fonttype": "none",
        }
    )


def read_json(rel: str) -> dict:
    with open(BENCH / rel, encoding="utf-8") as fh:
        return json.load(fh)


def git_commit() -> str:
    try:
        return subprocess.check_output(
            ["git", "-C", str(ROOT), "rev-parse", "--short", "HEAD"], text=True
        ).strip()
    except Exception:  # pragma: no cover - το υποσέλιδο δεν πρέπει να ρίξει το σχήμα
        return "unknown"


def _pack(parts, sep: str, size_pt: float, limit_pt: float):
    """Μοιράζει τα κομμάτια σε γραμμές που χωρούν στο πλάτος του καμβά.

    Το πλάτος υπολογίζεται κατά προσέγγιση (0,55 em ανά χαρακτήρα για τη
    DejaVu Sans). Η εκτίμηση είναι επίτηδες γενναιόδωρη: μια γραμμή παραπάνω
    δεν βλάπτει, ένα κομμένο υποσέλιδο ναι.
    """
    per_char = 0.55 * size_pt
    lines, cur = [], ""
    for part in parts:
        cand = part if not cur else cur + sep + part
        if cur and len(cand) * per_char > limit_pt:
            lines.append(cur)
            cur = part
        else:
            cur = cand
    if cur:
        lines.append(cur)
    return lines


def provenance(fig, *, measured_at: str, commit: str, sample: str, sources) -> None:
    """Γράφει το υποσέλιδο προέλευσης στο κάτω μέρος της εικόνας.

    Οι γραμμές στοιβάζονται από κάτω προς τα πάνω, με απόλυτο βήμα σε ίντσες,
    ώστε το υποσέλιδο να μη βγαίνει ποτέ έξω από τον καμβά όσο κι αν μεγαλώσουν
    τα γράμματα.
    """
    if isinstance(sources, str):
        sources = [sources]
    plotted = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
    size = fs(7.2)
    limit = (fig.get_figwidth() - 0.16) * 72
    lines = _pack(
        [f"commit {commit}", f"μέτρηση {measured_at}", sample, f"σχεδίαση {plotted}"],
        "  ·  ", size, limit,
    )
    lines += _pack(["δεδομένα: " + sources[0]] + list(sources[1:]), "   ", size, limit)
    step = size * 1.32 / 72.0
    bottom = 0.055
    H = fig.get_figheight()
    for i, line in enumerate(reversed(lines)):
        fig.text(0.006, (bottom + i * step) / H, line, fontsize=size,
                 color=MUTED, ha="left", va="bottom")


def wrap_to(text: str, size_pt: float, width_in: float):
    """Σπάει το κείμενο σε γραμμές που χωρούν σε δεδομένο πλάτος (κατά προσέγγιση)."""
    import textwrap

    n = max(12, int(width_in * 72.0 / (0.55 * size_pt)))
    return textwrap.wrap(text, n) or [text]


def block(fig, x_in: float, top_in: float, entries) -> float:
    """Γράφει μπλοκ κειμένου με απόλυτο βήμα γραμμής, μετρημένο σε ίντσες.

    Κάθε εγγραφή είναι (κείμενο, μέγεθος σε pt, χρώμα, έντονο, κενό πριν σε pt)
    και προαιρετικά μια έκτη τιμή: εσοχή σε ίντσες. Επιστρέφει το ύψος στο οποίο
    κατέληξε, ώστε τα μπλοκ να στοιβάζονται χωρίς να πέφτει το ένα πάνω στο άλλο.
    """
    W, H = fig.get_figwidth(), fig.get_figheight()
    y = top_in
    for entry in entries:
        text, size, colour, bold, pad = entry[:5]
        indent = entry[5] if len(entry) > 5 else 0.0
        y -= pad / 72.0
        fig.text((x_in + indent) / W, y / H, text, fontsize=size, color=colour,
                 fontweight=("bold" if bold else "normal"), ha="left", va="top")
        y -= size * 1.30 / 72.0
    return y


def save(fig, name: str) -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    for ext in ("svg", "png"):
        path = OUT / f"{name}.{ext}"
        fig.savefig(path, format=ext, dpi=300, facecolor=PAPER)
        print(f"  → {os.path.relpath(path, ROOT)}")
    plt.close(fig)
