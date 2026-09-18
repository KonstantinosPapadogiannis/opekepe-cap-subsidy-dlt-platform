# -*- coding: utf-8 -*-
"""
HUA - Μέρος Β - deck υπεράσπισης, 20 διαφάνειες / 15 λεπτά + 5 λεπτά live demo.
Χτισμένο πάνω στη γλώσσα του deck του Codex, με τρεις διορθώσεις:
  1. Γραμματοσειρά Arial (-> Liberation Sans τοπικά) αντί για Calibri που ΔΕΝ υπάρχει.
  2. Κανένα κεφαλαίο με τόνο (μονοτονικό).
  3. Καμία αναφορά σε ενότητα έκθεσης πάνω στη διαφάνεια - μόνο διαδρομές κώδικα.
"""
import json, os, unicodedata
from io import BytesIO
from pathlib import Path
from PIL import Image, ImageDraw
from pptx import Presentation
from pptx.util import Inches, Pt, Emu
from pptx.dml.color import RGBColor
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
from pptx.enum.shapes import MSO_SHAPE, MSO_CONNECTOR

HERE   = Path(__file__).resolve().parent          # docs/presentation/defense-15min/
ROOT   = HERE.parents[2]                          # ρίζα του repository
ASSETS = HERE / 'assets'                          # hua-seal.png, github-qr.png
OUT    = Path(os.environ.get('DECK_OUT', HERE))   # DECK_OUT=... για αλλού
OUT.mkdir(parents=True, exist_ok=True)
URL    = 'https://github.com/ananaaa8888-svg/OPEKEPE-HLF'

P = Presentation()
P.slide_width, P.slide_height = Inches(13.333), Inches(7.5)
BLANK = P.slide_layouts[6]

BLUE, GOLD, INK, GRAY = '2F5D8A', 'C9821B', '1B1B1F', '6B6B73'
PALE, TEAL, RED, WHITE = 'EEF3F8', '2A7F7A', 'B3352C', 'FFFFFF'
DARK, LINE, CODEBG = '14304A', 'D6E0EA', '11202E'
FONT, MONO = 'Arial', 'DejaVu Sans Mono'
FOOTER = 'Ανάπτυξη dApp και Έξυπνων Συμβολαίων · Κωνσταντίνος Παπαδογιάννης · Χαροκόπειο Πανεπιστήμιο'

def nofx(s):
    """Κεφαλαία χωρίς τόνους - μονοτονικό: ΤΟ ΠΡΟΒΛΗΜΑ, όχι ΤΟ ΠΡΌΒΛΗΜΑ."""
    d = unicodedata.normalize('NFD', s.upper())
    return unicodedata.normalize('NFC', ''.join(c for c in d if not unicodedata.combining(c)))

def box(s, x, y, w, h, fill=PALE, line=None, radius=False, lw=1.0):
    shp = s.shapes.add_shape(
        MSO_SHAPE.ROUNDED_RECTANGLE if radius else MSO_SHAPE.RECTANGLE,
        Inches(x), Inches(y), Inches(w), Inches(h))
    if radius:
        try: shp.adjustments[0] = 0.06
        except Exception: pass
    if fill is None:
        shp.fill.background()
    else:
        shp.fill.solid(); shp.fill.fore_color.rgb = RGBColor.from_string(fill)
    if line:
        shp.line.color.rgb = RGBColor.from_string(line); shp.line.width = Pt(lw)
    else:
        shp.line.fill.background()
    shp.shadow.inherit = False
    if shp.has_text_frame:
        shp.text_frame.text = ''
    return shp

def text(s, x, y, w, h, t, size=18, color=INK, bold=False, align=None,
         font=FONT, space=0, anchor=MSO_ANCHOR.TOP, line_spacing=None):
    tb = s.shapes.add_textbox(Inches(x), Inches(y), Inches(w), Inches(h))
    tf = tb.text_frame; tf.word_wrap = True
    tf.margin_left = tf.margin_right = Emu(0); tf.margin_top = tf.margin_bottom = Emu(0)
    tf.vertical_anchor = anchor
    for i, ln in enumerate(str(t).split('\n')):
        p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
        p.text = ln
        if align is not None: p.alignment = align
        if space: p.space_after = Pt(space)
        if line_spacing:
            p.line_spacing = (Pt(size * 1.2 * line_spacing)
                              if isinstance(line_spacing, float) else line_spacing)
        for r in p.runs:
            r.font.size = Pt(size); r.font.bold = bold
            r.font.color.rgb = RGBColor.from_string(color); r.font.name = font
    return tb

def pic(s, src, x, y, w, h):
    """Τοποθετεί εικόνα διατηρώντας τις αναλογίες, κεντραρισμένη στο πλαίσιο."""
    if isinstance(src, (str, Path)):
        im = Image.open(str(src)); src = str(src)
    else:
        src.seek(0); im = Image.open(src); src.seek(0)
    iw, ih = im.size
    sc = min(w / iw, h / ih)
    nw, nh = iw * sc, ih * sc
    return s.shapes.add_picture(src, Inches(x + (w - nw) / 2), Inches(y + (h - nh) / 2),
                                Inches(nw), Inches(nh))

def crop(path, l, t, r, b, pad=14, mask=()):
    """Κόβει ένα panel από σύνθετο σχήμα της έκθεσης, με λευκό περιθώριο.
    mask = [(l, t, r, b)] σε συντεταγμένες της ΑΡΧΙΚΗΣ εικόνας — σβήνονται σε λευκό
    (χρησιμεύει όταν διπλανό panel ακουμπά μέσα στο ορθογώνιο της περικοπής)."""
    im = Image.open(str(path)).convert('RGB')
    W, H = im.size
    if mask:
        d = ImageDraw.Draw(im)
        for ml, mt, mr, mb in mask:
            d.rectangle([int(ml * W), int(mt * H), int(mr * W), int(mb * H)], fill='white')
    im = im.crop((int(l * W), int(t * H), int(r * W), int(b * H)))
    canvas = Image.new('RGB', (im.width + 2 * pad, im.height + 2 * pad), 'white')
    canvas.paste(im, (pad, pad))
    buf = BytesIO(); canvas.save(buf, 'PNG', optimize=True); buf.seek(0)
    return buf

def arrow(s, x1, y1, x2, y2, color=BLUE, lw=1.4, head=True):
    c = s.shapes.add_connector(MSO_CONNECTOR.STRAIGHT, Inches(x1), Inches(y1), Inches(x2), Inches(y2))
    c.line.color.rgb = RGBColor.from_string(color); c.line.width = Pt(lw)
    if head:
        ln = c.line._get_or_add_ln()
        from pptx.oxml.ns import qn
        from lxml import etree
        tail = etree.SubElement(ln, qn('a:tailEnd'))
        tail.set('type', 'triangle'); tail.set('w', 'sm'); tail.set('len', 'sm')
    return c

def code(s, x, y, w, h, lines, size=11.5, title=None):
    """Πλαίσιο κώδικα. lines = [(κείμενο, χρώμα)] ή σκέτα strings.
    Το μέγεθος μικραίνει αυτόματα ώστε ΚΑΙ η μακρύτερη γραμμή ΚΑΙ ο αριθμός
    των γραμμών να χωρούν μέσα στο πλαίσιο — το LibreOffice δεν κάνει autofit."""
    box(s, x, y, w, h, fill=CODEBG, radius=True)
    head = 0.46 if title else 0.20
    pad_b = 0.18
    inner_w = w - 0.44
    inner_h = h - head - pad_b
    LH, ADV = 1.32, 0.602                      # DejaVu Sans Mono: ύψος γραμμής / πλάτος χαρακτήρα
    longest = max((len(ln[0] if isinstance(ln, tuple) else ln) for ln in lines), default=1)
    size = min(size,
               inner_w * 72.0 / (max(longest, 1) * ADV),
               inner_h * 72.0 / (max(len(lines), 1) * LH))
    if title:
        text(s, x + 0.22, y + 0.14, w - 0.44, 0.24, title, size=10.5, color='7FA8C9', font=MONO)
    tb = s.shapes.add_textbox(Inches(x + 0.22), Inches(y + head), Inches(inner_w), Inches(inner_h))
    tf = tb.text_frame; tf.word_wrap = False
    tf.margin_left = tf.margin_right = Emu(0); tf.margin_top = tf.margin_bottom = Emu(0)
    for i, ln in enumerate(lines):
        t, c = ln if isinstance(ln, tuple) else (ln, 'E6EDF3')
        p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
        p.text = t; p.line_spacing = Pt(size * LH)
        for r in p.runs:
            r.font.size = Pt(size); r.font.name = MONO
            r.font.color.rgb = RGBColor.from_string(c)
    return tb

def card(s, x, y, w, h, kicker, title, body='', accent=BLUE, fill=PALE, bsize=12.5):
    box(s, x, y, w, h, fill=fill, radius=True)
    box(s, x, y, 0.075, h, fill=accent)
    cy = y + 0.2
    if kicker:
        text(s, x + 0.3, cy, w - 0.5, 0.24, nofx(kicker), size=10, color=accent, bold=True); cy += 0.3
    th = 0.3 * (title.count('\n') + 1)          # 15pt x 1.2 ανά γραμμή τίτλου
    text(s, x + 0.3, cy, w - 0.5, th, title, size=15, color=DARK, bold=True); cy += th + 0.14
    if body:
        text(s, x + 0.3, cy, w - 0.5, h - (cy - y) - 0.18, body, size=bsize, color=INK, line_spacing=1.2)

def banner(s, t, y=6.16, color=BLUE, size=13.5, fill=None):
    box(s, 0.64, y, 12.06, 0.44, fill=fill or PALE, radius=True)
    text(s, 0.9, y + 0.09, 11.6, 0.3, t, size=size, color=color, bold=True)

N = [0]
def new(title, section, seconds=0, notes='', where=''):
    s = P.slides.add_slide(BLANK)
    bg = box(s, 0, 0, 13.333, 7.5, fill=WHITE); s.shapes._spTree.remove(bg._element); s.shapes._spTree.insert(2, bg._element)
    N[0] += 1; n = N[0]
    if section:
        text(s, 0.64, 0.42, 9.0, 0.28, nofx(section), size=11, color=GOLD, bold=True)
    text(s, 0.64, 0.72, 10.9, 0.62, title, size=27 if len(title) < 52 else 23, color=BLUE, bold=True)
    if (ASSETS / 'hua-seal.png').exists():
        pic(s, ASSETS / 'hua-seal.png', 12.03, 0.34, 0.62, 0.7)
    box(s, 0.64, 1.42, 12.06, 0.022, fill=LINE)
    text(s, 0.64, 7.02, 10.6, 0.26, FOOTER, size=8.5, color=GRAY)
    text(s, 11.6, 7.02, 1.1, 0.26, str(n), size=8.5, color=GRAY, align=PP_ALIGN.RIGHT)
    if where:
        text(s, 0.64, 6.7, 12.06, 0.26, where, size=9.5, color=GRAY, font=MONO)
    s.notes_slide.notes_text_frame.text = f'{n:02} · {seconds} sec\n\n{notes}'
    return s

# ═══════════════════════════════════════════════════════════════════════════
# 01 · ΤΙΤΛΟΣ — 20 sec
# ═══════════════════════════════════════════════════════════════════════════
s = P.slides.add_slide(BLANK); N[0] += 1
box(s, 0, 0, 13.333, 7.5, fill=DARK)
box(s, 0, 0, 13.333, 0.1, fill=GOLD)
if (ASSETS / 'hua-seal.png').exists():
    pic(s, ASSETS / 'hua-seal.png', 0.9, 0.78, 1.05, 1.18)
text(s, 2.25, 1.0, 8.4, 0.8, 'ΧΑΡΟΚΟΠΕΙΟ ΠΑΝΕΠΙΣΤΗΜΙΟ\nΤμήμα Πληροφορικής και Τηλεματικής',
     size=13, color='9FC0DC', line_spacing=1.28)
text(s, 0.9, 2.42, 11.6, 1.5, 'Ανάπτυξη dApp και\nΈξυπνων Συμβολαίων', size=46, color=WHITE, bold=True, line_spacing=1.08)
box(s, 0.9, 4.12, 2.4, 0.045, fill=GOLD)
text(s, 0.9, 4.38, 11.0, 0.5,
     'Αποκεντρωμένη διαχείριση αγροτικών επιδοτήσεων ΚΑΠ\nσε permissioned blockchain δικτύου Hyperledger Fabric',
     size=17, color='C9DCEC', line_spacing=1.3)
