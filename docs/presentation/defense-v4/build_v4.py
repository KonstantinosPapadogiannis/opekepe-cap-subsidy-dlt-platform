"""HUA defense v4: 22 editable slides, source-grounded diagrams, untimed notes.

Only writes defense-v4. Run with ../.venv/bin/python. No live services are called.
"""
from pathlib import Path
import json
import re
import unicodedata
from PIL import Image, ImageFont
from pptx import Presentation
from pptx.util import Inches, Pt
from pptx.dml.color import RGBColor
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR, MSO_AUTO_SIZE
from pptx.enum.shapes import MSO_SHAPE, MSO_CONNECTOR
from pptx.oxml.xmlchemy import OxmlElement

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
ASSETS = HERE / 'assets'
STEM = 'HUA_Μέρος_Β_v4'
P = Presentation()
P.slide_width, P.slide_height = Inches(13.333333), Inches(7.5)
P.core_properties.title = 'Ανάπτυξη dApp και Έξυπνων Συμβολαίων — Μέρος Β, v4'
P.core_properties.author = 'Κωνσταντίνος Παπαδογιάννης'
P.core_properties.subject = 'Ψηφιακή υποβολή και διαχείριση επιδοτήσεων'
P.core_properties.keywords = 'HUA, self-custody, wallet, Hyperledger Fabric, v4'
BLUE, NAVY, GOLD = '2F5D8A', '14304A', 'B47A20'
INK, GRAY, LINE = '233242', '586A79', 'D7E1E8'
PALE, WARM, TEAL, GREEN = 'EDF3F8', 'FBF3E3', '177C77', 'EAF4F1'
RED, WHITE = 'A93933', 'FFFFFF'
FONT, MONO = 'Liberation Sans', 'DejaVu Sans Mono'
META = []

def rgb(c): return RGBColor.from_string(c)
def upper(t):
    return unicodedata.normalize('NFC', ''.join(c for c in unicodedata.normalize('NFD', t.upper()) if not unicodedata.combining(c)))

def rect(s, x, y, w, h, fill=PALE, line=None, radius=False):
    sh = s.shapes.add_shape(MSO_SHAPE.ROUNDED_RECTANGLE if radius else MSO_SHAPE.RECTANGLE,
                            Inches(x), Inches(y), Inches(w), Inches(h))
    if radius: sh.adjustments[0] = .06
    sh.fill.solid(); sh.fill.fore_color.rgb = rgb(fill)
    if line: sh.line.color.rgb = rgb(line); sh.line.width = Pt(1)
    else: sh.line.fill.background()
    sh._element.spPr.append(OxmlElement('a:effectLst'))
    for effect in sh._element.xpath('./p:style/a:effectRef'): effect.set('idx','0')
    return sh

def text(s, x, y, w, h, t, size=19, color=INK, bold=False, font=FONT,
         align=None, spacing=1.13):
    sh = s.shapes.add_textbox(Inches(x), Inches(y), Inches(w), Inches(h))
    tf = sh.text_frame
    tf.clear(); tf.word_wrap = True; tf.auto_size = MSO_AUTO_SIZE.NONE
    tf.margin_left = tf.margin_right = tf.margin_top = tf.margin_bottom = 0
    for i, line in enumerate(t.split('\n')):
        p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
        p.text = line; p.line_spacing = spacing; p.space_after = Pt(0)
        p.alignment = align if align is not None else PP_ALIGN.LEFT
        for r in p.runs:
            r.font.name = font; r.font.size = Pt(size)
            r.font.bold = bold; r.font.color.rgb = rgb(color)
            r._r.get_or_add_rPr().set('lang', 'el-GR')
    return sh

def line(s, x1, y1, x2, y2, color=BLUE, width=1.5, arrow=False, dash=False):
    sh = s.shapes.add_connector(MSO_CONNECTOR.STRAIGHT, Inches(x1), Inches(y1), Inches(x2), Inches(y2))
    sh.line.color.rgb = rgb(color); sh.line.width = Pt(width)
    for effect in sh._element.xpath('./p:style/a:effectRef'): effect.set('idx','0')
    ln = sh.line._get_or_add_ln()
    if dash:
        e = OxmlElement('a:prstDash'); e.set('val', 'dash'); ln.append(e)
    if arrow:
        e = OxmlElement('a:tailEnd'); e.set('type', 'triangle'); e.set('w', 'sm'); e.set('len', 'sm'); ln.append(e)
    return sh

def picture(s, name, x, y, w, h):
    path = ASSETS / name
    with Image.open(path) as im: iw, ih = im.size
    k = min(w / iw, h / ih); nw, nh = iw*k, ih*k
    return s.shapes.add_picture(str(path), Inches(x+(w-nw)/2), Inches(y+(h-nh)/2), Inches(nw), Inches(nh))

def small(s, t, x=.66, y=6.64, w=12.0):
    return text(s, x, y, w, .26, t, 10.5, GRAY)

def takeaway(s, t, y=5.98, color=BLUE, size=20):
    rect(s, .66, y, 12.0, .57, color)
    text(s, .88, y+.10, 11.55, .44, t, size, WHITE, True)

def panel(s, x, y, w, h, num, title, body, accent=BLUE, fill=PALE, size=18):
    rect(s, x, y, w, h, fill, radius=True)
    rect(s, x, y, .055, h, accent)
    if num: text(s, x+.24, y+.2, w-.48, .24, upper(num), 10.5, accent, True)
    text(s, x+.24, y+.65, w-.48, .88, title, 23, accent, True)
    text(s, x+.24, y+1.72, w-.48, h-1.86, body, size)

def node(s, x, y, w, h, title, sub='', fill=PALE, accent=BLUE, size=19):
    rect(s,x,y,w,h,fill,radius=True)
    text(s,x+.17,y+.13,w-.34,.68 if '\n' in title else .47,title,size,accent,True,align=PP_ALIGN.CENTER)
    if sub: text(s,x+.15,y+h-.39,w-.3,.35,sub,14,'C5D6E3' if fill==NAVY else GRAY,align=PP_ALIGN.CENTER)

def slide(title, section, notes, evidence, dark=False):
    s = P.slides.add_slide(P.slide_layouts[6]); n = len(P.slides)
    s.background.fill.solid(); s.background.fill.fore_color.rgb = rgb(NAVY if dark else WHITE)
    rect(s, .0, .0, 13.333333, .07, GOLD)
    text(s,.66,.31,11.0,.27,upper(section),11,GOLD,True)
    face=ImageFont.truetype('/usr/share/fonts/truetype/liberation2/LiberationSans-Bold.ttf',300)
    measured=face.getlength(title)/10
    heading_size=min(30,30*11.05*72/max(measured,1)*.97)
    heading=text(s,.66,.77,11.05,.72,title,heading_size,WHITE if dark else BLUE,True)
    heading.text_frame.word_wrap=False
    picture(s,'hua-seal.png',12.05,.33,.6,.69)
    line(s,.66,1.64,12.66,1.64,LINE,.8)
    footer='Κωνσταντίνος Παπαδογιάννης  /  Χαροκόπειο Πανεπιστήμιο'
    text(s,.66,7.08,10.7,.23,footer,9,'C5D6E3' if dark else GRAY)
    text(s,11.7,7.06,.96,.24,f'{n:02d} / 22',10,'C5D6E3' if dark else GRAY,align=PP_ALIGN.RIGHT)
    s.notes_slide.notes_text_frame.text = notes
    META.append({'slide':n,'title':title,'notes':notes,'sources':evidence})
    return s

