"""Build the 20-minute HUA defense deck; only writes its own output directory."""
from pathlib import Path
from io import BytesIO
import json
from pptx import Presentation
from pptx.util import Inches, Pt
from pptx.dml.color import RGBColor
from pptx.enum.shapes import MSO_SHAPE, MSO_CONNECTOR
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
from pptx.oxml.xmlchemy import OxmlElement

ROOT = Path(__file__).resolve().parents[2]
OUT = Path(__file__).parent / 'defense-20min'
ASSETS = Path('/home/papadooo/Documents/Πτυχιακή/build-presentation/assets')
OLD = Path('/home/papadooo/Documents/Πτυχιακή/Παρουσίαση Μέρους Β - Παπαδογιάννης (v2 - υπεράσπιση).pptx')
URL = 'https://github.com/ananaaa8888-svg/OPEKEPE-HLF'
P = Presentation()
P.slide_width, P.slide_height = Inches(13.333), Inches(7.5)
BLUE, GOLD, INK, GRAY = '2F5D8A', 'C9821B', '1B1B1F', '6B6B73'
PALE, TEAL, RED, WHITE = 'EEF3F8', '2A7F7A', 'B3352C', 'FFFFFF'
FOOTER = 'Ανάπτυξη dApp και Έξυπνων Συμβολαίων / Κωνσταντίνος Παπαδογιάννης'
DATA=[]

def box(s,x,y,w,h,fill=PALE,line=None,radius=False):
    sh=s.shapes.add_shape(MSO_SHAPE.ROUNDED_RECTANGLE if radius else MSO_SHAPE.RECTANGLE, Inches(x),Inches(y),Inches(w),Inches(h))
    sh.fill.solid(); sh.fill.fore_color.rgb=RGBColor.from_string(fill)
    if line: sh.line.color.rgb=RGBColor.from_string(line)
    else: sh.line.fill.background()
    if radius: sh.adjustments[0]=0.09
    sh._element.spPr.append(OxmlElement('a:effectLst'))
    return sh

def text(s,x,y,w,h,t,size=22,color=INK,bold=False,align=None):
    sh=s.shapes.add_textbox(Inches(x),Inches(y),Inches(w),Inches(h))
    tf=sh.text_frame; tf.word_wrap=True
    tf.margin_left=tf.margin_right=tf.margin_top=tf.margin_bottom=0
    for i,line in enumerate(t.split('\n')):
        p=tf.paragraphs[0] if i==0 else tf.add_paragraph()
        p.space_after=Pt(5); p.line_spacing=1.08
        if align is not None: p.alignment=align
        r=p.add_run(); r.text=line; r.font.name='Calibri'; r.font.size=Pt(size)
        r.font.bold=bold; r.font.color.rgb=RGBColor.from_string(color)
    return sh

def pic(s,path,x,y,w,h):
    from PIL import Image
    data=BytesIO(path) if isinstance(path,bytes) else str(path)
    im=Image.open(data); iw,ih=im.size
    k=min(w/iw,h/ih); nw,nh=iw*k,ih*k
    if isinstance(path,bytes): data=BytesIO(path)
    return s.shapes.add_picture(data,Inches(x+(w-nw)/2),Inches(y+(h-nh)/2),width=Inches(nw),height=Inches(nh))

def arrow(s,x1,y1,x2,y2,color=BLUE):
    sh=s.shapes.add_connector(MSO_CONNECTOR.STRAIGHT, Inches(x1),Inches(y1),Inches(x2),Inches(y2))
    sh.line.color.rgb=RGBColor.from_string(color); sh.line.width=Pt(1.7)
    end=OxmlElement('a:tailEnd'); end.set('type','triangle'); sh._element.spPr.get_or_add_ln().append(end)

def card(s,x,y,w,h,kicker,title,body='',accent=BLUE):
    box(s,x,y,w,h,PALE if accent==BLUE else 'FBF3E3' if accent==GOLD else 'EDF5F2',radius=True)
    box(s,x,y,.045,h,accent)
    text(s,x+.2,y+.18,w-.4,.3,kicker,12,accent,True)
    text(s,x+.2,y+.65,w-.4,1.05,title,27,accent,True)
    if body: text(s,x+.2,y+1.85,w-.4,h-1.95,body,20)

def banner(s,t,y=5.98,color=BLUE):
    box(s,.7,y,11.93,.52,color)
    text(s,.9,y+.10,11.5,.35,t,18,WHITE,True)

def new(title,section,seconds=0,notes='',evidence='',backup=False):
    s=P.slides.add_slide(P.slide_layouts[6]); n=len(P.slides)
    label=f'A{n-18:02}' if backup else f'{n:02}'
    s.background.fill.solid(); s.background.fill.fore_color.rgb=RGBColor.from_string(WHITE)
    if backup: s._element.set('show','0')
    text(s,.7,.18,10.8,.24,section.upper(),11,GOLD,True)
    text(s,.7,.47,11.05,.87,title,24 if len(title)>43 else 28,BLUE,True)
    pic(s,ASSETS/'hua-seal.png',12.03,.29,.6,.68)
    box(s,.7,1.38,11.93,.018,BLUE)
    text(s,.7,6.98,10.8,.24,FOOTER,10,GRAY)
    text(s,11.45,6.97,1.18,.26,label,11,GRAY,align=PP_ALIGN.RIGHT)
    if evidence: text(s,.7,6.67,11.9,.22,evidence.split(' | ')[0],10,GRAY)
    DATA.append(dict(number=label,title=title,seconds=seconds,notes=notes,evidence=evidence,backup=backup))
    s.notes_slide.notes_text_frame.text=f'{label} · {seconds} sec\n\n{notes}\n\nΤΕΚΜΗΡΙΑ: {evidence}'
    return s

def row(s,y,num,title,body,color=BLUE):
    text(s,.78,y,.73,.45,num,18,color,True)
    text(s,1.65,y,4.35,.73,title,21,color,True)
    text(s,6.2,y,6.2,.65,body,20)
    box(s,.78,y+.77,11.65,.012,'DFE5EB')