text(s, 0.9, 5.52, 6.6, 1.0,
     'Κωνσταντίνος Παπαδογιάννης\nΜΕΡΟΣ Β — εφαρμογή, chaincodes, self-custody',
     size=14, color=WHITE, bold=True, line_spacing=1.34)
text(s, 7.9, 5.52, 4.5, 1.0,
     'Μέρος Α — υποδομή δικτύου: Αναστασία Ζέρβα\nΥπεράσπιση · Σεπτέμβριος 2026',
     size=12, color='9FC0DC', line_spacing=1.34)
if (ASSETS / 'github-qr.png').exists():
    pic(s, ASSETS / 'github-qr.png', 11.55, 5.5, 1.15, 1.15)
s.notes_slide.notes_text_frame.text = (
 '01 · 20 sec\n\nΚαλησπέρα σας. Ονομάζομαι Κωνσταντίνος Παπαδογιάννης και θα σας παρουσιάσω '
 'το Μέρος Β της πτυχιακής: την εφαρμογή και τα έξυπνα συμβόλαια. Το Μέρος Α, την υποδομή του '
 'δικτύου, το έχει αναλάβει η Αναστασία Ζέρβα. Θα μιλήσω 15 λεπτά και μετά θα σας δείξω ζωντανά '
 'μια πλήρη ροή αγρότη πάνω στο σύστημα.')

# ═══════════════════════════════════════════════════════════════════════════
# 02 · ΤΟ ΠΡΟΒΛΗΜΑ — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Το πρόβλημα: ποιος κρατά την αλήθεια για μια επιδότηση;', 'Η αφετηρία', 60,
 'Ξεκινάω από το πραγματικό πρόβλημα, όχι από την τεχνολογία. Μια αίτηση ΕΑΕ περνά από πέντε '
 'φορείς. Καθένας κρατά δικό του αντίγραφο σε δική του βάση και η συμφωνία μεταξύ τους γίνεται '
 'με αρχεία, email και τηλέφωνα. Δεύτερον, ο αγρότης δεν έχει ψηφιακή ταυτότητα μέσα στη ροή: '
 'υπογράφει ο υπάλληλος «εκ μέρους του». Τρίτον, το ποσό υπολογίζεται μία φορά, σε έναν server, '
 'και κανείς έξω από αυτόν τον server δεν μπορεί να το ελέγξει ανεξάρτητα. Το ζητούμενο δεν '
 'είναι να εμπιστευτούμε περισσότερο τους φορείς. Είναι να υπάρχει κοινό αποδεικτικό.')
card(s, 0.64, 1.72, 3.86, 3.62, 'Κατακερματισμός', 'Πέντε φορείς,\nπέντε βάσεις',
 'ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, Υπουργείο, Τράπεζα.\n\n'
 'Κάθε φορέας κρατά το δικό του αντίγραφο της ίδιας αίτησης. '
 'Η συμφωνία μεταξύ τους γίνεται εκτός συστήματος, με αρχεία και αλληλογραφία.\n\n'
 'Όταν δύο αντίγραφα διαφωνήσουν, δεν υπάρχει τρίτο για να κρίνει.', accent=BLUE, bsize=11.5)
card(s, 4.74, 1.72, 3.86, 3.62, 'Ταυτότητα', 'Ο αγρότης\nδεν υπογράφει',
 'Η υποβολή γίνεται από λογαριασμό υπαλλήλου, «εκ μέρους» του δικαιούχου.\n\n'
 'Ο ίδιος ο αγρότης δεν μπορεί να αποδείξει αργότερα τι ακριβώς υπέβαλε, ούτε να '
 'αντικρούσει κάτι που καταχωρίστηκε στο όνομά του.\n\n'
 'Η εμπιστοσύνη είναι μονόδρομη.', accent=GOLD, bsize=11.5)
card(s, 8.84, 1.72, 3.86, 3.62, 'Επαλήθευση', 'Ο έλεγχος έρχεται\nπάντα μετά',
 'Το ποσό υπολογίζεται μία φορά, από έναν κώδικα, σε ένα μηχάνημα.\n\n'
 'Ο έλεγχος είναι δειγματοληπτικός και εκ των υστέρων. Ένα λάθος ποσό που μοιάζει '
 'εύλογο πληρώνεται και εντοπίζεται χρόνια μετά — αν εντοπιστεί.', accent=RED, bsize=11.5)
banner(s, 'Δεν λείπει η εμπιστοσύνη μεταξύ των φορέων. Λείπει το κοινό αποδεικτικό πάνω στο οποίο συμφωνούν.',
       y=5.52, color=DARK, size=14.5)

# ═══════════════════════════════════════════════════════════════════════════
# 03 · Η ΙΔΕΑ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Η ιδέα: ένα κοινό κατάστιχο, με τους κανόνες μέσα στον κώδικα', 'Η προσέγγιση', 50,
 'Η πρόταση είναι τέσσερα πράγματα μαζί. Ένα permissioned ledger όπου γράφουν και οι εφτά '
 'φορείς — όχι δημόσιο blockchain, γιατί εδώ ξέρουμε ακριβώς ποιος συμμετέχει. Οι κανόνες της '
 'ΚΑΠ μπαίνουν ως δεδομένα μέσα στο ledger, όχι μέσα στον κώδικα, ώστε η αλλαγή περιόδου να '
 'μην απαιτεί νέα έκδοση chaincode. Ο αγρότης κρατά δικό του ιδιωτικό κλειδί και υπογράφει ο '
 'ίδιος. Και ό,τι είναι ευαίσθητο δεν μπαίνει στο κοινό κατάστιχο αλλά σε ιδιωτικές συλλογές. '
 'Το ερώτημα της εργασίας δεν είναι αν αυτά ακούγονται σωστά — είναι πόσο μακριά φτάνουν σε '
 'πραγματικό κώδικα και πού ακριβώς σταματούν.')
ITEMS = [
 ('1', 'Ένα κοινό κατάστιχο', 'Οι εφτά φορείς γράφουν στο ίδιο permissioned ledger — στο κανάλι subsidychannel — '
  'όχι ο καθένας στη δική του βάση. Η ταυτότητα κάθε φορέα είναι γνωστή και πιστοποιημένη.', BLUE),
 ('2', 'Οι κανόνες ως δεδομένα', 'Η ενεργή ΚΑΠ ζει στο ledger ως εγγραφή, όχι μέσα στον κώδικα του συμβολαίου. '
  'Νέα περίοδος σημαίνει νέα έκδοση εγγραφής, όχι επανεγκατάσταση chaincode.', TEAL),
 ('3', 'Ο αγρότης υπογράφει ο ίδιος', 'Ιδιωτικό κλειδί στον browser του δικαιούχου, μέσα σε επέκταση-πορτοφόλι. '
  'Κανένας φορέας δεν κρατά το κλειδί του και κανείς δεν υπογράφει στη θέση του.', GOLD),
 ('4', 'Ιδιωτικότητα κατά περίπτωση', 'Τα ευαίσθητα στοιχεία των ελέγχων μπαίνουν σε private data collections. '
  'Οι υπόλοιποι φορείς επικυρώνουν με hashes, χωρίς να βλέπουν το περιεχόμενο.', RED),
]
for i, (num, ttl, bd, col) in enumerate(ITEMS):
    x = 0.64 + i * 3.115
    box(s, x, 1.74, 2.92, 3.62, fill=PALE, radius=True)
    box(s, x + 0.26, 1.98, 0.46, 0.46, fill=col, radius=True)
    text(s, x + 0.26, 2.06, 0.46, 0.32, num, size=17, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.26, 2.62, 2.42, 0.62, ttl, size=14.5, color=DARK, bold=True, line_spacing=1.14)
    text(s, x + 0.26, 3.42, 2.42, 1.8, bd, size=11.5, color=INK, line_spacing=1.22)
banner(s, 'Το ερευνητικό ερώτημα: πόσο μακριά φτάνει αυτό σε πραγματικό, εκτελέσιμο κώδικα — και πού ακριβώς σταματά;',
       y=5.62, color=DARK, size=14.5)

# ═══════════════════════════════════════════════════════════════════════════
# 04 · Η ΔΙΑΔΡΟΜΗ — 20 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Η διαδρομή — δεκαπέντε λεπτά διαφάνειες, πέντε λεπτά ζωντανά', 'Δομή', 20,
 'Πολύ σύντομα η διαδρομή: δύο λεπτά το σύστημα, εφτά λεπτά οι πέντε σχεδιαστικές αποφάσεις '
 'με τον κώδικά τους, πέντε λεπτά ζωντανό demo με μια ροή αγρότη που κλιμακώνεται στο '
 'Υπουργείο, και τρία λεπτά επαλήθευση, όρια και συμπέρασμα.')
STAGES = [('Α', 'Το σύστημα', 'Εφτά φορείς, ένα κανάλι,\nτρία chaincodes', '2 λεπτά', BLUE),
          ('Β', 'Πέντε αποφάσεις', 'Η κάθε μία με τον κώδικα\nπου την επιβάλλει', '7 λεπτά', TEAL),
          ('Γ', 'Live demo', 'Πλήρης ροή αγρότη\nμε κλιμάκωση', '5 λεπτά', GOLD),
          ('Δ', 'Επαλήθευση', 'Πέντε ερευνητικά ερωτήματα,\nόρια, συμπέρασμα', '3 λεπτά', RED)]
for i, (l, ttl, bd, mins, col) in enumerate(STAGES):
    x = 0.64 + i * 3.115
    box(s, x, 1.92, 2.92, 2.9, fill=WHITE, line=LINE, radius=True, lw=1.25)
    box(s, x, 1.92, 2.92, 0.09, fill=col)
    text(s, x + 0.28, 2.24, 2.4, 0.3, l, size=22, color=col, bold=True)
    text(s, x + 0.28, 2.78, 2.4, 0.34, ttl, size=16, color=DARK, bold=True)
    text(s, x + 0.28, 3.28, 2.4, 0.9, bd, size=12, color=INK, line_spacing=1.24)
    text(s, x + 0.28, 4.32, 2.4, 0.3, mins, size=12, color=col, bold=True)
    if i < 3:
        arrow(s, x + 2.99, 3.37, x + 3.1, 3.37, color=GRAY, lw=1.2)
box(s, 0.64, 5.22, 12.06, 1.16, fill=PALE, radius=True)
text(s, 0.98, 5.44, 11.4, 0.76,
 'Ο πηγαίος κώδικας είναι διαθέσιμος στο GitHub — QR στην τελευταία διαφάνεια. Ό,τι δείτε στις '
 'διαφάνειες με σκούρο φόντο είναι αυτούσιος κώδικας του repository, με τη διαδρομή του αρχείου '
 'από κάτω. Το demo τρέχει σε δίκτυο dev πάνω σε αυτό το laptop.',
 size=12.5, color=INK, line_spacing=1.26)

# ═══════════════════════════════════════════════════════════════════════════
# 05 · ΤΟ ΣΥΣΤΗΜΑ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Εφτά φορείς, ένα κανάλι', 'Το σύστημα', 55,
 'Εφτά οργανισμοί σε ένα κανάλι. Έξι από αυτούς έχουν peer και μπαίνουν με Keycloak από τη '
 'δική τους πύλη. Ο έβδομος, ο γεωργός, είναι σκόπιμα client-only: δική του αρχή ταυτοποίησης, '
 'το FarmersMSP, χωρίς peer και χωρίς orderer. Δεν χρειάζεται να κρατά αντίγραφο του '
 'καταστίχου για να υπογράψει έγκυρα. Ο ΟΠΕΚΕΠΕ είναι ο ενορχηστρωτής, ο Παρατηρητής της ΕΕ '
 'έχει μόνο ανάγνωση. Πάνω από αυτά: εφτά πύλες React, έξι connectors σε Node, ένα Fabric '
 'Gateway ανά φορέα, εξωτερικά μητρώα σε PostgreSQL και IPFS για τα πτυχία των νέων γεωργών.',
 where='deploy/  ·  frontends/  ·  external/')
TOP = [('ΟΠΕΚΕΠΕ', 'OpekepeMSP', 'ενορχηστρωτής · consenter', BLUE),
       ('ΑΑΔΕ', 'AADEMSP', 'φορολογική επαλήθευση', BLUE),
       ('Περιφέρεια', 'RegionalMSP', 'γη · LPIS', BLUE),
       ('Υπουργείο', 'MinistryMSP', 'εθνική κατανομή · κλιμάκωση', BLUE)]
