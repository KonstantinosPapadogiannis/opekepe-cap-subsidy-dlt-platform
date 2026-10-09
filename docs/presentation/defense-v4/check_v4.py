"""Read-only checks on PPTX/PDF, notes, source excerpt and measured values."""
from pathlib import Path
from collections import Counter
from itertools import combinations
import json
import re
import subprocess
import unicodedata
from hashlib import sha256
from zipfile import ZipFile
from lxml import etree
from pptx import Presentation

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
PPTX = HERE/'HUA_Μέρος_Β_v4.pptx'
PDF = HERE/'HUA_Μέρος_Β_v4.pdf'
P = Presentation(PPTX)
issues=[]

def tokens(s):
    return Counter(re.findall(r'\w+',unicodedata.normalize('NFKC',s).casefold()))

def check(ok, message):
    if not ok: issues.append(message)

def main():
    check(len(P.slides)==22,'Expected exactly 22 slides')
    source_assets=json.loads((HERE/'assets/sources.json').read_text())
    for number,filename in [(7,'wallet-architecture-original.png'),(19,'technology-poster-original.png'),
                            (20,'demo-ministry-decision.png'),(20,'demo-payment-confirmation.png')]:
        source=source_assets[filename]
        with ZipFile(source['document']) as thesis:
            expected=sha256(thesis.read(source['member'])).digest()
        images=[sha256(sh.image.blob).digest() for sh in P.slides[number-1].shapes if sh.shape_type==13]
        check(expected in images,f'Slide {number}: original thesis image missing: {filename}')
    old_image=sha256((HERE/'assets/demo-payment.png').read_bytes()).digest()
    check(all(sha256(sh.image.blob).digest()!=old_image for sh in P.slides[19].shapes if sh.shape_type==13),
          'Slide 20: empty old bank screenshot still present')
    pdf_xml=subprocess.check_output(['pdftotext','-bbox-layout',str(PDF),'-'])
    doc=etree.fromstring(pdf_xml)
    pages=doc.xpath('//*[local-name()="page"]')
    check(len(pages)==22,'Expected exactly 22 PDF pages')
    all_new_text=[]
    for number,(s,page) in enumerate(zip(P.slides,pages),1):
        check(s._element.get('show')!='0',f'Slide {number}: hidden')
        slide_text=[]
        for sh in s.shapes:
            check(sh.left>=0 and sh.top>=0 and sh.left+sh.width<=P.slide_width+1000 and sh.top+sh.height<=P.slide_height+1000,
                  f'Slide {number}: shape outside slide')
            if sh.has_text_frame: slide_text.append(sh.text)
        words=page.xpath('.//*[local-name()="word"]')
        rendered=' '.join(w.text or '' for w in words)
        missing=tokens('\n'.join(slide_text))-tokens(rendered)
        check(not missing,f'Slide {number}: editable words missing from PDF: {dict(missing)}')
        check(not ('\ufffd' in rendered),f'Slide {number}: replacement glyph')
        for w in words:
            x1,y1,x2,y2=[float(w.get(k)) for k in ['xMin','yMin','xMax','yMax']]
            check(0<=x1<x2<=float(page.get('width')) and 0<=y1<y2<=float(page.get('height')),
                  f'Slide {number}: rendered word outside page: {w.text}')
        for a,b in combinations(words,2):
            ax1,ay1,ax2,ay2=[float(a.get(k)) for k in ['xMin','yMin','xMax','yMax']]
            bx1,by1,bx2,by2=[float(b.get(k)) for k in ['xMin','yMin','xMax','yMax']]
            ix=min(ax2,bx2)-max(ax1,bx1); iy=min(ay2,by2)-max(ay1,by1)
            if ix>1.2 and iy>2 and ix*iy/min((ax2-ax1)*(ay2-ay1),(bx2-bx1)*(by2-by1))>.25:
                issues.append(f'Slide {number}: overlapping rendered words: {a.text} / {b.text}')
        all_new_text.extend(slide_text)
        all_new_text.append(s.notes_slide.notes_text_frame.text)
    joined='\n'.join(all_new_text)
    for bad in ['αγρότης','αγρότη','αυτοφύλαξη','αυτο-φύλαξη','κατάστιχο','καθολικό','HERO','reinstallations']:
        check(bad not in joined.casefold(),f'Forbidden/inconsistent wording: {bad}')
    check(not re.search(r'\b\d{1,2}:\d{2}\b|\b\d+\s*sec\b',joined),'Timing labels in slides or notes')
    check('refusing to sign' in joined,'Missing real code excerpt')
    check('Σχήματος 9' in joined and 'Σχήματος 17' in joined,'Missing figure attribution')
    for label,expected in [('desktop',.075),('oldpc',.210)]:
        raw=json.loads((ROOT/f'docs/benchmarks/m7-signing-time/data/{label}-chromium-summary.json').read_text())
        actual=raw['modes']['per-iteration']['total']['median']
        check(abs(actual-expected)<.00001,f'Measurement mismatch: {label}')
        check(raw['meta']['iterations']==1000,f'Iteration mismatch: {label}')
    font_table=subprocess.check_output(['pdffonts',str(PDF)],text=True)
    check('LiberationSans' in font_table and 'DejaVuSansMono' in font_table,'Missing fonts in PDF')
    for row in font_table.splitlines()[2:]:
        check(' yes ' in row,f'Font not embedded: {row}')
    notes=json.loads((HERE/'sources.json').read_text())
    spoken_words=sum(len(re.findall(r'\S+',n['notes'])) for n in notes)
    # Private planning check only. No durations are inserted into delivered notes/slides.
    estimate=spoken_words/110*60+4*60+60
    check(estimate<=20*60,'Spoken draft leaves insufficient demonstration margin')
    report={'slides':len(P.slides),'pdf_pages':len(pages),'spoken_words':spoken_words,
            'rendered_text_preserved':not any('missing from PDF' in i for i in issues),
            'figure_sources':[9,17,60,64,'Ζ.1'],'human_rehearsal_verified':False,'issues':issues}
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if issues: raise SystemExit(1)

if __name__=='__main__': main()
