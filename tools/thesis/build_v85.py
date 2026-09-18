#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Χτίζει την έκδοση v85 της έκθεσης από την v84.

Εφαρμόζει τις πέντε παρατηρήσεις του επιβλέποντα (6/9/2026) και τα ευρήματα
της αξιολόγησης της v84. Δεν αγγίζει την v84: γράφει σε νέο αρχείο.

    python3 tools/thesis/build_v85.py
"""
import copy
import shutil
import sys
from pathlib import Path

import docx
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.shared import Emu, Inches

sys.path.insert(0, str(Path(__file__).resolve().parent))
import v85_text as T

W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"
NS = ('xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" '
      'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"')

BASE = Path("/home/papadooo/Documents/Πτυχιακή")
SRC = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v84 - πειραματική αξιολόγηση ΕΕ).docx"
DST = BASE / "Πτυχιακή Μέρος Β - Παπαδογιάννης (v85 - παρατηρήσεις επιβλέποντα).docx"

FIG_CAPTION_PAR = {84: 1082, 85: 1093, 86: 1104, 87: 1115, 88: 1126}
FIG_WIDTH_IN = 6.2          # 0.3: τα πυκνά σχήματα μεγαλώνουν
CODE_FONTS = ("Courier New", "Consolas", "Liberation Mono", "DejaVu Sans Mono")
JUSTIFY_FROM = 85           # πριν από αυτό είναι το εξώφυλλο και η τριμελής
LONG = 120                  # κατώφλι «μακράς» λεζάντας / κελιού πίνακα
MAX_H_IN = 8.6              # A3/A4: πάνω από αυτό η λεζάντα ξεμένει σε άλλη σελίδα

report = []


def note(msg):
    report.append(msg)
    print(msg)


def fail(msg):
    print("ΑΠΕΤΥΧΕ: " + msg, file=sys.stderr)
    sys.exit(1)


def esc(text):
    return text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


# --------------------------------------------------------------------------
# βοηθητικά πάνω στο OOXML

def texts(par):
    return par._p.findall(".//" + W + "t")


def set_text(par, text):
    """Αντικαθιστά όλο το κείμενο μιας παραγράφου κρατώντας τη μορφοποίηση."""
    runs = par.runs
    if not runs:
        tt = texts(par)
        if not tt:
            fail("παράγραφος χωρίς κείμενο")
        tt[0].text = text
        for t in tt[1:]:
            t.text = ""
        return
    runs[0].text = text
    for r in runs[1:]:
        r._r.getparent().remove(r._r)


def patch_text(par, old, new, where):
    """Χειρουργική αντικατάσταση μέσα σε παράγραφο. Πρέπει να βρεθεί."""
    hits = [t for t in texts(par) if old in t.text]
    if len(hits) != 1:
        joined = "".join(t.text or "" for t in texts(par))
        if old not in joined:
            fail("δεν βρέθηκε στο %s: %r" % (where, old[:70]))
        fail("σπασμένο σε runs στο %s: %r" % (where, old[:70]))
    hits[0].text = hits[0].text.replace(old, new)


def is_bold_all(par):
    runs = par.runs
    if not runs:
        return False
    for r in runs:
        if not (r.text or "").strip():
            continue
        if not r.bold:
            return False
    return True


def has_code_font(par):
    for f in par._p.findall(".//" + W + "rFonts"):
        if f.get(W + "ascii") in CODE_FONTS:
            return True
    return False


def style_id(par):
    pPr = par._p.find(W + "pPr")
    if pPr is None:
        return "Normal"
    st = pPr.find(W + "pStyle")
    return "Normal" if st is None else st.get(W + "val")


def set_pstyle(par, val):
    pPr = par._p.get_or_add_pPr()
    st = pPr.find(W + "pStyle")
    if st is None:
        st = docx.oxml.parse_xml(f'<w:pStyle {NS} w:val="{val}"/>')
        pPr.insert(0, st)
    else:
        st.set(W + "val", val)


def set_jc(par, val="both"):
    pPr = par._p.get_or_add_pPr()
    jc = pPr.find(W + "jc")
    if jc is None:
        jc = pPr.makeelement(W + "jc", {})
        pPr.append(jc)
    jc.set(W + "val", val)


def new_bookmark_id(document):
    ids = [int(b.get(W + "id")) for b in document.element.body.iter(W + "bookmarkStart")
           if b.get(W + "id") and b.get(W + "id").isdigit()]
    return max(ids) + 1 if ids else 1


# --------------------------------------------------------------------------

def main():
    if not SRC.exists():
        fail("λείπει η πηγή: %s" % SRC)
    shutil.copy2(SRC, DST)
    doc = docx.Document(str(DST))
    P = list(doc.paragraphs)          # παγωμένη αρίθμηση· κάθε αλλαγή δείχνει εδώ
    bid = [new_bookmark_id(doc)]

    # ---- 0.1 τριμελής: η ιδιότητα κάτω από κάθε όνομα -------------------
    for idx, lines in sorted(T.TRIMELIS.items()):
        blank = P[idx]
        if blank.text.strip():
            fail("η παράγραφος %d δεν είναι κενή: %r" % (idx, blank.text[:40]))
        model = P[idx - 1]            # η γραμμή με το όνομα
        prev = blank._p
        for k, line in enumerate(lines):
            if k == 0:
                set_text_in_blank(blank, model, line)
                prev = blank._p
            else:
                clone = copy.deepcopy(blank._p)
                prev.addnext(clone)
                prev = clone
                for t in clone.findall(".//" + W + "t"):
                    t.text = line
        # κενή γραμμή ανάμεσα στα μέλη
        gap = doc.element.makeelement(W + "p", {})
        gap.append(copy.deepcopy(blank._p.find(W + "pPr")))
        prev.addnext(gap)
    note("0.1 τριμελής: ιδιότητες μπήκαν κάτω από τα τρία ονόματα")

    # ---- 0.2 / 0.2α–δ κείμενο -------------------------------------------
    for idx, text in sorted(T.REWRITES.items()):
        set_text(P[idx], text)
    note("0.2 ξαναγράφτηκαν %d παράγραφοι" % len(T.REWRITES))

    for idx, old, new in T.PATCHES:
        patch_text(P[idx], old, new, "παρ. %d" % idx)
    note("0.2 χειρουργικές αντικαταστάσεις: %d" % len(T.PATCHES))

    for idx, old, new in T.LIST_PATCHES:
        patch_text(P[idx], old, new, "εγγραφή καταλόγου %d" % idx)
    note("0.2 εγγραφές καταλόγων: %d" % len(T.LIST_PATCHES))

    # οι επτά τίτλοι της Εισαγωγής γίνονται πραγματικές επικεφαλίδες
    for idx in (228, 235, 243, 248, 253, 258, 266):
        set_pstyle(P[idx], "Heading2")
        set_jc(P[idx], "left")
    note("Β1 επτά τίτλοι της Εισαγωγής → Heading 2")

    # η κεφαλίδα του Πίνακα 2
    tbl = None
    for t in doc.tables:
        if t.rows[0].cells[0].text.strip() == "Θεματική":
            tbl = t
            break
    if tbl is None:
        fail("δεν βρέθηκε ο Πίνακας 2")
    for cell, text in zip(tbl.rows[0].cells, T.TABLE2_HEADER):
        set_text(cell.paragraphs[0], text)
    note("0.2γ κεφαλίδα Πίνακα 2: %s" % " | ".join(T.TABLE2_HEADER))

    # ---- 0.5 URL αποθετηρίου --------------------------------------------
    kw = P[101]
    if not kw.text.startswith("Λέξεις κλειδιά"):
        fail("η παρ. 101 δεν είναι οι λέξεις-κλειδιά")
    url_p = copy.deepcopy(kw._p)
    kw._p.addnext(url_p)
    tt = url_p.findall(".//" + W + "t")
    tt[0].text = T.KEYWORDS_LINE
    for t in tt[1:]:
        t.text = ""

    intro_end = P[272]
    h = docx.oxml.parse_xml(
        f'<w:p {NS}><w:pPr><w:pStyle w:val="Heading2"/><w:keepNext w:val="true"/>'
        f'<w:numPr><w:ilvl w:val="0"/><w:numId w:val="0"/></w:numPr>'
        f'<w:spacing w:lineRule="auto" w:line="360" w:before="480" w:after="240"/>'
        f'<w:ind w:left="0" w:hanging="0"/><w:jc w:val="left"/><w:rPr/></w:pPr>'
        f'<w:r><w:rPr><w:rFonts w:cs="Calibri" w:ascii="Calibri" w:hAnsi="Calibri"/>'
        f'<w:b/><w:i w:val="false"/><w:sz w:val="26"/></w:rPr>'
        f'<w:t xml:space="preserve">{esc(T.CODE_AVAILABILITY_TITLE)}</w:t></w:r></w:p>')
    body = docx.oxml.parse_xml(
        f'<w:p {NS}><w:pPr><w:pStyle w:val="Normal"/>'
        f'<w:spacing w:lineRule="auto" w:line="360" w:before="0" w:after="480"/>'
        f'<w:jc w:val="both"/><w:rPr/></w:pPr>'
        f'<w:r><w:rPr><w:rFonts w:cs="Times New Roman"/><w:b w:val="false"/>'
        f'<w:i w:val="false"/><w:sz w:val="24"/></w:rPr>'
        f'<w:t xml:space="preserve">{esc(T.CODE_AVAILABILITY)}</w:t></w:r></w:p>')
    intro_end._p.addnext(body)
    intro_end._p.addnext(h)
    note("0.5 URL αποθετηρίου σε δύο σημεία (λέξεις-κλειδιά + Διαθεσιμότητα κώδικα)")

    # ---- λεζάντες 84–88: πραγματικό στυλ Caption ------------------------
    style_caption(doc)
    n = 0
    for i, p in enumerate(doc.paragraphs):
        t = p.text.strip()
        if i < 228 or not (t.startswith("Σχήμα ") or t.startswith("Πίνακας ")):
            continue
        if p._p.findall(".//" + W + "tab"):
            continue
        freeze_caption_format(p)
        set_pstyle(p, "Caption")
        n += 1
    note("λεζάντες σώματος με στυλ Caption: %d" % n)

    # ---- 0.3 τα πυκνά σχήματα 84–88 στα 6,2 ίντσες ----------------------
    for fig, cap_idx in sorted(FIG_CAPTION_PAR.items()):
        cap = P[cap_idx]
        if not cap.text.strip().startswith("Σχήμα %d:" % fig):
            fail("η παρ. %d δεν είναι η λεζάντα του Σχήματος %d" % (cap_idx, fig))
        img_p = P[cap_idx - 1]
        exts = img_p._p.findall(".//" + W.replace("wordprocessingml/2006/main",
                                                  "drawingml/2006/wordprocessingDrawing") + "extent")
        exts = img_p._p.findall(
            ".//{http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing}extent")
        if not exts:
            fail("δεν βρέθηκε εικόνα πριν από τη λεζάντα του Σχήματος %d" % fig)
        scale_picture(img_p, FIG_WIDTH_IN)
    note("0.3 Σχήματα 84–88 στα %.1f in" % FIG_WIDTH_IN)

    # ---- A3/A4 καμία εικόνα δεν ξεπερνά το ύψος της σελίδας -------------
    note("A3 εικόνες που ξανακέρδισαν την αναλογία τους: %d" % fix_aspect(doc))
    note("A3 εικόνες που μίκρυναν στα %.1f in ύψος: %d"
         % (MAX_H_IN, cap_height(doc, MAX_H_IN)))

    # ---- 0.4 πλήρης στοίχιση --------------------------------------------
    j = justify_all(doc)
    note("0.4 στοιχίστηκαν πλήρως %d παράγραφοι" % j)

    # ---- ευρετήριο: το GDPR δείχνε μέσα στη βιβλιογραφία ----------------
    name, old_idx, new_idx = T.GDPR_BOOKMARK
    move_bookmark(P[old_idx], P[new_idx], name)
    note("ευρετήριο: ο σελιδοδείκτης %s μετακινήθηκε %d → %d" % (name, old_idx, new_idx))

    # ---- Β3 γλωσσάρι -----------------------------------------------------
    add_glossary(doc)

    # ---- Β4 ευρετήριο ----------------------------------------------------
    add_index(doc, P, bid)

    doc.save(str(DST))
    note("γράφτηκε: %s" % DST)


# --------------------------------------------------------------------------

def set_text_in_blank(blank, model, line):
    """Η κενή παράγραφος του εξωφύλλου παίρνει κείμενο με τη μορφή του ονόματος."""
    src_run = model.runs[0] if model.runs else None
    if src_run is None:
        fail("η γραμμή ονόματος δεν έχει run")
    r = copy.deepcopy(src_run._r)
    for t in r.findall(W + "t"):
        t.text = line
        t.set("{http://www.w3.org/XML/1998/namespace}space", "preserve")
    # η ιδιότητα μπαίνει πιο ελαφριά από το όνομα, ώστε να ξεχωρίζει το όνομα
    rPr = r.find(W + "rPr")
    if rPr is not None:
        b = rPr.find(W + "b")
        if b is not None:
            b.set(W + "val", "false")
        for tag in ("sz", "szCs"):
            el = rPr.find(W + tag)
            if el is not None:
                el.set(W + "val", "24")
    for old in blank._p.findall(W + "r"):
        blank._p.remove(old)
    blank._p.append(r)


def style_caption(doc):
    """Το στυλ Caption παίρνει τη σύμβαση λεζάντας της έκθεσης."""
    el = None
    for st in doc.styles.element:
        if st.get(W + "styleId") == "Caption":
            el = st
            break
    if el is None:
        fail("λείπει το στυλ Caption")
    for tag in ("pPr", "rPr"):
        old = el.find(W + tag)
        if old is not None:
            el.remove(old)
    el.append(docx.oxml.parse_xml(
        f'<w:pPr {NS}><w:keepNext w:val="true"/><w:suppressLineNumbers/>'
        f'<w:spacing w:lineRule="auto" w:line="240" w:before="0" w:after="240"/>'
        f'<w:jc w:val="center"/></w:pPr>'))
    el.append(docx.oxml.parse_xml(
        f'<w:rPr {NS}><w:rFonts w:cs="Times New Roman"/><w:b w:val="false"/>'
        f'<w:i w:val="false"/><w:iCs w:val="false"/><w:sz w:val="20"/>'
        f'<w:szCs w:val="20"/></w:rPr>'))


def freeze_caption_format(par):
    """Κλειδώνει την τρέχουσα εμφάνιση πριν αλλάξει το στυλ της παραγράφου."""
    pPr = par._p.get_or_add_pPr()
    eff_sz = None
    for r in par.runs:
        rPr = r._r.get_or_add_rPr()
        sz = rPr.find(W + "sz")
        if sz is not None:
            eff_sz = sz.get(W + "val")
    for r in par.runs:
        rPr = r._r.get_or_add_rPr()
        if rPr.find(W + "sz") is None:
            rPr.append(docx.oxml.parse_xml(
                f'<w:sz {NS} w:val="{eff_sz or "24"}"/>'))
        if rPr.find(W + "i") is None:
            rPr.append(docx.oxml.parse_xml(f'<w:i {NS} w:val="false"/>'))
    if pPr.find(W + "jc") is None:
        set_jc(par, "left")
    if pPr.find(W + "spacing") is None:
        pPr.append(docx.oxml.parse_xml(
            f'<w:spacing {NS} w:lineRule="auto" w:line="276" w:before="0" w:after="200"/>'))


def scale_picture(par, width_in):
    A = "{http://schemas.openxmlformats.org/drawingml/2006/main}"
    WP = "{http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing}"
    target = int(Inches(width_in))
    for ext in par._p.findall(".//" + WP + "extent"):
        cx, cy = int(ext.get("cx")), int(ext.get("cy"))
        new_cy = int(round(cy * target / cx))
        ext.set("cx", str(target))
        ext.set("cy", str(new_cy))
        for e in par._p.findall(".//" + A + "ext"):
            e.set("cx", str(target))
            e.set("cy", str(new_cy))


def fix_aspect(doc):
    """A3: καμία εικόνα τεντωμένη — το ύψος βγαίνει από την αναλογία της πηγής."""
    import io
    from PIL import Image
    A = "{http://schemas.openxmlformats.org/drawingml/2006/main}"
    WP = "{http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing}"
    R = "{http://schemas.openxmlformats.org/officeDocument/2006/relationships}"
    n = 0
    for dr in doc.element.body.iter(W + "drawing"):
        ext = dr.find(".//" + WP + "extent")
        blip = dr.find(".//" + A + "blip")
        if ext is None or blip is None:
            continue
        cx, cy = int(ext.get("cx")), int(ext.get("cy"))
        part = doc.part.rels[blip.get(R + "embed")].target_part
        pw, ph = Image.open(io.BytesIO(part.blob)).size
        want = int(round(cx * ph / pw))
        if abs(want - cy) <= cy * 0.005:
            continue
        ext.set("cy", str(want))
        for e in dr.iter(A + "ext"):
            if e.get("cx") == str(cx) and e.get("cy") == str(cy):
                e.set("cy", str(want))
        n += 1
    return n


def cap_height(doc, max_in):
    """A3/A4: όποια εικόνα ξεπερνά το ύψος, μικραίνει αναλογικά — ποτέ τέντωμα.

    Το ωφέλιμο ύψος της σελίδας είναι περίπου 9,7 in· μια εικόνα 9,3 in σπρώχνει
    τη λεζάντα της στην επόμενη σελίδα. Η μείωση είναι αναλογική, οπότε η
    αναλογία διαστάσεων μένει ακέραιη και η ανάλυση σε dpi ανεβαίνει.
    """
    A = "{http://schemas.openxmlformats.org/drawingml/2006/main}"
    WP = "{http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing}"
    limit = int(Inches(max_in))
    n = 0
    for ext in doc.element.body.iter(WP + "extent"):
        cx, cy = int(ext.get("cx")), int(ext.get("cy"))
        if cy <= limit:
            continue
        new_cx = int(round(cx * limit / cy))
        ext.set("cx", str(new_cx))
        ext.set("cy", str(limit))
        anchor = ext.getparent()
        for e in anchor.iter(A + "ext"):
            if e.get("cx") == str(cx) and e.get("cy") == str(cy):
                e.set("cx", str(new_cx))
                e.set("cy", str(limit))
        n += 1
    return n


def justify_all(doc):
    count = 0

    def consider(p, idx):
        nonlocal count
        if style_id(p) not in ("Normal", "BodyText", "Caption"):
            return
        t = (p.text or "").strip()
        if len(t) <= 40:
            return
        if p._p.findall(".//" + W + "tab"):
            return
        if p._p.findall(".//" + W + "drawing"):
            return
        if has_code_font(p):
            return
        if is_bold_all(p):
            return
        if style_id(p) == "Caption" and len(t) <= LONG:
            return
        set_jc(p, "both")
        count += 1

    for i, p in enumerate(doc.paragraphs):
        if i < JUSTIFY_FROM:
            continue
        consider(p, i)
    for tbl in doc.tables:
        for row in tbl.rows:
            for cell in row.cells:
                if len(cell.text.strip()) <= LONG:
                    continue
                for p in cell.paragraphs:
                    consider(p, -1)
    return count


def move_bookmark(src_par, dst_par, name):
    found = None
    for b in src_par._p.findall(W + "bookmarkStart"):
        if b.get(W + "name") == name:
            found = b
            break
    if found is None:
        fail("δεν βρέθηκε ο σελιδοδείκτης %s" % name)
    bid = found.get(W + "id")
    end = None
    for e in src_par._p.findall(W + "bookmarkEnd"):
        if e.get(W + "id") == bid:
            end = e
            break
    src_par._p.remove(found)
    if end is not None:
        src_par._p.remove(end)
    dst_par._p.insert(1, found)
    dst_par._p.insert(2, end if end is not None else docx.oxml.parse_xml(
        f'<w:bookmarkEnd {NS} w:id="{bid}"/>'))


def add_glossary(doc):
    added = 0
    for entries, before_map in ((T.GLOSSARY_GREEK, T.GLOSSARY_GREEK_BEFORE),
                                (T.GLOSSARY_LATIN, T.GLOSSARY_LATIN_BEFORE)):
        for term in sorted(entries):
            text = entries[term]
            marker = before_map[term]
            anchor = None
            for p in doc.paragraphs:
                if p.text.strip().startswith(marker):
                    anchor = p
                    break
            if anchor is None:
                fail("δεν βρέθηκε το λήμμα γλωσσαρίου %r" % marker)
            head, rest = text.split(". ", 1)
            new = copy.deepcopy(anchor._p)
            tt = new.findall(".//" + W + "t")
            if len(tt) < 2:
                fail("απρόσμενη δομή λήμματος %r" % marker)
            tt[0].text = head + ". "
            tt[0].set("{http://www.w3.org/XML/1998/namespace}space", "preserve")
            tt[1].text = rest
            for t in tt[2:]:
                t.text = ""
            anchor._p.addprevious(new)
            added += 1
    note("Β3 γλωσσάρι: +%d λήμματα" % added)


def add_index(doc, P, bid):
    added = 0
    for lemma, name, anchor_idx, after in T.INDEX_ADD:
        target = P[anchor_idx]
        b = docx.oxml.parse_xml(f'<w:bookmarkStart {NS} w:id="{bid[0]}" w:name="{name}"/>')
        e = docx.oxml.parse_xml(f'<w:bookmarkEnd {NS} w:id="{bid[0]}"/>')
        bid[0] += 1
        target._p.insert(1, b)
        target._p.insert(2, e)

        model = None
        for p in doc.paragraphs:
            if p.text.split("\t")[0].strip() == after and p._p.findall(".//" + W + "instrText"):
                model = p
                break
        if model is None:
            fail("δεν βρέθηκε η εγγραφή ευρετηρίου %r" % after)
        new = copy.deepcopy(model._p)
        for hl in new.findall(".//" + W + "hyperlink"):
            hl.set(W + "anchor", name)
        tt = new.findall(".//" + W + "t")
        tt[0].text = lemma
        tt[-1].text = "0"
        for instr in new.findall(".//" + W + "instrText"):
            instr.text = " PAGEREF %s \\h " % name
        model._p.addnext(new)
        added += 1
    note("Β4 ευρετήριο: +%d λήμματα" % added)


if __name__ == "__main__":
    main()