BOT = [('Τράπεζα', 'BankMSP', 'εκτέλεση πληρωμής', BLUE),
       ('Παρατηρητής ΕΕ', 'EUObserverMSP', 'έλεγχος · μόνο ανάγνωση', BLUE),
       ('Γεωργός', 'FarmersMSP', 'client-only · χωρίς peer', GOLD)]
for i, (nm, msp, role, col) in enumerate(TOP):
    x = 0.64 + i * 3.115
    box(s, x, 1.66, 2.92, 1.04, fill=WHITE, line=col, radius=True, lw=1.4)
    text(s, x + 0.2, 1.8, 2.55, 0.28, nm, size=14, color=DARK, bold=True)
    text(s, x + 0.2, 2.11, 2.55, 0.22, msp, size=10, color=col, font=MONO)
    text(s, x + 0.2, 2.38, 2.55, 0.24, role, size=10, color=GRAY)
    arrow(s, x + 1.46, 2.7, x + 1.46 + (6.66 - (x + 1.46)) * 0.42, 3.36, color='9DB6CC', lw=1.1)
box(s, 1.9, 3.42, 9.55, 1.42, fill=DARK, radius=True)
text(s, 2.2, 3.56, 4.5, 0.3, 'subsidychannel', size=17, color=WHITE, bold=True, font=MONO)
text(s, 2.2, 3.92, 4.7, 0.84,
     'ένα permissioned ledger · SmartBFT ordering\nCouchDB world state · 5 private data collections\n'
     'Ο ΟΠΕΚΕΠΕ είναι πάντα μέλος σε κάθε συλλογή',
     size=10.5, color='9FC0DC', line_spacing=1.2)
for j, (cc, n) in enumerate([('policy-chaincode', '1 contract'),
                             ('entitlement-chaincode', '7 contracts'),
                             ('subsidy-chaincode', '7 contracts')]):
    cy = 3.58 + j * 0.38
    box(s, 7.25, cy, 3.9, 0.32, fill='23496B', radius=True)
    text(s, 7.42, cy + 0.06, 2.6, 0.22, cc, size=10, color='CFE2F3', font=MONO)
    text(s, 9.9, cy + 0.06, 1.1, 0.22, n, size=9.5, color='8FB4D4', font=MONO, align=PP_ALIGN.RIGHT)
for i, (nm, msp, role, col) in enumerate(BOT):
    x = 1.9 + i * 3.32
    box(s, x, 5.06, 3.1, 1.0, fill=WHITE if col == BLUE else 'FDF6E9', line=col, radius=True, lw=1.4)
    text(s, x + 0.2, 5.18, 2.7, 0.28, nm, size=14, color=DARK, bold=True)
    text(s, x + 0.2, 5.49, 2.7, 0.22, msp, size=10, color=col, font=MONO)
    text(s, x + 0.2, 5.75, 2.7, 0.24, role, size=10, color=GRAY)
    arrow(s, x + 1.55, 5.06, 6.66 + (x + 1.55 - 6.66) * 0.34, 4.84, color='9DB6CC' if col == BLUE else GOLD, lw=1.1)
text(s, 0.64, 6.24, 12.06, 0.32,
 'Πάνω από το κανάλι: 7 πύλες React · 6 connectors σε Node · Keycloak ανά φορέα · Fabric Gateway · εξωτερικά μητρώα σε PostgreSQL · IPFS για τα πτυχία',
 size=11, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 06 · ΤΑ ΤΡΙΑ CHAINCODES — 45 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τρία chaincodes, δεκαπέντε contracts — ποιος ορίζει τι', 'Το σύστημα', 45,
 'Ο κώδικας χωρίζεται σε τρία chaincodes με καθαρή ευθύνη το καθένα. Το policy-chaincode κρατά '
 'την ενεργή ΚΑΠ και είναι το μόνο με αυστηρό AND: για να αλλάξει η πολιτική πρέπει να '
 'υπογράψουν και ο ΟΠΕΚΕΠΕ και το Υπουργείο. Το entitlement-chaincode κάνει την εθνική κατανομή '
 'και εκδίδει δικαιώματα — ένα δικαίωμα ισούται με ένα εκτάριο. Το subsidy-chaincode κρατά τον '
 'κύκλο ζωής της ΕΑΕ, από την υποβολή ως την πληρωμή. Η αρχή που ακολούθησα παντού: ο κανόνας '
 'μπαίνει στο χαμηλότερο δυνατό επίπεδο, δηλαδή μέσα στο συμβόλαιο και όχι στην πύλη, γιατί '
 'την πύλη μπορείς να την παρακάμψεις.',
 where='chaincodes/policy-chaincode/  ·  chaincodes/entitlement-chaincode/  ·  chaincodes/subsidy-chaincode/')
CCS = [('policy-chaincode', '1 contract', 'Η ενεργή ΚΑΠ ως δεδομένο',
        'POLICY::ACTIVE  ->  "CAP-2026-v1"\nPOLICY::{version}  ->  το πλήρες JSON\n\n'
        'Κατώφλια, ποινές, καθεστώτα, όριο κλιμάκωσης — όλα εδώ, κανένα μέσα στον κώδικα.',
        'AND(ΟΠΕΚΕΠΕ, Υπουργείο)', TEAL),
       ('entitlement-chaincode', '7 contracts', 'Δικαιώματα βασικής ενίσχυσης',
        'Εθνική κατανομή, έκδοση, μεταβίβαση, επαλήθευση, καμπάνιες.\n\n'
        'Ένα δικαίωμα ισούται με ένα εκτάριο. Η αξία του ορίζεται από την ενεργή πολιτική.',
        'OR(ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, Υπουργείο)', BLUE),
       ('subsidy-chaincode', '7 contracts', 'Ο κύκλος ζωής της ΕΑΕ',
        'Υποβολή, έλεγχοι ΑΑΔΕ και Περιφέρειας, αξιολόγηση και υπολογισμός ποσού, '
        'απόφαση έγκρισης, εντολή και εκτέλεση πληρωμής.',
        'OR(ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, Υπουργείο, Τράπεζα)', GOLD)]
for i, (nm, cnt, ttl, bd, ep, col) in enumerate(CCS):
    x = 0.64 + i * 4.12
    box(s, x, 1.72, 3.88, 4.02, fill=WHITE, line=LINE, radius=True, lw=1.25)
    box(s, x, 1.72, 3.88, 0.09, fill=col)
    text(s, x + 0.26, 2.0, 3.4, 0.26, nm, size=13, color=col, bold=True, font=MONO)
    text(s, x + 0.26, 2.32, 3.4, 0.24, cnt, size=10.5, color=GRAY)
    text(s, x + 0.26, 2.66, 3.4, 0.3, ttl, size=14.5, color=DARK, bold=True)
    text(s, x + 0.26, 3.1, 3.4, 1.7, bd, size=11.5, color=INK, line_spacing=1.24)
    box(s, x + 0.26, 4.94, 3.36, 0.66, fill=PALE, radius=True)
    text(s, x + 0.42, 5.04, 3.06, 0.2, nofx('endorsement policy'), size=8.5, color=GRAY, bold=True)
    text(s, x + 0.38, 5.26, 3.16, 0.3, ep, size=9, color=col, bold=True, line_spacing=1.16)
banner(s, 'Ο κανόνας μπαίνει στο χαμηλότερο δυνατό επίπεδο: στο συμβόλαιο, όχι στην πύλη — την πύλη την παρακάμπτεις.',
       y=5.98, color=DARK, size=13.5)

# ═══════════════════════════════════════════════════════════════════════════
# 07 · ΑΠΟΦΑΣΗ 1 — SELF-CUSTODY, Η ΑΠΟΦΑΣΗ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 1 — ο γεωργός κρατά το κλειδί του', 'Πέντε αποφάσεις · 1 από 5', 50,
 'Πρώτη απόφαση, και η πιο ακριβή σε δουλειά. Ο εύκολος δρόμος ήταν να κρατά ο ΟΠΕΚΕΠΕ τα '
 'κλειδιά όλων και μια υπηρεσία να υπογράφει για λογαριασμό τους. Λειτουργεί, αλλά τότε η '
 'υπογραφή δεν αποδεικνύει τίποτα για τον γεωργό: αποδεικνύει μόνο ότι ο server υπέγραψε. '
 'Διάλεξα το δύσκολο: ξεχωριστή αρχή ταυτοποίησης, το FarmersMSP, και ιδιωτικό κλειδί ECDSA '
 'P-256 που γεννιέται και μένει στον browser του γεωργού, κρυπτογραφημένο με AES-GCM και '
 'PBKDF2 εξακοσίων χιλιάδων επαναλήψεων. Ο γεωργός είναι client-only: δεν έχει peer, δεν έχει '
 'orderer, δεν κρατά αντίγραφο του καταστίχου. Το κόστος το λέω ανοιχτά: αν χάσει τον κωδικό '
 'του, χάνει την ταυτότητά του. Υπάρχει εξαγωγή και επαναφορά αντιγράφου, δεν υπάρχει '
 'ανάκτηση από τον φορέα. Αυτό είναι το τίμημα της αυτοφύλαξης, όχι παράλειψη.',
 where='frontends/wallet-extension/src/crypto.js  ·  src/keystore.js')
box(s, 0.64, 1.72, 5.86, 3.28, fill='F7F7F8', line='E0E0E4', radius=True, lw=1.2)
text(s, 0.96, 1.94, 5.2, 0.3, 'Ο εύκολος δρόμος', size=15.5, color=GRAY, bold=True)
text(s, 0.96, 2.36, 5.2, 2.5,
 'Ο ΟΠΕΚΕΠΕ κρατά τα κλειδιά όλων των δικαιούχων. Μια υπηρεσία υπογράφει «εκ μέρους» του καθενός.\n\n'
 'Δουλεύει. Αλλά τότε η υπογραφή δεν αποδεικνύει τίποτα για τον γεωργό — αποδεικνύει μόνο ότι '
 'ο server υπέγραψε.\n\n'
 'Ένα σημείο κατάρρευσης για όλους, και καμία δυνατότητα του δικαιούχου να αντικρούσει '
 'κάτι που υποβλήθηκε στο όνομά του.', size=12, color=INK, line_spacing=1.2)
box(s, 6.84, 1.72, 5.86, 3.28, fill='FDF6E9', line=GOLD, radius=True, lw=1.4)
text(s, 7.16, 1.94, 5.2, 0.3, 'Τι υλοποίησα', size=15.5, color=GOLD, bold=True)
text(s, 7.16, 2.36, 5.2, 2.5,
 'FarmersMSP — ξεχωριστή αρχή ταυτοποίησης, μόνο για δικαιούχους.\n\n'
 'Ιδιωτικό κλειδί ECDSA P-256 που γεννιέται στον browser και δεν φεύγει ποτέ από εκεί. '
 'Αποθηκεύεται σε IndexedDB με AES-GCM και PBKDF2 / SHA-256, 600.000 επαναλήψεις.\n\n'
 'Client-only ταυτότητα: κανένας peer, κανένας orderer, κανένα αντίγραφο του καταστίχου.',
 size=12, color=INK, line_spacing=1.2)
box(s, 0.64, 5.18, 12.06, 1.24, fill='FBECEA', line=RED, radius=True, lw=1.2)
text(s, 0.96, 5.34, 2.3, 0.26, nofx('Το κόστος, ανοιχτά'), size=10, color=RED, bold=True)
text(s, 0.96, 5.62, 11.4, 0.7,
 'Αν ο γεωργός χάσει τον κωδικό του, χάνει την ταυτότητά του. Υπάρχει εξαγωγή και επαναφορά '
 'αντιγράφου ασφαλείας από τον ίδιο· δεν υπάρχει ανάκτηση από τον φορέα, εξ ορισμού. Αυτό είναι '
 'το τίμημα της αυτοφύλαξης, όχι παράλειψη της υλοποίησης.', size=12, color=INK, line_spacing=1.2)

