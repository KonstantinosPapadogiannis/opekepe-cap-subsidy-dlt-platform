#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Χτίζει την έκδοση v88 της έκθεσης από την v87. Τρία πράγματα, τίποτα άλλο.

1. Σχήμα 16: μπαίνει η νέα εικόνα, χωρίς καμία αναφορά σε «Part A» ή «Μέρος Α».
   Η γραμμή που έμενε είναι «Then FarmerGateway submit → peer
   (execute–order–validate)».
2. Σχήματα 84-88: οι ίδιες εικόνες με μεγαλύτερα γράμματα, σε πλάτος κειμένου
   6,40 in αντί για 6,20 in. Ίδιες λεζάντες, ίδιοι αριθμοί, ίδια θέση.
3. Καμία κενή σελίδα. Η αιτία ήταν το ίδιο μοτίβο σε 26 σημεία: μια κενή
   παράγραφος που κουβαλούσε το σπάσιμο σελίδας. Όταν το κείμενο από πάνω
   τελείωνε κοντά στο κάτω περιθώριο, η κενή γραμμή περνούσε μόνη της στην
   επόμενη σελίδα και το σπάσιμο έσπρωχνε την επικεφαλίδα μία σελίδα πιο κάτω.
   Το σπάσιμο γίνεται πλέον ιδιότητα της ίδιας της επικεφαλίδας
   (pageBreakBefore) και η κενή παράγραφος φεύγει.

Κανένα άλλο σχήμα δεν αγγίζεται: ίδιο PNG, ίδιο μέγεθος εμφάνισης με την v87.

    python3 tools/thesis/build_v88.py
    python3 tools/thesis/build_v88.py --seq-reset      # τελευταίο βήμα
