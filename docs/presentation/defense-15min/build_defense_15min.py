# -*- coding: utf-8 -*-
"""
HUA - deck υπεράσπισης, 22 διαφάνειες + εφεδρικές, 15 λεπτά + 5 λεπτά live demo.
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

# ── βίντεο του live demo: πρώτο .mp4 στο assets/, ή DECK_VIDEO=... ─────────
_vid = os.environ.get('DECK_VIDEO')
VIDEO = Path(_vid) if _vid else next(iter(sorted(ASSETS.glob('*.mp4'))), None)


def _poster_frame(path):
    """Πρώτο καρέ του βίντεο ως εικόνα κράτησης. Χωρίς ffmpeg -> σκούρο πλαίσιο."""
    import subprocess, tempfile
    png = Path(tempfile.gettempdir()) / f'{path.stem}-poster.png'
    if not png.exists():
        try:
            subprocess.run(['ffmpeg', '-y', '-loglevel', 'error', '-ss', '0.5', '-i', str(path),
                            '-frames:v', '1', str(png)], check=True, timeout=60)
        except Exception:
            img = Image.new('RGB', (1280, 720), (20, 48, 74))
            d = ImageDraw.Draw(img)
            d.rectangle([2, 2, 1277, 717], outline=(78, 123, 160), width=3)
            img.save(png)
    return str(png)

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
               (inner_w - 0.06) * 72.0 / (max(longest, 1) * ADV),
               inner_h * 72.0 / (max(len(lines), 1) * LH))
    if title:
        text(s, x + 0.22, y + 0.14, w - 0.44, 0.24, title, size=10.5, color='7FA8C9', font=MONO)
    tb = s.shapes.add_textbox(Inches(x + 0.22), Inches(y + head), Inches(inner_w), Inches(inner_h))
    tf = tb.text_frame; tf.word_wrap = True    # wrap=none => το LibreOffice κεντράρει το μπλοκ
    tf.margin_left = tf.margin_right = Emu(0); tf.margin_top = tf.margin_bottom = Emu(0)
    for i, ln in enumerate(lines):
        t, c = ln if isinstance(ln, tuple) else (ln, 'E6EDF3')
        p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
        p.text = t; p.line_spacing = Pt(size * LH); p.alignment = PP_ALIGN.LEFT
        for r in p.runs:
            r.font.size = Pt(size); r.font.name = MONO
            r.font.color.rgb = RGBColor.from_string(c)
    return tb

def card(s, x, y, w, h, kicker, title, body='', accent=BLUE, fill=PALE, bsize=12.5):
    box(s, x, y, w, h, fill=fill, radius=True)
    box(s, x, y, 0.075, h, fill=accent)
    cy = y + 0.2
    if kicker:
        text(s, x + 0.3, cy, w - 0.5, 0.26, nofx(kicker), size=11, color=accent, bold=True); cy += 0.32
    th = 0.33 * (title.count('\n') + 1)          # 16.5pt x 1.2 ανά γραμμή τίτλου
    text(s, x + 0.3, cy, w - 0.5, th, title, size=16.5, color=DARK, bold=True); cy += th + 0.14
    if body:
        text(s, x + 0.3, cy, w - 0.5, h - (cy - y) - 0.24, body, size=bsize, color=INK, line_spacing=1.2)

def banner(s, t, y=6.16, color=BLUE, size=15, fill=None):
    box(s, 0.64, y, 12.06, 0.44, fill=fill or PALE, radius=True)
    text(s, 0.9, y + 0.09, 11.6, 0.3, t, size=size, color=color, bold=True)

N = [0]
def new(title, section, seconds=0, notes='', where=''):
    s = P.slides.add_slide(BLANK)
    bg = box(s, 0, 0, 13.333, 7.5, fill=WHITE); s.shapes._spTree.remove(bg._element); s.shapes._spTree.insert(2, bg._element)
    N[0] += 1; n = N[0]
    if section:
        text(s, 0.64, 0.42, 9.0, 0.28, nofx(section), size=12, color=GOLD, bold=True)
    text(s, 0.64, 0.72, 10.9, 0.62, title, size=28 if len(title) < 52 else 24, color=BLUE, bold=True)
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
     size=14, color='9FC0DC', line_spacing=1.28)
text(s, 0.9, 2.42, 11.6, 1.5, 'Ανάπτυξη dApp και\nΈξυπνων Συμβολαίων', size=47, color=WHITE, bold=True, line_spacing=1.08)
box(s, 0.9, 4.12, 2.4, 0.045, fill=GOLD)
text(s, 0.9, 4.38, 11.0, 0.5,
     'Αποκεντρωμένη διαχείριση αγροτικών επιδοτήσεων ΚΑΠ\nπάνω σε ιδιωτικό δίκτυο Hyperledger Fabric',
     size=18, color='C9DCEC', line_spacing=1.3)
text(s, 0.9, 5.52, 6.6, 1.0,
     'Κωνσταντίνος Παπαδογιάννης',
     size=15, color=WHITE, bold=True, line_spacing=1.34)
text(s, 7.9, 5.52, 4.5, 1.0,
     'Υπεράσπιση · Σεπτέμβριος 2026',
     size=13, color='9FC0DC', line_spacing=1.34)
if (ASSETS / 'github-qr.png').exists():
    pic(s, ASSETS / 'github-qr.png', 11.55, 5.5, 1.15, 1.15)
s.notes_slide.notes_text_frame.text = (
 '01 · 20 sec\n\nΚαλησπέρα σας. Ονομάζομαι Κωνσταντίνος Παπαδογιάννης και θα σας παρουσιάσω '
 'την πτυχιακή μου εργασία: την εφαρμογή και τα έξυπνα συμβόλαια πάνω σε ιδιωτικό δίκτυο '
 'Hyperledger Fabric. Στο τέλος θα σας δείξω ζωντανά '
 'μια πλήρη ροή γεωργού πάνω στο σύστημα.')

# ═══════════════════════════════════════════════════════════════════════════
# 02 · ΤΟ ΤΕΧΝΟΛΟΓΙΚΟ ΥΠΟΒΑΘΡΟ (η αφίσα του Παραρτήματος Ζ) — 30 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Το τεχνολογικό υπόβαθρο της υλοποίησης', 'Η υλοποίηση', 30,
 'Η αφίσα του Παραρτήματος Ζ: όλα τα εργαλεία πάνω στα οποία στέκεται το σύστημα. Fabric με '
 'SmartBFT για το δίκτυο, Go για τα συμβόλαια, React με TypeScript για τις πύλες, και ένα '
 'πορτοφόλι που δανείζεται μόνο το Web Crypto του browser — καμία κρυπτογραφική βιβλιοθήκη '
 'τρίτου. Δεξιά οι ακριβείς εκδόσεις: όλες καρφωμένες σε ένα αρχείο, ώστε το laptop μου και '
 'οι κόμβοι της παραγωγής να τρέχουν το ίδιο.',
 where='deploy/versions.env — κάθε έκδοση καρφωμένη· ίδιο stack σε laptop και σε παραγωγή')
box(s, 0.44, 1.56, 8.42, 5.30, fill='F7F4EE', line=LINE)
if (ASSETS / 'figZ1-technology-poster.png').exists():
    pic(s, crop(ASSETS / 'figZ1-technology-poster.png', 0, 0.10968, 1, 1.0, pad=0),
        0.50, 1.62, 8.30, 5.18)
STACK = [
 ('Δίκτυο', BLUE,
  'Hyperledger Fabric 3.0.0 · SmartBFT ordering · Fabric CA 1.5.12 · CouchDB 3.3.3 world state · 7 MSPs στο subsidychannel'),
 ('Έξυπνα συμβόλαια', TEAL,
  'Go 1.25 · fabric-contract-api-go v2.0.0 · 3 chaincodes, 15 συμβόλαια · state-based endorsement'),
 ('Backend και πύλες', BLUE,
  '6 backends σε Go με fabric-gateway 1.5.0 · 5 εξωτερικά μητρώα · 7 πύλες React 19, TypeScript 6, Vite 8'),
 ('Πορτοφόλι γεωργού', GOLD,
  'Chrome Manifest V3 · Web Crypto ECDSA P-256 · low-S DER · AES-GCM με PBKDF2 600.000 γύρων'),
 ('Υποδομή και επαλήθευση', GRAY,
  'Docker Compose · Keycloak 26 · PostgreSQL 16 · IPFS Kubo v0.32.1 · Prometheus, Grafana · Playwright E2E'),
]
for i, (kick, col, body) in enumerate(STACK):
    y = 1.60 + i * 1.045
    box(s, 9.02, y, 3.68, 0.96, fill=PALE if col != GOLD else 'FDF6E9', radius=True)
    box(s, 9.02, y, 0.065, 0.96, fill=col)
    text(s, 9.26, y + 0.08, 3.30, 0.20, nofx(kick), size=9, color=col, bold=True)
    text(s, 9.26, y + 0.31, 3.30, 0.62, body, size=9.5, color=INK, line_spacing=1.16)

# ═══════════════════════════════════════════════════════════════════════════
# 03 · ΤΟ ΠΡΟΒΛΗΜΑ — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Το πρόβλημα: ποιος κρατά την αλήθεια για μια επιδότηση;', 'Η αφετηρία', 50,
 'Ξεκινάω από το πραγματικό πρόβλημα, όχι από την τεχνολογία. Μια αίτηση ΕΑΕ περνά από πέντε '
 'φορείς. Καθένας κρατά δικό του αντίγραφο σε δική του βάση και η συμφωνία μεταξύ τους γίνεται '
 'με αρχεία, email και τηλέφωνα. Δεύτερον, ο γεωργός δεν έχει ψηφιακή ταυτότητα μέσα στη ροή: '
 'υπογράφει ο υπάλληλος «εκ μέρους του». Τρίτον, το ποσό υπολογίζεται μία φορά, σε έναν server, '
 'και κανείς έξω από αυτόν τον server δεν μπορεί να το ελέγξει ανεξάρτητα. Το ζητούμενο δεν '
 'είναι να εμπιστευτούμε περισσότερο τους φορείς. Είναι να υπάρχει κοινό αποδεικτικό.')
card(s, 0.64, 1.66, 3.86, 4.16, 'Κατακερματισμός', 'Πέντε φορείς,\nπέντε βάσεις',
 'ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, Υπουργείο, Τράπεζα.\n\n'
 'Κάθε φορέας κρατά το δικό του αντίγραφο της ίδιας αίτησης. '
 'Η συμφωνία μεταξύ τους γίνεται εκτός συστήματος, με αρχεία και αλληλογραφία.\n\n'
 'Όταν δύο αντίγραφα διαφωνήσουν, δεν υπάρχει τρίτο για να κρίνει ποιο ισχύει.', accent=BLUE, bsize=12.5)
card(s, 4.74, 1.66, 3.86, 4.16, 'Ταυτότητα', 'Ο γεωργός\nδεν υπογράφει',
 'Η υποβολή γίνεται από λογαριασμό υπαλλήλου, «εκ μέρους» του δικαιούχου.\n\n'
 'Ο ίδιος ο γεωργός δεν μπορεί να αποδείξει αργότερα τι ακριβώς υπέβαλε, ούτε να '
 'αντικρούσει κάτι που καταχωρίστηκε στο όνομά του.\n\n'
 'Η εμπιστοσύνη κινείται μόνο προς μία κατεύθυνση.', accent=GOLD, bsize=12.5)
card(s, 8.84, 1.66, 3.86, 4.16, 'Επαλήθευση', 'Ο έλεγχος έρχεται\nπάντα μετά',
 'Το ποσό υπολογίζεται μία φορά, από έναν κώδικα, σε ένα μηχάνημα.\n\n'
 'Ο έλεγχος είναι δειγματοληπτικός και γίνεται εκ των υστέρων. Ένα λάθος ποσό που μοιάζει '
 'εύλογο πληρώνεται κανονικά, και εντοπίζεται χρόνια αργότερα — αν εντοπιστεί καν.', accent=RED, bsize=12.5)
banner(s, 'Δεν λείπει η εμπιστοσύνη μεταξύ των φορέων. Λείπει το κοινό αποδεικτικό πάνω στο οποίο συμφωνούν.',
       y=5.98, color=DARK, size=15)

# ═══════════════════════════════════════════════════════════════════════════
# 03 · Η ΙΔΕΑ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Η ιδέα: ένα κοινό ledger, με τους κανόνες μέσα στον κώδικα', 'Η προσέγγιση', 50,
 'Η πρόταση είναι τέσσερα πράγματα μαζί. Ένα permissioned ledger όπου γράφουν και οι επτά '
 'φορείς — όχι δημόσιο blockchain, γιατί εδώ ξέρουμε ποιος συμμετέχει. Οι κανόνες της ΚΑΠ '
 'μπαίνουν ως δεδομένα μέσα στο ledger, ώστε η αλλαγή περιόδου να μην απαιτεί νέα έκδοση '
 'chaincode. Ο γεωργός κρατά δικό του κλειδί και υπογράφει ο ίδιος. Και ό,τι είναι ευαίσθητο '
 'πάει σε ιδιωτικές συλλογές. Το ερώτημα δεν είναι αν αυτά ακούγονται σωστά — είναι πόσο '
 'μακριά φτάνουν σε πραγματικό κώδικα και πού ακριβώς σταματούν. Ό,τι δείτε από εδώ και πέρα '
 'με σκούρο φόντο είναι αυτούσιος κώδικας του repository, με τη διαδρομή του αρχείου από κάτω.')
ITEMS = [
 ('1', 'Ένα κοινό permissioned ledger', 'Οι επτά φορείς γράφουν στο ίδιο κανάλι, το subsidychannel — '
  'όχι ο καθένας στη δική του βάση. Η ταυτότητα κάθε φορέα είναι γνωστή και πιστοποιημένη.', BLUE),
 ('2', 'Οι κανόνες ως δεδομένα', 'Η ενεργή ΚΑΠ ζει στο ledger ως εγγραφή, όχι μέσα στον κώδικα του συμβολαίου. '
  'Νέα περίοδος σημαίνει νέα έκδοση εγγραφής, όχι επανεγκατάσταση chaincode.', TEAL),
 ('3', 'Ο γεωργός υπογράφει ο ίδιος', 'Ιδιωτικό κλειδί στον browser του δικαιούχου, μέσα σε επέκταση-πορτοφόλι. '
  'Κανένας φορέας δεν κρατά το κλειδί του και κανείς δεν υπογράφει στη θέση του.', GOLD),
 ('4', 'Ιδιωτικότητα κατά περίπτωση', 'Τα ευαίσθητα στοιχεία των ελέγχων μπαίνουν σε private data collections. '
  'Οι υπόλοιποι φορείς επικυρώνουν με hashes, χωρίς να βλέπουν το περιεχόμενο.', RED),
]
for i, (num, ttl, bd, col) in enumerate(ITEMS):
    x = 0.64 + i * 3.115
    box(s, x, 1.68, 2.92, 4.04, fill=PALE, radius=True)
    box(s, x + 0.26, 1.92, 0.46, 0.46, fill=col, radius=True)
    text(s, x + 0.26, 2.00, 0.46, 0.32, num, size=17, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.26, 2.56, 2.42, 0.62, ttl, size=15, color=DARK, bold=True, line_spacing=1.14)
    text(s, x + 0.26, 3.36, 2.42, 2.1, bd, size=12, color=INK, line_spacing=1.22)
banner(s, 'Το ερευνητικό ερώτημα: πόσο μακριά φτάνει αυτό σε πραγματικό, εκτελέσιμο κώδικα — και πού ακριβώς σταματά;',
       y=5.98, color=DARK, size=15)

# ═══════════════════════════════════════════════════════════════════════════
# 04 · ΤΟ ΣΥΣΤΗΜΑ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Επτά φορείς, ένα κανάλι', 'Το σύστημα', 50,
 'Επτά οργανισμοί σε ένα κανάλι. Έξι από αυτούς έχουν peer και μπαίνουν με Keycloak από τη '
 'δική τους πύλη. Ο έβδομος, ο γεωργός, είναι σκόπιμα client-only: δική του αρχή ταυτοποίησης, '
 'το FarmersMSP, χωρίς peer και χωρίς orderer. Δεν χρειάζεται να κρατά αντίγραφο του '
 'ledger για να υπογράψει έγκυρα. Ο ΟΠΕΚΕΠΕ είναι ο ενορχηστρωτής, ο Παρατηρητής της ΕΕ '
 'έχει μόνο ανάγνωση. Πάνω από αυτά: επτά πύλες React, έξι backends σε Go που μιλούν με το '
 'Fabric Gateway, πέντε εξωτερικά μητρώα σε PostgreSQL και IPFS για τα πτυχία των νέων γεωργών.',
 where='deploy/  ·  frontends/  ·  external/')
TOP = [('ΟΠΕΚΕΠΕ', 'OpekepeMSP', 'ενορχηστρωτής · consenter', BLUE),
       ('ΑΑΔΕ', 'AADEMSP', 'φορολογική επαλήθευση', BLUE),
       ('Περιφέρεια', 'RegionalMSP', 'γη · τοπική επαλήθευση', BLUE),
       ('Υπουργείο', 'MinistryMSP', 'εθνική κατανομή · κλιμάκωση', BLUE)]
BOT = [('Τράπεζα', 'BankMSP', 'εκτέλεση πληρωμής', BLUE),
       ('Παρατηρητής ΕΕ', 'EUObserverMSP', 'έλεγχος · μόνο ανάγνωση', BLUE),
       ('Γεωργός', 'FarmersMSP', 'client-only · χωρίς peer', GOLD)]
for i, (nm, msp, role, col) in enumerate(TOP):
    x = 0.64 + i * 3.115
    box(s, x, 1.66, 2.92, 1.04, fill=WHITE, line=col, radius=True, lw=1.4)
    text(s, x + 0.2, 1.78, 2.55, 0.28, nm, size=15, color=DARK, bold=True)
    text(s, x + 0.2, 2.10, 2.55, 0.22, msp, size=10.5, color=col, font=MONO)
    text(s, x + 0.2, 2.37, 2.55, 0.24, role, size=10.5, color=GRAY)
    arrow(s, x + 1.46, 2.7, x + 1.46 + (6.66 - (x + 1.46)) * 0.42, 3.36, color='9DB6CC', lw=1.1)
box(s, 1.9, 3.42, 9.55, 1.42, fill=DARK, radius=True)
text(s, 2.2, 3.54, 4.5, 0.3, 'subsidychannel', size=18, color=WHITE, bold=True, font=MONO)
text(s, 2.2, 3.90, 4.7, 0.84,
     'ένα permissioned ledger · SmartBFT ordering\nCouchDB world state · 5 private data collections\n'
     'Ο ΟΠΕΚΕΠΕ είναι πάντα μέλος σε κάθε συλλογή',
     size=11, color='9FC0DC', line_spacing=1.2)
for j, (cc, n) in enumerate([('policy-chaincode', '1 contract'),
                             ('entitlement-chaincode', '7 contracts'),
                             ('subsidy-chaincode', '7 contracts')]):
    cy = 3.58 + j * 0.38
    box(s, 7.25, cy, 3.9, 0.32, fill='23496B', radius=True)
    text(s, 7.42, cy + 0.05, 2.6, 0.22, cc, size=10.5, color='CFE2F3', font=MONO)
    text(s, 9.9, cy + 0.05, 1.1, 0.22, n, size=10, color='8FB4D4', font=MONO, align=PP_ALIGN.RIGHT)
for i, (nm, msp, role, col) in enumerate(BOT):
    x = 1.9 + i * 3.32
    box(s, x, 5.06, 3.1, 1.0, fill=WHITE if col == BLUE else 'FDF6E9', line=col, radius=True, lw=1.4)
    text(s, x + 0.2, 5.16, 2.7, 0.28, nm, size=15, color=DARK, bold=True)
    text(s, x + 0.2, 5.48, 2.7, 0.22, msp, size=10.5, color=col, font=MONO)
    text(s, x + 0.2, 5.74, 2.7, 0.24, role, size=10.5, color=GRAY)
    arrow(s, x + 1.55, 5.06, 6.66 + (x + 1.55 - 6.66) * 0.34, 4.84, color='9DB6CC' if col == BLUE else GOLD, lw=1.1)
text(s, 0.64, 6.24, 12.06, 0.32,
 'Πάνω από το κανάλι: 7 πύλες React · 6 backends σε Go (fabric-gateway) · Keycloak ανά φορέα · 5 εξωτερικά μητρώα σε PostgreSQL · IPFS για τα πτυχία',
 size=11.5, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 06 · ΑΠΟΦΑΣΗ 1 — SELF-CUSTODY, Η ΑΠΟΦΑΣΗ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 1 — ο γεωργός κρατά το κλειδί του', 'Πέντε αποφάσεις · 1 από 5', 50,
 'Πρώτη απόφαση, η πιο ακριβή σε δουλειά. Ο εύκολος δρόμος: ο ΟΠΕΚΕΠΕ κρατά τα κλειδιά όλων και '
 'μια υπηρεσία υπογράφει για λογαριασμό τους. Λειτουργεί, αλλά τότε η υπογραφή αποδεικνύει ότι '
 'υπέγραψε ο server, όχι ο γεωργός. Διάλεξα το δύσκολο: ξεχωριστή αρχή ταυτοποίησης, το '
 'FarmersMSP, και ιδιωτικό κλειδί ECDSA P-256 που γεννιέται και μένει στον browser του γεωργού, με '
 'AES-GCM και PBKDF2 εξακοσίων χιλιάδων γύρων. Ο γεωργός είναι client-only: δεν έχει peer ούτε '
 'αντίγραφο του ledger. Το κόστος το λέω ανοιχτά: αν χάσει τον κωδικό, χάνει την ταυτότητά του — '
 'υπάρχει αντίγραφο ασφαλείας, δεν υπάρχει ανάκτηση από τον φορέα. Αυτό είναι το τίμημα του '
 'self-custody, όχι παράλειψη.',
 where='frontends/wallet-extension/src/crypto.js  ·  src/keystore.js')
box(s, 0.64, 1.68, 5.86, 3.36, fill='F7F7F8', line='E0E0E4', radius=True, lw=1.2)
text(s, 0.96, 1.90, 5.2, 0.3, 'Ο εύκολος δρόμος', size=16.5, color=GRAY, bold=True)
text(s, 0.96, 2.34, 5.2, 2.6,
 'Ο ΟΠΕΚΕΠΕ κρατά τα κλειδιά όλων των δικαιούχων. Μια υπηρεσία υπογράφει «εκ μέρους» του καθενός.\n\n'
 'Δουλεύει. Αλλά τότε η υπογραφή δεν αποδεικνύει τίποτα για τον γεωργό — αποδεικνύει μόνο ότι '
 'ο server υπέγραψε.\n\n'
 'Ένα σημείο κατάρρευσης για όλους, και καμία δυνατότητα του δικαιούχου να αντικρούσει '
 'κάτι που υποβλήθηκε στο όνομά του.', size=12.5, color=INK, line_spacing=1.2)
box(s, 6.84, 1.68, 5.86, 3.36, fill='FDF6E9', line=GOLD, radius=True, lw=1.4)
text(s, 7.16, 1.90, 5.2, 0.3, 'Τι υλοποίησα', size=16.5, color=GOLD, bold=True)
text(s, 7.16, 2.34, 5.2, 2.6,
 'FarmersMSP — ξεχωριστή αρχή ταυτοποίησης, μόνο για δικαιούχους.\n\n'
 'Ιδιωτικό κλειδί ECDSA P-256 που γεννιέται στον browser και δεν φεύγει ποτέ από εκεί. '
 'Αποθηκεύεται σε IndexedDB με AES-GCM και PBKDF2 / SHA-256, 600.000 επαναλήψεις.\n\n'
 'Client-only ταυτότητα: κανένας peer, κανένας orderer, κανένα αντίγραφο του ledger.',
 size=12.5, color=INK, line_spacing=1.2)
box(s, 0.64, 5.20, 12.06, 1.30, fill='FBECEA', line=RED, radius=True, lw=1.2)
text(s, 0.96, 5.36, 2.3, 0.26, nofx('Το κόστος, ανοιχτά'), size=10.5, color=RED, bold=True)
text(s, 0.96, 5.64, 11.4, 0.76,
 'Αν ο γεωργός χάσει τον κωδικό του, χάνει την ταυτότητά του. Μπορεί να εξάγει και να επαναφέρει '
 'δικό του αντίγραφο ασφαλείας· ο φορέας δεν έχει τρόπο να την ανακτήσει, εξ ορισμού. Αυτό είναι '
 'το τίμημα του self-custody, όχι παράλειψη της υλοποίησης.', size=12.5, color=INK, line_spacing=1.2)

# ═══════════════════════════════════════════════════════════════════════════
# 07 · ΑΠΟΦΑΣΗ 1 — Ο ΚΩΔΙΚΑΣ ΚΑΙ ΤΑ ΟΡΙΑ ΕΜΠΙΣΤΟΣΥΝΗΣ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Πού τελειώνει η πύλη και πού αρχίζει το πορτοφόλι', 'Πέντε αποφάσεις · 1 από 5', 55,
 'Αυτό είναι το Σχήμα 9 της έκθεσης, αυτούσιο. Διαβάζεται από πάνω προς τα κάτω, και κάθε '
 'γραμμή είναι ένα όριο εμπιστοσύνης. Πάνω, με κόκκινο, η σελίδα της πύλης: κώδικας που δεν '
 'εμπιστεύομαι. Το inject.js λέει μόνο «υπάρχω», δεν μεταφέρει αιτήματα. Το content.js είναι η '
 'γέφυρα, σε απομονωμένο περιβάλλον, και δέχεται μόνο έντεκα τύπους μηνυμάτων. Από κάτω το '
 'background.js, ο service worker: ο μόνος κώδικας που αγγίζει το κλειδί. Κίτρινο είναι η '
 'IndexedDB, όπου το κλειδί κοιμάται κρυπτογραφημένο. Κρατήστε ένα πράγμα: το κλειδί δεν '
 'περνά ποτέ την τρίτη γραμμή. Ανεβαίνει μόνο η υπογραφή.',
 where='')
box(s, 0.44, 1.58, 6.92, 4.46, fill=WHITE, line=LINE)
if (ASSETS / 'fig09-wallet-architecture.png').exists():
    pic(s, ASSETS / 'fig09-wallet-architecture.png', 0.50, 1.64, 6.80, 4.34)
text(s, 0.44, 6.10, 6.92, 0.22, 'Σχήμα 9 της πτυχιακής, αυτούσιο',
     size=8, color=GRAY, align=PP_ALIGN.CENTER)

text(s, 7.56, 1.62, 5.14, 0.26, nofx('Τρία όρια, μία κατεύθυνση'), size=11.5, color=GOLD, bold=True)
text(s, 7.56, 1.94, 5.14, 0.78, 'Το κλειδί δεν ανεβαίνει ποτέ.\nΑνεβαίνει μόνο η υπογραφή.',
     size=21, color=BLUE, bold=True, line_spacing=1.14)
LAYERS = [('Η σελίδα της πύλης', 'Δεν αγγίζει ποτέ το κλειδί. Το inject.js δίνει σήμα παρουσίας, όχι δίοδο.', GRAY),
          ('content.js — γέφυρα', 'Απομονωμένο περιβάλλον. Έντεκα επιτρεπτοί τύποι μηνυμάτων· ό,τι άλλο αγνοείται σιωπηλά.', BLUE),
          ('background.js — υπογράφει', 'Ο μόνος κώδικας με πρόσβαση στο κλειδί. Εδώ γίνονται οι τέσσερις έλεγχοι.', GOLD),
          ('IndexedDB — αποθηκεύει', 'Το κλειδί μένει εδώ κρυπτογραφημένο: CryptoKey μη-εξαγώγιμο και πιστοποιητικό PEM, με AES-GCM και PBKDF2 600.000 επαναλήψεων.', GOLD)]
for i, (ttl, bd, col) in enumerate(LAYERS):
    y = 2.78 + i * 0.90
    box(s, 7.56, y, 5.14, 0.86, fill='FDF6E9' if col == GOLD else PALE, radius=True)
    box(s, 7.56, y, 0.065, 0.86, fill=col)
    text(s, 7.80, y + 0.07, 4.78, 0.24, ttl, size=13, color=DARK, bold=True)
    text(s, 7.80, y + 0.33, 4.78, 0.50, bd, size=10, color=INK, line_spacing=1.16)
banner(s, 'Ο connector μεταφέρει bytes προς υπογραφή και παίρνει πίσω υπογραφή — ποτέ το κλειδί',
       y=6.44, color=DARK, size=12.5)

# ═══════════════════════════════════════════════════════════════════════════
# 08 · ΑΡΝΗΣΗ ΤΥΦΛΗΣ ΥΠΟΓΡΑΦΗΣ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Άρνηση τυφλής υπογραφής — οι τέσσερις έλεγχοι πριν το κλειδί', 'Πέντε αποφάσεις · 1 από 5', 55,
 'Ιδιωτικό κλειδί στον browser δεν σημαίνει τίποτα αν το πορτοφόλι υπογράφει ό,τι του δώσουν. '
 'Ένα MetaMask υπογράφει ωμά bytes: ο χρήστης βλέπει έναν κατακερματισμό και ελπίζει. Εδώ όχι. '
 'Το πορτοφόλι αποκωδικοποιεί το proposal με δικό μου protobuf parser και ελέγχει τέσσερα '
 'πράγματα: ότι ο δημιουργός είναι το FarmersMSP, ότι το πιστοποιητικό είναι αυτού του '
 'πορτοφολιού, ότι η λειτουργία είναι η αναμενόμενη, και ότι το ΑΦΜ της αίτησης είναι το δικό '
 'του. Αν κάτι δεν ταιριάζει, αρνείται — δεν ρωτά τον χρήστη. Αυτό είναι το πιο δυνατό σημείο '
 'της υλοποίησης: το πορτοφόλι καταλαβαίνει τι υπογράφει.',
 where='frontends/wallet-extension/background.js  ·  src/protobuf.js')
code(s, 0.64, 1.70, 12.06, 2.86, [
 ('// πρώτη υπογραφή: το proposal αποκωδικοποιείται πριν υπογραφεί — ποτέ στα τυφλά', '6E9955'),
 ('const p = decodeProposal(bytes)', 'E6EDF3'),
 ('if (p.creatorMspId !== FARMERS_MSP)', 'C8A8E9'),
 ("  throw new Error(`unexpected proposal MSP '${p.creatorMspId}' \u2014 refusing to sign`)", 'CE9178'),
 ('if (normalisePEM(p.creatorCertPEM) !== normalisePEM(certData.pem))', 'C8A8E9'),
 ("  throw new Error('proposal creator is not this wallet \u2014 refusing to sign')", 'CE9178'),
 ('if (p.fn !== wantFn)', 'C8A8E9'),
 ("  throw new Error(`unexpected chaincode function '${p.fn}' \u2014 refusing to sign`)", 'CE9178'),
 ('if (expected.afm && appFarmerId !== expected.afm)', 'C8A8E9'),
 ("  throw new Error('application AFM does not match this wallet \u2014 refusing to sign')", 'CE9178'),
], size=11.5, title='frontends/wallet-extension/background.js  ·  handleSign()')
CHECKS = [('1', 'Ποιος το έφτιαξε;', 'Ο δημιουργός πρέπει να είναι το FarmersMSP — όχι κάποιος φορέας.', BLUE),
          ('2', 'Είναι δικό μου;', 'Το πιστοποιητικό μέσα στο proposal πρέπει να είναι αυτού του πορτοφολιού.', BLUE),
          ('3', 'Τι θα εκτελεστεί;', 'Η συνάρτηση chaincode πρέπει να είναι αυτή που ζήτησε η οθόνη.', GOLD),
          ('4', 'Για ποιον;', 'Το ΑΦΜ μέσα στην αίτηση πρέπει να ταιριάζει με το ΑΦΜ της ταυτότητας.', GOLD)]
for i, (num, ttl, bd, col) in enumerate(CHECKS):
    x = 0.64 + i * 3.08
    box(s, x, 4.70, 2.82, 1.36, fill='FDF6E9' if col == GOLD else PALE, radius=True)
    box(s, x, 4.70, 0.07, 1.36, fill=col)
    box(s, x + 0.26, 4.84, 0.34, 0.30, fill=col, radius=True)
    text(s, x + 0.26, 4.88, 0.34, 0.24, num, size=11.5, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.70, 4.86, 1.96, 0.26, ttl, size=13, color=DARK, bold=True)
    text(s, x + 0.26, 5.24, 2.42, 0.72, bd, size=10, color=INK, line_spacing=1.18)
banner(s, 'Αν αποτύχει έστω ένας έλεγχος, δεν υπάρχει κουμπί παράκαμψης — το wallet αρνείται να υπογράψει αυτή τη συγκεκριμένη αίτηση',
       y=6.12, color=DARK, size=12)

# ═══════════════════════════════════════════════════════════════════════════
# 08 · Ο ΚΥΚΛΟΣ ΜΙΑΣ ΣΥΝΑΛΛΑΓΗΣ — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Μία υποβολή περνά δύο φορές από το πορτοφόλι', 'Πέντε αποφάσεις · 1 από 5', 55,
 'Αριστερά το Σχήμα 16 της έκθεσης, αυτούσιο: η δομή του proposal που αποκωδικοποιεί το '
 'πορτοφόλι πριν υπογράψει. Αυτά ακριβώς τα πεδία διαβάζει ο parser μου — τον creator, το '
 'πιστοποιητικό, το όνομα της συνάρτησης, τα ορίσματα. Και τώρα το γιατί δύο υπογραφές. '
 'Πρώτος γύρος: «εγώ ζητώ αυτή την εκτέλεση». Οι peers προσυπογράφουν. Δεύτερος γύρος: ο '
 'φάκελος γυρίζει πίσω και υπογράφεται ξανά — «εγώ υποβάλλω αυτό ακριβώς». Ανάμεσα, η πύλη '
 'μεταφέρει μόνο bytes· αν πειράξει ποσό ή ΑΦΜ, η δεύτερη υπογραφή δεν ταιριάζει.',
 where='backends/internal/fabric/offline.go  ·  frontends/wallet-extension/src/protobuf.js')
box(s, 0.44, 1.56, 4.62, 4.84, fill=WHITE, line=LINE)
if (ASSETS / 'fig16-proposal-structure.png').exists():
    pic(s, ASSETS / 'fig16-proposal-structure.png', 0.52, 1.64, 4.46, 4.68)
text(s, 0.44, 6.44, 4.62, 0.20, 'Σχήμα 16 της πτυχιακής, αυτούσιο',
     size=8, color=GRAY, align=PP_ALIGN.CENTER)

text(s, 5.30, 1.62, 7.4, 0.26, nofx('Γιατί δύο υπογραφές και όχι μία'), size=11.5, color=GOLD, bold=True)
ROUNDS = [('ΓΥΡΟΣ 1', 'Υπογραφή του proposal',
           'Ο γεωργός λέει «εγώ ζητώ αυτή την εκτέλεση». Χωρίς αυτήν, οι peers δεν εκτελούν '
           'τίποτα στο όνομά του.', GOLD),
          ('ΓΥΡΟΣ 2', 'Υπογραφή του φακέλου',
           'Ο γεωργός λέει «εγώ υποβάλλω αυτό ακριβώς το αποτέλεσμα» — μαζί με τα endorsements '
           'που γύρισαν οι peers.', GOLD)]
for i, (kick, ttl, bd, col) in enumerate(ROUNDS):
    y = 2.00 + i * 1.28
    box(s, 5.30, y, 7.4, 1.16, fill='FDF6E9', radius=True)
    box(s, 5.30, y, 0.07, 1.16, fill=col)
    text(s, 5.56, y + 0.10, 1.4, 0.22, kick, size=9.5, color=col, bold=True)
    text(s, 5.56, y + 0.35, 6.8, 0.26, ttl, size=15, color=DARK, bold=True)
    text(s, 5.56, y + 0.63, 6.8, 0.48, bd, size=11.5, color=INK, line_spacing=1.18)
box(s, 5.30, 4.62, 7.4, 0.90, fill=PALE, radius=True)
box(s, 5.30, 4.62, 0.07, 0.90, fill=BLUE)
text(s, 5.56, 4.72, 6.8, 0.24, 'Δεμένες στο ίδιο txId', size=15, color=DARK, bold=True)
text(s, 5.56, 4.98, 6.8, 0.48,
     'Ανάμεσα στους δύο γύρους η πύλη μεταφέρει bytes. Δεν μπορεί να αλλάξει ποσό, ΑΦΜ ή '
     'συνάρτηση: η δεύτερη υπογραφή δεν θα ταίριαζε.', size=11.5, color=INK, line_spacing=1.18)
box(s, 5.30, 5.66, 7.4, 0.90, fill='FBECEA', radius=True)
box(s, 5.30, 5.66, 0.07, 0.90, fill=RED)
text(s, 5.56, 5.76, 6.8, 0.24, 'Στην επικύρωση κρίνεται η κλιμάκωση', size=15, color=DARK, bold=True)
text(s, 5.56, 6.02, 6.8, 0.48,
     'Το Fabric ελέγχει την πολιτική του chaincode και, αν το κλειδί έχει δική του, τη '
     'state-based policy. Εκεί πατά ο μηχανισμός των 100.000 ευρώ.', size=11.5, color=INK, line_spacing=1.18)

# ═══════════════════════════════════════════════════════════════════════════
# 09 · ΑΠΟΦΑΣΗ 2 — POLICY AS DATA — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 2 — η ΚΑΠ ως δεδομένο, όχι ως κώδικας', 'Πέντε αποφάσεις · 2 από 5', 55,
 'Δεύτερη απόφαση. Η ΚΑΠ αλλάζει κάθε λίγα χρόνια, και μέσα στην περίοδο αλλάζουν κατώφλια και '
 'ποσοστά. Αν είναι γραμμένα μέσα στον κώδικα, κάθε αλλαγή σημαίνει νέα έκδοση chaincode, νέα '
 'έγκριση, νέο deployment. Τα έβγαλα όλα έξω: η ενεργή πολιτική είναι μία εγγραφή στο ledger '
 'και ο κώδικας δεν ξέρει κανένα νούμερο — τα διαβάζει. Το μέτρησα: εξήντα μία μετρήσεις, '
 'αλλάζοντας ένα πεδίο τη φορά. Καμία δεν χρειάστηκε νέα έκδοση chaincode. Το γράφημα δείχνει '
 'πόσο μετακινεί το ποσό η κάθε αλλαγή. Το όριο το λέω κι αυτό: δεν υπάρχει λειτουργία '
 'επαναφοράς — η αλλαγή της ενεργής πολιτικής είναι μη αναστρέψιμη χωρίς πλήρη επαναφορά του '
 'δικτύου.',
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
], size=12.5, title='deploy/policies/cap-2026-v1.json  —  όπως ζει στο ledger')
text(s, 0.64, 5.72, 6.66, 0.66,
 'Ούτε ένα από αυτά τα νούμερα δεν υπάρχει μέσα στον κώδικα των συμβολαίων. Ο κώδικας τα '
 'διαβάζει από το ledger σε κάθε εκτέλεση.', size=12.5, color=INK, line_spacing=1.24)
F84 = ROOT / 'docs/figures/part-b/F84-ee1-policy-as-ledger-data.png'
# Η περικοπή ξεκινά 1 pixel δεξιά από τον heatmap του panel (α) — η λεζάντα του (α)
# ακουμπά μέσα στο ορθογώνιο, γι' αυτό σβήνεται με λευκή μάσκα.
box(s, 7.34, 1.7, 5.46, 2.86, fill=WHITE, line=LINE, radius=True, lw=1.2)
pic(s, crop(F84, 0.38215, 0.1500, 0.9945, 0.5440,
            mask=[(0.38215, 0.1400, 0.5550, 0.2070),     # τίτλος του panel (α)
                  (0.38215, 0.4730, 0.4600, 0.5250)]),   # λεζάντα του panel (α)
    7.44, 1.80, 5.26, 2.66)
text(s, 7.34, 4.66, 5.46, 0.36,
 '61 μετρήσεις σε 13 πεδία — 0 νέες εκδόσεις chaincode',
 size=13.5, color=BLUE, bold=True)
text(s, 7.34, 5.02, 5.46, 0.62,
 'Πόσο μετακινεί το ποσό η αλλαγή ενός μόνο πεδίου — εδώ 46 μετρήσεις σε 9 πεδία της πολιτικής, '
 'άλλες 15 σε 4 πεδία δικαιωμάτων. Νέα περίοδος ΚΑΠ σημαίνει νέα εγγραφή στο ledger.',
 size=10.5, color=INK, line_spacing=1.16)
box(s, 7.34, 5.66, 5.46, 0.48, fill='FBECEA', radius=True)
text(s, 7.56, 5.73, 5.02, 0.36,
 'Όριο: δεν υπάρχει επαναφορά πολιτικής — η αλλαγή δεν αναιρείται χωρίς reset δικτύου.',
 size=9.5, color=RED, line_spacing=1.1)
box(s, 7.34, 6.18, 5.46, 0.46, fill=PALE, radius=True)
text(s, 7.56, 6.22, 5.02, 0.36,
 'Πότε χρειάζεται επανεγκατάσταση:  νέα τιμή σε γνωστό πεδίο, καμία. Νέο πεδίο εκτός schema, νέα έκδοση.',
 size=9, color=INK, line_spacing=1.1)

# ═══════════════════════════════════════════════════════════════════════════
# 10 · ΑΠΟΦΑΣΗ 3 — ΙΔΙΩΤΙΚΟΤΗΤΑ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 3 — το ευαίσθητο δεν μπαίνει στο κοινό state', 'Πέντε αποφάσεις · 3 από 5', 55,
 'Τρίτη απόφαση. Κοινό ledger δεν σημαίνει ότι όλοι βλέπουν τα πάντα. Το φορολογικό αποτέλεσμα της '
 'ΑΑΔΕ και ο έλεγχος γης της Περιφέρειας μπαίνουν σε private data collections: ξεχωριστές βάσεις, '
 'με λίστα μελών. Οι υπόλοιποι κρατούν μόνο hashes, άρα επικυρώνουν χωρίς να βλέπουν. Το μέτρησα '
 'με το ίδιο ερώτημα από κάθε φορέα: μόνο τα δύο μέλη πήραν περιεχόμενο, και η άρνηση ήρθε από το '
 'Fabric, όχι από τον κώδικά μου. Δύο διευκρινίσεις: το ΑΦΜ και ο κωδικός αγροτεμαχίου υπάρχουν '
 'και στο κοινό state — ιδιωτικό είναι το περιεχόμενο των ελέγχων. Και η πέμπτη συλλογή, '
 'ΟΠΕΚΕΠΕ-Τράπεζα, μένει σκόπιμα κενή: η εντολή πληρωμής δεν μεταφέρει IBAN.',
 where='chaincodes/subsidy-chaincode/collections_config.json  ·  entitlement-chaincode/collections_config.json')
F86 = ROOT / 'docs/figures/part-b/F86-ee3-private-data-access.png'
box(s, 0.44, 1.64, 6.62, 4.42, fill=WHITE, line=LINE, radius=True, lw=1.2)
text(s, 0.68, 1.78, 6.2, 0.28, 'Ίδιο ερώτημα, ίδια ορίσματα, από κάθε φορέα', size=13, color=DARK, bold=True)
pic(s, crop(F86, 0.0300, 0.1305, 0.4890, 0.5440,
            mask=[(0.44880, 0.1754, 0.4890, 0.5035)]),   # ετικέτες του διπλανού panel (β)
    0.58, 2.12, 6.32, 3.82)
text(s, 0.44, 6.10, 6.62, 0.5,
 'Η άρνηση έρχεται από το ίδιο το Fabric, στο επίπεδο της συλλογής — όχι από έλεγχο μέσα στον κώδικα του συμβολαίου.',
 size=10.5, color=GRAY, line_spacing=1.2)
CARDS = [('5 δηλωμένες συλλογές — 4 ενεργές, 1 ανενεργή',
          'opekepe-aade (φορολογικό) · opekepe-regional (γη, LPIS) · entitlement-opekepe-aade · '
          'entitlement-opekepe-regional. Ο ΟΠΕΚΕΠΕ είναι μέλος σε κάθε μία.', BLUE, 13),
         ('memberOnlyRead και memberOnlyWrite = true',
          'Ο περιορισμός επιβάλλεται από το ίδιο το Fabric στο επίπεδο της συλλογής. '
          'blockToLive = 0: τα δεδομένα δεν σβήνονται ποτέ αυτόματα.', TEAL, 13),
         ('Οι μη-μέλη κρατούν μόνο hashes',
          'Επικυρώνουν τη συναλλαγή και συμφωνούν στο block χωρίς να δουν το περιεχόμενο. '
          'Αυτό είναι που κάνει την επιλεκτικότητα δυνατή.', TEAL, 13)]
yy = 1.64
for ttl, bd, col, tsize in CARDS:
    box(s, 7.22, yy, 5.66, 1.14, fill=PALE, radius=True)
    box(s, 7.22, yy, 0.07, 1.14, fill=col)
    text(s, 7.46, yy + 0.12, 5.24, 0.32, ttl, size=tsize, color=DARK, bold=True, line_spacing=1.08)
    text(s, 7.46, yy + (0.44 if tsize == 13 else 0.50), 5.24, 0.64, bd, size=10.5, color=INK, line_spacing=1.16)
    yy += 1.20
box(s, 7.22, 5.20, 5.66, 1.46, fill='FBECEA', line=RED, radius=True, lw=1.2)
text(s, 7.46, 5.30, 5.24, 0.22, nofx('Τι ΔΕΝ ισχυρίζομαι'), size=10.5, color=RED, bold=True)
text(s, 7.46, 5.54, 5.24, 0.44,
 'Το ΑΦΜ και ο κωδικός αγροτεμαχίου υπάρχουν και στο κοινό state — ιδιωτικό είναι το περιεχόμενο '
 'των ελέγχων.', size=9.6, color=INK, line_spacing=1.1)
text(s, 7.46, 5.98, 5.24, 0.70,
 'Η συλλογή ΟΠΕΚΕΠΕ-Τράπεζα μένει σκόπιμα κενή: η Τράπεζα συμμετέχει μέσω PaymentContract, '
 'όχι μέσω PDC — το IBAN δεν φεύγει ποτέ από το Core Banking σύστημά της.',
 size=9.6, color=INK, line_spacing=1.1)

# ═══════════════════════════════════════════════════════════════════════════
# 11 · ΑΠΟΦΑΣΗ 4 — ΡΟΛΟΙ ΚΑΙ ΜΕΤΑΒΑΣΕΙΣ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 4 — ποιος επιτρέπεται να κάνει τι, και πότε', 'Πέντε αποφάσεις · 4 από 5', 45,
 'Τέταρτη απόφαση. Η αίτηση δεν είναι ένα πεδίο κατάστασης που το αλλάζει όποιος προλάβει· '
 'είναι μηχανή καταστάσεων μέσα στο συμβόλαιο. Κάθε λειτουργία δέχεται ακριβώς έναν φορέα και '
 'ακριβώς τις καταστάσεις που ορίζει η ροή. Η ΑΑΔΕ δεν μπορεί να εγκρίνει, ο ΟΠΕΚΕΠΕ δεν '
 'μπορεί να καταχωρίσει φορολογικό έλεγχο. Το μέτρησα με εκατόν εξήντα πέντε δοκιμές, ρόλου '
 'και μετάβασης: καμία αναντιστοιχία. Το κενό που δεν έκρυψα: η IssueEntitlements δεν έχει '
 'έλεγχο MSP μέσα στον κώδικα — την καλύπτει μόνο OR τεσσάρων φορέων. Γνωστό κενό, όχι '
 'υλοποιημένη εγγύηση.',
 where='chaincodes/subsidy-chaincode/contracts/  ·  chaincodes/contracts_test/ee4_authorization_matrix_test.go')
F87 = ROOT / 'docs/figures/part-b/F87-ee4-role-and-transition-control.png'
box(s, 0.44, 1.60, 12.46, 3.30, fill=WHITE, line=LINE, radius=True, lw=1.2)
pic(s, crop(F87, 0.0136, 0.1160, 0.9909, 0.3953), 0.54, 1.68, 12.26, 3.14)
BOX = [('165 δοκιμές, 0 αναντιστοιχίες', '77 δοκιμές ρόλου: κάθε λειτουργία από κάθε MSP. 11 δεκτές, 66 απορρίψεις — '
        'ακριβώς οι αναμενόμενες. 88 δοκιμές μετάβασης: κάθε λειτουργία σε κάθε κατάσταση.', TEAL),
       ('Δύο στρώματα, όχι ένα', 'Ο έλεγχος ρόλου ζει μέσα στον κώδικα του συμβολαίου. Από κάτω υπάρχει και η '
        'endorsement policy του chaincode. Το δεύτερο στρώμα δεν αντικαθιστά το πρώτο.', BLUE)]
BOXW, GAP = 6.05, 0.22
for i, (ttl, bd, col) in enumerate(BOX):
    x = 0.64 + i * (BOXW + GAP)
    box(s, x, 5.06, BOXW, 1.42, fill=PALE if col != RED else 'FBECEA', radius=True)
    box(s, x, 5.06, 0.07, 1.42, fill=col)
    text(s, x + 0.24, 5.20, BOXW - 0.48, 0.28, ttl, size=13.5, color=DARK if col != RED else RED, bold=True)
    text(s, x + 0.24, 5.54, BOXW - 0.48, 0.84, bd, size=11.5, color=INK, line_spacing=1.2)

# ═══════════════════════════════════════════════════════════════════════════
# 12 · ΑΠΟΦΑΣΗ 5 — ΚΛΙΜΑΚΩΣΗ — 60 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Απόφαση 5 — πάνω από 100.000 ευρώ δεν αποφασίζει ένας', 'Πέντε αποφάσεις · 5 από 5', 60,
 'Πέμπτη απόφαση, η πιο ενδιαφέρουσα. Όταν το τελικό πληρωτέο ξεπερνά τις εκατό χιλιάδες ευρώ, η '
 'αίτηση δεν κλείνει με μία υπογραφή. Δεν το επέβαλα με έλεγχο μέσα στη συνάρτηση — παρακάμπτεται '
 'από άλλη διαδρομή εγγραφής. Κλειδώνω το ίδιο το κλειδί της αίτησης με state-based endorsement '
 'policy: AND ΟΠΕΚΕΠΕ και Υπουργείου. Το Fabric απορρίπτει πια κάθε εγγραφή που δεν τις φέρει και '
 'τις δύο. Δύο λεπτομέρειες που κόστισαν χρόνο: το SBE πιάνει μόνο υπάρχοντα κλειδιά, γι αυτό '
 'κλειδώνω το APPLICATION και όχι το DECISION. Και η σύγκριση είναι αυστηρά «μεγαλύτερο από»: '
 'στις 100.000 ακριβώς δεν υπάρχει κλιμάκωση. Πάνω από εκεί, το Υπουργείο γράφει πρώτο και ο '
 'ΟΠΕΚΕΠΕ οριστικοποιεί μόνο αν συμφωνεί.',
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
], size=12, title='Το κλειδί κλειδώνει — όχι η συνάρτηση')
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
yy = 1.66
for ttl, bd, col in EX:
    box(s, 8.24, yy, 4.46, 1.20, fill=PALE if col != RED else 'FDF6E9', radius=True)
    box(s, 8.24, yy, 0.07, 1.20, fill=col)
    text(s, 8.46, yy + 0.11, 4.08, 0.28, ttl, size=12, color=DARK, bold=True)
    text(s, 8.46, yy + 0.42, 4.08, 0.74, bd, size=10.5, color=INK, line_spacing=1.16)
    yy += 1.26

# ═══════════════════════════════════════════════════════════════════════════
# 13 · Ο ΥΠΟΛΟΓΙΣΜΟΣ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Από τα εκτάρια στο ποσό — και γιατί η σειρά των πράξεων μετράει', 'Ο υπολογισμός', 50,
 'Ο υπολογισμός που θα δείτε σε λίγο ζωντανά, με αυτόν ακριβώς τον γεωργό. Βάση είναι το '
 'μικρότερο από δηλωμένα και επαληθευμένα εκτάρια. Πάνω στη βάση μπαίνει η ποινή υπερδήλωσης, '
 'και μόνο μετά το πλαφόν των ενεργών δικαιωμάτων. Η σειρά δεν είναι αισθητική: το '
 'entitlement-chaincode έχει ήδη κόψει τα δικαιώματα με την ίδια ποινή. Αν κόβαμε πρώτα εκεί '
 'και μετά ξαναπολλαπλασιάζαμε, ο γεωργός θα τιμωρούνταν δύο φορές για το ίδιο γεγονός. Ήταν '
 'πραγματικό σφάλμα, βρέθηκε και διορθώθηκε. Στο παράδειγμα: 482 εκτάρια επί 210 ευρώ κάνουν '
 '101.220, συν 2.500 από το καθεστώς ακριβείας, σύνολο 103.720 — πάνω από τις 100.000, άρα '
 'κλιμάκωση.',
)
box(s, 0.64, 1.68, 12.06, 0.72, fill=DARK, radius=True)
text(s, 0.94, 1.84, 11.5, 0.42,
 'Πληρωτέα εκτάρια  =  min(  βάση x (1 - ποινή)  ,  ενεργά δικαιώματα  )      όπου   βάση = min( δηλωμένα ha , επαληθευμένα ha )',
 size=13.5, color=WHITE, bold=True, font=MONO)
ROWS = [('Δηλωμένα / επαληθευμένα εκτάρια', '482,00 ha  /  482,00 ha', 'το LPIS της Περιφέρειας επιβεβαίωσε τη δήλωση', INK),
        ('Απόκλιση έκτασης', '0,0 %', 'κάτω από το κατώφλι 3 % της ενεργής πολιτικής', INK),
        ('Ποινή υπερδήλωσης', '0,0 %', 'penaltyRules[0] : maxDiffPercent 0.03 -> factor 0.0', INK),
        ('Ενεργά δικαιώματα', '482  (1 δικαίωμα = 1 εκτάριο)', 'εκδόθηκαν από το entitlement-chaincode', INK),
        ('Βασική ενίσχυση BISS', '482 x 210,00 €  =  101.220,00 €', 'baseValuePerHectare από την ενεργή ΚΑΠ', BLUE),
        ('Καθεστώς ECO-PRECISION', '50 ha x 50,00 €  =  2.500,00 €', 'συμπληρωματική ενίσχυση, προσθετική', BLUE)]
yy = 2.50
for lbl, val, note, col in ROWS:
    box(s, 0.64, yy, 12.06, 0.48, fill=PALE if col == BLUE else 'FAFAFB', radius=False)
    text(s, 0.92, yy + 0.13, 3.5, 0.26, lbl, size=12.5, color=DARK, bold=True)
    text(s, 4.6, yy + 0.13, 3.6, 0.26, val, size=12.5, color=col, bold=True, font=MONO)
    text(s, 8.5, yy + 0.15, 4.0, 0.24, note, size=10.5, color=GRAY)
    yy += 0.54
box(s, 0.64, yy + 0.06, 12.06, 0.72, fill='FDF6E9', line=GOLD, radius=True, lw=1.5)
text(s, 0.92, yy + 0.21, 3.5, 0.3, 'Τελικό πληρωτέο', size=14, color=DARK, bold=True)
text(s, 4.6, yy + 0.19, 3.6, 0.32, '103.720,00 €', size=17, color=GOLD, bold=True, font=MONO)
text(s, 8.5, yy + 0.21, 4.1, 0.3, 'πάνω από 100.000 €  ->  ΚΛΙΜΑΚΩΣΗ', size=12.5, color=RED, bold=True)
text(s, 0.64, 6.62, 12.06, 0.3,
 'Η ποινή μπαίνει στη βάση ΠΡΙΝ το πλαφόν των δικαιωμάτων, ποτέ αντίστροφα: η αντίστροφη σειρά τιμωρεί δύο φορές το ίδιο γεγονός (βρέθηκε και διορθώθηκε).',
 size=10.5, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 14 · LIVE DEMO — 300 sec (εκτός του 15λεπτου)
# ═══════════════════════════════════════════════════════════════════════════
s = P.slides.add_slide(BLANK); N[0] += 1
box(s, 0, 0, 13.333, 7.5, fill=DARK)
box(s, 0, 0, 13.333, 0.1, fill=GOLD)
text(s, 0.9, 0.86, 11.5, 0.34, nofx('Live demo'), size=12, color=GOLD, bold=True)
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
    text(s, x + 0.16, 3.78, 1.52, 0.3, ttl, size=13.5, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.16, 4.16, 1.52, 0.86, bd, size=10.5, color='C9DCEC', align=PP_ALIGN.CENTER, line_spacing=1.2)
    text(s, x + 0.16, 5.06, 1.52, 0.24, who, size=9, color=GOLD, align=PP_ALIGN.CENTER)
    if i < 5:
        arrow(s, x + 1.84, 4.2, x + 1.98, 4.2, color='4E7BA0', lw=1.2)
box(s, 0.9, 5.66, 11.54, 0.86, fill='1E3E5C', radius=True)
text(s, 1.2, 5.82, 11.0, 0.58,
 'Δίκτυο dev πάνω σε αυτό το laptop · πειραματικό core banking — δεν κινούνται πραγματικά χρήματα · '
 'ο γεωργός, τα δικαιώματα και η ενεργή πολιτική υπάρχουν ήδη, ώστε να δείτε τη ροή και όχι την προετοιμασία.',
 size=11.5, color='C9DCEC', line_spacing=1.3)
text(s, 0.9, 7.02, 10.6, 0.26, FOOTER, size=8.5, color='5C7E9C')
text(s, 11.6, 7.02, 1.1, 0.26, '15', size=8.5, color='5C7E9C', align=PP_ALIGN.RIGHT)
s.notes_slide.notes_text_frame.text = (
 '14 · 300 sec — ΕΚΤΟΣ του 15λεπτου\n\n'
 'ΠΡΙΝ ΤΗΝ ΠΑΡΟΥΣΙΑΣΗ: δίκτυο dev up, καρτέλες ανοιχτές σε ΟΠΕΚΕΠΕ / ΑΑΔΕ / Περιφέρεια / '
 'Υπουργείο / Τράπεζα / Παρατηρητή / πύλη γεωργού, wallet ξεκλείδωτο, γεωργός με 482 ha και '
 '482 ενεργά δικαιώματα, καμπάνια ανοιχτή, ΚΑΜΙΑ ολοκληρωμένη ΕΑΕ ίδιου έτους.\n\n'
 'ΧΡΟΝΙΣΜΟΣ: 0:00-0:50 υποβολή με δύο υπογραφές · 0:50-1:40 κλείσιμο καμπάνιας και έλεγχοι · '
 '1:40-2:40 αξιολόγηση, 103.720 €, κλείδωμα κλειδιού · 2:40-3:40 Υπουργείο και οριστικοποίηση · '
 '3:40-4:20 εντολή και εκτέλεση πληρωμής · 4:20-5:00 γεωργός και Παρατηρητής, ίδιο txId.\n\n'
 'ΑΝ ΚΟΛΛΗΣΕΙ: αν μια ενέργεια αργεί πάνω από 15 sec, λέω ρητά ότι περνάω σε προετοιμασμένο '
 'παράδειγμα με άλλο applicationId και συνεχίζω. Δεν περιμένω σιωπηλά.')

# ═══════════════════════════════════════════════════════════════════════════
# 15 · ΠΩΣ ΤΟ ΕΠΑΛΗΘΕΥΣΑ — 45 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Πώς ξέρω ότι δουλεύει — πέντε ερευνητικά ερωτήματα', 'Επαλήθευση', 45,
 'Δεν αρκεί να δουλεύει στην οθόνη. Έθεσα πέντε ερωτήματα και τα μέτρησα, το καθένα με δικό '
 'του πείραμα και δικά του δεδομένα, όλα στο repository. Αλλάζει η πολιτική χωρίς νέο '
 'chaincode; Τι κοστίζει στον χρήστη το self-custody; Είναι πράγματι επιλεκτική η πρόσβαση; '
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
      ('ΕΕ-2', 'Τι κοστίζει στον χρήστη το self-custody;',
       '1.000 υπογραφές στον browser, δύο μηχανήματα, Web Crypto',
       'διάμεσος 0,075 ms · p95 0,140 ms', TEAL),
      ('ΕΕ-3', 'Είναι πράγματι επιλεκτική η πρόσβαση στα ιδιωτικά δεδομένα;',
       '8 ερωτήματα chaincode + 30 κελιά απευθείας στη CouchDB κάθε φορέα',
       '38 / 38 όπως αναμενόταν', TEAL),
      ('ΕΕ-4', 'Επιβάλλονται οι ρόλοι και οι επιτρεπτές μεταβάσεις;',
       '77 δοκιμές ρόλου + 88 δοκιμές μετάβασης, κάθε λειτουργία από κάθε MSP',
       '165 / 0 αναντιστοιχίες', TEAL),
      ('ΕΕ-5', 'Πιάνουν οι ανεξάρτητοι έλεγχοι λάθος ποσό πριν την πληρωμή;',
       '17 αριθμητικές περιπτώσεις με τρεις ανεξάρτητους υπολογισμούς + 80 σημεία καμπυλών',
       '15 συμφωνίες · 2 αποκλίσεις', RED)]
yy = 2.14
for tag, q, how, res, col in EE:
    box(s, 0.64, yy, 12.06, 0.78, fill=PALE if col == TEAL else 'FBECEA')
    text(s, 0.8, yy + 0.27, 0.9, 0.26, tag, size=12.5, color=col, bold=True)
    text(s, 1.76, yy + 0.15, 4.3, 0.5, q, size=12, color=DARK, bold=True, line_spacing=1.16)
    text(s, 6.31, yy + 0.15, 3.3, 0.5, how, size=10.5, color=INK, line_spacing=1.18)
    text(s, 9.86, yy + 0.27, 2.8, 0.26, res, size=12, color=col, bold=True)
    yy += 0.84
text(s, 0.64, 6.42, 12.06, 0.3,
 'Κάθε γραμμή έχει το δικό της σενάριο, τα δικά της ακατέργαστα δεδομένα και το δικό της σχήμα στην έκθεση. Όλα στο repository.',
 size=10.5, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 16 · ΑΠΟΤΕΛΕΣΜΑΤΑ — 55 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τα αποτελέσματα — και η μία μέτρηση που δεν βγήκε καθαρή', 'Επαλήθευση', 55,
 'Τα νούμερα. Εξήντα μία αλλαγές πολιτικής, καμία επανεγκατάσταση. Εβδομήντα πέντε εκατομμυριοστά '
 'του δευτερολέπτου ανά υπογραφή — το self-custody δεν κοστίζει τίποτα. Εκατόν εξήντα πέντε '
 'δοκιμές ρόλων και μεταβάσεων, καμία αναντιστοιχία. Τριάντα οκτώ έλεγχοι ορατότητας, όπως '
 'αναμενόταν. Και το ΕΕ-5: έγραψα δεύτερο, ανεξάρτητο υπολογισμό σε ακέραια λεπτά. Από τις '
 'δεκαεπτά περιπτώσεις συμφώνησαν οι δεκαπέντε. Η μία διαφορά είναι σφάλμα κινητής υποδιαστολής '
 'στο κατώφλι του τρία τοις εκατό. Η άλλη είναι διαφορά ερμηνείας: ο έλεγχος διάβασε το ανώτατο '
 'ποσό της βασικής ενίσχυσης ως κόφτη πληρωμής, ο κώδικας σκόπιμα όχι. Δύο ανεξάρτητοι '
 'υπολογισμοί βρήκαν κάτι που ένας δεν θα έβρισκε — το έγραψα, δεν το στρογγυλοποίησα.',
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
    text(s, x + 0.16, 2.0, 1.9, 0.44, big, size=25, color=col, bold=True, align=PP_ALIGN.CENTER)
    text(s, x + 0.16, 2.58, 1.9, 0.6, lbl, size=10.5, color=INK, align=PP_ALIGN.CENTER, line_spacing=1.2)
box(s, 0.64, 3.46, 12.06, 2.84, fill=WHITE, line=GOLD, radius=True, lw=1.5)
text(s, 0.96, 3.66, 11.4, 0.32, 'Οι δύο αποκλίσεις του ΕΕ-5 — γιατί τις κρατάω στη διαφάνεια',
     size=16, color=GOLD, bold=True)
text(s, 0.96, 4.06, 11.4, 0.3,
 'Ο ανεξάρτητος έλεγχος δεν εισάγει ούτε αντιγράφει τον κώδικα υπολογισμού: έχει δικούς του τύπους και δουλεύει σε ακέραια λεπτά του ευρώ.',
 size=12, color=GRAY)
box(s, 0.96, 4.48, 5.6, 1.66, fill='FAFAFB', radius=True)
text(s, 1.2, 4.62, 5.12, 0.26, '1 · Αριθμητική — σφάλμα κινητής υποδιαστολής', size=12.5, color=DARK, bold=True)
text(s, 1.2, 4.94, 5.12, 1.12,
 'Για 10,3 δηλωμένα έναντι 10 επαληθευμένων, η απόκλιση είναι ακριβώς 3 % και ο κανόνας λέει '
 '«καμία ποινή». Ο κώδικας όμως υπολογίζει 0,030000000000000072, οριακά πάνω από το 0,03. '
 'Επιβάλλεται ποινή 50 % και το πληρωτέο πέφτει από 2.100 σε 1.050 €. Αιτία η δυαδική '
 'αναπαράσταση του 10,3 — στα κατώφλια 20 % και 50 % οι ίδιες πράξεις βγαίνουν ακριβείς.',
 size=10.5, color=INK, line_spacing=1.16)
box(s, 6.78, 4.48, 5.6, 1.66, fill='FAFAFB', radius=True)
text(s, 7.02, 4.62, 5.12, 0.26, '2 · Ερμηνείας — όχι λάθος του chaincode', size=12.5, color=DARK, bold=True)
text(s, 7.02, 4.94, 5.12, 1.12,
 'Σε γεωργό με 600 εκτάρια, ο ανεξάρτητος έλεγχος διάβασε το ανώτατο ποσό της βασικής ενίσχυσης '
 'ως κόφτη πληρωμής και σταμάτησε στα 125.000 €. Ο κώδικας υπολογίζει επιλέξιμα εκτάρια επί '
 'αξία δικαιώματος και δεν περνά τη βασική ενίσχυση από τον πίνακα πλαφόν — βγάζει 151.000 €. '
 'Τα 100.000 € εδώ είναι κατώφλι κλιμάκωσης, όχι πλαφόν πληρωμής.',
 size=10.5, color=INK, line_spacing=1.16)
text(s, 0.64, 6.34, 12.06, 0.3,
 'Δύο ανεξάρτητοι υπολογισμοί βρήκαν κάτι που ένας δεν θα έβρισκε. Γράφτηκαν και τα δύο, χωρίς κανένα να στρογγυλοποιηθεί προς τα κάτω.',
 size=11.5, color=DARK, bold=True)

# ═══════════════════════════════════════════════════════════════════════════
# 17 · ΤΑ ΟΡΙΑ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τι δεν κάνει αυτό το σύστημα — και το ξέρω', 'Όρια', 45,
 'Τα όριά του, ρητά, γιατί μια εργασία που δεν τα λέει δεν είναι αξιόπιστη. Οι μετρήσεις '
 'έγιναν σε δίκτυο dev, σε ένα μηχάνημα· το πραγματικό mesh των έξι κόμβων ζει σε άλλο στρώμα της υποδομής. '
 'Τα μητρώα ΑΑΔΕ και LPIS είναι πειραματικές βάσεις, όχι πραγματικές διασυνδέσεις. Η '
 'IssueEntitlements δεν έχει έλεγχο MSP μέσα στο συμβόλαιο. Μία από τις πέντε ιδιωτικές '
 'συλλογές δηλώνεται και δεν γράφεται. Το ΑΦΜ και τα αγροτεμάχια είναι στο κοινό state. Δεν '
 'υπάρχει επαναφορά πολιτικής. Και τα 0,075 χιλιοστά είναι μία υπογραφή στον browser, όχι '
 'χρόνος από άκρη σε άκρη. Κανένα δεν ακυρώνει το εύρημα· όλα ορίζουν πού σταματά.')
LIMS = [('Δίκτυο dev, όχι παραγωγή', 'Όλες οι μετρήσεις έγιναν σε ένα μηχάνημα. Το mesh των έξι κόμβων με WireGuard '
         'και SmartBFT ζει σε άλλο στρώμα της υποδομής, εκτός του σημερινού πεδίου.', BLUE),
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
    text(s, x + 0.26, y + 0.17, 3.42, 0.5, ttl, size=13.5, color=DARK, bold=True, line_spacing=1.14)
    text(s, x + 0.26, y + 0.68, 3.42, 0.94, bd, size=11.5, color=INK, line_spacing=1.18)
banner(s, 'Και μια διευκρίνιση στα νούμερα: τα 0,075 ms είναι μία υπογραφή μέσα στον browser, όχι χρόνος από άκρη σε άκρη.',
       y=5.62, color=DARK, size=13.5)
text(s, 0.64, 6.24, 12.06, 0.32,
 'Κανένα από αυτά δεν ακυρώνει το εύρημα της εργασίας. Όλα ορίζουν πού ακριβώς σταματά — και τι θα χρειαζόταν το επόμενο βήμα.',
 size=12, color=GRAY)

# ═══════════════════════════════════════════════════════════════════════════
# 18 · ΣΥΜΠΕΡΑΣΜΑ — 50 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τι δείχνει η εργασία', 'Συμπέρασμα', 45,
 'Τρία πράγματα. Πρώτο: οι κανόνες μιας δημόσιας πολιτικής μπορούν να ζήσουν ως δεδομένα σε '
 'κοινό ledger και να αλλάζουν χωρίς να ξαναγραφτεί ο κώδικας — εξήντα μία αλλαγές, καμία '
 'επανεγκατάσταση. Δεύτερο: ο πολίτης μπορεί να υπογράφει ο ίδιος, χωρίς αισθητό κόστος και '
 'χωρίς να εμπιστευτεί τον φορέα. Τρίτο, το πιο ουσιαστικό: η συναπόφαση για μεγάλα ποσά μπορεί '
 'να επιβληθεί από το ίδιο το ledger, ανά κλειδί, αντί να στηρίζεται σε διαδικασία που κανείς '
 'δεν ελέγχει. Το δίκτυο και η εφαρμογή είναι η ίδια αλυσίδα σε δύο στρώματα: το ένα στρώμα '
 'αποδεικνύει ότι το δίκτυο στέκεται, το άλλο ότι πάνω του στέκεται μια πλήρης δημόσια διαδικασία.')
CONC = [('1', 'Η πολιτική ως δεδομένο λειτουργεί',
         'Οι κανόνες μιας δημόσιας πολιτικής μπορούν να ζήσουν ως εγγραφή σε κοινό ledger και να '
         'αλλάζουν χωρίς να ξαναγραφτεί ή να επανεγκατασταθεί ο κώδικας. 61 αλλαγές, 0 επανεγκαταστάσεις.', TEAL),
        ('2', 'Το self-custody είναι εφικτό εδώ',
         'Ο πολίτης μπορεί να υπογράφει ο ίδιος τις πράξεις του, με κόστος 0,075 ms ανά υπογραφή και '
         'χωρίς να εμπιστεύεται τον φορέα για την υπογραφή του. Το τίμημα είναι η ευθύνη του κλειδιού.', BLUE),
        ('3', 'Η συναπόφαση μπορεί να είναι τεχνική, όχι διαδικαστική',
         'Η απαίτηση δύο φορέων για ποσά άνω των 100.000 € επιβάλλεται από το ίδιο το ledger, ανά '
         'κλειδί, με state-based endorsement — όχι από συμφωνία που κανείς δεν ελέγχει εκ των υστέρων.', GOLD)]
yy = 1.70
for num, ttl, bd, col in CONC:
    box(s, 0.64, yy, 12.06, 1.2, fill=PALE if col != GOLD else 'FDF6E9', radius=True)
    box(s, 0.64, yy, 0.08, 1.2, fill=col)
    box(s, 0.96, yy + 0.3, 0.56, 0.56, fill=col, radius=True)
    text(s, 0.96, yy + 0.38, 0.56, 0.36, num, size=19, color=WHITE, bold=True, align=PP_ALIGN.CENTER)
    text(s, 1.78, yy + 0.17, 10.6, 0.32, ttl, size=16, color=DARK, bold=True)
    text(s, 1.78, yy + 0.57, 10.6, 0.56, bd, size=12.5, color=INK, line_spacing=1.18)
    yy += 1.3
box(s, 0.64, 5.62, 12.06, 0.98, fill=DARK, radius=True)
text(s, 0.98, 5.78, 11.4, 0.64,
     'Η δουλειά αυτή αποδεικνύει το εφαρμοστικό στρώμα πάνω στο ήδη λειτουργικό δίκτυο — '
     'δικαιώματα, επιδοτήσεις, self-custody, ιδιωτικότητα.',
     size=14.5, color='C9DCEC', align=PP_ALIGN.CENTER, line_spacing=1.28)
text(s, 0.64, 6.68, 12.06, 0.28, 'Η ίδια αλυσίδα σε δύο στρώματα: το δίκτυο στέκεται, και πάνω του στέκεται μια πλήρης δημόσια διαδικασία.',
     size=11.5, color=GRAY, align=PP_ALIGN.CENTER)

# ═══════════════════════════════════════════════════════════════════════════
# 20 · ΜΕΛΛΟΝΤΙΚΕΣ ΕΠΕΚΤΑΣΕΙΣ — 30 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Τι θα ακολουθούσε — τέσσερις επεκτάσεις', 'Μελλοντικές επεκτάσεις', 30,
 'Πριν κλείσω, τέσσερις επεκτάσεις που έμειναν εκτός πεδίου λόγω χρόνου, όχι επειδή δεν αξίζουν. '
 'Το Εθνικό Απόθεμα θα επέτρεπε σε γεωργό να πάρει επιπλέον δικαιώματα μέσα σε ανοιχτό κύκλο ΚΑΠ. '
 'Η αγοραπωλησία δικαιωμάτων μεταξύ γεωργών θα έκανε το ήδη προβλεπόμενο ιστορικό μεταβίβασης στο '
 'μοντέλο πραγματική λειτουργία. Το υλικό κλειδί θα μετέφερε το ιδιωτικό κλειδί από το λογισμικό σε '
 'αποκλειστική συσκευή. Και μια εφαρμογή κινητού θα έφερνε το ίδιο μοντέλο αυτοδιαχείρισης εκτός browser.')
FUT = [('ΕΘΝΙΚΟ ΑΠΟΘΕΜΑ', 'Δικαιώματα μέσα σε ανοιχτό κύκλο',
        'Σήμερα ο γεωργός παίρνει τα δικαιώματά του μία φορά, στην αρχή του τετραετούς κύκλου της '
        'ΚΑΠ. Αν αργότερα καλλιεργήσει νέα γη, δεν υπάρχει τρόπος να ζητήσει επιπλέον δικαιώματα '
        'μέσα στον ίδιο κύκλο. Το backend του Υπουργείου έχει ήδη λειτουργικό μηχανισμό αποθέματος, '
        'αλλά μόνο για τον αρχικό έλεγχο διαθεσιμότητας κατά την κατανομή· λείπει η ροή που θα '
        'δεχόταν αίτημα από συγκεκριμένο γεωργό και θα το ενέκρινε ή θα το απέρριπτε βάσει του '
        'υπολοίπου.', BLUE),
       ('ΑΓΟΡΑΠΩΛΗΣΙΑ ΔΙΚΑΙΩΜΑΤΩΝ', 'Μεταβίβαση μεταξύ γεωργών',
        'Το μοντέλο δεδομένων του entitlement-chaincode προβλέπει ήδη πεδία για αρχικό και '
        'τρέχοντα κάτοχο και για ιστορικό μεταβίβασης, αλλά καμία συνάρτηση δεν τα χρησιμοποιεί '
        'σήμερα. Θα χρειαζόταν συναίνεση και των δύο πλευρών σε δύο φάσεις, με ξεχωριστή υπογραφή '
        'από τον καθέναν και ένα IPFS συμφωνητικό — με τη λογική που ήδη χρησιμοποιώ για το '
        'πτυχίο του νέου γεωργού — και διάκριση οριστικής πώλησης από προσωρινή ενοικίαση με '
        'ημερομηνία λήξης.', GOLD),
       ('ΥΛΙΚΟ ΚΛΕΙΔΙ', 'YubiKey και PKCS#11',
        'Το ιδιωτικό κλειδί του γεωργού ζει σήμερα στον browser, κρυπτογραφημένο με AES-GCM. Η '
        'μεταφορά του σε αποκλειστική συσκευή υλικού τύπου YubiKey, μέσω του προτύπου PKCS#11, θα '
        'έβγαζε το κλειδί εντελώς έξω από τον υπολογιστή: ακόμη και ένα παραβιασμένο λειτουργικό '
        'σύστημα δεν θα μπορούσε να το διαβάσει. Το τίμημα είναι μια αυτόνομη εφαρμογή companion, '
        'έξω από τον browser, που θα μιλά με τη συσκευή.', RED),
       ('ΕΦΑΡΜΟΓΗ ΚΙΝΗΤΟΥ', 'Το ίδιο μοντέλο εκτός browser',
        'Μια εγγενής ή cross-platform εφαρμογή κινητού, για παράδειγμα σε React Native, θα '
        'μετέφερε το ίδιο μοντέλο self-custody στο κινητό: παραγωγή και φύλαξη κλειδιού στη '
        'συσκευή του γεωργού, υπογραφή τοπικά, καμία εξάρτηση από το wallet extension. Θα έλυνε '
        'τον σημερινό περιορισμό πρόσβασης μόνο από desktop browser με εγκατεστημένη επέκταση.', TEAL)]
for i, (kick, ttl, bd, col) in enumerate(FUT):
    x = 0.44 + (i % 2) * 6.24
    y = 1.5 + (i // 2) * 2.52
    card(s, x, y, 6.0, 2.42, kick, ttl, bd, accent=col, bsize=10.2)
banner(s, 'Καμία δεν άλλαξε την ενεργή απόδειξη της εργασίας — καταγράφονται ως ό,τι θα ακολουθούσε, όχι ως κενό στο σημερινό σύστημα.',
       y=6.50, color=DARK, size=12)

# ═══════════════════════════════════════════════════════════════════════════
# 21 · ΜΙΑ ΥΠΟΔΟΜΗ, ΠΟΛΛΕΣ ΠΕΡΙΠΤΩΣΕΙΣ ΧΡΗΣΗΣ — 40 sec
# ═══════════════════════════════════════════════════════════════════════════
s = new('Ο ΟΠΕΚΕΠΕ είναι μία περίπτωση χρήσης', 'Μία υποδομή, πολλοί κλάδοι', 40,
 'Κλείνω με κάτι που θεωρώ το πιο ενδιαφέρον εύρημα της εργασίας. Ο ΟΠΕΚΕΠΕ δεν είναι το '
 'σύστημα — είναι η πρώτη περίπτωση χρήσης πάνω του. Το σύστημα χωρίζεται σε τρία επίπεδα με '
 'μία μόνο επιτρεπτή κατεύθυνση εξάρτησης: τα μητρώα των φορέων, οι connectors, και η '
 'κοινοπραξία. Τα μητρώα δεν ξέρουν καν ότι υπάρχει blockchain, και οι connectors δεν κρατούν '
 'ποτέ credential βάσης. Αυτό δεν είναι σύμβαση ονομάτων: το επιβάλλει το CI με go list -deps '
 'πάνω στο πραγματικό transitive closure των εξαρτήσεων, σε κάθε build. Πρακτικά σημαίνει ότι '
 '6.434 γραμμές κοινής υποδομής μένουν ίδιες και ο κάθε φορέας κοστίζει τρία με τέσσερα '
 'αρχεία. Και επειδή η πολιτική ζει ως δεδομένο στο ledger, αλλάζουν οι κανόνες χωρίς να '
 'ξαναγραφτεί ο κώδικας. Το κριτήριο για το πού αλλού πιάνει είναι συγκεκριμένο: φορείς που '
 'συναλλάσσονται θεσμικά χωρίς να εμπιστεύονται πλήρως ο ένας τον άλλον, που ο καθένας κρατά '
 'ήδη το δικό του σύστημα και δεν πρόκειται να το παραδώσει, αλλά που οφείλουν να συμφωνούν σε '
 'κοινά γεγονότα. Σε αυτές τις περιπτώσεις αλλάζει το skin — όχι η υποδομή.')

text(s, 0.64, 1.62, 5.76, 0.3,
     'Τρία επίπεδα, μία κατεύθυνση εξάρτησης',
     size=13, color=DARK, bold=True)

# ── αριστερά: τα τρία επίπεδα ────────────────────────────────────────────────
PLANES = [('EXTERNAL', 'Τα μητρώα των φορέων',
           'Postgres και HTTP API. Δεν ξέρουν ότι υπάρχει ledger.', GOLD),
          ('CONNECTOR', 'Το μόνο σημείο που βλέπει και τα δύο',
           'gRPC/mTLS στο peer, HTTP στο μητρώο. Κανένα credential βάσης.', BLUE),
          ('CONSORTIUM', 'Κανάλι, chaincodes, PDC, SBE',
           'Η λογική που γράφει στο ledger και οι κανόνες ορατότητας.', TEAL)]
yy = 2.04
for kick, ttl, bd, col in PLANES:
    box(s, 0.64, yy, 5.76, 1.06, fill=PALE, radius=True)
    box(s, 0.64, yy, 0.07, 1.06, fill=col)
    text(s, 0.92, yy + 0.13, 5.3, 0.24, kick, size=10.5, color=col, bold=True, font=MONO)
    text(s, 0.92, yy + 0.40, 5.3, 0.26, ttl, size=13, color=DARK, bold=True)
    text(s, 0.92, yy + 0.70, 5.3, 0.3, bd, size=11, color=INK, line_spacing=1.16)
    yy += 1.14

box(s, 0.64, 5.48, 5.76, 1.00, fill=DARK, radius=True)
text(s, 0.92, 5.58, 5.24, 0.82,
     'ΜΕΝΕΙ: Fabric, MSP, PDC, SBE, wallet, connectors — 6.434 γραμμές κοινές.\n'
     'ΑΛΛΑΖΕΙ: μητρώα, μοντέλα, κανόνες, πύλες — ΑΑΔΕ 598, Περιφέρεια 562,\n'
     'Τράπεζα 486, Υπουργείο 387 γραμμές. Τόσο κοστίζει ένας νέος φορέας.',
     size=10.5, color='C9DCEC', line_spacing=1.2)

# ── δεξιά: πού αλλού πιάνει ──────────────────────────────────────────────────
text(s, 6.76, 1.62, 5.94, 0.3, 'Τέσσερις κλάδοι με το ίδιο ακριβώς πρόβλημα', size=13, color=DARK, bold=True)
SECT = [('ΕΦΟΔΙΑΣΤΙΚΗ ΑΛΥΣΙΔΑ', 'Παραγωγός, μεταποιητής, μεταφορέας, λιανική: ανταγωνιστές που '
         'μοιράζονται παρτίδες. Κοινή η ιχνηλασιμότητα, ιδιωτικοί οι εμπορικοί όροι κάθε ζεύγους '
         'σε PDC. Η ανάκληση γίνεται σε λεπτά, όχι σε ημέρες.', BLUE),
        ('ΥΓΕΙΑ', 'Νοσοκομεία, ασφαλιστικά ταμεία, φαρμακεία: συνταγή, εκτέλεση, αποζημίωση από '
         'τρεις φορείς με χωριστά συστήματα. Στο ledger μπαίνουν hashes και δικαιώματα πρόσβασης '
         '— ποτέ ο ιατρικός φάκελος.', TEAL),
        ('ΔΗΜΟΣΙΕΣ ΣΥΜΒΑΣΕΙΣ', 'Προμήθειες, εγκρίσεις δαπανών, ασφαλιστικές αποζημιώσεις. Η '
         'κλιμάκωση δύο φορέων άνω των 100.000 € είναι έτοιμο μοτίβο ελέγχου: το τέταρτο μάτι '
         'επιβάλλεται από το δίκτυο, όχι από εγκύκλιο.', GOLD),
        ('ΠΙΣΤΟΠΟΙΗΤΙΚΑ', 'Ακαδημαϊκοί τίτλοι, εγγυήσεις προέλευσης ενέργειας, πιστοποιητικά '
         'ποιότητας. Ο εκδότης υπογράφει, ο ελεγκτής επαληθεύει χωρίς να τον ρωτήσει — όπως ήδη '
         'κάνει εδώ το πτυχίο του νέου γεωργού μέσω IPFS.', RED)]
yy = 2.04
for kick, bd, col in SECT:
    box(s, 6.76, yy, 5.94, 1.06, fill='FBECEA' if col == RED else ('FDF6E9' if col == GOLD else PALE), radius=True)
    box(s, 6.76, yy, 0.07, 1.06, fill=col)
    text(s, 7.04, yy + 0.11, 5.48, 0.24, kick, size=10.5, color=col, bold=True)
    text(s, 7.04, yy + 0.38, 5.48, 0.62, bd, size=10.2, color=INK, line_spacing=1.14)
    yy += 1.14

banner(s, 'Το κριτήριο: φορείς που συναλλάσσονται χωρίς να εμπιστεύονται ο ένας τον άλλον και δεν παραδίδουν το σύστημά τους. Αλλάζει το «skin», όχι η υποδομή.',
       y=6.54, color=DARK, size=11)

# ═══════════════════════════════════════════════════════════════════════════
# 22 · ΕΥΧΑΡΙΣΤΩ / Q&A
# ═══════════════════════════════════════════════════════════════════════════
s = P.slides.add_slide(BLANK); N[0] += 1
box(s, 0, 0, 13.333, 7.5, fill=DARK)
box(s, 0, 0, 13.333, 0.1, fill=GOLD)
if (ASSETS / 'hua-seal.png').exists():
    pic(s, ASSETS / 'hua-seal.png', 0.9, 0.9, 1.0, 1.12)
text(s, 0.9, 2.42, 8.6, 1.0, 'Ευχαριστώ', size=53, color=WHITE, bold=True)
box(s, 0.9, 3.6, 2.4, 0.045, fill=GOLD)
text(s, 0.9, 3.9, 8.6, 0.4, 'Ερωτήσεις;', size=25, color='C9DCEC')
text(s, 0.9, 4.86, 8.0, 1.2,
 'Κωνσταντίνος Παπαδογιάννης · it2022141@hua.gr\n'
 'Χαροκόπειο Πανεπιστήμιο · Τμήμα Πληροφορικής και Τηλεματικής',
 size=13.5, color='9FC0DC', line_spacing=1.42)
box(s, 9.9, 2.3, 2.8, 3.3, fill='1E3E5C', radius=True)
if (ASSETS / 'github-qr.png').exists():
    pic(s, ASSETS / 'github-qr.png', 10.25, 2.6, 2.1, 2.1)
text(s, 10.0, 4.86, 2.6, 0.6, 'Πηγαίος κώδικας\nστο GitHub', size=11.5, color='C9DCEC',
     align=PP_ALIGN.CENTER, line_spacing=1.28)
text(s, 0.9, 6.5, 11.8, 0.3, URL, size=11, color=GOLD, font=MONO)
text(s, 0.9, 7.02, 10.6, 0.26, FOOTER, size=8.5, color='5C7E9C')
text(s, 11.6, 7.02, 1.1, 0.26, '22', size=8.5, color='5C7E9C', align=PP_ALIGN.RIGHT)
s.notes_slide.notes_text_frame.text = (
 '22 · Q&A\n\nΣας ευχαριστώ. Είμαι στη διάθεσή σας για ερωτήσεις.\n\n'
 'ΕΤΟΙΜΕΣ ΑΠΑΝΤΗΣΕΙΣ:\n'
 '· «Γιατί Fabric και όχι Ethereum;» — γνωστοί συμμετέχοντες, ανάγκη ιδιωτικότητας ανά ζεύγος '
 'φορέων, καμία ανάγκη για κρυπτονόμισμα ή ανοιχτή συμμετοχή.\n'
 '· «Τι γίνεται αν χάσει το κλειδί ο γεωργός;» — export/restore από τον ίδιο· δεν υπάρχει '
 'ανάκτηση από τον φορέα, εξ ορισμού του self-custody.\n'
 '· «Κλιμακώνει;» — δεν μετρήθηκε throughput σε παραγωγή. Είναι ρητά εκτός πεδίου και '
 'καταγράφεται ως μελλοντική εργασία.\n'
 '· «Είναι το SBE ασφαλές αν το θέσει ο ΟΠΕΚΕΠΕ μόνος;» — ναι, γιατί τη στιγμή που τίθεται το '
 'κλειδί έχει ακόμη chaincode-level OR· από εκεί και μετά κανείς δεν το ξεκλειδώνει μόνος.\n'
 '· «Γιατί δεν είναι υποχρεωτικό AND στην IssueEntitlements;» — είναι γνωστό κενό, το '
 'καταγράφω ως τέτοιο και όχι ως εγγύηση.\n'
 '· «Πόση δουλειά θέλει πραγματικά για να πάει σε άλλον κλάδο;» — τα τρία επίπεδα και η '
 'κοινή υποδομή των 6.434 γραμμών μένουν. Ξαναγράφονται τα μοντέλα δεδομένων, οι κανόνες '
 'πολιτικής και οι πύλες. Δεν είναι έτοιμο προϊόν· είναι αρχιτεκτονική που το επιτρέπει.')


# ═══════════════════════════════════════════════════════════════════════════
# ΕΦΕΔΡΙΚΕΣ ΔΙΑΦΑΝΕΙΕΣ — κρυφές, μόνο για ερωτήσεις
def backup(tag, title, notes=''):
    """Κρυφή διαφάνεια: δεν παίζει στη ροή, ανοίγει μόνο με άλμα στις ερωτήσεις."""
    s = P.slides.add_slide(BLANK)
    bg = box(s, 0, 0, 13.333, 7.5, fill=WHITE); s.shapes._spTree.remove(bg._element); s.shapes._spTree.insert(2, bg._element)
    text(s, 0.64, 0.42, 9.0, 0.28, nofx('Εφεδρική διαφάνεια · για ερωτήσεις'), size=11, color=RED, bold=True)
    text(s, 0.64, 0.72, 10.9, 0.62, title, size=27 if len(title) < 52 else 23, color=BLUE, bold=True)
    if (ASSETS / 'hua-seal.png').exists():
        pic(s, ASSETS / 'hua-seal.png', 12.03, 0.34, 0.62, 0.7)
    box(s, 0.64, 1.42, 12.06, 0.022, fill=LINE)
    text(s, 0.64, 7.02, 10.6, 0.26, FOOTER, size=8.5, color=GRAY)
    text(s, 11.5, 7.02, 1.2, 0.26, tag, size=8.5, color=RED, align=PP_ALIGN.RIGHT, bold=True)
    s.notes_slide.notes_text_frame.text = f'{tag} · εφεδρική\n\n{notes}'
    s.element.set('show', '0')
    return s

# ═══════════════════════════════════════════════════════════════════════════
s = backup('Β0', 'Τρία chaincodes, δεκαπέντε contracts — ποιος ορίζει τι',
 'Τρία chaincodes, με καθαρή ευθύνη το καθένα. Το policy-chaincode κρατά την ενεργή ΚΑΠ και '
 'είναι το μόνο με αυστηρό AND: για να αλλάξει η πολιτική υπογράφουν και ο ΟΠΕΚΕΠΕ και το '
 'Υπουργείο. Το entitlement-chaincode εκδίδει δικαιώματα — ένα δικαίωμα, ένα εκτάριο. Το '
 'subsidy-chaincode κρατά τον κύκλο ζωής της ΕΑΕ ως την πληρωμή. Η αρχή παντού: ο κανόνας '
 'μπαίνει στο χαμηλότερο δυνατό επίπεδο, μέσα στο συμβόλαιο και όχι στην πύλη — την πύλη την '
 'παρακάμπτεις.')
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
    text(s, x + 0.26, 2.0, 3.4, 0.26, nm, size=13.5, color=col, bold=True, font=MONO)
    text(s, x + 0.26, 2.32, 3.4, 0.24, cnt, size=11, color=GRAY)
    text(s, x + 0.26, 2.66, 3.4, 0.3, ttl, size=15, color=DARK, bold=True)
    text(s, x + 0.26, 3.1, 3.4, 1.7, bd, size=12, color=INK, line_spacing=1.22)
    box(s, x + 0.26, 4.84, 3.36, 0.84, fill=PALE, radius=True)
    text(s, x + 0.42, 4.93, 3.06, 0.2, nofx('endorsement policy'), size=9, color=GRAY, bold=True)
    text(s, x + 0.38, 5.16, 3.16, 0.46, ep, size=9.5, color=col, bold=True, line_spacing=1.14)
banner(s, 'Ο κανόνας μπαίνει στο χαμηλότερο δυνατό επίπεδο: στο συμβόλαιο, όχι στην πύλη — την πύλη την παρακάμπτεις.',
       y=5.98, color=DARK, size=14)

# ═══════════════════════════════════════════════════════════════════════════
# ═══════════════════════════════════════════════════════════════════════════
# Β0 · ΤΑ ΤΡΙΑ CHAINCODES (εφεδρική)

# ── Β1 · ΕΓΓΡΑΦΗ ΚΑΙ CSR ───────────────────────────────────────────────────
s = backup('Β1', 'Πώς αποκτά ταυτότητα ο γεωργός — CSR από τον browser',
 'Το ζεύγος κλειδιών παράγεται στον browser. Στο δίκτυο φεύγει μόνο το CSR με το δημόσιο '
 'κλειδί· η CA του FarmersMSP επιστρέφει πιστοποιητικό X.509. Το ιδιωτικό κλειδί δεν βγήκε '
 'ποτέ από τη μηχανή. Η δεύτερη έκδοση ταυτότητας στο ίδιο wallet μπλοκάρεται: ένα σκέτο '
 'BUILD_CSR θα έγραφε πάνω στο αποθηκευμένο κλειδί και θα κατέστρεφε αμετάκλητα μια ζωντανή '
 'ταυτότητα. Η μόνη διέξοδος είναι ρητή ανθρώπινη πράξη στο popup — η σελίδα δεν έχει flag '
 'παράκαμψης.')
STEPS = [('1', 'Το wallet παράγει κλειδιά', 'generateKeyPair() με Web Crypto, P-256, στη μηχανή του γεωργού'),
         ('2', 'Χτίζει CSR', 'buildCSR(keyPair, "farmer_" + ΑΦΜ) — υπογεγραμμένο με το ιδιωτικό κλειδί'),
         ('3', 'Στέλνει μόνο το CSR', 'Φεύγει το δημόσιο κλειδί και το αίτημα· ποτέ το ιδιωτικό'),
         ('4', 'Η CA εκδίδει X.509', 'Fabric CA του FarmersMSP — η ταυτότητα γίνεται αναγνωρίσιμη από τους peers'),
         ('5', 'STORE_CERT', 'Πιστοποιητικό και κλειδί κλειδώνονται μαζί στην IndexedDB')]
for i, (num, ttl, bd) in enumerate(STEPS):
    x = 0.64 + i * 2.44
    box(s, x, 1.70, 2.24, 1.54, fill=PALE, radius=True)
    box(s, x, 1.70, 0.065, 1.54, fill=BLUE)
    text(s, x + 0.24, 1.82, 0.3, 0.24, num, size=15.5, color=GOLD, bold=True)
    text(s, x + 0.24, 2.12, 1.86, 0.46, ttl, size=12, color=DARK, bold=True, line_spacing=1.16)
    text(s, x + 0.24, 2.62, 1.86, 0.54, bd, size=9, color=INK, line_spacing=1.12)
    if i < 4:
        arrow(s, x + 2.24, 2.47, x + 2.44, 2.47, color=GRAY, lw=1.2)
code(s, 0.64, 3.46, 12.06, 1.55, [
 ('// μία ταυτότητα ανά wallet — και ποτέ σιωπηλή αντικατάστασή της', '6E9955'),
 ('const existing = await getCert()', 'E6EDF3'),
 ('if (existing)', 'C8A8E9'),
 ("  throw new Error('αυτό το wallet κρατά ήδη ενεργή ψηφιακή ταυτότητα — διαγράψτε την πρώτα')", 'CE9178'),
], size=12.5, title='frontends/wallet-extension/background.js · handleBuildCSR()')
box(s, 0.64, 5.20, 12.06, 1.32, fill='FDF6E9', line=GOLD, radius=True)
text(s, 0.9, 5.54, 11.5, 0.90,
 'Ο έλεγχος κοιτά το πιστοποιητικό, όχι το κλειδί: πιστοποιητικό σημαίνει «η ταυτότητα ολοκληρώθηκε». Ένα μισοτελειωμένο enroll '
 '(κλειδί χωρίς πιστοποιητικό) ξαναδοκιμάζεται ελεύθερα. Η διέξοδος είναι ρητή ανθρώπινη πράξη — «Διαγραφή ταυτότητας» στο popup. '
 'Δεν δίνεται flag παράκαμψης στη σελίδα: μια σελίδα δεν πρέπει να μπορεί να ζητήσει τη διαγραφή του κλειδιού που φυλάει η επέκταση.',
 size=11.5, color=INK, line_spacing=1.22)

# ── Β2 · ΔΕΝΤΡΟ ΕΠΙΘΕΣΗΣ ───────────────────────────────────────────────────
s = backup('Β2', 'Δέντρο επίθεσης στο πορτοφόλι — τι κλείνει και τι μένει',
 'Το Σχήμα 18 της έκθεσης, αυτούσιο. Ο στόχος του επιτιθέμενου είναι ένας: να υπογράψει ως ο '
 'γεωργός ή να βγάλει το κλειδί. Με μπλε είναι όσα κλείνουν με μηχανισμό μέσα στον κώδικα. Με '
 'κόκκινο όσα μένουν ανοιχτά — τα γράφω ως υπολειπόμενα, όχι ως λυμένα. Δύο από αυτά είναι εξ '
 'ορισμού έξω από το μοντέλο μιας επέκτασης: παραβιασμένο λειτουργικό και χαμένος κωδικός '
 'χωρίς αντίγραφο. Τα υπόλοιπα τέσσερα είναι δικά μου κενά και τα ονομάζω.')
box(s, 0.44, 1.54, 6.42, 5.16, fill=WHITE, line=LINE)
if (ASSETS / 'fig18-attack-tree.png').exists():
    pic(s, ASSETS / 'fig18-attack-tree.png', 0.50, 1.60, 6.30, 5.04)
text(s, 0.44, 6.72, 6.42, 0.22, 'Σχήμα 18 της πτυχιακής, αυτούσιο',
     size=8.5, color=GRAY, align=PP_ALIGN.CENTER)

text(s, 7.10, 1.58, 5.60, 0.28, nofx('Τι μένει ανοιχτό — και γιατί το γράφω'),
     size=12, color=RED, bold=True)
RESIDUAL = [('OPEKEPE_CLEAR / OPEKEPE_LOCK από τη σελίδα',
             'Και οι δύο τύποι είναι στο HANDLED_TYPES. Καταγράφεται ως κενό της υλοποίησης.', RED),
            ('Κακόβουλη πύλη ίδιας προέλευσης',
             'Το UNLOCK δεν έχει rate-limit. Το SET_PASSWORD μόνο στο πρώτο enroll.', RED),
            ('Εξαγώγιμο CryptoKey στο πρώτο enroll',
             'Παράθυρο λίγων δευτερολέπτων μέχρι να κλειδωθεί το keystore.', RED),
            ('Κοινωνική μηχανική στο UI',
             'Το πορτοφόλι ελέγχει τη δομή του αιτήματος, όχι την πρόθεση του χρήστη.', RED),
            ('Παραβιασμένο λειτουργικό ή browser',
             'Εκτός μοντέλου απειλών για οποιαδήποτε επέκταση περιηγητή.', GRAY),
            ('Χαμένος κωδικός χωρίς αντίγραφο',
             'Μη ανακτήσιμο εξ ορισμού — αυτό ακριβώς σημαίνει self-custody.', GRAY)]
for i, (ttl, bd, col) in enumerate(RESIDUAL):
    y = 1.96 + i * 0.80
    box(s, 7.10, y, 5.60, 0.72, fill='FBEEEC' if col == RED else 'F7F7F8', radius=True)
    box(s, 7.10, y, 0.055, 0.72, fill=col)
    text(s, 7.32, y + 0.08, 5.22, 0.22, ttl, size=11, color=DARK, bold=True)
    text(s, 7.32, y + 0.33, 5.22, 0.32, bd, size=9.5, color=INK, line_spacing=1.14)
text(s, 7.10, 6.72, 5.60, 0.22,
     'Τα δύο γκρι είναι εκτός μοντέλου. Τα τέσσερα κόκκινα είναι δικά μου κενά.',
     size=9.5, color=GRAY)

# ── Β3 · ΕΕ-2 · Η ΚΑΤΑΝΟΜΗ ────────────────────────────────────────────────
s = backup('Β3', 'ΕΕ-2 · η κατανομή των χρόνων υπογραφής',
 'Χίλιες υπογραφές σε δύο μηχανές. Στο laptop του 2022 η διάμεσος είναι 0,075 χιλιοστά του '
 'δευτερολέπτου και το p95 0,140. Σε υπολογιστή του 2011 η διάμεσος ανεβαίνει στα 0,210 και '
 'το p95 στα 0,345 — δηλαδή ακόμη και το τριπλάσιο παραμένει αόρατο για τον χρήστη. Το βαρύ '
 'κομμάτι είναι η ίδια η ECDSA, γύρω στα 0,050· η αποκωδικοποίηση και η κωδικοποίηση DER '
 'είναι ψίχουλα. Το συμπέρασμα δεν είναι ότι το σύστημα είναι γρήγορο· είναι ότι το '
 'self-custody δεν κοστίζει τίποτα αισθητό στον γεωργό.')
if (ROOT / 'docs/figures/part-b/F85-ee2-client-signing-time.png').exists():
    pic(s, ROOT / 'docs/figures/part-b/F85-ee2-client-signing-time.png', 0.44, 1.58, 8.00, 5.06)
NUMS = [('Laptop 2022 · Chromium', 'AMD Ryzen 7 7735HS', 'διάμεσος 0,075 ms  ·  p95 0,140 ms  ·  max 0,355 ms', BLUE),
        ('Υπολογιστής 2011 · Chromium', 'Intel Core i3-2100', 'διάμεσος 0,210 ms  ·  p95 0,345 ms', GRAY),
        ('Πού πάει ο χρόνος', 'ανά υπογραφή, διάμεσοι', 'decode 0,010 · verify 0,005 · ECDSA 0,050 · DER 0,010', TEAL)]
for i, (ttl, sub, bd, col) in enumerate(NUMS):
    y = 1.58 + i * 1.28
    box(s, 8.60, y, 4.10, 1.16, fill=PALE, radius=True)
    box(s, 8.60, y, 0.065, 1.16, fill=col)
    text(s, 8.84, y + 0.11, 3.70, 0.24, ttl, size=12.5, color=DARK, bold=True)
    text(s, 8.84, y + 0.39, 3.70, 0.20, sub, size=9.5, color=GRAY)
    text(s, 8.84, y + 0.65, 3.70, 0.44, bd, size=10, color=INK, bold=True, line_spacing=1.14)
box(s, 8.60, 5.42, 4.10, 1.20, fill='FDF6E9', line=GOLD, radius=True)
text(s, 8.84, 5.54, 3.70, 0.96,
 '1.000 επαναλήψεις ανά μηχανή, Chromium και Node.js. Το Chromium χοντραίνει το performance.now() '
 'στα 100 μs, γι αυτό μετριέται συνολικός χρόνος 1.000 υπογραφών και διαιρείται.',
 size=9.5, color=INK, line_spacing=1.18)

# ── Β4 · ΓΙΑΤΙ FABRIC ──────────────────────────────────────────────────────
s = backup('Β4', 'Γιατί Fabric και όχι δημόσιο blockchain',
 'Η απάντηση δεν είναι «γιατί μου άρεσε». Είναι τέσσερις απαιτήσεις που το δημόσιο blockchain '
 'δεν τις καλύπτει. Οι συμμετέχοντες είναι γνωστοί και θεσμικοί, όχι ανώνυμοι. Το ΑΦΜ και τα '
 'αγροτεμάχια δεν επιτρέπεται να είναι δημόσια. Δεν υπάρχει λόγος να πληρώνεται gas για μια '
 'κρατική διαδικασία, ούτε να εξαρτάται μια πληρωμή από την τιμή ενός νομίσματος. Και το '
 'κρίσιμο για την εργασία: το Fabric μου δίνει endorsement policy ανά κλειδί, που είναι '
 'ακριβώς ο μηχανισμός της κλιμάκωσης.')
WHY = [('Ποιοι συμμετέχουν', 'Επτά γνωστοί θεσμικοί φορείς με νομική ευθύνη',
        'Δεν χρειάζεται ανοιχτή, αδειοδότητη συμμετοχή ούτε οικονομικό κίνητρο για να παραμείνει κανείς τίμιος. Χρειάζεται ταυτότητα — MSP και X.509.', BLUE),
       ('Τι βλέπει ο καθένας', 'Προσωπικά δεδομένα κατά GDPR',
        'ΑΦΜ, αγροτεμάχια και ποσά δεν μπορούν να είναι δημόσια. Τα private data collections δίνουν ορατότητα ανά ζεύγος φορέων, με τα hashes στο κοινό ledger.', TEAL),
       ('Τι κοστίζει', 'Καμία ανάγκη για κρυπτονόμισμα',
        'Μια κρατική διαδικασία δεν μπορεί να πληρώνει gas ούτε να εξαρτά την επιδότηση από την τιμή ενός token. Το κόστος εδώ είναι υποδομή, όχι προμήθεια.', GRAY),
       ('Τι επιτρέπει', 'Endorsement policy ανά κλειδί',
        'Το state-based endorsement είναι ο λόγος που η κλιμάκωση των 100.000 ευρώ υλοποιείται καθόλου: αλλάζω τον κανόνα σε ένα κλειδί, όχι σε όλο το κανάλι.', GOLD)]
for i, (kick, ttl, bd, col) in enumerate(WHY):
    x = 0.54 + (i % 2) * 6.28
    y = 1.64 + (i // 2) * 2.22
    card(s, x, y, 6.02, 2.02, kick, ttl, bd, accent=col,
         fill='FDF6E9' if col == GOLD else PALE, bsize=13)
banner(s, 'Το ερώτημα δεν είναι «blockchain ή όχι» — είναι ποιος επικυρώνει, ποιος βλέπει, και ποιος σηκώνει το κόστος',
       y=6.20, color=DARK, size=15)

# ═══════════════════════════════════════════════════════════════════════════
P.save(str(OUT / 'HUA_Μέρος_Β_15min_v3.pptx'))
print('slides:', len(P.slides.__iter__.__self__._sldIdLst))
print('saved  :', OUT / 'HUA_Μέρος_Β_15min_v3.pptx')