# ═══════════════════════════════════════════════════════════════════════════
# 08 · ΑΠΟΦΑΣΗ 1 — Ο ΚΩΔΙΚΑΣ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Δύο υπογραφές — και άρνηση τυφλής υπογραφής', 'Πέντε αποφάσεις · 1 από 5', 55,
 'Ιδιωτικό κλειδί στον browser δεν σημαίνει τίποτα αν το πορτοφόλι υπογράφει ό,τι του δώσουν. '
 'Γι αυτό το wallet αποκωδικοποιεί το proposal πριν το υπογράψει και ελέγχει τέσσερα πράγματα: '
 'ότι ο δημιουργός είναι το FarmersMSP, ότι το πιστοποιητικό είναι ακριβώς αυτού του '
 'πορτοφολιού, ότι η λειτουργία του συμβολαίου είναι αυτή που περιμένει, και ότι το ΑΦΜ μέσα '
 'στην αίτηση ταιριάζει με το ΑΦΜ που κρατά. Αν κάτι δεν ταιριάζει, αρνείται. Υπάρχουν δύο '
 'υπογραφές ανά υποβολή: η πρώτη στο proposal, η δεύτερη στον endorsed φάκελο. Η δεύτερη '
 'δένεται στο ίδιο txId με την πρώτη — έτσι η πύλη δεν μπορεί να αλλάξει το περιεχόμενο '
 'ανάμεσα στις δύο υπογραφές. Ο connector μεταφέρει bytes· δεν βλέπει ποτέ το κλειδί.',
 where='frontends/wallet-extension/background.js  ·  handleSign()')
code(s, 0.64, 1.7, 7.9, 4.68, [
 ('// πρώτη υπογραφή: το proposal — ποτέ στα τυφλά', '6E9955'),
 ('const p = decodeProposal(bytes)', 'E6EDF3'),
 ('if (p.creatorMspId !== FARMERS_MSP)', 'C8A8E9'),
 ("  throw new Error('unexpected proposal MSP - refusing to sign')", 'CE9178'),
 ('if (normalisePEM(p.creatorCertPEM) !== normalisePEM(certData.pem))', 'C8A8E9'),
 ("  throw new Error('proposal creator is not this wallet - refusing to sign')", 'CE9178'),
 ('if (p.fn !== wantFn)', 'C8A8E9'),
 ("  throw new Error('unexpected chaincode function - refusing to sign')", 'CE9178'),
 ('if (expected.afm && appFarmerId !== expected.afm)', 'C8A8E9'),
 ("  throw new Error('application AFM does not match this wallet')", 'CE9178'),
 ('', 'E6EDF3'),
 ('// δεύτερη υπογραφή: ο endorsed φάκελος, δεμένος στο ίδιο txId', '6E9955'),
 ('const env = decodeEnvelopePayload(bytes)', 'E6EDF3'),
 ('if (expected.txId && env.txId !== expected.txId)', 'C8A8E9'),
 ("  throw new Error('transaction id does not match the approved proposal')", 'CE9178'),
 ('', 'E6EDF3'),
 ('const signature = await signFabric(privateKey, bytes)   // ECDSA P-256 + SHA-256', 'E6EDF3'),
 ('                                                        // DER, low-S', '6E9955'),
], size=11.5, title='frontends/wallet-extension/background.js')
GATES = [('Τέσσερις έλεγχοι πριν την υπογραφή',
          'MSP δημιουργού · πιστοποιητικό αυτού του πορτοφολιού · όνομα λειτουργίας · ΑΦΜ της αίτησης. '
          'Αν κάποιο δεν ταιριάζει, αρνείται.', GOLD),
         ('Δύο υπογραφές ανά υποβολή',
          'Η δεύτερη δένεται στο txId που ήδη ενέκρινε ο γεωργός. Η πύλη δεν μπορεί να αλλάξει '
          'το περιεχόμενο ανάμεσα στις δύο.', BLUE),
         ('Ο connector δεν βλέπει ποτέ το κλειδί',
          'Μεταφέρει bytes προς υπογραφή και παίρνει πίσω υπογραφή. Τίποτε άλλο.', TEAL)]
yy = 1.7
for ttl, bd, col in GATES:
    box(s, 8.78, yy, 3.92, 1.48, fill=PALE, radius=True)
    box(s, 8.78, yy, 0.07, 1.48, fill=col)
    text(s, 9.02, yy + 0.16, 3.5, 0.5, ttl, size=12.5, color=DARK, bold=True, line_spacing=1.16)
    text(s, 9.02, yy + 0.7, 3.5, 0.7, bd, size=10.5, color=INK, line_spacing=1.18)
    yy += 1.6

# ═══════════════════════════════════════════════════════════════════════════
# 09 · Ο ΚΥΚΛΟΣ ΜΙΑΣ ΣΥΝΑΛΛΑΓΗΣ — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τι συμβαίνει σε μία υποβολή', 'Πέντε αποφάσεις · 1 από 5', 60,
 'Αυτή είναι η διαδρομή μιας υποβολής από άκρη σε άκρη, και είναι χρήσιμη γιατί σε λίγο θα τη '
 'δείτε ζωντανά. Η πύλη χτίζει το proposal. Το πορτοφόλι το ελέγχει και το υπογράφει — πρώτη '
 'υπογραφή. Το Gateway το στέλνει στους peers που το εκτελούν και το προσυπογράφουν. Ο φάκελος '
 'γυρίζει στο πορτοφόλι για τη δεύτερη υπογραφή, δεμένη στο ίδιο txId. Μετά πάει στον orderer, '
 'στο SmartBFT. Κατά την επικύρωση ελέγχονται δύο πράγματα: η endorsement policy του chaincode '
 'και — αν το κλειδί έχει δική του πολιτική — η state-based policy του κλειδιού. Αυτό το δεύτερο '
 'είναι ο μηχανισμός της κλιμάκωσης που θα δούμε σε τρεις διαφάνειες. Στο τέλος όλοι οι φορείς '
 'βλέπουν το ίδιο txId.',
 where='external/*-connector/  ·  Fabric Gateway (grpc)  ·  chaincodes/')
STEPS = [('1', 'Η πύλη χτίζει\nτο proposal', 'Ο γεωργός συμπληρώνει την ΕΑΕ.\nΗ πύλη σειριοποιεί το αίτημα.', BLUE),
         ('2', 'Πρώτη υπογραφή\nστο πορτοφόλι', 'Αποκωδικοποίηση, τέσσερις έλεγχοι, ECDSA P-256.', GOLD),
         ('3', 'Endorsement\nαπό τους peers', 'Οι peers εκτελούν το chaincode και προσυπογράφουν.', BLUE),
         ('4', 'Δεύτερη υπογραφή\nστον φάκελο', 'Δεμένη στο ίδιο txId με την πρώτη.', GOLD),
         ('5', 'Ordering\nSmartBFT', 'Ο φάκελος μπαίνει σε block με ανοχή σε βυζαντινά σφάλματα.', BLUE),
         ('6', 'Επικύρωση\nκαι SBE', 'Ελέγχεται η πολιτική του chaincode και, αν υπάρχει, του κλειδιού.', RED),
         ('7', 'Commit —\nίδιο txId παντού', 'Κάθε φορέας βλέπει την ίδια εγγραφή με το ίδιο αναγνωριστικό.', TEAL)]
for i, (num, ttl, bd, col) in enumerate(STEPS):
    x = 0.64 + i * 1.74
    box(s, x, 2.12, 1.62, 2.86, fill=WHITE if col != GOLD else 'FDF6E9', line=col, radius=True, lw=1.35)
    box(s, x + 0.56, 2.28, 0.5, 0.36, fill=col, radius=True)
    text(s, x + 0.56, 2.33, 0.5, 0.26, num, size=13.5, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.14, 2.78, 1.34, 0.76, ttl, size=11.5, color=DARK, bold=True, align=PP_ALIGN.CENTER, line_spacing=1.16)
    text(s, x + 0.14, 3.64, 1.34, 1.2, bd, size=9.5, color=INK, align=PP_ALIGN.CENTER, line_spacing=1.2)
    if i < 6:
        arrow(s, x + 1.62, 3.55, x + 1.74, 3.55, color=GRAY, lw=1.2)
box(s, 0.64, 1.7, 12.06, 0.3, fill=None)
text(s, 0.64, 1.7, 12.06, 0.3, 'Γεωργός και πορτοφόλι  ->  πύλη  ->  connector  ->  Fabric Gateway  ->  peers  ->  orderer  ->  ledger',
     size=11.5, color=GRAY, font=MONO)
box(s, 0.64, 5.2, 5.86, 1.2, fill='FDF6E9', line=GOLD, radius=True, lw=1.2)
text(s, 0.96, 5.34, 5.2, 0.24, nofx('Τα δύο χρυσά βήματα'), size=10, color=GOLD, bold=True)
text(s, 0.96, 5.6, 5.2, 0.7,
 'Είναι οι μόνες στιγμές που αγγίζεται το ιδιωτικό κλειδί, και συμβαίνουν και οι δύο μέσα στον '
 'browser του γεωργού. Ο connector μεταφέρει bytes, δεν κρατά κλειδιά.', size=11.5, color=INK, line_spacing=1.22)
box(s, 6.84, 5.2, 5.86, 1.2, fill='FBECEA', line=RED, radius=True, lw=1.2)
text(s, 7.16, 5.34, 5.2, 0.24, nofx('Το βήμα 6 είναι το κλειδί για την κλιμάκωση'), size=10, color=RED, bold=True)
text(s, 7.16, 5.6, 5.2, 0.7,
 'Στην επικύρωση το Fabric ελέγχει και τη state-based endorsement policy του συγκεκριμένου '
 'κλειδιού, αν υπάρχει. Εκεί πατάει ο μηχανισμός των 100.000 ευρώ.', size=11.5, color=INK, line_spacing=1.22)

# ═══════════════════════════════════════════════════════════════════════════
# 10 · ΑΠΟΦΑΣΗ 2 — POLICY AS DATA — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 2 — η ΚΑΠ ως δεδομένο, όχι ως κώδικας', 'Πέντε αποφάσεις · 2 από 5', 60,
 'Δεύτερη απόφαση. Η ΚΑΠ αλλάζει κάθε λίγα χρόνια, και μέσα στην περίοδο αλλάζουν κατώφλια και '
 'ποσοστά. Αν αυτά είναι γραμμένα μέσα στον κώδικα, κάθε αλλαγή σημαίνει νέα έκδοση chaincode, '
 'νέα έγκριση από τους φορείς, νέο deployment. Τα έβγαλα λοιπόν όλα έξω: η ενεργή πολιτική είναι '
 'μία εγγραφή στο ledger. Ο κώδικας δεν ξέρει κανένα νούμερο — τα διαβάζει. Το μέτρησα: εξήντα '
 'μία μετρήσεις αλλάζοντας ένα πεδίο τη φορά, σε εννιά πεδία της πολιτικής και τέσσερα των '
 'δικαιωμάτων. Καμία δεν χρειάστηκε νέα έκδοση chaincode. Το γράφημα δεξιά δείχνει πόσο '
 'μετακινεί το ποσό η αλλαγή κάθε πεδίου. Το όριο το λέω κι αυτό: το policy-chaincode δεν έχει '
 'λειτουργία επαναφοράς. Η αλλαγή της ενεργής πολιτικής είναι μη αναστρέψιμη χωρίς πλήρη '
 'επαναφορά του δικτύου.',
 where='chaincodes/policy-chaincode/contracts/policy_contract.go  ·  deploy/policies/cap-2026-v1.json')
code(s, 0.64, 1.7, 6.66, 3.9, [
 ('// POLICY::ACTIVE  ->  "CAP-2026-v1"', '6E9955'),
 ('{', 'E6EDF3'),
 ('  "version": "CAP-2026-v1",  "kapPeriod": "2023-2027",', '9CDCFE'),
 ('  "eligibility": {', '9CDCFE'),
 ('     "minHectares": 0.5,  "maxHectares": 1000,', 'CE9178'),
 ('     "minAge": 18,        "maxDebtEuros": 5000 },', 'CE9178'),
 ('  "penaltyRules": [', '9CDCFE'),
 ('     { "maxDiffPercent": 0.03, "penaltyFactor":  0.0 },', 'CE9178'),
 ('     { "maxDiffPercent": 0.20, "penaltyFactor":  0.5 },', 'CE9178'),
 ('     { "maxDiffPercent": 0.50, "penaltyFactor":  1.0 },', 'CE9178'),
 ('     { "maxDiffPercent": 1.00, "penaltyFactor": -1  } ],', 'CE9178'),
 ('  "youngFarmerBonus": { "bonusFactor": 0.25,', '9CDCFE'),
 ('                        "maxHectares": 90, "maxAge": 40 },', 'CE9178'),
 ('  "paymentSchemes": { ... 12 καθεστώτα ... },', '9CDCFE'),
 ('  "escalation": { "thresholdEuros": 100000 }', 'F2C14E'),
 ('}', 'E6EDF3'),
], size=11.5, title='deploy/policies/cap-2026-v1.json  —  όπως ζει στο ledger')
text(s, 0.64, 5.72, 6.66, 0.66,
 'Ούτε ένα από αυτά τα νούμερα δεν υπάρχει μέσα στον κώδικα των συμβολαίων. Ο κώδικας τα '
 'διαβάζει από το ledger σε κάθε εκτέλεση.', size=12, color=INK, line_spacing=1.24)
