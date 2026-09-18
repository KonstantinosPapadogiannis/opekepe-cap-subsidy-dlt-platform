#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Παράγει την έκδοση v84 της έκθεσης του Μέρους Β από το σημερινό .docx.

Τι κάνει:
  1. Αντιγράφει την πηγή στο αρχείο εξόδου (η πηγή δεν αγγίζεται ποτέ).
  2. Διορθώνει «Ζέρβας» σε «Ζέρβα» παντού.
  3. Ξαναγράφει τις παραγράφους που περιέχουν παρωχημένες ή λανθασμένες
     διατυπώσεις (v84_text.REWRITES).
  4. Ενημερώνει τον Πίνακα 1 με τα πέντε κλειδωμένα ερευνητικά ερωτήματα.
  5. Γράφει τη νέα ενότητα 9.12 με τις πέντε υποενότητες και τα Σχήματα 84-88.
  6. Μετατρέπει τις πέντε απαντήσεις της 10.2 σε πραγματικές υποενότητες.
  7. Προσθέτει τις πέντε νέες εγγραφές στον ΚΑΤΑΛΟΓΟ ΣΧΗΜΑΤΩΝ.

Δεν αγγίζει τη ζωντανή υποδομή, δεν τρέχει πειράματα, δεν παράγει PDF.
"""
import copy
import shutil
import sys
from pathlib import Path

import docx
from docx.oxml.ns import qn
from docx.shared import Inches
from docx.text.paragraph import Paragraph

sys.path.insert(0, str(Path(__file__).resolve().parent))
import v84_text as T

HOME = Path.home()
SRC = HOME / "Documents" / "Πτυχιακή" / "Πτυχιακή Μέρος Β - Παπαδογιάννης.docx"
DST = (HOME / "Documents" / "Πτυχιακή" /
       "Πτυχιακή Μέρος Β - Παπαδογιάννης (v84 - πειραματική αξιολόγηση ΕΕ).docx")
FIGDIR = Path("/home/papadooo/Desktop/OPEKEPE-HLF/docs/figures/part-b")

FIGFILES = {
    84: FIGDIR / "F84-ee1-policy-as-ledger-data.png",
    85: FIGDIR / "F85-ee2-client-signing-time.png",
    86: FIGDIR / "F86-ee3-private-data-access.png",
    87: FIGDIR / "F87-ee4-role-and-transition-control.png",
    88: FIGDIR / "F88-ee5-amount-oracle.png",
}
FIG_ANCHOR = {84: "_fig_077", 85: "_fig_078", 86: "_fig_079",
              87: "_fig_080", 88: "_fig_081"}
FIG_WIDTH_IN = 5.4

NS = ('xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" '
      'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"')


# --------------------------------------------------------------------------
# Βοηθητικά

def esc(text):
    return (text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;"))


def body_p(text, jc="both", after=480, keepnext=False):
    return docx.oxml.parse_xml(
        f'<w:p {NS}><w:pPr><w:pStyle w:val="Normal"/>'
        f'<w:keepNext w:val="{"true" if keepnext else "false"}"/>'
        f'<w:spacing w:lineRule="auto" w:line="360" w:before="0" w:after="{after}"/>'
        f'<w:jc w:val="{jc}"/><w:rPr/></w:pPr>'
        f'<w:r><w:rPr><w:rFonts w:cs="Times New Roman"/><w:b w:val="false"/>'
        f'<w:i w:val="false"/><w:sz w:val="24"/></w:rPr>'
        f'<w:t xml:space="preserve">{esc(text)}</w:t></w:r></w:p>')


def heading2_p(text):
    return docx.oxml.parse_xml(
        f'<w:p {NS}><w:pPr><w:pStyle w:val="Heading2"/><w:keepNext w:val="true"/>'
        f'<w:numPr><w:ilvl w:val="0"/><w:numId w:val="0"/></w:numPr>'
        f'<w:spacing w:lineRule="auto" w:line="360" w:before="480" w:after="240"/>'
        f'<w:ind w:left="0" w:hanging="0"/><w:jc w:val="left"/><w:rPr/></w:pPr>'
        f'<w:r><w:rPr><w:rFonts w:cs="Calibri" w:ascii="Calibri" w:hAnsi="Calibri"/>'
        f'<w:b/><w:i w:val="false"/><w:sz w:val="26"/></w:rPr>'
        f'<w:t xml:space="preserve">{esc(text)}</w:t></w:r></w:p>')


def caption_p(text, anchor, bid):
    return docx.oxml.parse_xml(
        f'<w:p {NS}><w:pPr><w:pStyle w:val="Normal"/><w:keepNext w:val="true"/>'
        f'<w:spacing w:lineRule="auto" w:line="240" w:before="0" w:after="240"/>'
        f'<w:jc w:val="center"/><w:rPr/></w:pPr>'
        f'<w:bookmarkStart w:id="{bid}" w:name="{anchor}"/>'
        f'<w:bookmarkEnd w:id="{bid}"/>'
        f'<w:r><w:rPr><w:rFonts w:cs="Times New Roman"/><w:b w:val="false"/>'
        f'<w:i w:val="false"/><w:sz w:val="20"/></w:rPr>'
        f'<w:t xml:space="preserve">{esc(text)}</w:t></w:r></w:p>')


def image_p():
    return docx.oxml.parse_xml(
        f'<w:p {NS}><w:pPr><w:pStyle w:val="Normal"/><w:keepNext w:val="true"/>'
        f'<w:spacing w:lineRule="auto" w:line="360" w:before="0" w:after="120"/>'
        f'<w:jc w:val="center"/><w:rPr/></w:pPr></w:p>')


def set_text(par, text):
    """Αλλάζει το κείμενο μιας παραγράφου κρατώντας τη μορφοποίηση του πρώτου run."""
    runs = par.runs
    if not runs:
        raise RuntimeError("παράγραφος χωρίς run: %r" % par.text[:60])
    runs[0].text = text
    for r in runs[1:]:
        r._r.getparent().remove(r._r)


def all_paragraphs(document):
    yield from document.paragraphs
    for tbl in document.tables:
        for row in tbl.rows:
            for cell in row.cells:
                yield from cell.paragraphs


# --------------------------------------------------------------------------

def main():
    if not SRC.exists():
        sys.exit("λείπει η πηγή: %s" % SRC)
    for f in FIGFILES.values():
        if not f.exists():
            sys.exit("λείπει το σχήμα: %s" % f)
    shutil.copy2(SRC, DST)
    doc = docx.Document(str(DST))
    report = []

    # ---- 1. Ζέρβας -> Ζέρβα ------------------------------------------------
    fixed = 0
    for par in all_paragraphs(doc):
        if "Ζέρβας" not in par.text:
            continue
        touched = False
        for r in par.runs:
            if "Ζέρβας" in r.text:
                r.text = r.text.replace("Ζέρβας", "Ζέρβα")
                touched = True
                fixed += 1
        if not touched:
            raise RuntimeError("«Ζέρβας» σπασμένο σε runs: %r" % par.text[:80])
    report.append("Ζέρβας→Ζέρβα σε %d runs" % fixed)

    # ---- 2. Ξαναγραμμένες παράγραφοι --------------------------------------
    # Οι δείκτες πιάνονται πριν από κάθε εισαγωγή, ώστε να μη μετακινηθούν.
    targets = {i: doc.paragraphs[i] for i in T.REWRITES}
    p1063 = doc.paragraphs[1063]._p        # αλλαγή σελίδας πριν το ΚΕΦΑΛΑΙΟ 10
    p102 = [doc.paragraphs[i] for i in range(1075, 1080)]
    p1073 = doc.paragraphs[1073]        # τίτλος «10.2 …»
    p1074 = doc.paragraphs[1074]
    p216 = doc.paragraphs[216]          # τελευταία εγγραφή «Σχήμα 83» στον κατάλογο

    assert doc.paragraphs[1063].text.strip() == "", "λάθος παράγραφος αλλαγής σελίδας"
    assert doc.paragraphs[1064].text.startswith("ΚΕΦΑΛΑΙΟ 10"), \
        "λάθος σημείο εισαγωγής: %r" % doc.paragraphs[1064].text[:40]
    for i, par in targets.items():
        set_text(par, T.REWRITES[i])
    report.append("ξαναγράφτηκαν %d παράγραφοι" % len(targets))

    # ---- 3. Πίνακας 1: τα πέντε ερευνητικά ερωτήματα ----------------------
    tbl = doc.tables[1]
    for n in range(1, 6):
        row = tbl.rows[n]
        assert row.cells[0].text.strip() == "ΕΕ-%d" % n, \
            "λάθος γραμμή πίνακα: %r" % row.cells[0].text
        set_text(row.cells[1].paragraphs[0], T.EE[n])
        set_text(row.cells[2].paragraphs[0], T.EE_WHERE[n])
    report.append("Πίνακας 1: 5 ερωτήματα ενημερώθηκαν")

    # ---- 4. Η νέα ενότητα 9.12 --------------------------------------------
    parent = doc.paragraphs[0]._parent
    bid = 269
    for kind, payload in T.S912:
        if kind == "h2":
            p1063.addprevious(heading2_p(payload))
        elif kind == "p":
            p1063.addprevious(body_p(payload))
        elif kind == "fig":
            num = payload
            el = image_p()
            p1063.addprevious(el)
            Paragraph(el, parent).add_run().add_picture(
                str(FIGFILES[num]), width=Inches(FIG_WIDTH_IN))
            p1063.addprevious(caption_p(
                "Σχήμα %d: %s" % (num, T.CAPTIONS[num]),
                FIG_ANCHOR[num], bid))
            bid += 1
        else:
            raise RuntimeError("άγνωστο είδος: %s" % kind)
    report.append("ενότητα 9.12: %d στοιχεία, 5 σχήματα" % len(T.S912))

    # ---- 5. Η 10.2 σε πραγματικές υποενότητες -----------------------------
    set_text(p1073, "10.2 Απαντήσεις στα ερευνητικά ερωτήματα")
    set_text(p1074, T.S102_INTRO)
    for par, (title, text) in zip(p102, T.S102):
        assert par.text.startswith("ΕΕ-"), "λάθος παράγραφος 10.2: %r" % par.text[:40]
        par._p.addprevious(heading2_p(title))
        set_text(par, text)
    report.append("10.2: 5 υποενότητες με Heading 2")

    # ---- 6. Κατάλογος σχημάτων -------------------------------------------
    for num in (84, 85, 86, 87, 88):
        el = copy.deepcopy(p216._p)
        link = el.find(qn("w:hyperlink"))
        link.set(qn("w:anchor"), FIG_ANCHOR[num])
        texts = el.findall(".//" + qn("w:t"))
        texts[0].text = "Σχήμα %d: %s" % (num, T.CAPTIONS[num])
        texts[0].set(qn("xml:space"), "preserve")
        texts[-1].text = "0"          # ανανεώνεται από το πεδίο PAGEREF
        instr = el.find(".//" + qn("w:instrText"))
        instr.text = " PAGEREF %s \\h " % FIG_ANCHOR[num]
        p216._p.addnext(el)
        p216 = Paragraph(el, parent)
    report.append("κατάλογος σχημάτων: 5 νέες εγγραφές")

    doc.save(str(DST))
    for line in report:
        print("  ✓", line)
    print("γράφτηκε:", DST)


if __name__ == "__main__":
    main()