def flow(s, items, x=.66, y=2.1, w=12, h=1.05):
    gap=.22; cw=(w-gap*(len(items)-1))/len(items)
    for i,(title,sub) in enumerate(items):
        xx=x+i*(cw+gap)
        node(s,xx,y,cw,h,title,sub,size=17)
        if i<len(items)-1: line(s,xx+cw+.025,y+h/2,xx+cw+gap-.025,y+h/2,arrow=True)

def build():
    # 01 — The complete official title, with institutional identity.
    s=slide('', 'Πτυχιακή εργασία · Μέρος Β',
      'Καλησπέρα σας. Είμαι ο Κωνσταντίνος Παπαδογιάννης. Η πτυχιακή μου αφορά μια εφαρμογή για τη διαχείριση επιδοτήσεων, από την υποβολή της αίτησης μέχρι την καταγραφή της πληρωμής. Το βασικό σημείο είναι ότι ο γεωργός κρατά το δικό του κλειδί και υπογράφει ο ίδιος. Θα δείξω πώς συνδέεται αυτή η υπογραφή με τους ελέγχους των φορέων και με τον υπολογισμό του ποσού.',
      ['Τελική έκθεση v88, τίτλος και εισαγωγή'])
    for sh in list(s.shapes)[1:5]: sh._element.getparent().remove(sh._element)
    rect(s,9.35,.07,3.984,6.84,NAVY)
    picture(s,'hua-seal.png',.72,.47,.78,.91)
    text(s,1.76,.63,7.2,.6,'ΧΑΡΟΚΟΠΕΙΟ ΠΑΝΕΠΙΣΤΗΜΙΟ\nΤμήμα Πληροφορικής και Τηλεματικής',14,BLUE,True)
    text(s,.72,1.9,8.13,2.47,'Ανάπτυξη Αποκεντρωμένης\nΕφαρμογής (dApp) και\nΈξυπνων Συμβολαίων',33,BLUE,True,spacing=1.08)
    text(s,.72,4.37,7.98,.95,'για την Ψηφιακή Υποβολή\nκαι Διαχείριση Επιδοτήσεων',26,INK)
    text(s,.72,5.67,7.98,.41,'Κωνσταντίνος Παπαδογιάννης',24,BLUE,True)
    text(s,.72,6.26,8.05,.46,'Επιβλέπων: Ανάργυρος Τσαδήμας\nΕπιτροπή: Ανάργυρος Τσαδήμας · Βασίλειος Δαλάκας · Γεώργιος Κουσιουρής',11.5,GRAY)
    for yy,t,st in [(1.8,'Υπογράφω','με το δικό μου κλειδί'),(3.3,'Ελέγχω','με σαφείς κανόνες'),(4.8,'Επαληθεύω','την πορεία και το ποσό')]:
        rect(s,9.72,yy,.08,.89,GOLD)
        text(s,10.0,yy,2.95,.45,t,26,WHITE,True)
        text(s,10.0,yy+.58,2.95,.55,st,17,'C5D6E3')

    # 02 — A research problem, without unsupported allegations about public services.
    s=slide('Μία αίτηση, πολλοί φορείς. Ποιος ελέγχει τι;', 'Το πρόβλημα',
      'Για να εγκριθεί μια ενίσχυση, πρέπει να συνδεθούν η δήλωση του γεωργού, ο φορολογικός έλεγχος, ο έλεγχος της γης και η απόφαση πληρωμής. Κάθε φορέας έχει διαφορετική αρμοδιότητα. Το πρόβλημα που εξετάζω είναι πώς αυτές οι πράξεις αποκτούν κοινή, ελέγξιμη πορεία: ποιος υπέβαλε τι, ποιος το έλεγξε και πώς προέκυψε το ποσό. Μια έγκυρη συναλλαγή μπορεί να έχει λάθος υπολογισμό. Χρειάζεται επομένως να ελέγχουμε και την ταυτότητα και την επιχειρησιακή λογική.',
      ['Τελική έκθεση v88, εισαγωγή και ερευνητικά ερωτήματα'])
    for x,n,t,b,c in [(.66,'01 · Υποβολή','Ποιος υπέγραψε;','Ο γεωργός χρειάζεται να ελέγχει την υπογραφή της δικής του αίτησης.',BLUE),
       (4.77,'02 · Συνεργασία','Ποιος ελέγχει;','Οι φορείς χρειάζονται κοινή πορεία της αίτησης, με διακριτές αρμοδιότητες.',TEAL),
       (8.88,'03 · Πληρωμή','Γιατί αυτό το ποσό;','Ο υπολογισμός πρέπει να εξηγείται και να ελέγχεται ανεξάρτητα.',GOLD)]:
        panel(s,x,2.04,3.78,3.43,n,t,b,c,PALE if c!=GOLD else WARM)
    takeaway(s,'Ζητούμενο: από την προσωπική υπογραφή σε μια ελέγξιμη πληρωμή.')

    # 03 — Direct response to each need and the choice of a permissioned network.
    s=slide('Η ιδέα: κάθε πράξη έχει υπογραφή και διαδρομή', 'Η λύση που υλοποίησα',
      'Υλοποίησα μια εφαρμογή πάνω σε Hyperledger Fabric, ένα blockchain με γνωστούς συμμετέχοντες. Το ledger είναι το κοινό ημερολόγιο του δικτύου. Εκεί συνδέονται οι πράξεις και οι αποφάσεις. Το wallet υπογράφει για τον γεωργό, τα συμβόλαια εφαρμόζουν τους κανόνες και οι φορείς καταγράφουν τους δικούς τους ελέγχους. Η επιλογή του Fabric έχει νόημα επειδή οι οργανισμοί χρειάζονται κοινό ιστορικό και συμφωνημένους κανόνες επικύρωσης. Δεν αρκεί από μόνη της για να κάνει αληθή τα στοιχεία ενός μητρώου.',
      ['Τελική έκθεση v88, εισαγωγή, Κεφάλαια 3–6'])
    for i,(a,b,c) in enumerate([('Ο γεωργός υπογράφει','Wallet στη δική του συσκευή',BLUE),('Οι φορείς συνεργάζονται','Κοινό ledger και έλεγχοι ανά ρόλο',TEAL),('Το ποσό επαληθεύεται','Κανόνες στο chaincode και ανεξάρτητος υπολογισμός',GOLD)]):
        y=2.0+i*1.08
        text(s,.76,y,4.25,.47,a,22,c,True)
        line(s,5.11,y+.25,5.6,y+.25,c,arrow=True)
        text(s,5.88,y,6.64,.79,b,21)
        line(s,.76,y+.87,12.6,y+.87,LINE,.6)
    text(s,.76,5.52,11.8,.8,'Hyperledger Fabric: γνωστές ταυτότητες, κοινό ιστορικό,\nπολιτικές endorsement και επιλεκτική πρόσβαση σε δεδομένα.',19,BLUE)

    # 04 — Architecture is explicitly scoped to application responsibilities.
    s=slide('Από τις πύλες των φορέων στο κοινό ledger', 'Αρχιτεκτονική εφαρμογής',
      'Στην κορυφή βρίσκονται οι επτά πύλες. Ο γεωργός χρησιμοποιεί το wallet, ενώ οι υπάλληλοι συνδέονται στις θεσμικές πύλες μέσω Keycloak. Έξι connectors συνδέουν τις πύλες με το Fabric και τα εξωτερικά μητρώα. Κάθε connector χρησιμοποιεί τον peer του φορέα του, δηλαδή τον κόμβο που συμμετέχει στο δίκτυο. Τα μητρώα παραμένουν ξεχωριστά. Ο ΟΠΕΚΕΠΕ συντονίζει τη ροή, αλλά οι έλεγχοι καταγράφονται με την ταυτότητα του αρμόδιου φορέα. Το FarmersMSP παρέχει ταυτότητες πελάτη, χωρίς δικό του peer.',
      ['backends/internal/fabric/fabric.go','backends/internal/regclient/regclient.go','deploy/topology.conf','Τελική έκθεση v88, Κεφάλαιο 6'])
    node(s,.66,1.94,3.36,.9,'Γεωργός + wallet',size=20)
    node(s,4.27,1.94,4.45,.9,'6 θεσμικές πύλες + Keycloak',size=20)
    line(s,2.34,2.89,2.34,3.23,arrow=True); line(s,6.5,2.89,6.5,3.23,arrow=True)
    node(s,.66,3.28,8.06,1.03,'6 connectors','REST API · συμβάντα · συντονισμός ροής',fill=NAVY,accent=WHITE,size=23)
    node(s,9.25,3.28,3.41,1.03,'Εξωτερικά μητρώα','HTTP API → PostgreSQL',fill=WARM,accent=GOLD,size=18)
    line(s,8.78,3.8,9.18,3.8,GOLD,arrow=True)
    text(s,.89,4.48,7.63,.35,'Fabric Gateway → peer του αντίστοιχου φορέα',18,BLUE,True)
    line(s,4.69,4.92,4.69,5.13,arrow=True)
    node(s,.66,5.18,12,1.04,'policy-chaincode   ·   entitlement-chaincode   ·   subsidy-chaincode','Κανάλι subsidychannel · κοινό ledger',size=20)
    small(s,'ΟΠΕΚΕΠΕ · ΑΑΔΕ · Περιφέρεια · Υπουργείο · Τράπεζα · Παρατηρητής ΕΕ · γεωργοί (FarmersMSP)')

    # 05 — Chaincode is not used as a synonym for contract.
    s=slide('Τρεις ευθύνες, τρία chaincodes', 'Οι κανόνες της εφαρμογής',
      'Χώρισα την εφαρμογή σε τρία chaincodes, δηλαδή τρεις μονάδες εγκατάστασης, που περιέχουν συνολικά δεκαπέντε έξυπνα συμβόλαια. Το πρώτο κρατά την πολιτική. Το δεύτερο διαχειρίζεται τα δικαιώματα ενίσχυσης. Το τρίτο ακολουθεί την Ενιαία Αίτηση Ενίσχυσης, την ΕΑΕ, μέχρι την πληρωμή. Τα δικαιώματα δεν είναι η πληρωμή: είναι δεδομένα που χρησιμοποιεί ο υπολογισμός της ετήσιας αίτησης. Στην αξιολόγηση, το subsidy-chaincode διαβάζει την ενεργή πολιτική και τα διαθέσιμα δικαιώματα.',
      ['chaincodes/policy-chaincode/main.go','chaincodes/entitlement-chaincode/main.go','chaincodes/subsidy-chaincode/main.go'])
    for x,k,t,b,c in [(.66,'policy-chaincode','Ποιοι κανόνες ισχύουν;','Εκδόσεις πολιτικής\nΧρονική ισχύς\nΌρια και συντελεστές',BLUE),(4.77,'entitlement-chaincode','Ποια δικαιώματα έχει;','Εγγραφή γεωργού\nΈλεγχοι και κατανομή\nΈκδοση δικαιωμάτων',TEAL),(8.88,'subsidy-chaincode','Ποιο ποσό πληρώνεται;','Ετήσια ΕΑΕ\nΑξιολόγηση και απόφαση\nΕντολή πληρωμής',GOLD)]:
        panel(s,x,2.04,3.78,3.52,k,t,b,c,PALE if c!=GOLD else WARM,18)
    takeaway(s,'3 chaincodes · 15 έξυπνα συμβόλαια · μία συνδεδεμένη διαδικασία',size=20)

    # 06 — Wallet in context, with an authentic figure from the thesis.
    s=slide('Ο γεωργός υπογράφει με το δικό του κλειδί', 'Wallet · η βασική συνεισφορά',
      'Το wallet είναι η επέκταση του περιηγητή που κρατά το ιδιωτικό κλειδί. Αυτό είναι το self-custody στην εφαρμογή μου: ο γεωργός κατέχει και χρησιμοποιεί το δικό του κλειδί. Το ζεύγος ECDSA P-256 δημιουργείται τοπικά. Η αρχή πιστοποίησης εκδίδει το πιστοποιητικό της ταυτότητας FarmersMSP από το αίτημα πιστοποιητικού, χωρίς να πάρει το ιδιωτικό κλειδί. Το backend προετοιμάζει τις συναλλαγές και μεταφέρει τις υπογραφές. Στην κανονική λειτουργία, το ιδιωτικό κλειδί παραμένει στη συσκευή.',
      ['Τελική έκθεση v88, Σχήμα 12 και ενότητες 5.2–5.5','frontends/wallet-extension/src/crypto.js','frontends/wallet-extension/background.js'])
    picture(s,'wallet-popup.png',.88,1.9,4.1,4.76)
    text(s,5.39,2.04,6.98,.66,'Self-custody',34,BLUE,True)
    text(s,5.39,2.87,6.8,1.01,'Ο ίδιος ο γεωργός κατέχει\nκαι χρησιμοποιεί το ιδιωτικό του κλειδί.',24,INK)
    for y,t in [(4.19,'Κλειδί ECDSA P-256 μέσα στον browser.'),(4.87,'Πιστοποιητικό με ταυτότητα FarmersMSP.'),(5.55,'Στο backend επιστρέφει η υπογραφή.')]:
        rect(s,5.41,y+.10,.08,.30,GOLD)
        text(s,5.72,y,6.7,.62,t,19)
    small(s,'Αυθεντικό στιγμιότυπο της επέκτασης · δοκιμαστική ταυτότητα. Οι ετικέτες της εικόνας διατηρούνται ως είχαν.')

    # 07 — The original thesis figure, embedded byte-for-byte, not redrawn.
    s=slide('Πού τελειώνει η πύλη και πού αρχίζει το wallet', 'Wallet · αρχιτεκτονική της επέκτασης',
      'Εδώ φαίνεται η αρχιτεκτονική του wallet. Η πύλη και το inject.js βρίσκονται στο ίδιο περιβάλλον JavaScript. Το inject.js δηλώνει ότι η επέκταση είναι διαθέσιμη. Τα αιτήματα περνούν με postMessage στο content.js, που τρέχει σε απομονωμένο περιβάλλον, και από εκεί στον service worker. Εκεί γίνονται οι έλεγχοι και η υπογραφή. Το popup χειρίζεται τον κωδικό και το αντίγραφο ασφαλείας. Στην IndexedDB αποθηκεύεται κρυπτογραφημένο ιδιωτικό υλικό. Το διάγραμμα ξεχωρίζει τις ευθύνες· δεν σημαίνει ότι μια παραβιασμένη σελίδα παύει να αποτελεί απειλή.',
      ['Τελική έκθεση v88, Σχήμα 9, word/media/image12.png','frontends/wallet-extension/inject.js','frontends/wallet-extension/content.js','frontends/wallet-extension/background.js','frontends/wallet-extension/src/storage.js'])
    for i in [4,2,1]:
        sh=s.shapes[i]; sh._element.getparent().remove(sh._element)
    picture(s,'wallet-architecture-original.png',.30,.24,6.55,6.48)
    line(s,7.06,1.12,7.06,6.45,LINE,1)
    text(s,7.43,.90,4.94,.35,'WALLET · ΑΡΧΙΤΕΚΤΟΝΙΚΗ',12,GOLD,True)
    text(s,7.43,1.43,5.0,1.25,'Η πύλη ζητά.\nΤο wallet υπογράφει.',29,BLUE,True)
    for y,a,b in [(3.0,'Πύλη → content.js','Τα αιτήματα περνούν στο απομονωμένο περιβάλλον της επέκτασης.'),
                  (4.16,'Service worker','Ελέγχει τα δεδομένα και χρησιμοποιεί το κλειδί για την υπογραφή.'),
                  (5.32,'Τοπική αποθήκευση','Το ιδιωτικό υλικό αποθηκεύεται κρυπτογραφημένο στην IndexedDB.')]:
        text(s,7.43,y,5.0,.39,a,21,BLUE,True)
        text(s,7.43,y+.47,4.99,.67,b,17)
    small(s,'Αυτούσια εικόνα του Σχήματος 9 της πτυχιακής · η διευκρίνιση για την αποθήκευση ελέγχθηκε στον κώδικα.',y=6.78)

    # 08 — Source figure 17, condensed without changing participant/message direction.
    s=slide('Μία συναλλαγή περνά δύο φορές από το wallet', 'Wallet · κύκλος υπογεγραμμένης συναλλαγής',
      'Το δεύτερο διάγραμμα ακολουθεί μια υποβολή. Το backend ετοιμάζει το proposal με το πιστοποιητικό του γεωργού. Η πύλη το μεταφέρει στο wallet, όπου αποκωδικοποιείται και υπογράφεται. Έπειτα οι peers εκτελούν το συμβόλαιο και επιστρέφουν τις υπογραφές τους, τα endorsements. Το wallet υπογράφει ξανά, αυτή τη φορά το payload του envelope. Ακολουθούν η υποβολή, το ordering και η επικύρωση. Η πύλη ελέγχει την καταχωρισμένη κατάσταση. Οι δύο υπογραφές του γεωργού και τα endorsements των peers εξυπηρετούν διαφορετικούς σκοπούς.',
      ['Τελική έκθεση v88, Σχήμα 17, word/media/image20.png','backends/internal/fabric/offline.go','backends/opekepe/farmer_gateway.go','frontends/wallet-extension/background.js'])
    xs=[1.46,4.20,7.8,11.66]
    for x,t in zip(xs,['Πύλη','Wallet','Backend / Gateway','Fabric']):
        width=2.77 if t=='Backend / Gateway' else 2
        node(s,x-width/2,1.93,width,.66,t,fill=WARM if t=='Wallet' else PALE,size=16)
        line(s,x,2.64,x,6.10,LINE,1,dash=True)
    def seq(y,a,b,t,color=BLUE):
        line(s,xs[a],y,xs[b],y,color,1.6,arrow=True)
        text(s,min(xs[a],xs[b])+.1,y-.29,abs(xs[a]-xs[b])-.2,.28,t,14.5,color,align=PP_ALIGN.CENTER)
    seq(2.95,0,2,'Προετοιμασία proposal')
    seq(3.39,2,0,'Proposal bytes')
    seq(3.83,0,1,'Έλεγχος και υπογραφή')
    rect(s,3.58,3.88,1.24,.34,GOLD);text(s,3.60,3.91,1.20,.27,'Υπογραφή 1',11.5,WHITE,True,align=PP_ALIGN.CENTER)
    seq(4.38,1,2,'Υπογεγραμμένο proposal');seq(4.38,2,3,'Endorsement')
    seq(4.83,3,2,'Endorsed transaction');seq(4.83,2,1,'Payload envelope μέσω πύλης')
    rect(s,3.58,4.88,1.24,.34,GOLD);text(s,3.60,4.91,1.20,.27,'Υπογραφή 2',11.5,WHITE,True,align=PP_ALIGN.CENTER)
    seq(5.40,1,2,'Δεύτερη υπογραφή μέσω πύλης');seq(5.40,2,3,'Submit → order → validate')
    seq(5.99,2,0,'Ανάγνωση κατάστασης από την πύλη',TEAL)
    small(s,'Προσαρμογή του Σχήματος 17 της πτυχιακής · οι επιστροφές των υπογραφών περνούν από την πύλη.')

    # 09 — Actual code excerpt, automatically matched verbatim against source.
    s=slide('Το wallet διαβάζει τα bytes πριν υπογράψει', 'Wallet · έλεγχοι πριν από την υπογραφή',
      'Το να κρατάω το κλειδί τοπικά δεν αρκεί, αν υπογράφω χωρίς να εξετάζω τα δεδομένα. Γι’ αυτό το wallet διαβάζει το ίδιο το proposal. Ελέγχει το MSP, το πιστοποιητικό, τη συνάρτηση και το ΑΦΜ σε σχέση με την εγγεγραμμένη ταυτότητα. Εδώ φαίνεται ο πραγματικός έλεγχος του πιστοποιητικού. Ο αναγνώστης protobuf απορρίπτει επίσης διφορούμενα πεδία. Στη δεύτερη υπογραφή γίνεται έλεγχος του αναμενόμενου txId, όταν παρέχεται. Αυτό δεν ισοδυναμεί με πλήρη ανεξάρτητο έλεγχο όλου του περιεχομένου του envelope.',
      ['frontends/wallet-extension/background.js: handleSignFabric','frontends/wallet-extension/src/protobuf.js: singular'])
    for i,(n,t) in enumerate([('01','MSP δημιουργού'),('02','Πιστοποιητικό wallet'),('03','Συνάρτηση συμβολαίου'),('04','ΑΦΜ / ταυτότητα')]):
        x=.66+i*3.065
        rect(s,x,2.03,2.805,1.20,PALE,radius=True)
        text(s,x+.18,2.18,.38,.3,n,13,GOLD,True)
        text(s,x+.18,2.53,2.48,.64,t,16,BLUE,True)
    source=(ROOT/'frontends/wallet-extension/background.js').read_text()
    snippet="""if (normalisePEM(p.creatorCertPEM) !== normalisePEM(certData.pem)) {
  throw new Error('proposal creator is not this wallet — refusing to sign')
}"""
    assert snippet in '\n'.join(l[4:] if l.startswith('    ') else l for l in source.splitlines())
    rect(s,.66,3.39,12,1.61,NAVY,radius=True)
    text(s,.91,3.55,11.45,.24,'background.js  ·  handleSignFabric()',12,'B9D4E8',font=MONO)
    text(s,.91,4.04,11.42,.79,snippet,13.8,WHITE,font=MONO,spacing=1.2)
    text(s,.83,5.30,11.65,.8,'Ο parser απορρίπτει αμφίσημα protobuf πεδία.\nΗ υπογραφή παράγεται σε ECDSA / SHA-256 και μετατρέπεται σε DER με low-S.',19,BLUE)
    small(s,'Στη δεύτερη υπογραφή ελέγχεται το αναμενόμενο txId · δεν γίνεται πλήρης επαλήθευση του envelope.')

    # 10 — Key lifecycle and the cost of ownership.
    s=slide('Το self-custody χρειάζεται και ασφαλή ανάκτηση', 'Wallet · φύλαξη, χρήση, αντίγραφο ασφαλείας',
      'Το κλειδί αποθηκεύεται κρυπτογραφημένο με AES-GCM. Ο κωδικός χρησιμοποιείται μέσω PBKDF2 για την παραγωγή του κλειδιού κρυπτογράφησης. Όταν το wallet ξεκλειδώνει, το ιδιωτικό υλικό μένει προσωρινά στη μνήμη της συνεδρίας και αφαιρείται με το κλείδωμα. Ο χρήστης μπορεί να εξαγάγει κρυπτογραφημένο αντίγραφο με κλειδί και πιστοποιητικό, μέσα από την επέκταση. Άρα δεν λέω ότι το κλειδί είναι μη εξαγώγιμο. Η ευθύνη φύλαξης μεταφέρεται στον χρήστη, και μια παραβιασμένη συσκευή παραμένει εκτός προστασίας.',
      ['frontends/wallet-extension/src/keystore.js','frontends/wallet-extension/src/lock.js','frontends/wallet-extension/src/storage.js','frontends/wallet-extension/background.js'])
    for x,n,t,b,c in [(.66,'Στον δίσκο','Κρυπτογραφημένο','IndexedDB\nAES-GCM\nPBKDF2 / SHA-256\n600.000 επαναλήψεις',BLUE),(4.77,'Στη συνεδρία','Ξεκλείδωτο για χρήση','Προσωρινή μνήμη\nΑυτόματο κλείδωμα\nΑφαίρεση του κλειδιού\nαπό τη συνεδρία',TEAL),(8.88,'Στο αντίγραφο','Με επιλογή του χρήστη','Κλειδί + πιστοποιητικό\nΚρυπτογραφημένο JSON\nΕξαγωγή και επαναφορά\nμέσα στην επέκταση',GOLD)]:
        panel(s,x,2.04,3.78,3.66,n,t,b,c,PALE if c!=GOLD else WARM,17)
    text(s,.85,6.03,11.7,.53,'Η απώλεια κλειδιού και χρήσιμου αντιγράφου δεν λύνεται από το backend.',20,BLUE,True)

    # 11 — A small chart directly from measured values, not a general latency claim.
    s=slide('Το κόστος της υπογραφής μετρήθηκε στον browser', 'Wallet · πειραματική αξιολόγηση',
      'Μέτρησα την αποκωδικοποίηση, τους ελέγχους, την κρυπτογραφική υπογραφή και τη μετατροπή της υπογραφής σε μορφή που δέχεται το Fabric. Με το ίδιο δείγμα και χίλιες επαναλήψεις, η διάμεσος ήταν 0,075 χιλιοστά του δευτερολέπτου στη νεότερη μηχανή και 0,210 στην παλαιότερη. Αυτό δείχνει μικρό υπολογιστικό κόστος για το συγκεκριμένο δείγμα. Δεν μετρά την ολοκλήρωση της συναλλαγής στο δίκτυο, ούτε αποδεικνύει ότι ένας πραγματικός χρήστης χειρίζεται εύκολα το wallet. Η μελέτη χρηστικότητας παραμένει επόμενο βήμα.',
      ['docs/benchmarks/m7-signing-time/RESULTS.md','docs/benchmarks/m7-signing-time/data/desktop-chromium-summary.json','docs/benchmarks/m7-signing-time/data/oldpc-chromium-summary.json','Τελική έκθεση v88, ενότητα 9.12.2'])
    text(s,.84,2.02,7.1,.4,'Διάμεσος ανά κύκλο υπογραφής στον πελάτη',19,BLUE,True)
    for yy,label,value,c in [(2.91,'Ryzen 7 7735HS',.075,TEAL),(4.35,'Core i3-2100',.210,BLUE)]:
        text(s,.84,yy,3.49,.35,label,19)
        rect(s,.84,yy+.5,6.2*value/.25,.45,c)
        text(s,.98+6.2*value/.25,yy+.47,1.73,.44,f'{value:.3f}'.replace('.',',')+' ms',21,c,True)
    rect(s,9.17,2.08,3.49,3.58,PALE,radius=True)
    text(s,9.44,2.41,2.95,.76,'1.000',38,BLUE,True)
    text(s,9.44,3.16,2.85,.9,'επαναλήψεις\nανά μηχανή',20)
    text(s,9.44,4.47,2.83,.9,'Ίδιο δείγμα\nChromium / Web Crypto',16,GRAY)
    takeaway(s,'Μικρό κόστος υπογραφής στο συγκεκριμένο πείραμα.',size=21)
    small(s,'Αποκωδικοποίηση + έλεγχοι + ECDSA + DER · δεν περιλαμβάνονται ξεκλείδωμα, δίκτυο ή καταχώριση.')

    # 12 — Policy updates have versioned state and limited schema scope.
    s=slide('Αλλάζουν οι παράμετροι, χωρίς νέο chaincode', 'Πολιτική ως δεδομένα',
      'Η δεύτερη βασική επιλογή είναι να ξεχωρίζουν οι παράμετροι της πολιτικής από τον κώδικα που τις εφαρμόζει. Μια νέα έκδοση αποθηκεύεται στο ledger και γίνεται η ενεργή πολιτική. Το chaincode συνεχίζει να εκτελεί τους ίδιους κανόνες με νέες τιμές. Η αλλαγή απαιτεί endorsement από ΟΠΕΚΕΠΕ και Υπουργείο. Στο πείραμα έγιναν εξήντα μία μετρήσεις παραμέτρων χωρίς επανεγκατάσταση. Το όριο είναι συγκεκριμένο: μια εντελώς νέα λογική που δεν υποστηρίζει το σχήμα χρειάζεται αλλαγή κώδικα. Η πολιτική είναι ερευνητική, εμπνευσμένη από την ΚΑΠ.',
      ['chaincodes/policy-chaincode/contracts/policy_contract.go','Τελική έκθεση v88, ενότητες 4.3 και 9.12.1'])
    flow(s,[('Νέα έκδοση πολιτικής','όρια · τιμές · συντελεστές'),('POLICY::ACTIVE','ενεργή έκδοση στο ledger'),('Ίδιο chaincode','νέος υπολογισμός')],y=2.07,h=1.3)
    text(s,.83,3.86,5.72,.67,'61 μετρήσεις',34,TEAL,True)
    text(s,.83,4.62,5.72,.62,'0 επανεγκαταστάσεις',26,TEAL,True)
    text(s,7.1,3.99,5.26,1.11,'Η νέα έκδοση απαιτεί endorsement\nαπό ΟΠΕΚΕΠΕ και Υπουργείο.',21,BLUE,True)
    text(s,.83,5.55,11.7,.71,'Η ευελιξία αφορά όσα υποστηρίζει το σχήμα της πολιτικής.\nΝέος αλγόριθμος σημαίνει και αλλαγή κώδικα.',18)
    small(s,'Ελεγχόμενες δοκιμές Go με προσομοιωμένο stub · στο ζωντανό δίκτυο έγινε μόνο ανάγνωση.')

    # 13 — Public within the consortium is not the same as public on the internet.
    s=slide('Ποια δεδομένα μοιράζονται οι φορείς;', 'Ιδιωτικότητα · διαφορετική πρόσβαση ανά δεδομένο',
      'Η ιδιωτικότητα εξαρτάται από το σημείο αποθήκευσης. Η πολιτική, οι αιτήσεις και τα ποσά βρίσκονται στο κοινό world state του καναλιού. Οι λεπτομέρειες φορολογικού ελέγχου και ελέγχου γης γράφονται στις κατάλληλες ιδιωτικές συλλογές δεδομένων, τις PDC. Το IBAN μένει στο τραπεζικό μητρώο και το πτυχίο στο IPFS, με αναφορά στο ledger. Το κοινό state όμως περιλαμβάνει ΑΦΜ και δηλωμένα αγροτεμάχια. Επομένως μιλάω για επιλεκτική πρόσβαση, όχι για ανωνυμία. Από τις πέντε δηλωμένες PDC, τέσσερις έχουν διαδρομές εγγραφής.',
      ['Τελική έκθεση v88, ενότητες 4.9 και 9.12.3','chaincodes/subsidy-chaincode/collections_config.json','chaincodes/entitlement-chaincode/collections_config.json'])
    panel(s,.66,2.03,3.78,3.63,'Κοινό στο κανάλι','World state','Πολιτική · αίτηση · ποσά\nΑΦΜ / farmerId\nΔηλωμένα αγροτεμάχια',BLUE,PALE,18)
    panel(s,4.77,2.03,3.78,3.63,'Σε συγκεκριμένα μέλη','PDC','ΟΠΕΚΕΠΕ ↔ ΑΑΔΕ\nΟΠΕΚΕΠΕ ↔ Περιφέρεια\nΛεπτομέρειες ελέγχων',TEAL,GREEN,18)
    panel(s,8.88,2.03,3.78,3.63,'Εκτός ledger','Μητρώα / IPFS','IBAN → τραπεζικό μητρώο\nΠτυχίο → IPFS\nΑναφορά CID → ledger',GOLD,WARM,18)
    takeaway(s,'Επιλεκτική πρόσβαση στα δεδομένα ελέγχου, με κοινά αναγνωριστικά.',size=19)
    small(s,'Private Data Collection: ιδιωτική συλλογή δεδομένων · 5 δηλωμένες, 4 με εγγραφές · η bank PDC δεν χρησιμοποιείται.')

    # 14 — Guard, endorsement and selective SBE are intentionally separated.
    s=slide('Πάνω από 100.000 € χρειάζεται δεύτερος φορέας', 'Έλεγχος ρόλων και απόφασης',
      'Υπάρχουν τρία επίπεδα ελέγχου. Το συμβόλαιο ελέγχει ποιος καλεί τη μέθοδο. Η endorsement policy καθορίζει ποιοι peers πρέπει να υπογράψουν το αποτέλεσμα. Η state-based endorsement policy, ή SBE, μπορεί να ορίσει πρόσθετη απαίτηση για ένα συγκεκριμένο κλειδί. Όταν το ποσό ξεπεράσει τις εκατό χιλιάδες ευρώ, η αίτηση αποκτά πολιτική ΟΠΕΚΕΠΕ και Υπουργείου. Προηγείται η υπουργική απόφαση και ακολουθεί η συμβατή τελική απόφαση του ΟΠΕΚΕΠΕ. Αυτή η απαίτηση αφορά την κλιμακωμένη αίτηση· δεν είναι η γενική πολιτική όλων των συναλλαγών.',
      ['chaincodes/subsidy-chaincode/contracts/approval_contract.go','chaincodes/subsidy-chaincode/contracts/eligibility_contract.go','Τελική έκθεση v88, ενότητες 4.7 και 4.10'])
    flow(s,[('Έλεγχος ταυτότητας','ποιος καλεί τη μέθοδο'),('Endorsement policy','ποιοι peers υπογράφουν'),('SBE ανά κλειδί','ποιοι απαιτούνται εδώ')],y=2.05,h=1.12)
    text(s,.84,3.57,11.7,.61,'Τελικό ποσό > 100.000 €',30,GOLD,True)
    flow(s,[('1 · Κλείδωμα αίτησης','AND(ΟΠΕΚΕΠΕ, Υπουργείο)'),('2 · Υπουργείο','καταγράφει την απόφασή του'),('3 · ΟΠΕΚΕΠΕ','οριστικοποιεί την ίδια απόφαση')],y=4.43,h=1.19)
    small(s,'Γενική πολιτική subsidy-chaincode: OR · στην κλιμακωμένη αίτηση: AND · μετά την απόφαση γίνεται επαναφορά.')

    # 15 — Concrete amount, with units and explicit example assumptions.
    s=slide('Το ποσό βγαίνει από συγκεκριμένη σειρά κανόνων', 'Υπολογισμός ενίσχυσης',
      'Η σειρά του υπολογισμού έχει σημασία. Πρώτα ελέγχεται η επιλεξιμότητα και προκύπτει η βάση έκτασης. Η ποινή υπερδήλωσης εφαρμόζεται πριν από το όριο των δικαιωμάτων. Στη συνέχεια υπολογίζονται τα καθεστώτα ενίσχυσης. Στο καταγεγραμμένο παράδειγμα, χωρίς ποινή, πληρώνονται 482 εκτάρια για τη βασική ενίσχυση και 50 για την αναδιανεμητική. Το σύνολο είναι 103.720 ευρώ. Έτσι ενεργοποιείται η συμμετοχή του Υπουργείου. Οι εκατό χιλιάδες είναι κατώφλι κλιμάκωσης στη δοκιμαστική πολιτική, όχι κόφτης της βασικής ενίσχυσης.',
      ['Τελική έκθεση v88, ενότητα 4.12, Κεφάλαιο 8 και Παράρτημα Δ','chaincodes/subsidy-chaincode/contracts/eligibility_contract.go'])
    flow(s,[('Επιλεξιμότητα','και βάση έκτασης'),('Ποινή','υπερδήλωσης'),('Όριο','δικαιωμάτων'),('Καθεστώτα','και προσαυξήσεις')],y=2.02,h=1.09)
    text(s,.86,3.57,11.6,.47,'Πληρωτέα έκταση = min(βάση × (1 − ποινή), ενεργά δικαιώματα)',21,BLUE,True)
    rect(s,.66,4.37,12,1.28,WARM,radius=True)
    text(s,.9,4.63,11.52,.56,'482 × 210 €  +  50 × 50 €  =  103.720 €',32,GOLD,True,align=PP_ALIGN.CENTER)
    text(s,.88,5.97,11.65,.55,'Βασική ενίσχυση (BISS) + αναδιανεμητική ενίσχυση (CRISS)',19,BLUE)
    small(s,'Καταγεγραμμένο παράδειγμα: χωρίς ποινή, 482 ενεργά δικαιώματα · το κατώφλι κλιμάκωσης ελέγχει το τελικό ποσό.')

    # 16 — Research questions and measured answers, without method inflation.
    s=slide('Πέντε ερωτήματα, πέντε συγκεκριμένοι έλεγχοι', 'Τι επαληθεύτηκε',
      'Έλεγξα την υλοποίηση σε επίπεδο μονάδας, ολοκλήρωσης και ροών στις πύλες. Τα πειράματα απαντούν στα πέντε ερευνητικά ερωτήματα: αλλαγή πολιτικής, κόστος υπογραφής, πρόσβαση σε δεδομένα, ρόλοι και μεταβάσεις, ανεξάρτητος υπολογισμός ποσού. Οι τριάντα οκτώ έλεγχοι πρόσβασης και οι εκατόν εξήντα πέντε δοκιμές ρόλων συμφώνησαν με το αναμενόμενο στο πεδίο που εξετάστηκε. Στα ποσά υπήρχαν δεκαπέντε συμφωνίες στις δεκαεπτά περιπτώσεις. Αυτά είναι αποτελέσματα της καταγεγραμμένης αξιολόγησης, όχι νέες μετρήσεις της σημερινής εκτέλεσης.',
      ['Τελική έκθεση v88, ενότητες 9.12.1–9.12.5, Σχήματα 84–88'])
    rows=[('ΕΕ-1','Αλλαγή παραμέτρων πολιτικής','61 / 0','μετρήσεις / επανεγκαταστάσεις'),('ΕΕ-2','Κόστος υπογραφής στον browser','0,075 ms','διάμεσος στη μηχανή αναφοράς'),('ΕΕ-3','Πρόσβαση στα ιδιωτικά δεδομένα','38 / 38','έλεγχοι με το αναμενόμενο αποτέλεσμα'),('ΕΕ-4','Ρόλοι και επιτρεπτές μεταβάσεις','165 / 165','δοκιμές με το αναμενόμενο αποτέλεσμα'),('ΕΕ-5','Ανεξάρτητη επαλήθευση ποσού','15 / 17','συμφωνίες · δύο διαφορετικές αποκλίσεις')]
    for i,(n,label,value,detail) in enumerate(rows):
        y=1.99+i*.80
        if i%2==0: rect(s,.66,y-.03,12,.73,WARM if i==4 else PALE,radius=True)
        text(s,.86,y+.12,.76,.3,n,14,GOLD,True)
        text(s,1.88,y+.1,4.34,.5,label,18,BLUE,True)
        text(s,6.68,y+.06,2.12,.5,value,23,TEAL if i<4 else GOLD,True)
        text(s,9.00,y+.09,3.37,.52,detail,13.5,GRAY)
    small(s,'Δίκτυο ανάπτυξης και ελεγχόμενα πειράματα · το πεδίο κάθε μέτρησης είναι διαφορετικό.')

    # 17 — Explanatory comparison, not a false pass rate for correctness.
    s=slide('Οι δύο αποκλίσεις έδειξαν τι χρειαζόταν έλεγχο', 'Ανεξάρτητη επαλήθευση ποσού',
      'Οι δύο αποκλίσεις δεν έχουν την ίδια αιτία. Στην πρώτη, τα 10,3 δηλωμένα εκτάρια έναντι 10 επαληθευμένων δίνουν μαθηματικά τρία τοις εκατό. Η κινητή υποδιαστολή δίνει λίγο περισσότερο και ενεργοποιεί ποινή. Στη δεύτερη, ο ανεξάρτητος υπολογισμός ερμήνευσε ένα πεδίο ως όριο πληρωμής, ενώ η υλοποίηση δεν το εφαρμόζει έτσι στη βασική ενίσχυση. Το πρώτο χρειάζεται αριθμητική διόρθωση και δοκιμή ορίου. Το δεύτερο χρειάζεται ενιαία, σαφή προδιαγραφή. Αυτός ήταν ο σκοπός του δεύτερου υπολογισμού: να φανερώσει διαφορές.',
      ['Τελική έκθεση v88, ενότητα 9.12.5 και Σχήμα 88'])
    panel(s,.66,2.02,5.86,3.80,'Αριθμητική απόκλιση','Το όριο του 3%','10,3 δηλωμένα / 10 επαληθευμένα ha\n\n0,030000000000000072 > 0,03\n\n1.050 € αντί 2.100 €',RED,'FCF0EE',18)
    panel(s,6.8,2.02,5.86,3.80,'Διαφορετική ερμηνεία','Το ανώτατο ποσό του BISS','Ίδια δεδομένα, άλλη ανάγνωση\nτου πεδίου ορίου της πολιτικής.\n\n125.000 € αντί 151.000 €',GOLD,WARM,18)
    text(s,.84,6.08,11.7,.52,'Αριθμητική στα όρια + σαφής προδιαγραφή + ανεξάρτητος έλεγχος.',20,BLUE,True)

    # 18 — Specific limits, connected to practical next steps.
    s=slide('Τι μένει πριν από πραγματική χρήση', 'Όρια και επόμενα βήματα',
      'Η εφαρμογή είναι ερευνητικό σύστημα. Τα μητρώα και η τραπεζική εκτέλεση είναι πειραματικά. Για πραγματική χρήση χρειάζονται παραγωγικές διασυνδέσεις και επαλήθευση των δεδομένων εισόδου. Χρειάζεται επίσης αυστηρότερη εξουσιοδότηση σε γνωστά σημεία, όπως η IssueEntitlements που δεν έχει έλεγχο MSP μέσα στη μέθοδο. Στο wallet θα ενίσχυα τον έλεγχο του τελικού payload και την επιβεβαίωση της πράξης μέσα στην επέκταση. Θα δοκίμαζα επίσης τη διαδικασία ανάκτησης με πραγματικούς χρήστες. Αυτά ορίζουν την επόμενη έκδοση της εφαρμογής.',
      ['Τελική έκθεση v88, ενότητες 5.9–5.11 και 10.3','chaincodes/entitlement-chaincode/contracts/entitlement_issuance_contract.go','frontends/wallet-extension/background.js'])
    rows=[('Διασυνδέσεις','Πειραματικά μητρώα και πληρωμές','Πραγματικές υπηρεσίες και αξιόπιστα δεδομένα'),('Εξουσιοδότηση','IssueEntitlements χωρίς MSP guard','Αυστηρότεροι έλεγχοι μέσα στο συμβόλαιο'),('Wallet','Περιορισμένος έλεγχος του envelope','Έλεγχος περιεχομένου και επιβεβαίωση πράξης'),('Χρήση από πολίτες','Χωρίς μελέτη χρηστικότητας','Δοκιμές υποβολής, κλειδώματος και ανάκτησης')]
    for i,(a,b,c) in enumerate(rows):
        y=2.02+i*1.02
        text(s,.79,y,2.7,.45,a,21,BLUE,True)
        text(s,3.58,y,8.71,.38,b,18)
        text(s,3.58,y+.44,8.71,.40,'Επόμενο βήμα: '+c,16,TEAL)
        line(s,.79,y+.91,12.56,y+.91,LINE,.7)

    # 19 — Original technology poster, with the TypeScript label clarified separately.
    s=slide('Η δική μου συνεισφορά είναι η εφαρμογή', 'Υλοποίηση και τεχνολογίες',
      'Το δικό μου αντικείμενο είναι το επίπεδο εφαρμογής: τα τρία chaincodes, οι έξι connectors, οι επτά πύλες, το wallet και οι έλεγχοι. Τα chaincodes και τα backends είναι σε Go. Οι πύλες χρησιμοποιούν React και TypeScript, ενώ το wallet είναι σε JavaScript με Web Crypto. Το Keycloak καλύπτει τις θεσμικές συνδέσεις, η PostgreSQL τα πειραματικά μητρώα και το IPFS τα έγγραφα. Η υποδομή του δικτύου, το WireGuard και η αξιολόγηση της συναίνεσης αποτελούν το Μέρος Α της Αναστασίας Ζέρβα.',
      ['Τελική έκθεση v88, Παράρτημα Ζ΄, Σχήμα Ζ.1, word/media/image79.png','chaincodes/','backends/','frontends/','external/','Τελική έκθεση v88, οριοθέτηση Μέρους Α/Β'])
    for i in [4,2,1]:
        sh=s.shapes[i]; sh._element.getparent().remove(sh._element)
    picture(s,'technology-poster-original.png',.28,.30,8.75,6.18)
    text(s,9.38,1.32,3.22,.83,'Η εφαρμογή\nπου υλοποίησα',25,BLUE,True)
    text(s,9.38,2.45,3.17,.90,'3 chaincodes · 6 connectors\n7 πύλες · wallet',18)
    rect(s,9.29,3.59,3.47,1.60,WARM,radius=True)
    text(s,9.48,3.76,3.08,.32,'Διευκρίνιση για το wallet',16,GOLD,True)
    text(s,9.48,4.24,3.02,.74,'JavaScript / Web Crypto.\nTypeScript στις πύλες.',17)
    text(s,9.38,5.48,3.18,1.00,'Μέρος Α · Αναστασία Ζέρβα\nΥποδομή δικτύου και\nαξιολόγηση συναίνεσης.',14,GRAY)
    small(s,'Αυθεντική αφίσα από το Παράρτημα Ζ΄ · Σχήμα Ζ.1. Η διευκρίνιση δεξιά διορθώνει τη λεζάντα του TypeScript.',y=6.78)

    # 20 — A real screen doubles as a truthful fallback without extra hidden slides.
    s=slide('Μια αίτηση πάνω από το όριο: απόφαση και πληρωμή', 'Η εφαρμογή στην πράξη · Θεοδώρα Τσιώνη',
      'Εδώ είναι το καταγεγραμμένο παράδειγμα της Θεοδώρας Τσιώνη. Το ποσό είναι 103.720 ευρώ, πάνω από το όριο των 100.000 ευρώ της δοκιμαστικής πολιτικής. Γι’ αυτό η αίτηση κλιμακώθηκε στο Υπουργείο. Αριστερά φαίνεται η υπουργική έγκριση και δεξιά η τελική επιβεβαίωση εκτέλεσης από την τράπεζα, για την ίδια αίτηση και το ίδιο ποσό. Δεν πρόκειται για εκκρεμή κλιμάκωση: έχει προηγηθεί η απόφαση. Τα στιγμιότυπα προέρχονται από την πτυχιακή και η πληρωμή είναι πειραματική, χωρίς πραγματική μεταφορά χρημάτων. Στην εφαρμογή μπορούμε να ακολουθήσουμε τη ροή από την υπογραφή του wallet έως την καταγραφή της πληρωμής.',
      ['Τελική έκθεση v88, ενότητες 8.4–8.5, Σχήματα 60 και 64','word/media/image33.png','word/media/image54.png'])
    text(s,.77,1.91,7.10,.50,'103.720 € > 100.000 €',28,GOLD,True)
    text(s,.77,2.52,7.10,.47,'Κλιμάκωση → υπουργική έγκριση → πληρωμή',19,BLUE,True)
    picture(s,'demo-ministry-decision.png',.66,3.09,7.17,3.53)
    # Native PPTX crop removes only the blurred surroundings, not the modal.
    pic=s.shapes.add_picture(str(ASSETS/'demo-payment-confirmation.png'),Inches(8.29),Inches(1.88),Inches(4.25),Inches(5.14))
    pic.crop_left=384/1440; pic.crop_right=384/1440
    pic.crop_top=45/900; pic.crop_bottom=45/900
    text(s,.66,6.67,7.38,.38,'Σχήματα 60 και 64 της πτυχιακής · αποθηκευμένο παράδειγμα.\nΠειραματική πληρωμή, χωρίς μεταφορά πραγματικών χρημάτων.',10.5,GRAY)

    # 21 — Return to the problem, not to chapters in a report.
    s=slide('Η προσωπική υπογραφή συνδέεται με όλη τη διαδικασία', 'Τι κρατάμε',
      'Η βασική συνεισφορά είναι ότι η υπογραφή του γεωργού συνδέεται με μια διαδικασία που μπορεί να ελεγχθεί μέχρι την πληρωμή. Το wallet κρατά το κλειδί στην πλευρά του χρήστη, η πολιτική αλλάζει ως δεδομένο μέσα στα όρια του σχήματός της και οι φορείς καταγράφουν τις πράξεις τους με διακριτούς ρόλους. Οι μετρήσεις δείχνουν τι λειτουργεί και οι αποκλίσεις δείχνουν τι χρειάζεται βελτίωση. Η ιδέα που θέλω να μείνει είναι αυτή η σύνδεση: ποιος υπέβαλε, ποιος αποφάσισε και πώς βγήκε το ποσό.',
      ['Τελική έκθεση v88, Κεφάλαιο 10'])
    for yy,n,a,b,c in [(2.11,'01','Προσωπική υπογραφή','Το wallet κρατά το κλειδί στην πλευρά του γεωργού.',GOLD),(3.37,'02','Κανόνες που ελέγχονται','Η πολιτική και ο υπολογισμός έχουν συγκεκριμένο πεδίο ισχύος.',BLUE),(4.63,'03','Κοινή πορεία της αίτησης','Οι πράξεις των φορέων συνδέονται μέχρι την πληρωμή.',TEAL)]:
        text(s,.85,yy,.76,.65,n,32,c,True)
        text(s,1.95,yy,10.4,.52,a,25,c,True)
        text(s,1.95,yy+.63,10.4,.54,b,20)
    takeaway(s,'Ποιος υπέβαλε. Ποιος αποφάσισε. Πώς προέκυψε το ποσό.',y=6.11,size=22)

    # 22 — No timing labels or appendix; exactly 22 slides total.
    s=slide('Ευχαριστώ', 'Ερωτήσεις και συζήτηση',
      'Σας ευχαριστώ. Είμαι στη διάθεσή σας για ερωτήσεις.',
      ['https://github.com/ananaaa8888-svg/OPEKEPE-HLF'])
    text(s,.84,2.21,8.26,.76,'Κωνσταντίνος Παπαδογιάννης',32,BLUE,True)
    text(s,.84,3.12,7.6,.94,'Ανάπτυξη dApp και Έξυπνων Συμβολαίων\nΧαροκόπειο Πανεπιστήμιο',23)
    picture(s,'github-qr.png',9.32,2.38,2.8,2.8)
    text(s,9.15,5.44,3.18,.37,'Πηγαίος κώδικας',19,BLUE,True,align=PP_ALIGN.CENTER)
    url='https://github.com/ananaaa8888-svg/OPEKEPE-HLF'
    tb=text(s,.84,5.89,11.7,.51,url,20,BLUE)
    tb.text_frame.paragraphs[0].runs[0].hyperlink.address=url
    assert len(P.slides)==22
    P.save(HERE / (STEM+'.pptx'))
    notes='# Σημειώσεις ομιλητή — v4\n\nΦυσικός λόγος για πρόβα. Οι σημειώσεις δεν εμφανίζονται στην προβολή.\n\n'
    notes+='\n\n'.join(f"## {m['slide']:02d} · {m['title'] or 'Τίτλος'}\n\n{m['notes']}" for m in META)+'\n'
    (HERE/'SPEAKER_NOTES.md').write_text(notes)
    (HERE/'sources.json').write_text(json.dumps(META,ensure_ascii=False,indent=2)+'\n')
    word_count=sum(len(re.findall(r'\S+',m['notes'])) for m in META)
    print(json.dumps({'slides':len(P.slides),'spoken_words':word_count,'pptx':str(HERE/(STEM+'.pptx'))},ensure_ascii=False))

if __name__=='__main__': build()