F84 = ROOT / 'docs/figures/part-b/F84-ee1-policy-as-ledger-data.png'
# Η περικοπή ξεκινά 1 pixel δεξιά από τον heatmap του panel (α) — η λεζάντα του (α)
# ακουμπά μέσα στο ορθογώνιο, γι' αυτό σβήνεται με λευκή μάσκα.
box(s, 7.44, 1.7, 5.26, 2.72, fill=WHITE, line=LINE, radius=True, lw=1.2)
pic(s, crop(F84, 0.38215, 0.1500, 0.9945, 0.5440,
            mask=[(0.38215, 0.1400, 0.5550, 0.2070),     # τίτλος του panel (α)
                  (0.38215, 0.4730, 0.4600, 0.5250)]),   # λεζάντα του panel (α)
    7.54, 1.80, 5.06, 2.52)
text(s, 7.44, 4.54, 5.26, 0.36,
 '61 μετρήσεις σε 13 πεδία — 0 νέες εκδόσεις chaincode',
 size=13.5, color=BLUE, bold=True)
text(s, 7.44, 4.98, 5.26, 0.84,
 'Πόσο μετακινεί το ποσό η αλλαγή ενός μόνο πεδίου — εδώ 46 μετρήσεις σε 9 πεδία της πολιτικής, '
 'άλλες 15 σε 4 πεδία δικαιωμάτων. Νέα περίοδος ΚΑΠ σημαίνει νέα εγγραφή στο ledger.',
 size=11.5, color=INK, line_spacing=1.2)
box(s, 7.44, 5.86, 5.26, 0.66, fill='FBECEA', radius=True)
text(s, 7.66, 5.98, 4.84, 0.44,
 'Όριο: δεν υπάρχει λειτουργία επαναφοράς πολιτικής. Η αλλαγή είναι μη αναστρέψιμη χωρίς reset δικτύου.',
 size=10, color=RED, line_spacing=1.16)

# ═══════════════════════════════════════════════════════════════════════════
# 11 · ΑΠΟΦΑΣΗ 3 — ΙΔΙΩΤΙΚΟΤΗΤΑ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 3 — ό,τι είναι ευαίσθητο δεν μπαίνει στο κοινό world state', 'Πέντε αποφάσεις · 3 από 5', 55,
 'Τρίτη απόφαση. Κοινό κατάστιχο δεν σημαίνει ότι όλοι βλέπουν τα πάντα. Το φορολογικό '
 'αποτέλεσμα της ΑΑΔΕ και το αποτέλεσμα γης της Περιφέρειας μπαίνουν σε private data '
 'collections: ξεχωριστές βάσεις, με λίστα μελών. Οι υπόλοιποι φορείς κρατούν μόνο hashes, '
 'άρα επικυρώνουν χωρίς να βλέπουν. Το μέτρησα με το ίδιο ερώτημα από κάθε φορέα: αριστερά '
 'βλέπετε ότι μόνο τα δύο μέλη πήραν περιεχόμενο, ο ΟΠΕΚΕΠΕ και η Περιφέρεια· η άρνηση για '
 'τους άλλους ήρθε από το Fabric, όχι από τον κώδικά μου. Δύο πράγματα τα λέω καθαρά: το ΑΦΜ '
 'και ο κωδικός αγροτεμαχίου υπάρχουν και στο κοινό state — ιδιωτικό είναι το περιεχόμενο των '
 'ελέγχων, όχι τα αναγνωριστικά. Και από τις πέντε δηλωμένες συλλογές, οι τέσσερις έχουν '
 'ενεργή διαδρομή εγγραφής· η συλλογή ΟΠΕΚΕΠΕ-Τράπεζα δηλώνεται αλλά δεν γράφεται.',
 where='chaincodes/subsidy-chaincode/collections_config.json  ·  entitlement-chaincode/collections_config.json')
F86 = ROOT / 'docs/figures/part-b/F86-ee3-private-data-access.png'
box(s, 0.64, 1.7, 6.3, 4.24, fill=WHITE, line=LINE, radius=True, lw=1.2)
text(s, 0.88, 1.84, 5.9, 0.28, 'Ίδιο ερώτημα, ίδια ορίσματα, από κάθε φορέα', size=12.5, color=DARK, bold=True)
pic(s, crop(F86, 0.0300, 0.1305, 0.4890, 0.5440,
            mask=[(0.44880, 0.1754, 0.4890, 0.5035)]),   # ετικέτες του διπλανού panel (β)
    0.78, 2.16, 6.02, 3.62)
text(s, 0.64, 6.02, 6.3, 0.5,
 'Η άρνηση έρχεται από το ίδιο το Fabric, στο επίπεδο της συλλογής — όχι από έλεγχο μέσα στον κώδικα του συμβολαίου.',
 size=10.5, color=GRAY, line_spacing=1.2)
CARDS = [('5 δηλωμένες συλλογές — 4 ενεργές',
          'opekepe-aade (φορολογικό) · opekepe-regional (γη, LPIS) · entitlement-opekepe-aade · '
          'entitlement-opekepe-regional. Ο ΟΠΕΚΕΠΕ είναι μέλος σε κάθε μία.', BLUE),
         ('memberOnlyRead και memberOnlyWrite = true',
          'Ο περιορισμός επιβάλλεται από το ίδιο το Fabric στο επίπεδο της συλλογής. '
          'blockToLive = 0: τα δεδομένα δεν σβήνονται ποτέ αυτόματα.', TEAL),
         ('Οι μη-μέλη κρατούν μόνο hashes',
          'Επικυρώνουν τη συναλλαγή και συμφωνούν στο block χωρίς να δουν το περιεχόμενο. '
          'Αυτό είναι που κάνει την επιλεκτικότητα δυνατή.', TEAL)]
yy = 1.7
for ttl, bd, col in CARDS:
    box(s, 7.22, yy, 5.48, 1.22, fill=PALE, radius=True)
    box(s, 7.22, yy, 0.07, 1.22, fill=col)
    text(s, 7.46, yy + 0.14, 5.06, 0.28, ttl, size=12.5, color=DARK, bold=True)
    text(s, 7.46, yy + 0.46, 5.06, 0.66, bd, size=10.5, color=INK, line_spacing=1.2)
    yy += 1.30
box(s, 7.22, 5.60, 5.48, 1.02, fill='FBECEA', line=RED, radius=True, lw=1.2)
text(s, 7.46, 5.72, 5.06, 0.22, nofx('Τι ΔΕΝ ισχυρίζομαι'), size=10, color=RED, bold=True)
text(s, 7.46, 5.96, 5.06, 0.6,
 'Το ΑΦΜ και ο κωδικός αγροτεμαχίου υπάρχουν και στο κοινό state. Ιδιωτικό είναι το περιεχόμενο '
 'των ελέγχων. Η συλλογή ΟΠΕΚΕΠΕ-Τράπεζα δηλώνεται αλλά δεν γράφεται από κανένα σημείο.',
 size=10, color=INK, line_spacing=1.18)

# ═══════════════════════════════════════════════════════════════════════════
# 12 · ΑΠΟΦΑΣΗ 4 — ΡΟΛΟΙ ΚΑΙ ΜΕΤΑΒΑΣΕΙΣ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 4 — ποιος επιτρέπεται να κάνει τι, και πότε', 'Πέντε αποφάσεις · 4 από 5', 55,
 'Τέταρτη απόφαση. Η αίτηση δεν είναι ένα πεδίο κατάστασης που το αλλάζει όποιος προλάβει. '
 'Είναι μηχανή καταστάσεων μέσα στο συμβόλαιο. Κάθε λειτουργία δέχεται ακριβώς έναν φορέα και '
 'ακριβώς τις καταστάσεις που ορίζει η ροή. Η ΑΑΔΕ δεν μπορεί να εγκρίνει, ο ΟΠΕΚΕΠΕ δεν μπορεί '
 'να καταχωρίσει φορολογικό έλεγχο, και καμία λειτουργία δεν τρέχει σε λάθος κατάσταση. Το '
 'μέτρησα με εκατόν εξήντα πέντε δοκιμές: εβδομήντα εφτά ρόλου και ογδόντα οκτώ μετάβασης. '
 'Καμία αναντιστοιχία με το αναμενόμενο. Το κενό που βρήκα και δεν το έκρυψα: η IssueEntitlements '
 'δεν έχει έλεγχο MSP μέσα στον κώδικα — από κάτω την καλύπτει μόνο OR τεσσάρων φορέων. Είναι '
 'γνωστό κενό, όχι υλοποιημένη εγγύηση.',
 where='chaincodes/subsidy-chaincode/contracts/  ·  chaincodes/contracts_test/ee4_authorization_matrix_test.go')
F87 = ROOT / 'docs/figures/part-b/F87-ee4-role-and-transition-control.png'
box(s, 0.64, 1.66, 12.06, 3.14, fill=WHITE, line=LINE, radius=True, lw=1.2)
pic(s, crop(F87, 0.0136, 0.1160, 0.9909, 0.3953), 0.74, 1.74, 11.86, 2.98)
BOX = [('165 δοκιμές, 0 αναντιστοιχίες', '77 δοκιμές ρόλου: κάθε λειτουργία από κάθε MSP. 11 δεκτές, 66 απορρίψεις — '
        'ακριβώς οι αναμενόμενες. 88 δοκιμές μετάβασης: κάθε λειτουργία σε κάθε κατάσταση.', TEAL),
       ('Δύο στρώματα, όχι ένα', 'Ο έλεγχος ρόλου ζει μέσα στον κώδικα του συμβολαίου. Από κάτω υπάρχει και η '
        'endorsement policy του chaincode. Το δεύτερο στρώμα δεν αντικαθιστά το πρώτο.', BLUE),
       ('Το κενό που βρήκα', 'Η IssueEntitlements δεν ελέγχει MSP μέσα στον κώδικα. Το endorsement του '
        'entitlement-chaincode είναι OR τεσσάρων φορέων — αρκεί η υπογραφή ενός. Καταγράφεται ως κενό.', RED)]
for i, (ttl, bd, col) in enumerate(BOX):
    x = 0.64 + i * 4.12
    box(s, x, 4.96, 3.88, 1.5, fill=PALE if col != RED else 'FBECEA', radius=True)
    box(s, x, 4.96, 0.07, 1.5, fill=col)
    text(s, x + 0.24, 5.12, 3.46, 0.28, ttl, size=12.5, color=DARK if col != RED else RED, bold=True)
    text(s, x + 0.24, 5.46, 3.46, 0.9, bd, size=10.5, color=INK, line_spacing=1.2)

# ═══════════════════════════════════════════════════════════════════════════
# 13 · ΑΠΟΦΑΣΗ 5 — ΚΛΙΜΑΚΩΣΗ — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 5 — πάνω από 100.000 ευρώ δεν αποφασίζει ένας', 'Πέντε αποφάσεις · 5 από 5', 60,
 'Πέμπτη και πιο ενδιαφέρουσα απόφαση. Όταν το τελικό πληρωτέο ξεπερνά τις εκατό χιλιάδες '
 'ευρώ, η αίτηση δεν μπορεί να κλείσει με μία υπογραφή. Ο τρόπος που το επέβαλα δεν είναι '
 'έλεγχος μέσα στη συνάρτηση — έλεγχο μέσα στη συνάρτηση τον παρακάμπτεις αν βρεις άλλη '
 'συνάρτηση. Κλειδώνω το ίδιο το κλειδί της αίτησης με state-based endorsement policy '
 'AND ΟΠΕΚΕΠΕ και Υπουργείου. Από εκείνη τη στιγμή, οποιαδήποτε εγγραφή σε αυτό το κλειδί '
 'απορρίπτεται από το Fabric αν λείπει μία από τις δύο υπογραφές. Δύο λεπτομέρειες που '
 'κόστισαν χρόνο: το SBE επιβάλλεται μόνο σε κλειδιά που ήδη υπάρχουν, γι αυτό κλειδώνω το '
 'APPLICATION που υπάρχει και όχι το DECISION που θα δημιουργηθεί αργότερα. Και η σύγκριση '
 'είναι αυστηρά «μεγαλύτερο από», όχι «μεγαλύτερο ή ίσο» — στις 100.000 ακριβώς δεν υπάρχει '
 'κλιμάκωση. Πάνω από αυτό, το Υπουργείο γράφει πρώτο τη γνώμη του και ο ΟΠΕΚΕΠΕ '
 'οριστικοποιεί μόνο αν συμφωνεί.',
 where='chaincodes/subsidy-chaincode/contracts/eligibility_contract.go  ·  approval_contract.go')
