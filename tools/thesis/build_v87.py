#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Χτίζει την έκδοση v87 της έκθεσης από την v86. Μόνο ευκρίνεια σχημάτων.

Η παρατήρηση 0.3 του επιβλέποντα ζητούσε τα πυκνά σχήματα να γίνουν πιο
ευδιάκριτα. Τα διαγράμματα δεν είχαν πρόβλημα πλάτους — ήταν πανοραμικά, με τα
πάνελ δίπλα-δίπλα, οπότε στο πλάτος της σελίδας κατέρρεε το ύψος και τα
γράμματα μέσα στα κουτιά έπεφταν κάτω από τα 3 pt. Οι πηγές D2 ξαναστήθηκαν
κατακόρυφα, με μεγαλύτερα fonts, και ξαναβγήκαν σε PNG άνω των 300 dpi.

Κάθε σχήμα μένει στη θέση του: ίδιο κεφάλαιο, ίδια σειρά, ίδια λεζάντα, ίδιος
αριθμός. Η μόνη εξαίρεση είναι το Σχήμα 4, που δεν χωρούσε ως ένα (δύο κλάδοι
δίπλα-δίπλα) και σπάει σε (α) και (β) κρατώντας τον αριθμό 4.

    python3 tools/thesis/build_v87.py
    python3 tools/thesis/build_v87.py --seq-reset      # τελευταίο βήμα
"""
import copy
import shutil
import sys
from pathlib import Path

import docx
import docx.text.paragraph
from docx.shared import Inches
from lxml import etree

W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"

BASE = Path("/home/papadooo/Documents/Πτυχιακή")
SRC = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v86 - λεζάντα 43 και SEQ).docx"
DST = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v87 - ευκρινή διαγράμματα).docx"

BOX = Path("/home/papadooo/Documents/Διαγραμματα-Πτυχιακη-D2")
SEQ = Path("/home/papadooo/Documents/sequence_diagrams_thesis")

WIDTH = Inches(6.4)

# σχήμα -> (δείκτης παραγράφου εικόνας, δείκτης λεζάντας, νέο PNG)
FIGURES = [
    ("1",  240, 241, BOX / "F01-seven-actors-context.png"),
    ("4",  428, 429, BOX / "F04a-domain-model-subsidy.png"),
    ("5",  449, 450, BOX / "F05-chaincode-contracts.png"),
    ("6",  484, 485, BOX / "F06-eae-state-machine.png"),
    ("6a", 486, 487, BOX / "F06b-entitlement-request-fsm.png"),
    ("7",  500, 501, BOX / "F07-pdc-hub-spoke.png"),
    ("8",  503, 504, BOX / "F08-what-is-written-where.png"),
    ("9",  557, 558, BOX / "F09-wallet-architecture.png"),
    ("16", 596, 597, BOX / "F16-signed-proposal-protobuf.png"),
    ("18", 617, 618, BOX / "F18-attack-tree.png"),
    ("38", 849, 850, SEQ / "F19-farmer-registration-selfcustody.png"),
    ("45", 878, 879, SEQ / "F21-entitlement-request-issuance.png"),
    ("54", 912, 913, SEQ / "F20-eae-submission-approval.png"),
    ("57", 927, 928, SEQ / "F22-escalation-ministry-approval.png"),
    ("62", 947, 948, SEQ / "F23-bank-payment-execution.png"),
]

# Το Σχήμα 4 σπάει στα δύο. Ο αριθμός δεν αλλάζει, ούτε η σειρά.
FIG4_CAP_PAR = 429
FIG4_LIST_PAR = 143
FIG4_B_PNG = BOX / "F04b-domain-model-entitlement.png"
FIG4_A_TEXT = ("Σχήμα 4: Μοντέλο πεδίου (α) — ο κλάδος της Ενιαίας Αίτησης "
               "Ενίσχυσης, οι κοινές κλάσεις και τα ζεύγη δημόσιας/ιδιωτικής "
               "κλάσης.")
FIG4_B_TEXT = ("Σχήμα 4: Μοντέλο πεδίου (β) — ο κλάδος των δικαιωμάτων "
               "ενίσχυσης και τα ζεύγη δημόσιας/ιδιωτικής κλάσης.")
FIG4_B_BOOKMARK = "_fig_004b"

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

    Το keep_with_next κρατά τη λεζάντα κολλητά στην εικόνα: με τα ψηλότερα
    διαγράμματα, χωρίς αυτό η λεζάντα ξεμένει μόνη της στην επόμενη σελίδα.
    """
    if par._p.find(".//" + W + "drawing") is None:
        fail("η παράγραφος δεν κρατά εικόνα")
    clear_runs(par)
    par.add_run().add_picture(str(png), width=WIDTH)
    par.paragraph_format.keep_with_next = True


