#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Χτίζει την έκδοση v86 της έκθεσης από την v85. Δύο διορθώσεις κειμένου.

1. Κεφάλαιο 8, η παράγραφος ανάμεσα στα Σχήματα 42 και 43 μπέρδευε δύο
   διαφορετικά πράγματα: τον κωδικό εγγραφής μίας χρήσης του email έγκρισης
   (αυτό δείχνει το Σχήμα 43) και τον κωδικό με τον οποίο κλειδώνει το wallet
   (αυτό είναι θέμα του Κεφαλαίου 5).
2. Οι λεζάντες των Σχημάτων 84-88 είχαν στυλ Caption αλλά στατικό αριθμό.
   Γίνονται ζωντανά πεδία SEQ, με τις ίδιες ακριβώς λέξεις.

    python3 tools/thesis/build_v86.py
"""
import copy
import shutil
import sys
from pathlib import Path

import docx
from docx.oxml import parse_xml

W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"
NS = 'xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"'

BASE = Path("/home/papadooo/Documents/Πτυχιακή")
SRC = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v85 - παρατηρήσεις επιβλέποντα).docx"
DST = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v86 - λεζάντα 43 και SEQ).docx"

# Η παράγραφος ανάμεσα στα Σχήματα 42 και 43, με τα σχήματα εκατέρωθεν.
STEP_TWO_PAR = 866
FIG42_PAR, FIG43_PAR = 865, 869

STEP_TWO = (
    "Στο δεύτερο βήμα ο γεωργός δίνει το ΑΦΜ του και τον κωδικό μίας χρήσης "
    "που έφτασε με το email έγκρισης. Μόλις τα δύο ταιριάξουν, εκδίδεται το "
    "πιστοποιητικό και το ιδιωτικό κλειδί μένει στη συσκευή του. Το πώς "
    "κλειδώνει και πώς επανέρχεται αυτό το κλειδί το δείχνει το Κεφάλαιο 5, "
    "στα Σχήματα 10 έως 15."
)

# Λεζάντες σώματος των Σχημάτων 84-88 (v85: δείκτες παραγράφων).
SEQ_CAPTIONS = {84: 1091, 85: 1102, 86: 1113, 87: 1124, 88: 1135}
SEQ_ID = "Figure"          # το αναγνωριστικό του μετρητή δεν εμφανίζεται πουθενά

report = []


def note(msg):
    report.append(msg)
    print(msg)


def fail(msg):
    print("ΑΠΕΤΥΧΕ: " + msg, file=sys.stderr)
    sys.exit(1)


def esc(text):
    return text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def set_text(par, text):
    """Αντικαθιστά όλο το κείμενο μιας παραγράφου κρατώντας τη μορφοποίηση."""
    runs = par.runs
    if not runs:
        fail("παράγραφος χωρίς runs")
    runs[0].text = text
    for r in runs[1:]:
        r._r.getparent().remove(r._r)


def run_xml(rpr, inner):
    return "<w:r %s>%s%s</w:r>" % (NS, rpr, inner)


def make_seq_caption(par, number, first):
    """Σπάει τη λεζάντα σε «Σχήμα » + πεδίο SEQ + το υπόλοιπο κείμενο.

    Ο πρώτος αριθμός της σειράς μηδενίζει τον μετρητή στο 84 (\\r), ώστε τα
    Σχήματα 1-83 να μένουν στατικά και η αρίθμηση να μη μετακινηθεί.
    """
    text = par.text
    head = "Σχήμα %d" % number
    if not text.startswith(head + ":"):
        fail("η παράγραφος δεν είναι η λεζάντα του Σχήματος %d" % number)
    tail = text[len(head):]          # ξεκινά από την άνω τελεία

    runs = par.runs
    if not runs:
        fail("λεζάντα χωρίς runs στο Σχήμα %d" % number)
    rpr_el = runs[0]._r.find(W + "rPr")
    from lxml import etree
    rpr = etree.tostring(rpr_el, encoding="unicode") if rpr_el is not None else ""
    # το NS δηλώνεται ήδη στο <w:r>, το αντίγραφο του rPr το κουβαλά κι αυτό

    instr = " SEQ %s%s \\* ARABIC " % (SEQ_ID, " \\r %d" % number if first else "")
    pieces = [
        run_xml(rpr, "<w:t xml:space=\"preserve\">Σχήμα </w:t>"),
        run_xml(rpr, "<w:fldChar w:fldCharType=\"begin\"/>"),
        run_xml(rpr, "<w:instrText xml:space=\"preserve\">%s</w:instrText>" % esc(instr)),
        run_xml(rpr, "<w:fldChar w:fldCharType=\"separate\"/>"),
        run_xml(rpr, "<w:t>%d</w:t>" % number),
        run_xml(rpr, "<w:fldChar w:fldCharType=\"end\"/>"),
        run_xml(rpr, "<w:t xml:space=\"preserve\">%s</w:t>" % esc(tail)),
    ]

    for r in list(runs):
        r._r.getparent().remove(r._r)
    for xml in pieces:
        par._p.append(parse_xml(xml))


def restore_seq_reset(path):
    """Μετά την ανανέωση πεδίων, το LibreOffice πετάει τον διακόπτη \\r.

    Χωρίς αυτόν, μια μελλοντική ανανέωση στο Word θα ξαναρίθμαγε τα πέντε
    σχήματα από το 1. Ο διακόπτης ξαναμπαίνει στο πρώτο πεδίο της σειράς,
    αφού το LibreOffice έχει κάνει τη δουλειά του. Τρέχει τελευταίο:

        python3 tools/thesis/build_v86.py --seq-reset
    """
    doc = docx.Document(str(path))
    want = " SEQ %s \\r 84 \\* ARABIC " % SEQ_ID
    for par in doc.paragraphs:
        if not par.text.startswith("Σχήμα 84:"):
            continue
        for t in par._p.findall(".//" + W + "instrText"):
            if "SEQ" in (t.text or ""):
                t.text = want
                doc.save(str(path))
                return want
    fail("δεν βρέθηκε το πεδίο SEQ του Σχήματος 84")


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--seq-reset":
        note("ο διακόπτης επαναφοράς ξαναμπήκε: %s" % restore_seq_reset(DST))
        return
    if not SRC.exists():
        fail("δεν βρέθηκε η πηγή: %s" % SRC)
    shutil.copy2(SRC, DST)
    doc = docx.Document(str(DST))
    P = list(doc.paragraphs)

    # ---- 1. Κεφάλαιο 8: ο κωδικός εγγραφής δεν είναι ο κωδικός του wallet --
    if not P[FIG42_PAR].text.startswith("Σχήμα 42:"):
        fail("η παρ. %d δεν είναι η λεζάντα του Σχήματος 42" % FIG42_PAR)
    if not P[FIG43_PAR].text.startswith("Σχήμα 43:"):
        fail("η παρ. %d δεν είναι η λεζάντα του Σχήματος 43" % FIG43_PAR)
    if "κωδικός ανάκτησης" not in P[STEP_TWO_PAR].text:
        fail("η παρ. %d δεν είναι αυτή που περιμέναμε" % STEP_TWO_PAR)
    set_text(P[STEP_TWO_PAR], STEP_TWO)
    note("1. ξαναγράφτηκε η παράγραφος του δεύτερου βήματος (Κεφάλαιο 8)")

    # ---- 2. Σχήματα 84-88: ζωντανή αρίθμηση SEQ, ίδιες λέξεις -------------
    for n, (fig, idx) in enumerate(sorted(SEQ_CAPTIONS.items())):
        make_seq_caption(P[idx], fig, first=(n == 0))
    note("2. λεζάντες Σχημάτων 84-88 σε πεδία SEQ: %d" % len(SEQ_CAPTIONS))

    doc.save(str(DST))
    note("γράφτηκε: %s" % DST)


if __name__ == "__main__":
    main()