code(s, 0.64, 1.7, 7.42, 4.82, [
 ('// eligibility_contract.go — AssessEligibility', '6E9955'),
 ('assessment.RequiresEscalation =', 'E6EDF3'),
 ('    finalAmount > policy.Escalation.ThresholdEuros &&', 'F2C14E'),
 ('    policy.Escalation.ThresholdEuros > 0', 'F2C14E'),
 ('', 'E6EDF3'),
 ('if assessment.RequiresEscalation {', 'C8A8E9'),
 ('    setKeyEndorsementAND(ctx, appKey)   // ΟΧΙ στο DECISION key', '6E9955'),
 ('}', 'C8A8E9'),
 ('', 'E6EDF3'),
 ('func setKeyEndorsementAND(ctx, key string) error {', '9CDCFE'),
 ('    ep, _ := statebased.NewStateEP(nil)', 'E6EDF3'),
 ('    ep.AddOrgs(statebased.RoleTypePeer, "OpekepeMSP", "MinistryMSP")', 'CE9178'),
 ('    epBytes, _ := ep.Policy()', 'E6EDF3'),
 ('    return ctx.GetStub().SetStateValidationParameter(key, epBytes)', 'F2C14E'),
 ('}', '9CDCFE'),
 ('', 'E6EDF3'),
 ('// approval_contract.go — FinalizeApprovalDecision', '6E9955'),
 ('md, _ := getMinistryDecision(ctx, applicationID)', 'E6EDF3'),
 ('if md == nil               { ... }   // δεν μίλησε ακόμη το Υπουργείο', 'C8A8E9'),
 ('if md.Decision != decision { ... }   // διαφωνία -> αποτυχία tx', 'C8A8E9'),
], size=11, title='Το κλειδί κλειδώνει — όχι η συνάρτηση')
EX = [('Κλειδώνει το κλειδί, όχι η συνάρτηση',
       'Ένας έλεγχος μέσα στη συνάρτηση παρακάμπτεται αν υπάρχει άλλη διαδρομή εγγραφής. '
       'Η state-based policy ζει πάνω στο κλειδί: κάθε μελλοντική εγγραφή την περνά.', GOLD),
      ('Γιατί στο APPLICATION και όχι στο DECISION',
       'Το Fabric επιβάλλει SBE μόνο σε κλειδιά που ήδη υπάρχουν. Το APPLICATION υπάρχει από την '
       'υποβολή· το DECISION δημιουργείται αργότερα, δεν θα προλάβαινε.', BLUE),
      ('Δύο φάσεις, με συμφωνία',
       'Το Υπουργείο καταγράφει πρώτο τη γνώμη του. Ο ΟΠΕΚΕΠΕ οριστικοποιεί μόνο αν η απόφασή '
       'του ΣΥΜΦΩΝΕΙ με εκείνη του Υπουργείου. Διαφωνία σημαίνει αποτυχία της συναλλαγής.', TEAL),
      ('Αυστηρά «μεγαλύτερο από»',
       'Στα 100.000,00 € ακριβώς δεν υπάρχει κλιμάκωση. Το κατώφλι διαβάζεται από την ενεργή '
       'πολιτική, άρα αλλάζει χωρίς νέα έκδοση chaincode.', RED)]
yy = 1.7
for ttl, bd, col in EX:
    box(s, 8.34, yy, 4.36, 1.16, fill=PALE if col != RED else 'FDF6E9', radius=True)
    box(s, 8.34, yy, 0.07, 1.16, fill=col)
    text(s, 8.56, yy + 0.12, 3.98, 0.26, ttl, size=11.5, color=DARK, bold=True)
    text(s, 8.56, yy + 0.42, 3.98, 0.7, bd, size=10, color=INK, line_spacing=1.16)
    yy += 1.22

# ═══════════════════════════════════════════════════════════════════════════
# 14 · Ο ΥΠΟΛΟΓΙΣΜΟΣ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Από τα εκτάρια στο ποσό — και γιατί η σειρά των πράξεων μετράει', 'Ο υπολογισμός', 55,
 'Αυτός είναι ο υπολογισμός που θα δείτε σε ένα λεπτό ζωντανά, με αυτόν ακριβώς τον γεωργό. '
 'Η βάση είναι το μικρότερο από δηλωμένα και επαληθευμένα εκτάρια. Πάνω στη βάση εφαρμόζεται '
 'η ποινή υπερδήλωσης, και μόνο μετά μπαίνει το πλαφόν των ενεργών δικαιωμάτων. Η σειρά αυτή '
 'δεν είναι αισθητική. Το entitlement-chaincode έχει ήδη κόψει τον αριθμό των δικαιωμάτων με '
 'την ίδια ποινή για την ίδια υπερδήλωση. Αν κόβαμε πρώτα στα δικαιώματα και μετά '
 'ξαναπολλαπλασιάζαμε, ο γεωργός θα τιμωρούνταν δύο φορές για το ίδιο γεγονός — είκοσι εκτάρια '
 'με απόκλιση τέσσερα τοις εκατό θα έπεφταν από 2.100 σε 1.050 ευρώ. Ήταν πραγματικό σφάλμα '
 'που βρέθηκε και διορθώθηκε. Στο παράδειγμά μας: 482 εκτάρια επί 210 ευρώ κάνουν 101.220, '
 'συν 2.500 από το καθεστώς ακριβείας, σύνολο 103.720. Πάνω από τις 100.000, άρα κλιμάκωση.',
)
box(s, 0.64, 1.68, 12.06, 0.72, fill=DARK, radius=True)
text(s, 0.94, 1.84, 11.5, 0.42,
 'Πληρωτέα εκτάρια  =  min(  βάση x (1 - ποινή)  ,  ενεργά δικαιώματα  )      όπου   βάση = min( δηλωμένα ha , επαληθευμένα ha )',
 size=14, color=WHITE, bold=True, font=MONO)
ROWS = [('Δηλωμένα / επαληθευμένα εκτάρια', '482,00 ha  /  482,00 ha', 'το LPIS της Περιφέρειας επιβεβαίωσε τη δήλωση', INK),
        ('Απόκλιση έκτασης', '0,0 %', 'κάτω από το κατώφλι 3 % της ενεργής πολιτικής', INK),
        ('Ποινή υπερδήλωσης', '0,0 %', 'penaltyRules[0] : maxDiffPercent 0.03 -> factor 0.0', INK),
        ('Ενεργά δικαιώματα', '482  (1 δικαίωμα = 1 εκτάριο)', 'εκδόθηκαν από το entitlement-chaincode', INK),
        ('Βασική ενίσχυση BISS', '482 x 210,00 €  =  101.220,00 €', 'baseValuePerHectare από την ενεργή ΚΑΠ', BLUE),
        ('Καθεστώς ECO-PRECISION', '50 ha x 50,00 €  =  2.500,00 €', 'συμπληρωματική ενίσχυση, προσθετική', BLUE)]
yy = 2.56
for lbl, val, note, col in ROWS:
    box(s, 0.64, yy, 12.06, 0.5, fill=PALE if col == BLUE else 'FAFAFB', radius=False)
    text(s, 0.92, yy + 0.14, 3.5, 0.26, lbl, size=12, color=DARK, bold=True)
    text(s, 4.6, yy + 0.14, 3.6, 0.26, val, size=12, color=col, bold=True, font=MONO)
    text(s, 8.5, yy + 0.15, 4.0, 0.24, note, size=10, color=GRAY)
    yy += 0.56
box(s, 0.64, yy + 0.06, 12.06, 0.72, fill='FDF6E9', line=GOLD, radius=True, lw=1.5)
text(s, 0.92, yy + 0.22, 3.5, 0.3, 'Τελικό πληρωτέο', size=13.5, color=DARK, bold=True)
text(s, 4.6, yy + 0.2, 3.6, 0.32, '103.720,00 €', size=16, color=GOLD, bold=True, font=MONO)
text(s, 8.5, yy + 0.22, 4.1, 0.3, 'πάνω από 100.000 €  ->  ΚΛΙΜΑΚΩΣΗ', size=12, color=RED, bold=True)
text(s, 0.64, 6.74, 12.06, 0.3,
 'Η ποινή μπαίνει στη βάση ΠΡΙΝ το πλαφόν των δικαιωμάτων, ποτέ αντίστροφα: η αντίστροφη σειρά τιμωρεί δύο φορές το ίδιο γεγονός (βρέθηκε και διορθώθηκε).',
 size=10.5, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 15 · LIVE DEMO — 300 sec (εκτός του 15λεπτου)
# ═══════════════════════════════════════════════════════════════════════════
s = P.slides.add_slide(BLANK); N[0] += 1
box(s, 0, 0, 13.333, 7.5, fill=DARK)
box(s, 0, 0, 13.333, 0.1, fill=GOLD)
text(s, 0.9, 0.86, 11.5, 0.34, nofx('Live demo · 5 λεπτά'), size=12, color=GOLD, bold=True)
text(s, 0.9, 1.28, 11.5, 0.82, 'Πλήρης ροή γεωργού με κλιμάκωση', size=40, color=WHITE, bold=True)
text(s, 0.9, 2.2, 11.5, 0.36,
 'Ο ίδιος γεωργός του προηγούμενου υπολογισμού — 482 εκτάρια, 103.720,00 € — ζωντανά, πάνω στο δίκτυο.',
 size=15, color='C9DCEC')
DEMO = [('1', 'Υποβολή ΕΑΕ', 'Ο γεωργός υπογράφει\nδύο φορές από το wallet', 'Πύλη γεωργού'),
        ('2', 'Έλεγχοι φορέων', 'Κλείσιμο καμπάνιας,\nΑΑΔΕ, Περιφέρεια, LPIS', 'ΑΑΔΕ · Περιφέρεια'),
        ('3', 'Αξιολόγηση', '103.720,00 € — το κλειδί\nκλειδώνει με AND', 'ΟΠΕΚΕΠΕ'),
        ('4', 'Κλιμάκωση', 'Το Υπουργείο αποφασίζει\nπρώτο, ο ΟΠΕΚΕΠΕ μετά', 'Υπουργείο · ΟΠΕΚΕΠΕ'),
        ('5', 'Πληρωμή', 'Εντολή και εκτέλεση\nστο πειραματικό core banking', 'Τράπεζα'),
        ('6', 'Κοινή εικόνα', 'Γεωργός και Παρατηρητής ΕΕ\nβλέπουν το ίδιο txId', 'Γεωργός · Παρατηρητής')]
for i, (num, ttl, bd, who) in enumerate(DEMO):
    x = 0.9 + i * 1.98
    box(s, x, 3.04, 1.84, 2.36, fill='1E3E5C', radius=True)
    box(s, x + 0.62, 3.22, 0.6, 0.42, fill=GOLD, radius=True)
    text(s, x + 0.62, 3.28, 0.6, 0.3, num, size=15, color=DARK, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.16, 3.78, 1.52, 0.3, ttl, size=13, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.16, 4.16, 1.52, 0.86, bd, size=10, color='C9DCEC', align=PP_ALIGN.CENTER, line_spacing=1.2)
    text(s, x + 0.16, 5.06, 1.52, 0.24, who, size=8.5, color=GOLD, align=PP_ALIGN.CENTER)
    if i < 5:
        arrow(s, x + 1.84, 4.2, x + 1.98, 4.2, color='4E7BA0', lw=1.2)
box(s, 0.9, 5.66, 11.54, 0.86, fill='1E3E5C', radius=True)
text(s, 1.2, 5.82, 11.0, 0.58,
 'Δίκτυο dev πάνω σε αυτό το laptop · πειραματικό core banking — δεν κινούνται πραγματικά χρήματα · '
 'ο γεωργός, τα δικαιώματα και η ενεργή πολιτική υπάρχουν ήδη, ώστε τα πέντε λεπτά να πάνε στη ροή και όχι στην προετοιμασία.',
 size=11.5, color='C9DCEC', line_spacing=1.3)
text(s, 0.9, 7.02, 10.6, 0.26, FOOTER, size=8.5, color='5C7E9C')
text(s, 11.6, 7.02, 1.1, 0.26, '15', size=8.5, color='5C7E9C', align=PP_ALIGN.RIGHT)
s.notes_slide.notes_text_frame.text = (
 '15 · 300 sec — ΕΚΤΟΣ του 15λεπτου\n\n'
 'ΠΡΙΝ ΤΗΝ ΠΑΡΟΥΣΙΑΣΗ: δίκτυο dev up, καρτέλες ανοιχτές σε ΟΠΕΚΕΠΕ / ΑΑΔΕ / Περιφέρεια / '
 'Υπουργείο / Τράπεζα / Παρατηρητή / πύλη γεωργού, wallet ξεκλείδωτο, γεωργός με 482 ha και '
 '482 ενεργά δικαιώματα, καμπάνια ανοιχτή, ΚΑΜΙΑ ολοκληρωμένη ΕΑΕ ίδιου έτους.\n\n'
 'ΧΡΟΝΙΣΜΟΣ: 0:00-0:50 υποβολή με δύο υπογραφές · 0:50-1:40 κλείσιμο καμπάνιας και έλεγχοι · '
 '1:40-2:40 αξιολόγηση, 103.720 €, κλείδωμα κλειδιού · 2:40-3:40 Υπουργείο και οριστικοποίηση · '
 '3:40-4:20 εντολή και εκτέλεση πληρωμής · 4:20-5:00 γεωργός και Παρατηρητής, ίδιο txId.\n\n'
 'ΑΝ ΚΟΛΛΗΣΕΙ: αν μια ενέργεια αργεί πάνω από 15 sec, λέω ρητά ότι περνάω σε προετοιμασμένο '
 'παράδειγμα με άλλο applicationId και συνεχίζω. Δεν περιμένω σιωπηλά.')

# ═══════════════════════════════════════════════════════════════════════════
# 16 · ΠΩΣ ΤΟ ΕΠΑΛΗΘΕΥΣΑ — 45 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Πώς ξέρω ότι δουλεύει — πέντε ερευνητικά ερωτήματα', 'Επαλήθευση', 45,
 'Δεν αρκεί να δουλεύει στην οθόνη. Έθεσα πέντε ερωτήματα και τα μέτρησα, το καθένα με δικό '
 'του πείραμα και δικά του δεδομένα, όλα στο repository. Αλλάζει η πολιτική χωρίς νέο '
 'chaincode; Τι κοστίζει στον χρήστη η αυτοφύλαξη; Είναι πράγματι επιλεκτική η πρόσβαση; '
 'Επιβάλλονται ρόλοι και μεταβάσεις; Και επαληθεύεται ανεξάρτητα το ποσό; Τα τέσσερα πρώτα '
 'βγήκαν καθαρά. Το πέμπτο όχι, και είναι το πιο ενδιαφέρον — το εξηγώ στην επόμενη.',
 where='docs/benchmarks/  ·  chaincodes/contracts_test/  ·  tests/research/')