def max_bookmark_id(doc):
    ids = [int(b.get(W + "id")) for b in doc.element.body.iter(W + "bookmarkStart")
           if b.get(W + "id") and b.get(W + "id").isdigit()]
    return max(ids) if ids else 0


def set_lead_text(par, text):
    """Αλλάζει μόνο το πρώτο <w:t>, αφήνοντας ανέπαφα τα πεδία PAGEREF."""
    for t in par._p.iter(W + "t"):
        t.text = text
        return
    fail("παράγραφος χωρίς κείμενο")


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--seq-reset":
        note("ο διακόπτης επαναφοράς ξαναμπήκε: %s" % restore_seq_reset(DST))
        return
    if not SRC.exists():
        fail("δεν βρέθηκε η πηγή: %s" % SRC)
    for _, _, _, png in FIGURES:
        if not png.exists():
            fail("λείπει το PNG: %s" % png)
    if not FIG4_B_PNG.exists():
        fail("λείπει το PNG: %s" % FIG4_B_PNG)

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
        targets.append((num, P[ipar], P[cpar], png))
    note("ταυτοποιήθηκαν %d σχήματα, όλες οι λεζάντες στη θέση τους"
         % len(targets))

    # --- αντικατάσταση στο ίδιο σημείο ------------------------------------
    for num, ipar, cpar, png in targets:
        swap_picture(ipar, png)
        note("Σχήμα %-3s ← %s" % (num, png.name))

    # --- Σχήμα 4: (α) εκεί που ήταν, (β) αμέσως από κάτω ------------------
    cap4 = P[FIG4_CAP_PAR]
    img4 = P[FIG4_CAP_PAR - 1]
    set_lead_text(cap4, FIG4_A_TEXT)

    new_img = copy.deepcopy(img4._p)
    for r in list(new_img.findall(W + "r")):
        new_img.remove(r)
    cap4._p.addnext(new_img)
    new_img_par = docx.text.paragraph.Paragraph(new_img, cap4._parent)
    new_img_par.add_run().add_picture(str(FIG4_B_PNG), width=WIDTH)
    new_img_par.paragraph_format.keep_with_next = True

    new_cap = copy.deepcopy(cap4._p)
    bid = max_bookmark_id(doc) + 1
    for b in list(new_cap.iter(W + "bookmarkStart")) + \
             list(new_cap.iter(W + "bookmarkEnd")):
        b.set(W + "id", str(bid))
        if b.tag == W + "bookmarkStart":
            b.set(W + "name", FIG4_B_BOOKMARK)
    for t in new_cap.iter(W + "t"):
        t.text = FIG4_B_TEXT
        break
    new_img.addnext(new_cap)
    note("Σχήμα 4 ← F04a + F04b (α/β, ίδιος αριθμός, ίδια θέση)")

    # --- κατάλογος σχημάτων: η ίδια εγγραφή δύο φορές ---------------------
    lst = P[FIG4_LIST_PAR]
    if not lst.text.startswith("Σχήμα 4:"):
        fail("η παρ. %d δεν είναι η εγγραφή του Σχήματος 4 στον κατάλογο"
             % FIG4_LIST_PAR)
    set_lead_text(lst, FIG4_A_TEXT)
    new_lst = copy.deepcopy(lst._p)
    for t in new_lst.iter(W + "t"):
        t.text = FIG4_B_TEXT
        break
    for h in new_lst.iter(W + "hyperlink"):
        h.set(W + "anchor", FIG4_B_BOOKMARK)
    for t in new_lst.iter(W + "instrText"):
        if "PAGEREF" in (t.text or ""):
            t.text = " PAGEREF %s \\h " % FIG4_B_BOOKMARK
    lst._p.addnext(new_lst)
    note("κατάλογος σχημάτων: προστέθηκε η εγγραφή του Σχήματος 4 (β)")

    doc.save(str(DST))
    note("γράφτηκε: %s (%.1f MB)" % (DST, DST.stat().st_size / 1e6))


if __name__ == "__main__":
    main()