"""
import shutil
import sys
from pathlib import Path

import docx
from docx.shared import Inches
from lxml import etree

W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"

BASE = Path("/home/papadooo/Documents/Πτυχιακή")
SRC = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v87 - ευκρινή διαγράμματα).docx"
DST = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v88 - ΕΕ ευκρινή, χωρίς κενές).docx"

PB = Path("/home/papadooo/Desktop/OPEKEPE-HLF/docs/figures/part-b")

WIDTH = Inches(6.4)

# σχήμα -> (δείκτης παραγράφου εικόνας, δείκτης λεζάντας, νέο PNG) — δείκτες v87
FIGURES = [
    ("16", 599, 600, PB / "F16-signed-proposal.png"),
    ("84", 1093, 1094, PB / "F84-ee1-policy-as-ledger-data.png"),
    ("85", 1104, 1105, PB / "F85-ee2-client-signing-time.png"),
    ("86", 1115, 1116, PB / "F86-ee3-private-data-access.png"),
    ("87", 1126, 1127, PB / "F87-ee4-role-and-transition-control.png"),
    ("88", 1137, 1138, PB / "F88-ee5-amount-oracle.png"),
]

SEQ_ID = "Figure"


def fail(msg):
    print("ΑΠΕΤΥΧΕ: " + msg, file=sys.stderr)
    sys.exit(1)


def note(msg):
    print(msg)


def restore_seq_reset(path):
    """Το LibreOffice πετάει τον διακόπτη \\r· ξαναμπαίνει στο Σχήμα 84."""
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


def clear_runs(par):
    for r in list(par._p.findall(W + "r")):
        par._p.remove(r)


def swap_picture(par, png):
    """Βγάζει το παλιό drawing και βάζει το νέο στην ίδια παράγραφο.

    Το keep_with_next κρατά τη λεζάντα κολλητά στην εικόνα.
    """
    if par._p.find(".//" + W + "drawing") is None:
        fail("η παράγραφος δεν κρατά εικόνα")
    clear_runs(par)
    par.add_run().add_picture(str(png), width=WIDTH)
    par.paragraph_format.keep_with_next = True


def text_of(el):
    return "".join(t.text or "" for t in el.iter(W + "t")).strip()


def is_lone_page_break(el):
    """Κενή παράγραφος που κουβαλά μόνο ένα σπάσιμο σελίδας — τίποτα άλλο."""
    if etree.QName(el).localname != "p":
        return False
    if text_of(el):
        return False
    if not any(br.get(W + "type") == "page" for br in el.iter(W + "br")):
        return False
    for tag in ("drawing", "bookmarkStart", "bookmarkEnd", "fldChar",
                "instrText", "hyperlink", "sectPr", "footnoteReference",
                "commentReference"):
        if el.find(".//" + W + tag) is not None:
            return False
    for r in el.findall(W + "r"):
        for child in r:
            if etree.QName(child).localname not in ("br", "rPr", "lastRenderedPageBreak"):
                return False
    return True


def set_page_break_before(el):
    ppr = el.find(W + "pPr")
    if ppr is None:
        ppr = etree.SubElement(el, W + "pPr")
        el.insert(0, ppr)
    if ppr.find(W + "pageBreakBefore") is not None:
        return
    tag = etree.SubElement(ppr, W + "pageBreakBefore")
    # η σειρά μέσα στο pPr μετράει: αμέσως μετά το pStyle, πριν από τα υπόλοιπα
    ppr.remove(tag)
    style = ppr.find(W + "pStyle")
    if style is not None:
        style.addnext(tag)
    else:
        ppr.insert(0, tag)


def fix_blank_pages(doc):
    """Το σπάσιμο σελίδας γίνεται ιδιότητα της επικεφαλίδας, όχι κενή γραμμή."""
    body = doc.element.body
    kids = list(body)
    moved = 0
    for i, el in enumerate(kids):
        if not is_lone_page_break(el):
            continue
        nxt = None
        for j in range(i + 1, len(kids)):
            if etree.QName(kids[j]).localname == "p":
                nxt = kids[j]
                break
        if nxt is None or not text_of(nxt):
            continue          # κενές παράγραφοι της προμετωπίδας: μένουν
        set_page_break_before(nxt)
        body.remove(el)
        moved += 1
    return moved


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--seq-reset":
        note("ο διακόπτης επαναφοράς ξαναμπήκε: %s" % restore_seq_reset(DST))
        return
    if not SRC.exists():
        fail("δεν βρέθηκε η πηγή: %s" % SRC)
    for _, _, _, png in FIGURES:
        if not png.exists():
            fail("λείπει το PNG: %s" % png)

    shutil.copy2(SRC, DST)
    doc = docx.Document(str(DST))
    P = list(doc.paragraphs)

    # --- έλεγχος ταυτότητας πριν αγγίξουμε οτιδήποτε ----------------------
    targets = []
    for num, ipar, cpar, png in FIGURES:
        head = "Σχήμα %s:" % num
        if not P[cpar].text.startswith(head):
            fail("η παρ. %d δεν είναι η λεζάντα «%s» αλλά «%s»"
                 % (cpar, head, P[cpar].text[:60]))
        if P[ipar]._p.find(".//" + W + "drawing") is None:
            fail("η παρ. %d δεν κρατά εικόνα (Σχήμα %s)" % (ipar, num))
        targets.append((num, P[ipar], png))
    note("ταυτοποιήθηκαν %d σχήματα, όλες οι λεζάντες στη θέση τους"
         % len(targets))

    # --- αντικατάσταση στο ίδιο σημείο ------------------------------------
    for num, ipar, png in targets:
        swap_picture(ipar, png)
        note("Σχήμα %-3s ← %s" % (num, png.name))

    # --- καμία κενή σελίδα -------------------------------------------------
    moved = fix_blank_pages(doc)
    note("σπασίματα σελίδας που έγιναν pageBreakBefore: %d" % moved)

    doc.save(str(DST))
    note("γράφτηκε: %s (%.1f MB)" % (DST, DST.stat().st_size / 1e6))


if __name__ == "__main__":
    main()