HDR = [('', 0.64, 0.9), ('Το ερώτημα', 1.6, 4.5), ('Πώς μετρήθηκε', 6.15, 3.5), ('Αποτέλεσμα', 9.7, 3.0)]
box(s, 0.64, 1.72, 12.06, 0.42, fill=DARK)
for h, x, w in HDR:
    if h: text(s, x + 0.16, 1.82, w - 0.2, 0.24, nofx(h), size=10, color=WHITE, bold=True)
EE = [('ΕΕ-1', 'Αλλάζουν οι κανόνες της ΚΑΠ χωρίς νέα έκδοση chaincode;',
       '61 μετρήσεις, ένα πεδίο τη φορά, σε 13 πεδία πολιτικής και δικαιωμάτων',
       '61 / 0 επανεγκαταστάσεις', TEAL),
      ('ΕΕ-2', 'Τι κοστίζει στον χρήστη η αυτοφύλαξη κλειδιού;',
       '1.000 υπογραφές στον browser, δύο μηχανήματα, Web Crypto',
       'διάμεσος 0,075 ms  ·  p95 0,14 ms', TEAL),
      ('ΕΕ-3', 'Είναι πράγματι επιλεκτική η πρόσβαση στα ιδιωτικά δεδομένα;',
       '8 ερωτήματα chaincode + 30 κελιά απευθείας στη CouchDB κάθε φορέα',
       '38 / 38 όπως αναμενόταν', TEAL),
      ('ΕΕ-4', 'Επιβάλλονται οι ρόλοι και οι επιτρεπτές μεταβάσεις;',
       '77 δοκιμές ρόλου + 88 δοκιμές μετάβασης, κάθε λειτουργία από κάθε MSP',
       '165 / 0 αναντιστοιχίες', TEAL),
      ('ΕΕ-5', 'Πιάνουν οι ανεξάρτητοι έλεγχοι λάθος ποσό πριν την πληρωμή;',
       '17 αριθμητικές περιπτώσεις με τρεις ανεξάρτητους υπολογισμούς + 80 σημεία καμπυλών',
       '15 συμφωνίες  ·  2 αποκλίσεις', RED)]
yy = 2.14
for tag, q, how, res, col in EE:
    box(s, 0.64, yy, 12.06, 0.78, fill=PALE if col == TEAL else 'FBECEA')
    text(s, 0.8, yy + 0.27, 0.9, 0.26, tag, size=12, color=col, bold=True)
    text(s, 1.76, yy + 0.16, 4.3, 0.5, q, size=11.5, color=DARK, bold=True, line_spacing=1.16)
    text(s, 6.31, yy + 0.16, 3.3, 0.5, how, size=10, color=INK, line_spacing=1.18)
    text(s, 9.86, yy + 0.27, 2.8, 0.26, res, size=11.5, color=col, bold=True)
    yy += 0.84
text(s, 0.64, 6.42, 12.06, 0.3,
 'Κάθε γραμμή έχει το δικό της σενάριο, τα δικά της ακατέργαστα δεδομένα και το δικό της σχήμα στην έκθεση. Όλα στο repository.',
 size=10.5, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 17 · ΑΠΟΤΕΛΕΣΜΑΤΑ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τα αποτελέσματα — και η μία μέτρηση που δεν βγήκε καθαρή', 'Επαλήθευση', 55,
 'Τα νούμερα. Εξήντα μία αλλαγές πολιτικής, καμία επανεγκατάσταση. Εβδομήντα πέντε χιλιοστά του '
 'χιλιοστού του δευτερολέπτου ανά υπογραφή — η αυτοφύλαξη δεν κοστίζει τίποτα στον χρήστη. '
 'Εκατόν εξήντα πέντε δοκιμές ρόλων και μεταβάσεων, καμία αναντιστοιχία. Τριάντα οκτώ έλεγχοι '
 'ορατότητας, όλοι όπως αναμενόταν. Και το ΕΕ-5: έγραψα δεύτερο, ανεξάρτητο υπολογισμό του '
 'ποσού, με δικούς του τύπους και σε ακέραια λεπτά αντί για δεκαδικούς. Από τις δεκαεπτά '
 'περιπτώσεις, οι δεκαπέντε συμφώνησαν. Οι δύο όχι. Η μία είναι σφάλμα κινητής υποδιαστολής '
 'στο κατώφλι του τρία τοις εκατό: το 10,3 δεν αναπαρίσταται ακριβώς σε δυαδικό και η απόκλιση '
 'βγαίνει οριακά μεγαλύτερη από 0,03. Η δεύτερη είναι διαφορά ερμηνείας, όχι λάθος: ο '
 'ανεξάρτητος έλεγχος διάβασε το ανώτατο ποσό της βασικής ενίσχυσης ως κόφτη πληρωμής, ενώ ο '
 'κώδικας σκόπιμα δεν το εφαρμόζει έτσι. Δύο ανεξάρτητοι υπολογισμοί βρήκαν κάτι που ένας δεν '
 'θα έβρισκε. Το έγραψα, δεν το στρογγυλοποίησα.',
 where='docs/benchmarks/ee5-amount-oracle/  ·  tests/research/')
NUMS = [('61 / 0', 'αλλαγές πολιτικής\nκαμία επανεγκατάσταση', TEAL),
        ('0,075 ms', 'διάμεσος χρόνος\nμίας υπογραφής στον browser', TEAL),
        ('165 / 0', 'δοκιμές ρόλων και μεταβάσεων\nκαμία αναντιστοιχία', TEAL),
        ('38 / 38', 'έλεγχοι ορατότητας\nόπως αναμενόταν', TEAL),
        ('15 / 17', 'αριθμητικές περιπτώσεις\nσυμφώνησαν με ανεξάρτητο έλεγχο', GOLD)]
for i, (big, lbl, col) in enumerate(NUMS):
    x = 0.64 + i * 2.44
    box(s, x, 1.72, 2.22, 1.56, fill=PALE if col == TEAL else 'FDF6E9', radius=True)
    box(s, x, 1.72, 2.22, 0.08, fill=col)
    text(s, x + 0.16, 2.0, 1.9, 0.44, big, size=24, color=col, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.16, 2.58, 1.9, 0.6, lbl, size=10, color=INK, align=PP_ALIGN.CENTER, line_spacing=1.2)
box(s, 0.64, 3.46, 12.06, 2.84, fill=WHITE, line=GOLD, radius=True, lw=1.5)
text(s, 0.96, 3.66, 11.4, 0.32, 'Οι δύο αποκλίσεις του ΕΕ-5 — γιατί τις κρατάω στη διαφάνεια',
     size=15.5, color=GOLD, bold=True)
text(s, 0.96, 4.06, 11.4, 0.3,
 'Ο ανεξάρτητος έλεγχος δεν εισάγει ούτε αντιγράφει τον κώδικα υπολογισμού: έχει δικούς του τύπους και δουλεύει σε ακέραια λεπτά του ευρώ.',
 size=11.5, color=GRAY)
box(s, 0.96, 4.48, 5.6, 1.66, fill='FAFAFB', radius=True)
text(s, 1.2, 4.62, 5.12, 0.26, '1 · Αριθμητική — σφάλμα κινητής υποδιαστολής', size=12, color=DARK, bold=True)
text(s, 1.2, 4.94, 5.12, 1.12,
 'Για 10,3 δηλωμένα έναντι 10 επαληθευμένων, η απόκλιση είναι ακριβώς 3 % και ο κανόνας λέει '
 '«καμία ποινή». Ο κώδικας όμως υπολογίζει 0,030000000000000072, οριακά πάνω από το 0,03. '
 'Επιβάλλεται ποινή 50 % και το πληρωτέο πέφτει από 2.100 σε 1.050 €. Αιτία η δυαδική '
 'αναπαράσταση του 10,3 — στα κατώφλια 20 % και 50 % οι ίδιες πράξεις βγαίνουν ακριβείς.',
 size=10, color=INK, line_spacing=1.2)
box(s, 6.78, 4.48, 5.6, 1.66, fill='FAFAFB', radius=True)
text(s, 7.02, 4.62, 5.12, 0.26, '2 · Ερμηνείας — όχι λάθος του chaincode', size=12, color=DARK, bold=True)
text(s, 7.02, 4.94, 5.12, 1.12,
 'Σε γεωργό με 600 εκτάρια, ο ανεξάρτητος έλεγχος διάβασε το ανώτατο ποσό της βασικής ενίσχυσης '
 'ως κόφτη πληρωμής και σταμάτησε στα 125.000 €. Ο κώδικας υπολογίζει επιλέξιμα εκτάρια επί '
 'αξία δικαιώματος και δεν περνά τη βασική ενίσχυση από τον πίνακα πλαφόν — βγάζει 151.000 €. '
 'Τα 100.000 € εδώ είναι κατώφλι κλιμάκωσης, όχι πλαφόν πληρωμής.',
 size=10, color=INK, line_spacing=1.2)
text(s, 0.64, 6.42, 12.06, 0.3,
 'Δύο ανεξάρτητοι υπολογισμοί βρήκαν κάτι που ένας δεν θα έβρισκε. Γράφτηκαν και τα δύο, χωρίς κανένα να στρογγυλοποιηθεί προς τα κάτω.',
 size=11, color=DARK, bold=True)