def build():
    s=new('','Πτυχιακή εργασία · Μέρος Β',20,
      'Καλησπέρα σας. Η εργασία μου αφορά την εφαρμογή που συνδέει τον γεωργό, τα έξυπνα συμβόλαια και τους φορείς διαχείρισης ενισχύσεων. Θα εστιάσω σε δύο συνεισφορές: την υπογραφή από το wallet του γεωργού και την πολιτική ως δεδομένο στο ledger. Στο τέλος θα δείξω την εφαρμογή ζωντανά.',
      'Τελική έκθεση · τίτλος και εισαγωγή, σ. 1–30')
    # Cover retains the original seal, institutional palette and centered identity.
    for sh in list(s.shapes)[:4]:
        sh._element.getparent().remove(sh._element)
    pic(s,ASSETS/'hua-seal.png',5.97,.52,1.4,1.4)
    text(s,.8,2.0,11.73,.4,'ΧΑΡΟΚΟΠΕΙΟ ΠΑΝΕΠΙΣΤΗΜΙΟ',24,BLUE,True,PP_ALIGN.CENTER)
    text(s,.8,2.48,11.73,.5,'Σχολή Ψηφιακής Τεχνολογίας · Τμήμα Πληροφορικής και Τηλεματικής',16,GRAY,align=PP_ALIGN.CENTER)
    text(s,.95,3.2,11.43,1.38,'Ανάπτυξη Αποκεντρωμένης Εφαρμογής (dApp)\nκαι Έξυπνων Συμβολαίων για την Ψηφιακή\nΥποβολή και Διαχείριση Επιδοτήσεων',27,INK,True,PP_ALIGN.CENTER)
    text(s,.7,4.9,11.93,.45,'Κωνσταντίνος Παπαδογιάννης',26,BLUE,True,PP_ALIGN.CENTER)
    text(s,.9,5.54,11.53,.83,'Επιβλέπων: Ανάργυρος Τσαδήμας\nΕξεταστική επιτροπή: Ανάργυρος Τσαδήμας · Βασίλειος Δαλάκας · Γεώργιος Κουσιουρής\nΑθήνα, 2026',16,GRAY,align=PP_ALIGN.CENTER)

    s=new('Το λάθος ποσό μπορεί να περάσει ως επιτυχία','01 · Το πρόβλημα',50,
      'Το κρίσιμο σφάλμα εδώ είναι μια πληρωμή που φαίνεται έγκυρη, αλλά έχει λάθος ποσό. Η εργασία εξετάζει τρεις εντάσεις: ποιος ελέγχει την υπογραφή, ποιος βλέπει ποια δεδομένα και με ποιους κανόνες προκύπτει η ενίσχυση. Χρειάζεται η δήλωση του πολίτη, οι ανεξάρτητοι έλεγχοι και η πολιτική να συνδέονται σε ελέγξιμη ακολουθία. Το ledger κρατά αυτή την ακολουθία· ο υπολογισμός εξακολουθεί να χρειάζεται επαλήθευση.',
      'Έκθεση · εισαγωγή, σ. 21–25')
    for x,label,body in [(0.7,'Υπογραφή','Ο γεωργός ελέγχει\nτο δικό του κλειδί'),(4.8,'Ορατότητα','Κάθε φορέας χρειάζεται\nδιαφορετικά δεδομένα'),(8.9,'Ορθό ποσό','Οι κανόνες και το αποτέλεσμα\nπρέπει να ελέγχονται')]:
        card(s,x,2.0,3.73,3.25,'Η ΑΠΑΙΤΗΣΗ',label,body)
    banner(s,'Μια έγκυρη συναλλαγή χρειάζεται και σωστή επιχειρησιακή λογική.')

    s=new('Πέντε ερωτήματα — πέντε ελέγξιμες ιδιότητες','01 · Ερευνητικό πεδίο',40,
      'Τα ερευνητικά ερωτήματα ορίζουν τι θα κρίνουμε: αλλάζει η πολιτική χωρίς νέα έκδοση chaincode; υπογράφει ο γεωργός από τον browser; απομονώνονται τα ιδιωτικά δεδομένα; επιβάλλονται ρόλοι και μεταβάσεις; συμφωνεί ένας δεύτερος, ανεξάρτητος υπολογισμός; Θα επιστρέψω στα ίδια πέντε ερωτήματα όταν παρουσιάσω τα αποτελέσματα.',
      'Έκθεση · ερευνητικά ερωτήματα, σ. 24–25')
    for i,(a,b) in enumerate([('Policy-as-data','Παράμετροι ως versioned ledger data'),('Self-custody','Υπογραφή στον browser και μετρημένο κόστος'),('Selective privacy','Πρόσβαση στις ενεργές ιδιωτικές ροές'),('Authorization','Ρόλοι και επιτρεπτές μεταβάσεις'),('Amount verification','Ανεξάρτητη επαλήθευση του ποσού')]): row(s,1.75+i*.88,f'ΕΕ-{i+1}',a,b)

    s=new('Η εφαρμογή συνδέει φορείς, μητρώα και κοινό ledger','02 · Αρχιτεκτονική',65,
      'Ξεκινώ από πάνω: ο γεωργός έχει πύλη και wallet, οι υπάλληλοι έχουν πύλες με Keycloak. Οι έξι connectors εκθέτουν τα API και αντιδρούν στα συμβάντα. Ο καθένας συνδέεται στο δικό του μητρώο μέσω HTTP και στο Fabric μέσω Gateway. Το μητρώο γνωρίζει τη δική του βάση, ο connector γνωρίζει το Fabric. Στο κανάλι ζουν τα τρία chaincodes. Ο ΟΠΕΚΕΠΕ συντονίζει τη ροή, αλλά οι άλλοι φορείς καταγράφουν τους ελέγχους με τις δικές τους ταυτότητες. Το FarmersMSP είναι client-only.',
      'Έκθεση · §§4.1, 6.1–6.3, 6.11 | backends/internal/fabric/fabric.go; backends/internal/regclient/regclient.go; backends/opekepe/orchestrator.go')
    box(s,.7,1.85,11.93,.76,PALE); text(s,.95,2.04,11.4,.4,'Γεωργός + wallet                         Θεσμικές πύλες + Keycloak',23,BLUE,True)
    arrow(s,4.6,2.64,4.6,3.03)
    box(s,.7,3.08,7.9,.87,BLUE);text(s,.95,3.25,7.4,.55,'6 connectors · REST · events · orchestration',22,WHITE,True)
    box(s,9.15,3.08,3.48,1.1,PALE);text(s,9.35,3.27,3.1,.75,'Εξωτερικά μητρώα\nHTTP → PostgreSQL',19,BLUE,True)
    arrow(s,8.61,3.6,9.1,3.6)
    text(s,1.0,4.13,7.4,.32,'Fabric Gateway · ανά φορέα σύνδεση στον peer του',17,GRAY)
    arrow(s,4.6,4.55,4.6,4.88)
    box(s,.7,4.96,11.93,1.18,PALE);text(s,.95,5.14,11.4,.5,'policy-chaincode     /     entitlement-chaincode     /     subsidy-chaincode',22,BLUE,True)
    text(s,.95,5.74,11.1,.3,'subsidychannel · OPEKEPE · AADE · Regional · Ministry · Bank · EU Observer · FarmersMSP',14,GRAY)

    s=new('Τρία chaincodes χωρίζουν κανόνες, δικαιώματα, αίτηση','02 · Διαχωρισμός ευθυνών',45,
      'Το policy-chaincode απαντά ποιοι κανόνες ισχύουν. Το entitlement-chaincode διαχειρίζεται την εγγραφή και τα δικαιώματα ανά περίοδο. Το subsidy-chaincode διαχειρίζεται την ετήσια αίτηση, από τον έλεγχο ως την πληρωμή. Στην αξιολόγηση, το subsidy διαβάζει την ενεργή πολιτική και το σύνολο δικαιωμάτων με cross-chaincode queries. Έτσι αλλάζουν οι παράμετροι της πολιτικής χωρίς να συγχέονται με την κατάσταση της αίτησης.',
      'Έκθεση · §§4.1–4.5 | chaincodes/*-chaincode/main.go; chaincodes/subsidy-chaincode/contracts/helpers.go')
    for x,k,t,b in [(.7,'POLICY','Ποιοι κανόνες;','Εκδόσεις πολιτικής\nΕνεργή έκδοση\nΧρονική ισχύς'),(4.8,'ENTITLEMENT','Ποια δικαιώματα;','Εγγραφή · καμπάνια\nΈλεγχοι · κατανομή\nΈκδοση ανά περίοδο'),(8.9,'SUBSIDY','Ποιο πληρωτέο;','Ετήσια ΕΑΕ\nΑξιολόγηση · απόφαση\nΕντολή πληρωμής')]: card(s,x,1.9,3.73,3.9,k,t,b)
    banner(s,'Η ΕΑΕ αξιολογείται με την ενεργή πολιτική και τα εκδοθέντα δικαιώματα.')

    s=new('Το wallet κρατά το κλειδί στην πλευρά του γεωργού','03 · Hero 1 — Self-custody',80,
      'Η πύλη επικοινωνεί με την επέκταση μέσω μηνυμάτων. Το content script βρίσκεται σε isolated world και ο service worker χειρίζεται το κλειδί. Το ιδιωτικό υλικό αποθηκεύεται κρυπτογραφημένο τοπικά και ξεκλειδώνεται μέσα στην επέκταση. Το backend παραλαμβάνει CSR, πιστοποιητικό και υπογραφές· δεν παραλαμβάνει το ιδιωτικό κλειδί. Κατά την κανονική λειτουργία το ιδιωτικό κλειδί δεν εγκαταλείπει τη συσκευή. Υπάρχει μόνο ρητή, κρυπτογραφημένη λειτουργία backup/export από τον ίδιο τον χρήστη. Αυτό είναι self-custody, με ευθύνη ασφαλούς φύλαξης και ανάκτησης για τον πολίτη.',
      'Έκθεση · §§5.2–5.5, 5.9–5.11 | frontends/wallet-extension/background.js; src/storage.js; src/keystore.js; backends/opekepe/farmer_gateway.go')
    box(s,.7,1.85,8.25,3.65,PALE,BLUE,radius=True)
    text(s,.95,2.02,7.7,.32,'ΣΥΣΚΕΥΗ ΓΕΩΡΓΟΥ · ΟΡΙΟ ΦΥΛΑΞΗΣ ΚΛΕΙΔΙΟΥ',14,BLUE,True)
    for x,w,title,body in [(1.0,1.7,'Πύλη','page / inject'),(3.2,2.0,'Content script','isolated world'),(5.7,2.8,'Service worker','crypto + έλεγχοι')]:
        box(s,x,2.8,w,1.0,WHITE);text(s,x+.12,2.95,w-.24,.4,title,16,BLUE,True);text(s,x+.12,3.45,w-.24,.3,body,12,GRAY)
    arrow(s,2.75,3.3,3.15,3.3);arrow(s,5.25,3.3,5.65,3.3)
    box(s,5.7,4.32,2.8,.72,BLUE);text(s,5.85,4.49,2.5,.4,'Key · IndexedDB',18,WHITE,True)
    arrow(s,7.1,3.85,7.1,4.27)
    box(s,9.7,2.8,2.93,2.15,'FBF3E3');text(s,9.9,3.0,2.5,.5,'Backend',25,BLUE,True);text(s,9.9,3.67,2.5,1.0,'CSR · certificate\nυπογραφές',20)
    arrow(s,9.0,3.3,9.65,3.3,GOLD)
    text(s,.95,4.45,4.3,.65,'Κωδικός και backup\nμέσα στην επέκταση',19,BLUE)
    text(s,.8,5.83,11.65,.65,'Κανονική λειτουργία: το κλειδί μένει στη συσκευή.\nBackup/export: μόνο ρητά από τον χρήστη, κρυπτογραφημένο.',20,BLUE,True)

    s=new('Δύο υπογραφές συνδέουν την πρόθεση με τη συναλλαγή','03 · Hero 1 — Κύκλος συναλλαγής',75,
      'Διαβάζουμε το διάγραμμα από πάνω προς τα κάτω. Η πύλη ζητά την υποβολή και το backend ετοιμάζει πρόταση με την ταυτότητα FarmersMSP. Το wallet αποκωδικοποιεί τα bytes, ελέγχει την ταυτότητα, το πιστοποιητικό, τη συνάρτηση και το ΑΦΜ, και υπογράφει την πρόταση. Οι peers εκτελούν το chaincode και δίνουν endorsements. Το wallet υπογράφει δεύτερη φορά, τώρα το payload του envelope, με έλεγχο txId. Το backend υποβάλλει και επιβεβαιώνει την καταχώριση με ανάγνωση. Οι δύο browser υπογραφές και οι peer endorsements είναι διαφορετικοί ρόλοι.',
      'Έκθεση · §§5.6–5.8, 6.10 | backends/internal/fabric/offline.go; frontends/wallet-extension/background.js; src/protobuf.js; src/der.js')
    xs=[1.65,4.55,7.6,11.3]
    for x,t in zip(xs,['Πύλη','Wallet','Backend / Gateway','Fabric δίκτυο']):
        text(s,x-1.22,1.76,2.44,.55,t,19,BLUE,True,PP_ALIGN.CENTER)
        box(s,x,2.38,.014,3.8,'DFE5EB')
    def seq(y,a,b,label):
        arrow(s,xs[a],y,xs[b],y)
        text(s,min(xs[a],xs[b])+.1,y-.28,abs(xs[a]-xs[b])-.2,.24,label,13,GRAY,align=PP_ALIGN.CENTER)
    seq(2.76,0,2,'1 · αίτημα → prepare proposal')
    seq(3.38,2,1,'2 · proposal bytes')
    box(s,3.65,3.47,1.8,.43,GOLD);text(s,3.73,3.53,1.64,.28,'ΥΠΟΓΡΑΦΗ 1',13,WHITE,True,PP_ALIGN.CENTER)
    seq(4.17,1,2,'3 · signed proposal');seq(4.17,2,3,'endorse')
    seq(4.78,3,2,'4 · endorsed transaction');seq(4.78,2,1,'payload envelope')
    box(s,3.65,4.87,1.8,.43,GOLD);text(s,3.73,4.93,1.64,.28,'ΥΠΟΓΡΑΦΗ 2',13,WHITE,True,PP_ALIGN.CENTER)
    seq(5.57,1,2,'5 · signed envelope');seq(5.57,2,3,'submit → order → validate')
    text(s,.8,6.23,11.8,.3,'Πρώτα parse + έλεγχοι · μετά ECDSA / SHA-256 · ο creator είναι FarmersMSP',18,BLUE,True)

    s=new('Η πολιτική αλλάζει ως δεδομένο του ledger','04 · Hero 2 — Policy-as-data',70,
      'Η CAP-2026-v1 είναι ένα έγγραφο με έκδοση, ημερομηνίες ισχύος, όρια και συντελεστές. Η δημιουργία νέας έκδοσης είναι συναλλαγή στο policy-chaincode και απαιτεί endorsement ΟΠΕΚΕΠΕ και Υπουργείου. Τα άλλα contracts καταναλώνουν την ενεργή έκδοση. Στο πείραμα έγιναν 61 μεταβολές παραμέτρων χωρίς επανεγκατάσταση chaincode. Αυτό ήταν ελεγχόμενο πείραμα στον υπολογισμό· στο ζωντανό δίκτυο επαληθεύτηκε μόνο η ανάγνωση της πολιτικής. Η πολιτική είναι ερευνητική, εμπνευσμένη από την ΚΑΠ, και οι νέοι τύποι κανόνων εξακολουθούν να απαιτούν κατάλληλο σχήμα και κώδικα.',
      'Έκθεση · §§4.3, 9.12.1, 10.2.1 | chaincodes/policy-chaincode/contracts/policy_contract.go; deploy/policies/cap-2026-v1.json')
    text(s,.85,1.88,5.6,.8,'POLICY ≠ CODE',42,BLUE,True)
    for x,t,b in [(.85,'CAP-2026-v1','έκδοση · όρια · συντελεστές'),(5.0,'Ledger state','POLICY::ACTIVE'),(9.15,'Υπολογισμός','κανόνες + δεδομένα αίτησης')]:
        box(s,x,3.13,3.3,1.25,PALE);text(s,x+.15,3.3,3.0,.45,t,25,BLUE,True);text(s,x+.15,3.9,3.0,.35,b,15,GRAY)
    arrow(s,4.2,3.75,4.95,3.75);arrow(s,8.35,3.75,9.1,3.75)
    text(s,.85,4.9,5.8,.8,'61 μεταβολές\n0 reinstallations',25,TEAL,True)
    text(s,7.0,4.95,5.4,.9,'Νέα έκδοση: transaction\nEndorsement: ΟΠΕΚΕΠΕ + Υπουργείο',20,BLUE)
    text(s,.85,6.0,11.6,.48,'Ελεγχόμενο πείραμα παραμέτρων · live έλεγχος μόνο ανάγνωσης · δοκιμαστική πολιτική ΚΑΠ',15,GRAY)

    s=new('Η ιδιωτικότητα εξαρτάται από το πού γράφεται το δεδομένο','05 · Privacy',60,
      'Το κοινό world state κρατά την αίτηση, τις καταστάσεις, τα ποσά και την πολιτική. Περιέχει επίσης αναγνωριστικά όπως farmerId/ΑΦΜ και τις δηλώσεις αγροτεμαχίων· δεν υποστηρίζω ότι όλα τα προσωπικά στοιχεία είναι κρυφά. Οι λεπτομέρειες φορολογικού ελέγχου και η γεωμετρία επικυρωμένων τεμαχίων γράφονται στις αντίστοιχες PDC. Υπάρχουν πέντε δηλωμένες συλλογές, αλλά ενεργές εγγραφές υλοποιούνται σε τέσσερις. Η bank collection δεν χρησιμοποιείται. Το IBAN παραμένει στην Τράπεζα και τα αρχεία πτυχίων στο IPFS, με CID στο ledger.',
      'Έκθεση · §§4.9, 6.4, 10.2.3 | chaincodes/models/farmer.go; subsidy-chaincode/models/application.go; */collections_config.json; payment_contract.go')
    for x,k,t,b,c in [(.7,'ΚΟΙΝΟ ΣΤΟ ΚΑΝΑΛΙ','World state','Πολιτική · αίτηση · ποσά\nfarmerId / ΑΦΜ\nΔηλωμένα αγροτεμάχια',BLUE),(4.8,'ΠΕΡΙΟΡΙΣΜΕΝΟ ΣΕ ΜΕΛΗ','Private data','ΟΠΕΚΕΠΕ ↔ ΑΑΔΕ\nΟΠΕΚΕΠΕ ↔ Περιφέρεια\nσε 2 chaincodes',TEAL),(8.9,'ΕΚΤΟΣ LEDGER','Μητρώα / IPFS','IBAN → Bank registry\nΠτυχίο → IPFS\nCID → ledger',GOLD)]:card(s,x,1.9,3.73,3.8,k,t,b,c)
    banner(s,'5 δηλωμένες PDCs · 4 με διαδρομές εγγραφής · η bank PDC δεν χρησιμοποιείται')

    s=new('Πάνω από 100.000 € η απόφαση χρειάζεται δύο φορείς','05 · Authorization & escalation',65,
      'Χρειάζονται τρεις διακρίσεις. Ο MSP guard ελέγχει ποιος καλεί μια μέθοδο. Η γενική πολιτική endorsement λέει ποιοι peers συνυπογράφουν. Στο subsidy αυτή είναι OR. Όταν όμως το πραγματικό πληρωτέο υπερβεί τα 100.000 ευρώ, η αξιολόγηση θέτει SBE AND στο κλειδί APPLICATION. Το Υπουργείο γράφει πρώτα τη δική του απόφαση. Ο ΟΠΕΚΕΠΕ οριστικοποιεί μόνο αν συμφωνεί με αυτήν, με endorsements και των δύο οργανισμών. Μετά το κλειδί επιστρέφει στη γενική πολιτική. Το όριο είναι αυστηρά μεγαλύτερο, όχι μεγαλύτερο ή ίσο.',
      'Έκθεση · §§4.7, 4.10, 8.4 | eligibility_contract.go:setKeyEndorsementAND; approval_contract.go; deploy/lib/chaincode.sh')
    for x,t,b in [(.7,'MSP guard','Ποιος υποβάλλει;'),(4.8,'Endorsement','Ποιοι peers συνυπογράφουν;'),(8.9,'State-based policy','Ποιοι για αυτό το κλειδί;')]:
        box(s,x,1.85,3.73,1.05,PALE);text(s,x+.17,2.0,3.4,.4,t,23,BLUE,True);text(s,x+.17,2.5,3.4,.3,b,15,GRAY)
    text(s,.8,3.3,11.6,.53,'FinalAmount > 100.000 €',32,GOLD,True)
    for x,t,b in [(.8,'1 · Κλείδωμα','APPLICATION\nAND(OPEKEPE, Ministry)'),(4.9,'2 · Υπουργείο','Ξεχωριστή\nυπουργική απόφαση'),(9.0,'3 · ΟΠΕΚΕΠΕ','Ίδια απόφαση\n+ dual endorsement')]:
        box(s,x,4.25,3.5,1.22,PALE);text(s,x+.13,4.38,3.24,.36,t,21,BLUE,True);text(s,x+.13,4.88,3.24,.54,b,16)
    arrow(s,4.35,4.85,4.85,4.85);arrow(s,8.45,4.85,8.95,4.85)
    banner(s,'Γενικό subsidy policy: OR · στο escalated APPLICATION: AND · μετά την απόφαση: reset')

    s=new('Η ποινή προηγείται του πλαφόν των δικαιωμάτων','05 · Ορθότητα υπολογισμού',60,
      'Αφού περάσουν οι έλεγχοι, βάση είναι το μικρότερο μεταξύ δηλωμένης και επικυρωμένης έκτασης. Η υποδήλωση δεν έχει ποινή. Για υπερδήλωση εφαρμόζεται το αντίστοιχο κλιμάκιο. Το κρίσιμο είναι να εφαρμόζεται η ποινή στη βάση και μετά να μπαίνει το πλαφόν ενεργών δικαιωμάτων. Αν τα δικαιώματα έχουν ήδη μειωθεί για την ίδια απόκλιση, η αντίστροφη σειρά θα τιμωρούσε δύο φορές. Στη συνέχεια προστίθενται η προσαύξηση νέου γεωργού και τα επιλέξιμα καθεστώτα. Το άθροισμα κρίνει και το escalation. Το παράδειγμα δείχνει 482 επί 210 και 2.500 CRISS.',
      'Έκθεση · §4.12, Παράρτημα Δ | subsidy-chaincode/contracts/eligibility_contract.go; helpers.go')
    labels=['Έλεγχοι\nεπιλεξιμότητας','Βάση\nεκταρίων','Ποινή\nυπερδήλωσης','Πλαφόν\nδικαιωμάτων','Καθεστώτα\n+ νέο γεωργό']
    for i,t in enumerate(labels):
        x=.7+i*2.43;box(s,x,1.95,2.15,1.14,PALE);text(s,x+.10,2.17,1.95,.78,t,17,BLUE,True,PP_ALIGN.CENTER)
        if i<4:arrow(s,x+2.18,2.52,x+2.39,2.52)
    text(s,.9,3.55,11.5,.75,'Πληρωτέα ha = min(βάση × (1 − ποινή), ενεργά δικαιώματα)',27,BLUE,True)
    box(s,.7,4.67,11.93,1.16,'FBF3E3')
    text(s,.95,4.86,11.4,.65,'482 × 210 €    +    50 × 50 €    =    103.720 €',34,GOLD,True,PP_ALIGN.CENTER)
    text(s,.9,6.04,11.5,.48,'BISS + CRISS · το κατώφλι 100.000 € είναι κλιμάκωση, όχι κόφτης της βασικής ενίσχυσης',17,GRAY)

    s=new('Η επαλήθευση ελέγχει ποσά και επιτρεπτές μεταβάσεις','06 · Evidence',45,
      'Η επαλήθευση έχει επίπεδα. Τα unit tests ελέγχουν guards, υπολογισμό και ακραίες τιμές. Τα integration tests συγκρίνουν API και ledger. Τα end-to-end σενάρια ακολουθούν τις πύλες και τις επιχειρησιακές διαδρομές. Πάνω από αυτά βρίσκονται τα πέντε πειράματα που απαντούν στα ερευνητικά ερωτήματα. Ένα mock PDC δεν αποδεικνύει απομόνωση στο Fabric, γι’ αυτό η ορατότητα δοκιμάζεται χωριστά στο δίκτυο. Και ο ανεξάρτητος amount oracle είναι ερευνητικός έλεγχος, όχι online μηχανισμός που μπλοκάρει πληρωμές.',
      'Έκθεση · §§9.1–9.12 | chaincodes/contracts_test/; tests/integration/; tests/e2e/; tests/research/')
    for i,(w,t,b) in enumerate([(6.2,'Ανεξάρτητα πειράματα','ΕΕ-1 … ΕΕ-5'),(7.6,'End-to-end','Ροές στις πύλες'),(9.0,'Integration','API ↔ ledger'),(10.4,'Unit / adversarial','Guards · ποσά · ακραίες τιμές')]):
        x=(13.333-w)/2;y=1.9+i*.93;box(s,x,y,w,.75,BLUE if i==0 else PALE)
        text(s,x+.2,y+.17,w*.55,.43,t,18,WHITE if i==0 else BLUE,True)
        text(s,x+w*.56,y+.2,w*.42,.35,b,17,WHITE if i==0 else GRAY)
    banner(s,'Το «απάντησε 200» δεν αποδεικνύει ούτε σωστό ποσό ούτε σωστή μετάβαση.')

    s=new('Τα πειράματα έδωσαν αποτελέσματα — και συγκεκριμένα όρια','06 · Αποτελέσματα ΕΕ-1 … ΕΕ-5',80,
      'Η πρώτη μέτρηση εξετάζει την παραμετροποίηση: 61 μεταβολές χωρίς νέο chaincode, με live έλεγχο μόνο ανάγνωσης. Η δεύτερη μετρά 0,075 ms ανά υπογραφή στη συγκεκριμένη μηχανή, όχι τον χρόνο από το click ως το commit. Οι 38 έλεγχοι ορατότητας και οι 165 δοκιμές ρόλων και μεταβάσεων συμφώνησαν με τις προσδοκίες στο εξεταζόμενο πεδίο. Αυτό δεν καλύπτει όλα τα contracts. Ο ανεξάρτητος υπολογισμός συμφώνησε στις 15 από 17 περιπτώσεις. Βρήκε πραγματικό αριθμητικό πρόβλημα στο όριο 3% και διαφορετική ερμηνεία του BISS cap. Ο oracle δεν βρίσκεται στη live διαδρομή πληρωμής.',
      'Έκθεση · §§9.12.1–9.12.5, σ. 207–218 · αποτελέσματα της έκθεσης, όχι νέα εκτέλεση')
    vals=[('ΕΕ-1','61 / 0','μεταβολές / reinstallations'),('ΕΕ-2','0,075 ms','διάμεσος ανά υπογραφή'),('ΕΕ-3','38','έλεγχοι ορατότητας'),('ΕΕ-4','165','δοκιμές ρόλων / μεταβάσεων')]
    for i,(k,v,b) in enumerate(vals):
        x=.7+i*3.04;box(s,x,1.85,2.81,1.75,PALE,radius=True)
        text(s,x+.16,2.01,2.5,.25,k,12,BLUE,True);text(s,x+.16,2.41,2.5,.58,v,30,BLUE,True);text(s,x+.16,3.08,2.5,.48,b,13,GRAY)
    box(s,.7,3.95,3.5,1.87,'EDF5F2');text(s,.9,4.1,3.1,.27,'ΕΕ-5 · ΑΝΕΞΑΡΤΗΤΟΣ ORACLE',12,TEAL,True);text(s,.9,4.56,3.1,.65,'15 / 17',43,TEAL,True);text(s,.9,5.3,3.1,.32,'συμφωνίες ποσού',18,TEAL)
    text(s,4.65,4.05,7.8,.48,'2 αποκλίσεις με διαφορετική αιτία',25,GOLD,True)
    text(s,4.65,4.78,7.5,.87,'01  Floating-point στο όριο 3%\n02  Διαφορετική ερμηνεία του BISS maximum',22)
    text(s,.8,6.02,11.7,.5,'Development experiments · η υπογραφή μετρά μόνο τον client · η ορατότητα αφορά τα μετρημένα δεδομένα',15,GRAY)

    s=new('Η συνεισφορά μου είναι το επίπεδο εφαρμογής','06 · Μέρος Β',45,
      'Η προσωπική μου συνεισφορά καλύπτει τα τρία chaincodes και τα δεκαπέντε contracts, το wallet self-custody, την πολιτική ως δεδομένο, τους connectors και τις πύλες. Περιλαμβάνει την υλοποίηση της ιδιωτικότητας και της εξουσιοδότησης μέσα στις επιχειρησιακές ροές και την αξιολόγηση των πέντε ερωτημάτων. Η υποδομή πάνω στην οποία στηρίζεται η εφαρμογή ανήκει στο Μέρος Α της Αναστασίας Ζέρβα. Η τοπολογία, το WireGuard και τα πειράματα συναίνεσης δεν παρουσιάζονται ως δική μου συνεισφορά.',
      'Έκθεση · οριοθέτηση σ. 26–28, §10.1 | chaincodes/*-chaincode/main.go; backends/; frontends/')
    card(s,.7,1.92,7.65,3.8,'ΚΩΝΣΤΑΝΤΙΝΟΣ ΠΑΠΑΔΟΓΙΑΝΝΗΣ','Chaincodes · wallet · εφαρμογή','3 chaincodes / 15 contracts\nPolicy-as-data · self-custody\nConnectors · 7 πύλες · έλεγχοι ΕΕ-1 … ΕΕ-5')
    card(s,8.7,1.92,3.93,3.8,'ΜΕΡΟΣ Α · ΑΝΑΣΤΑΣΙΑ ΖΕΡΒΑ','Υποδομή δικτύου','Τοπολογία · WireGuard\nOrderers · συναίνεση\nPlatform benchmarks',GOLD)
    banner(s,'Οι δύο εργασίες συνδέονται σε ένα λειτουργικό σύστημα με διακριτό αντικείμενο.')

    s=new('Η αρχιτεκτονική υλοποιήθηκε σε ολοκληρωμένο codebase','06 · Technology poster',30,
      'Αυτό είναι το τεχνολογικό υπόβαθρο της υλοποίησης. Go για contracts και connectors, Fabric και CouchDB για το ledger, PostgreSQL για τα εξωτερικά μητρώα, IPFS για αρχεία, Keycloak για ταυτοποίηση προσωπικού και React με TypeScript για τις πύλες. Η επέκταση είναι JavaScript και Web Crypto. Ο πηγαίος κώδικας είναι διαθέσιμος στο GitHub που θα εμφανιστεί στο κλείσιμο.',
      'Έκθεση · Παράρτημα Ζ · αρχικό technology poster')
    pic(s,ASSETS/'tech-stack-poster.png',.7,1.55,9.0,4.97)
    text(s,10.0,2.0,2.5,1.45,'3 chaincodes\n6 connectors\n7 πύλες',25,BLUE,True)
    text(s,10.0,4.12,2.5,1.35,'Wallet extension\nJavaScript\n+ Web Crypto',20,GRAY)

    s=new('Live demo — μία διαδρομή μέχρι την πληρωμή','07 · Ζωντανή απόδειξη',250,
      '10 sec εισαγωγή: Θα ακολουθήσω μία αίτηση σε όλη τη ροή, με έτοιμες συνδέσεις στις πύλες. 4 λεπτά demo σύμφωνα με τον οδηγό DEMO_AND_REHEARSAL.md. Προαπαιτούμενα: εγγεγραμμένος γεωργός, έτοιμο wallet, εκδοθέντα δικαιώματα και σωστά παράθυρα καμπάνιας. Δείχνω υπογραφή ΕΑΕ, ελέγχους, υπουργική απόφαση, τελική έγκριση, πληρωμή και observer. Αν η υποβολή/κλείσιμο/έλεγχοι δεν έχουν ολοκληρωθεί στον διαθέσιμο χρόνο, περνώ στο προετοιμασμένο παράδειγμα και το δηλώνω. Αν τεχνικό πρόβλημα ξεπεράσει 15 sec, ανοίγω τις εφεδρικές οθόνες. Δεν παρουσιάζω παλιό screenshot ως live αποτέλεσμα.',
      'Έκθεση · §§8.2–8.5 | backends/opekepe/orchestrator.go; backends/bank/main.go')
    text(s,.85,1.98,11.6,.9,'Από την υπογραφή στην ελέγξιμη πληρωμή',36,BLUE,True)
    text(s,.85,3.22,11.6,.95,'Γεωργός  →  έλεγχοι φορέων  →  Υπουργείο\n→  ΟΠΕΚΕΠΕ  →  Τράπεζα  →  EU Observer',25,INK)
    text(s,.85,5.15,8.2,.55,'Μία αίτηση · ίδιο applicationId · ίδιο ποσό',25,TEAL,True)
    text(s,10.0,5.0,2.4,.85,'04:00',43,GOLD,True)

    s=new('Υπογραφή, κανόνες και έλεγχος στην ίδια ροή','08 · Συμπέρασμα',60,
      'Κρατώ τρία αποτελέσματα. Πρώτον, ο γεωργός κρατά τον έλεγχο της υπογραφής κατά την κανονική λειτουργία. Δεύτερον, οι υποστηριζόμενες παράμετροι πολιτικής είναι δεδομένα με έκδοση στο ledger. Τρίτον, ιδιωτικότητα, ρόλοι και ανεξάρτητη επαλήθευση αξιολογήθηκαν ως μέρη της ίδιας πολυφορεακής εφαρμογής. Τα πειράματα έδειξαν τόσο δυνατότητες όσο και όρια: συγκεκριμένη κάλυψη PDC, κενό authorization στην έκδοση δικαιωμάτων και αριθμητική απόκλιση στο 3%. Η συνεισφορά είναι η κατασκευή και η τεκμηριωμένη αξιολόγηση αυτού του ερευνητικού συστήματος. Δεν υπάρχει σύνδεση με παραγωγικές δημόσιες υπηρεσίες ή πραγματικά ευρώ.',
      'Έκθεση · §§10.1–10.3')
    for i,(a,b) in enumerate([('Ο πολίτης ελέγχει την υπογραφή','Self-custody στην κανονική λειτουργία'),('Η policy είναι versioned ledger data','Για τους κανόνες που υποστηρίζει το σχήμα'),('Η ροή ελέγχεται σε πολλαπλά επίπεδα','Privacy · authorization · independent verification')]):
        row(s,2.0+i*1.22,f'0{i+1}',a,b)
    text(s,.85,6.04,11.6,.43,'Ερευνητικό σύστημα · χωρίς παραγωγικές διασυνδέσεις · με ρητά δηλωμένα όρια',18,GRAY)

    s=new('Ευχαριστώ','Ερωτήσεις & συζήτηση',0,'Σταματώ εδώ. Παραμένει ο σύνδεσμος του repository και το QR code. Το κουμπί «Εφεδρικές διαφάνειες» ανοίγει το παράρτημα. Οι εφεδρικές διαφάνειες είναι κρυφές στην κανονική προβολή.', 'Πηγαίος κώδικας · '+URL)
    pic(s,ASSETS/'hua-seal.png',5.97,1.72,1.4,1.4)
    text(s,.7,3.3,11.93,.6,'Στη διάθεσή σας για ερωτήσεις',30,BLUE,True,PP_ALIGN.CENTER)
    qr=pic(s,ASSETS/'github-qr.png',5.63,4.15,2.07,2.07);qr.click_action.hyperlink.address=URL
    link=text(s,.7,6.27,11.93,.33,'github.com/ananaaa8888-svg/OPEKEPE-HLF',19,BLUE,align=PP_ALIGN.CENTER)
    link.text_frame.paragraphs[0].runs[0].hyperlink.address=URL
    closing=s
    backups(closing)
    OUT.mkdir(parents=True,exist_ok=True)
    P.core_properties.title='Μέρος Β · Ανάπτυξη dApp και Έξυπνων Συμβολαίων · 20 λεπτά'
    P.core_properties.author='Κωνσταντίνος Παπαδογιάννης'
    P.save(OUT/'HUA_Μέρος_Β_20min.pptx')
    (OUT/'slide_manifest.json').write_text(json.dumps(DATA,ensure_ascii=False,indent=2))
    timing=[];elapsed=0
    for d in DATA[:18]:
        start=elapsed;elapsed+=d['seconds']
        timing.append(f"| {d['number']} | {d['title']} | {d['seconds']}″ | {elapsed//60:02}:{elapsed%60:02} |")
    notes=['# Σημειώσεις ομιλητή και χρονισμός','', 'Στόχος 19:00 μαζί με 4:00 demo. Πρόκειται για χρονικό σχεδιασμό, όχι μετρημένη ανθρώπινη πρόβα. Απομένει 1:00 ασφαλείας μέχρι το όριο των 20:00.','', '| Slide | Τίτλος | Διάρκεια | Σύνολο |','|---|---|---:|---:|',*timing,'']
    for d in DATA:
        notes += [f"## {d['number']} — {d['title']}",'',d['notes'],'',f"Evidence: {d['evidence']}",'']
    (OUT/'SPEAKER_NOTES.md').write_text('\n'.join(notes),encoding='utf-8')
    print(f'Created {len(P.slides)} slides; main timing {elapsed}s; output {OUT}')

