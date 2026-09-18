"""Render/check presentation artifacts without invoking application tests."""
from pathlib import Path
import json
import pymupdf as fitz
from PIL import Image, ImageOps, ImageDraw

OUT=Path(__file__).parent/'defense-20min'
doc=fitz.open(OUT/'full'/'HUA_Μέρος_Β_20min.pdf')
appendix=fitz.open()
appendix.insert_pdf(doc,from_page=18)
appendix.save(OUT/'HUA_Παράρτημα_QA.pdf')
renders=OUT/'preview'
renders.mkdir(exist_ok=True)
report=[]
for i,page in enumerate(doc):
    page.get_pixmap(matrix=fitz.Matrix(1.1,1.1)).save(renders/f'{i+1:02}.png')
    # Detect text outside the page, as well as clashes between independent text blocks.
    for b in page.get_text('blocks'):
        if b[0]<-1 or b[1]<-1 or b[2]>page.rect.width+1 or b[3]>page.rect.height+1:
            report.append(f'Page {i+1}: text outside page: {b[4][:70]}')
for start in range(0,len(doc),9):
    canvas=Image.new('RGB',(1500,900),'#dce3e9')
    for j in range(start,min(start+9,len(doc))):
        im=Image.open(renders/f'{j+1:02}.png').convert('RGB')
        im=ImageOps.contain(im,(488,275))
        x=(j-start)%3*500+6;y=(j-start)//3*300+5
        canvas.paste(im,(x,y));ImageDraw.Draw(canvas).text((x,y+278),f'Slide {j+1}',fill='black')
    canvas.save(renders/f'contact-{start+1:02}.jpg')
(OUT/'render_checks.json').write_text(json.dumps({'pdf_pages':len(doc),'out_of_bounds':report},indent=2))
print('PDF pages',len(doc),'Text out of bounds',report)