# ═══════════════════════════════════════════════════════════════════════════
# 18 · ΤΑ ΟΡΙΑ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τι δεν κάνει αυτό το σύστημα — και το ξέρω', 'Όρια', 50,
 'Τα όριά του, ρητά, γιατί μια εργασία που δεν τα λέει δεν είναι αξιόπιστη. Οι μετρήσεις έγιναν '
 'σε δίκτυο dev, σε ένα μηχάνημα· το πραγματικό mesh των έξι κόμβων είναι το Μέρος Α. Τα '
 'μητρώα ΑΑΔΕ και LPIS είναι πειραματικές βάσεις PostgreSQL, όχι πραγματικές διασυνδέσεις. '
 'Η IssueEntitlements δεν έχει έλεγχο MSP μέσα στο συμβόλαιο. Μία από τις πέντε ιδιωτικές '
 'συλλογές δηλώνεται και δεν γράφεται. Το ΑΦΜ και τα αγροτεμάχια είναι στο κοινό state. Δεν '
 'υπάρχει επαναφορά πολιτικής. Και τα 0,075 χιλιοστά είναι μία υπογραφή στον browser, όχι '
 'χρόνος από άκρη σε άκρη. Κανένα από αυτά δεν ακυρώνει το εύρημα. Όλα ορίζουν πού σταματά.')
LIMS = [('Δίκτυο dev, όχι παραγωγή', 'Όλες οι μετρήσεις έγιναν σε ένα μηχάνημα. Το mesh των έξι κόμβων με WireGuard '
         'και SmartBFT είναι το αντικείμενο του Μέρους Α.', BLUE),
        ('Πειραματικά μητρώα', 'Τα μητρώα ΑΑΔΕ, LPIS και δημοτολογίου είναι τοπικές βάσεις PostgreSQL με '
         'ρεαλιστικά δεδομένα. Καμία πραγματική διασύνδεση με φορέα.', BLUE),
        ('IssueEntitlements χωρίς MSP guard', 'Η λειτουργία δεν ελέγχει τον φορέα μέσα στον κώδικα. Από κάτω '
         'υπάρχει μόνο OR τεσσάρων φορέων — αρκεί η υπογραφή ενός.', RED),
        ('Μία συλλογή δηλωμένη, ανενεργή', 'Η opekepe-bank-collection υπάρχει στο collections_config.json '
         'αλλά κανένα σημείο του κώδικα δεν γράφει σε αυτήν.', RED),
        ('Τα αναγνωριστικά είναι δημόσια', 'ΑΦΜ και κωδικός αγροτεμαχίου υπάρχουν στο κοινό world state. '
         'Ιδιωτικό είναι το περιεχόμενο των ελέγχων, όχι η ταυτότητα.', GOLD),
        ('Καμία επαναφορά πολιτικής', 'Το policy-chaincode δεν εκθέτει rollback. Η αλλαγή της ενεργής '
         'πολιτικής είναι μη αναστρέψιμη χωρίς πλήρη επαναφορά του δικτύου.', GOLD)]
for i, (ttl, bd, col) in enumerate(LIMS):
    x = 0.64 + (i % 3) * 4.12
    y = 1.76 + (i // 3) * 1.86
    box(s, x, y, 3.88, 1.66, fill=PALE if col == BLUE else ('FBECEA' if col == RED else 'FDF6E9'), radius=True)
    box(s, x, y, 0.07, 1.66, fill=col)
    text(s, x + 0.26, y + 0.18, 3.42, 0.5, ttl, size=13, color=DARK, bold=True, line_spacing=1.14)
    text(s, x + 0.26, y + 0.74, 3.42, 0.84, bd, size=11, color=INK, line_spacing=1.2)
banner(s, 'Και μια διευκρίνιση στα νούμερα: τα 0,075 ms είναι μία υπογραφή μέσα στον browser, όχι χρόνος από άκρη σε άκρη.',
       y=5.62, color=DARK, size=13)
text(s, 0.64, 6.24, 12.06, 0.32,
 'Κανένα από αυτά δεν ακυρώνει το εύρημα της εργασίας. Όλα ορίζουν πού ακριβώς σταματά — και τι θα χρειαζόταν το επόμενο βήμα.',
 size=11.5, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 19 · ΣΥΜΠΕΡΑΣΜΑ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τι δείχνει η εργασία', 'Συμπέρασμα', 50,
 'Τρία πράγματα. Πρώτο: οι κανόνες μιας δημόσιας πολιτικής μπορούν να ζήσουν ως δεδομένα σε '
 'κοινό κατάστιχο και να αλλάζουν χωρίς να ξαναγραφτεί ο κώδικας — εξήντα μία αλλαγές, καμία '
 'επανεγκατάσταση. Δεύτερο: ο πολίτης μπορεί να υπογράφει ο ίδιος, με κόστος εβδομήντα πέντε '
 'χιλιοστά του χιλιοστού, χωρίς να χρειάζεται να εμπιστευτεί τον φορέα για την υπογραφή του. '
 'Τρίτο, και το πιο ουσιαστικό: η συναπόφαση για μεγάλα ποσά μπορεί να επιβληθεί από το ίδιο '
 'το κατάστιχο, ανά κλειδί, αντί να στηρίζεται σε συμφωνία διαδικασίας που κανείς δεν ελέγχει. '
 'Το Μέρος Α και το Μέρος Β είναι η ίδια αλυσίδα σε δύο στρώματα: η Αναστασία απέδειξε ότι το '
 'δίκτυο στέκεται, εγώ ότι πάνω του στέκεται μια πλήρης δημόσια διαδικασία.')
CONC = [('1', 'Η πολιτική ως δεδομένο λειτουργεί',
         'Οι κανόνες μιας δημόσιας πολιτικής μπορούν να ζήσουν ως εγγραφή σε κοινό κατάστιχο και να '
         'αλλάζουν χωρίς να ξαναγραφτεί ή να επανεγκατασταθεί ο κώδικας. 61 αλλαγές, 0 επανεγκαταστάσεις.', TEAL),
        ('2', 'Η αυτοφύλαξη κλειδιού είναι εφικτή εδώ',
         'Ο πολίτης μπορεί να υπογράφει ο ίδιος τις πράξεις του, με κόστος 0,075 ms ανά υπογραφή και '
         'χωρίς να εμπιστεύεται τον φορέα για την υπογραφή του. Το τίμημα είναι η ευθύνη του κλειδιού.', BLUE),
        ('3', 'Η συναπόφαση μπορεί να είναι τεχνική, όχι διαδικαστική',
         'Η απαίτηση δύο φορέων για ποσά άνω των 100.000 € επιβάλλεται από το ίδιο το κατάστιχο, ανά '
         'κλειδί, με state-based endorsement — όχι από συμφωνία που κανείς δεν ελέγχει εκ των υστέρων.', GOLD)]
yy = 1.70
for num, ttl, bd, col in CONC:
    box(s, 0.64, yy, 12.06, 1.2, fill=PALE if col != GOLD else 'FDF6E9', radius=True)
    box(s, 0.64, yy, 0.08, 1.2, fill=col)
    box(s, 0.96, yy + 0.3, 0.56, 0.56, fill=col, radius=True)
    text(s, 0.96, yy + 0.38, 0.56, 0.36, num, size=19, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, 1.78, yy + 0.18, 10.6, 0.32, ttl, size=15.5, color=DARK, bold=True)
    text(s, 1.78, yy + 0.58, 10.6, 0.54, bd, size=12, color=INK, line_spacing=1.18)
    yy += 1.3
box(s, 0.64, 5.62, 12.06, 0.98, fill=DARK, radius=True)
text(s, 0.98, 5.76, 5.3, 0.72, 'ΜΕΡΟΣ Α — Αναστασία Ζέρβα\nΥποδομή: 6 κόμβοι, WireGuard mesh, SmartBFT ordering',
     size=11.5, color='C9DCEC', line_spacing=1.26)
text(s, 6.5, 5.76, 0.4, 0.3, '+', size=17, color=GOLD, bold=True, align=PP_ALIGN.CENTER)
text(s, 7.1, 5.76, 5.6, 0.72, 'ΜΕΡΟΣ Β — Κωνσταντίνος Παπαδογιάννης\nΕφαρμογή: 3 chaincodes, 7 πύλες, self-custody, ιδιωτικότητα',
     size=11.5, color='C9DCEC', line_spacing=1.26)
text(s, 0.64, 6.68, 12.06, 0.28, 'Η ίδια αλυσίδα σε δύο στρώματα: το δίκτυο στέκεται, και πάνω του στέκεται μια πλήρης δημόσια διαδικασία.',
     size=11, color=GRAY, align=PP_ALIGN.CENTER)

# ═══════════════════════════════════════════════════════════════════════════
# 20 · ΕΥΧΑΡΙΣΤΩ / Q&A
# ═══════════════════════════════════════════════════════════════════════════
s = P.slides.add_slide(BLANK); N[0] += 1
box(s, 0, 0, 13.333, 7.5, fill=DARK)
box(s, 0, 0, 13.333, 0.1, fill=GOLD)
if (ASSETS / 'hua-seal.png').exists():
    pic(s, ASSETS / 'hua-seal.png', 0.9, 0.9, 1.0, 1.12)
text(s, 0.9, 2.42, 8.6, 1.0, 'Ευχαριστώ', size=52, color=WHITE, bold=True)
box(s, 0.9, 3.6, 2.4, 0.045, fill=GOLD)
text(s, 0.9, 3.9, 8.6, 0.4, 'Ερωτήσεις;', size=24, color='C9DCEC')
text(s, 0.9, 4.86, 8.0, 1.2,
 'Κωνσταντίνος Παπαδογιάννης · it2022141@hua.gr\n'
 'Χαροκόπειο Πανεπιστήμιο · Τμήμα Πληροφορικής και Τηλεματικής\n'
 'Μέρος Α — υποδομή δικτύου: Αναστασία Ζέρβα',
 size=13, color='9FC0DC', line_spacing=1.42)
box(s, 9.9, 2.3, 2.8, 3.3, fill='1E3E5C', radius=True)
if (ASSETS / 'github-qr.png').exists():
    pic(s, ASSETS / 'github-qr.png', 10.25, 2.6, 2.1, 2.1)
text(s, 10.0, 4.86, 2.6, 0.6, 'Πηγαίος κώδικας\nστο GitHub', size=11.5, color='C9DCEC',
     align=PP_ALIGN.CENTER, line_spacing=1.28)
text(s, 0.9, 6.5, 11.8, 0.3, URL, size=11, color=GOLD, font=MONO)
text(s, 0.9, 7.02, 10.6, 0.26, FOOTER, size=8.5, color='5C7E9C')
text(s, 11.6, 7.02, 1.1, 0.26, '20', size=8.5, color='5C7E9C', align=PP_ALIGN.RIGHT)
s.notes_slide.notes_text_frame.text = (
 '20 · Q&A — 10 λεπτά\n\nΣας ευχαριστώ. Είμαι στη διάθεσή σας για ερωτήσεις.\n\n'
 'ΕΤΟΙΜΕΣ ΑΠΑΝΤΗΣΕΙΣ:\n'
 '· «Γιατί Fabric και όχι Ethereum;» — γνωστοί συμμετέχοντες, ανάγκη ιδιωτικότητας ανά ζεύγος '
 'φορέων, καμία ανάγκη για κρυπτονόμισμα ή ανοιχτή συμμετοχή.\n'
 '· «Τι γίνεται αν χάσει το κλειδί ο γεωργός;» — export/restore από τον ίδιο· δεν υπάρχει '
 'ανάκτηση από τον φορέα, εξ ορισμού της αυτοφύλαξης.\n'
 '· «Κλιμακώνει;» — δεν μετρήθηκε throughput σε παραγωγή. Είναι ρητά εκτός πεδίου και '
 'καταγράφεται ως μελλοντική εργασία.\n'
 '· «Είναι το SBE ασφαλές αν το θέσει ο ΟΠΕΚΕΠΕ μόνος;» — ναι, γιατί τη στιγμή που τίθεται το '
 'κλειδί έχει ακόμη chaincode-level OR· από εκεί και μετά κανείς δεν το ξεκλειδώνει μόνος.\n'
 '· «Γιατί δεν είναι υποχρεωτικό AND στην IssueEntitlements;» — είναι γνωστό κενό, το '
 'καταγράφω ως τέτοιο και όχι ως εγγύηση.')

# ═══════════════════════════════════════════════════════════════════════════
P.save(str(OUT / 'HUA_Μέρος_Β_15min_v2.pptx'))
print('slides:', len(P.slides.__iter__.__self__._sldIdLst))
print('saved  :', OUT / 'HUA_Μέρος_Β_15min_v2.pptx')