def backups(closing):
    s=new('Εφεδρικές διαφάνειες — επιλέξτε θέμα','Q&A · Πλοήγηση',backup=True)
    index=s
    btn=text(closing,9.2,5.0,3.2,.45,'Εφεδρικές διαφάνειες →',17,BLUE,True);btn.click_action.target_slide=index
    entries=[]
    def b(title,ev):
        s=new(title,'Q&A · Τεχνικό βάθος',evidence=ev,backup=True);entries.append((title,s));return s
    s=b('Οι 15 contracts κατανέμονται σε τρεις ευθύνες','Έκθεση · §§4.1–4.5 | chaincodes/*-chaincode/main.go')
    groups=[('Policy · 1',['PolicyContract']),('Entitlement · 7',['FarmerContract','EntitlementCampaignContract','EntitlementRequestContract','EntitlementVerificationContract','EntitlementAllocationContract','EntitlementIssuanceContract','EntitlementQueryContract']),('Subsidy · 7',['SubsidyCampaignContract','ApplicationContract','ValidationContract','EligibilityContract','ApprovalContract','PaymentContract','AuditContract'])]
    for i,(title,items) in enumerate(groups):
        x=.7+i*4.06;box(s,x,1.85,3.81,4.5,PALE);text(s,x+.16,2.04,3.45,.4,title,24,BLUE,True);text(s,x+.16,2.8,3.45,3.35,'\n'.join(items),16)
    s=b('Οι μεταβάσεις γράφονται στο ledger','Έκθεση · §§4.7–4.8 | subsidy-chaincode/models/status_types.go; entitlement_allocation_contract.go')
    text(s,.85,1.85,11.7,2.1,'SUBMITTED → UNDER_VALIDATION → VALIDATION_COMPLETE\n→ ELIGIBILITY_ASSESSED → APPROVED → PAYMENT_ORDERED\n→ PAYMENT_COMPLETE ή PAYMENT_FAILED',25,BLUE,True)
    text(s,.85,4.15,11.65,1.05,'REJECTED: μετά την αξιολόγηση / απόφαση\nCANCELLED: από SUBMITTED ή UNDER_VALIDATION',22)
    text(s,.85,5.72,11.6,.66,'Δικαιώματα: SUBMITTED → ALLOCATED → COMPLETED, ή REJECTED.\nUNDER_VERIFICATION / VERIFIED υπάρχουν ως enums, αλλά δεν γράφονται.',18,GRAY)
    s=b('Οι πέντε πραγματικές PDCs','Έκθεση · §4.9 | chaincodes/entitlement-chaincode/collections_config.json; chaincodes/subsidy-chaincode/collections_config.json')
    pairs=[('subsidy / opekepe-aade-collection','ΟΠΕΚΕΠΕ + ΑΑΔΕ · φορολογικές λεπτομέρειες'),('subsidy / opekepe-regional-collection','ΟΠΕΚΕΠΕ + Περιφέρεια · επικυρωμένα τεμάχια'),('entitlement / opekepe-aade-collection','ΟΠΕΚΕΠΕ + ΑΑΔΕ · ΑΜΚΑ / εισόδημα'),('entitlement / opekepe-regional-collection','ΟΠΕΚΕΠΕ + Περιφέρεια · γεωμετρία γης'),('subsidy / opekepe-bank-collection','ΟΠΕΚΕΠΕ + Bank · δηλωμένη, χωρίς writes')]
    for i,(a,c) in enumerate(pairs):
        text(s,.85,1.82+i*.83,5.75,.55,a,18,BLUE,True);text(s,6.85,1.82+i*.83,5.6,.55,c,18)
    text(s,.85,6.18,11.6,.33,'Τα entitlement ονόματα φέρουν prefix entitlement- · blockToLive = 0 · memberOnlyRead/Write = true',14,GRAY)
    s=b('Τα καθεστώτα διαχωρίζουν ποσά και όρια','Έκθεση · §4.12, Παράρτημα Δ | deploy/policies/cap-2026-v1.json; eligibility_contract.go')
    pol=json.loads((ROOT/'deploy/policies/cap-2026-v1.json').read_text())
    for col,items in enumerate([list(pol['paymentSchemes'].items())[:6],list(pol['paymentSchemes'].items())[6:]]):
        x=.8+col*6.0
        text(s,x,1.8,5.6,.4,'ΚΑΘΕΣΤΩΣ          €/ha       max ha       max €',16,GRAY,True)
        for i,(name,v) in enumerate(items):
            text(s,x,2.38+i*.51,5.6,.4,f"{name:16}  {v.get('baseValuePerHectare',0):g}  /  {v.get('maxHectares','—')}  /  {v.get('maxPaymentEuros','—')}",18,BLUE)
    text(s,.85,5.83,11.6,.75,'BISS / CIS-YF: τα παραπάνω scheme caps δεν εφαρμόζονται όπως στα λοιπά καθεστώτα.\nCIS-YF: ενεργός κανόνας 25% με youngFarmerBonus.maxHectares = 90 και ηλικία ≤40.',18,GOLD,True)
    s=b('Το wallet ελέγχει τα πραγματικά bytes πριν υπογράψει','Έκθεση · §§5.3–5.10 | frontends/wallet-extension/background.js; src/protobuf.js; src/der.js; src/keystore.js')
    for i,(a,c) in enumerate([('Proposal parsing','MSP · certificate · function · ΑΦΜ'),('Cryptography','ECDSA P-256 + SHA-256 · DER · low-S'),('Envelope','Δεύτερη υπογραφή · αντιστοίχιση txId'),('Τοπική φύλαξη','AES-GCM · PBKDF2 SHA-256 / 600.000'),('Backup','Ρητό export/import μέσα στην επέκταση')]):row(s,1.8+i*.88,str(i+1),a,c)
    s=b('Peer endorsement και ταυτότητα καλούντος είναι διακριτά','Έκθεση · §§4.10, 9.12.4 | deploy/lib/chaincode.sh; entitlement_issuance_contract.go; approval_contract.go')
    text(s,.85,1.85,11.6,1.6,'Policy: AND(OPEKEPE, Ministry)\nEntitlement: OR(OPEKEPE, AADE, Regional, Ministry)\nSubsidy: OR(OPEKEPE, AADE, Regional, Ministry, Bank)',22,BLUE,True)
    text(s,.85,3.82,11.6,1.0,'Escalation: SBE AND στο APPLICATION + προϋπάρχουσα υπουργική απόφαση.\nΑυτό είναι ισχυρότερο από την επιλογή endorsers μόνο μέσα σε backend.',22)
    text(s,.85,5.28,11.6,1.0,'Όριο: η IssueEntitlements δεν έχει MSP guard και το chaincode policy είναι OR.\nΟι σημερινοί backend callers δεν αποδεικνύουν αδυναμία παράκαμψης.',20,GOLD,True)
    s=b('Η βάση, η ποινή και τα καθεστώτα δίνουν το τελικό ποσό','Έκθεση · Παράρτημα Δ | subsidy-chaincode/contracts/eligibility_contract.go; helpers.go')
    for i,(a,c) in enumerate([('Έλεγχοι','TAX / LAND · δικαιώματα · χρονική ισχύς policy'),('Βάση','min(δηλωμένα, επικυρωμένα), όρια έκτασης'),('Πληρωτέα ha','min(βάση × (1−ποινή), activeCount)'),('Ποσό','BISS + νέο γεωργό + πιστοποιημένα καθεστώτα'),('Τελική απόφαση','Μηδενικό ποσό → απόρριψη · >100.000 € → escalation')]):row(s,1.8+i*.88,str(i+1),a,c)
    s=b('Ο oracle εντόπισε δύο διαφορετικές αποκλίσεις','Έκθεση · §9.12.5 | chaincodes/contracts_test/ee5_amount_oracle_test.go; subsidy-chaincode/contracts/helpers.go')
    card(s,.7,1.9,5.8,3.85,'ΑΡΙΘΜΗΤΙΚΟ ΕΥΡΗΜΑ','Το όριο 3%','10,3 ha έναντι 10 ha\n0,030000000000000072 > 0,03\n1.050 € αντί 2.100 €',GOLD)
    card(s,6.83,1.9,5.8,3.85,'ΔΙΑΦΟΡΕΤΙΚΗ ΕΡΜΗΝΕΙΑ','Το BISS maximum','Oracle: εφαρμόζει scheme cap\nChaincode: χρησιμοποιεί αξία δικαιώματος\nΔηλωμένο πεδίο ≠ ενεργός κανόνας',BLUE)
    text(s,.85,6.08,11.6,.4,'17 περιπτώσεις + 80 σημεία καμπύλης · ο oracle είναι ερευνητικό εργαλείο εκτός live ροής',17,GRAY)
    s=b('Κάθε αποτέλεσμα έχει συγκεκριμένο πεδίο ισχύος','Έκθεση · §§9.12, 10.2–10.3')
    for i,(a,c) in enumerate([('ΕΕ-1','Μεταβολές στο harness · live μόνο ανάγνωση'),('ΕΕ-2','Client signing · εκτός χρόνου Gateway / commit'),('ΕΕ-3','Διάκριση PDC denial και chaincode approval failure'),('ΕΕ-4','165 cases στο εξεταζόμενο σύνολο λειτουργιών'),('ΕΕ-5','15/17 · χωρίς online πύλη σύγκρισης ποσού')]):row(s,1.8+i*.88,str(i+1),a,c)
    s=b('Τα όρια καθορίζουν τι μπορούμε να υποστηρίξουμε','Έκθεση · §§9.11, 10.3 | subsidy-chaincode/contracts/payment_contract.go')
    for i,(a,c) in enumerate([('Δημόσιες υπηρεσίες','Καμία παραγωγική ΑΑΔΕ / LPIS / τράπεζα'),('Χρηστικότητα wallet','Χωρίς μελέτη πραγματικών γεωργών'),('Νέος γεωργός','Δεν υλοποιείται πλήρης πενταετής κανόνας'),('Execution amount','Δεν συγκρίνεται με το ποσό της εντολής'),('Προσωπικά δεδομένα','PDC ≠ απόκρυψη όλου του public state')]):row(s,1.8+i*.88,str(i+1),a,c)
    s=b('Demo fallback — οθόνες από τη ροή της έκθεσης','Έκθεση · Κεφάλαιο 8 · υλικό της προηγούμενης παρουσίασης')
    fallback_index=s
    text(s,.85,1.85,11.6,.72,'Σε τεχνική καθυστέρηση: δηλώνω τη μετάβαση στο καταγεγραμμένο παράδειγμα.',25,BLUE,True)
    text(s,.85,2.95,11.6,1.35,'Η ίδια αίτηση: 482 ενεργά δικαιώματα\nBISS 101.220 € + CRISS 2.500 € = 103.720 €\nΥπουργική απόφαση → πληρωμή → observer',26)
    text(s,.85,5.05,11.6,.8,'Οι ακόλουθες 25 οθόνες είναι εφεδρικές.\nΔεν αποτελούν σημερινή ζωντανή εκτέλεση.',21,GOLD,True)
    old=Presentation(OLD)
    screenshots=[]
    for i in range(21,46):
        os=old.slides[i]
        photos=[sh for sh in os.shapes if sh.shape_type==13]
        image_sh=max(photos,key=lambda sh:sh.width*sh.height)
        title=next((sh.text for sh in os.shapes if sh.has_text_frame and sh.text and len(sh.text)>22 and not sh.text.startswith('Ανάπτυξη')),f'Οθόνη {i-20}')
        fs=new(title,'Demo fallback · Καταγεγραμμένο παράδειγμα',evidence=f'Προηγούμενη παρουσίαση · διαφάνεια {i+1} · έκθεση Κεφ. 8',backup=True)
        pic(fs,image_sh.image.blob,.7,1.52,11.93,4.95)
        screenshots.append(fs)
    btn=text(fallback_index,.85,6.03,6.0,.43,'Έναρξη εφεδρικής διαδρομής →',19,BLUE,True);btn.click_action.target_slide=screenshots[0]
    for i,(title,dest) in enumerate(entries):
        col=i//6;rr=i%6;x=.85+col*6.0;y=1.77+rr*.74
        label=DATA[list(P.slides).index(dest)]['number']
        t=text(index,x,y,5.6,.59,f'{label}   {title}',18,BLUE,True);t.click_action.target_slide=dest
    # Hidden appendix still supports click-through navigation, without entering the main slideshow.
    for i in range(18,len(P.slides)):
        sl=P.slides[i]
        t=text(sl,.7,7.29,2.0,.17,'← Q&A',10,BLUE);t.click_action.target_slide=closing
        t=text(sl,3.0,7.29,2.0,.17,'Ευρετήριο',10,BLUE);t.click_action.target_slide=index
        if i+1<len(P.slides):
            t=text(sl,10.75,7.29,1.9,.17,'Επόμενη →',10,BLUE);t.click_action.target_slide=P.slides[i+1]

if __name__=='__main__': build()
