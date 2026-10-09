"""Extract unmodified source figures from the submitted thesis and local assets."""
from pathlib import Path
from zipfile import ZipFile
from shutil import copy2
from lxml import etree
import json

HERE = Path(__file__).resolve().parent
ASSETS = HERE / 'assets'
ROOT = HERE.parents[2]
THESIS = Path('/home/papadooo/Documents/Πτυχιακή/Πτυχιακή Μέρος Β - Παπαδογιάννης (v88 - ΕΕ ευκρινή, χωρίς κενές).docx')
NS = {'w': 'http://schemas.openxmlformats.org/wordprocessingml/2006/main',
      'a': 'http://schemas.openxmlformats.org/drawingml/2006/main',
      'r': 'http://schemas.openxmlformats.org/officeDocument/2006/relationships'}

def main():
    ASSETS.mkdir(parents=True, exist_ok=True)
    wanted = {9: 'wallet-architecture-original.png', 12: 'wallet-popup.png',
              17: 'wallet-lifecycle-original.png',
              60: 'demo-ministry-decision.png',
              63: 'demo-payment-order.png',
              64: 'demo-payment-confirmation.png',
              66: 'demo-payment-history.png',
              'Ζ.1': 'technology-poster-original.png'}
    sources = {}
    with ZipFile(THESIS) as z:
        rels = {r.get('Id'): r.get('Target') for r in etree.fromstring(z.read('word/_rels/document.xml.rels'))}
        last = []
        for el in etree.fromstring(z.read('word/document.xml')).find('w:body', NS):
            ids = el.xpath('.//a:blip/@r:embed', namespaces=NS)
            if ids:
                last = [rels[r] for r in ids]
            txt = ''.join(el.xpath('.//w:t/text()', namespaces=NS))
            for number, dest in wanted.items():
                if txt.startswith((f'Σχήμα {number}:', f'Σχήμα {number} —')) and last:
                    # The last occurrence is the actual figure, after the list of figures.
                    (ASSETS / dest).write_bytes(z.read('word/' + last[-1]))
                    sources[dest] = {'document': str(THESIS), 'figure': number, 'caption': txt, 'member': 'word/' + last[-1]}
    for filename in ['hua-seal.png', 'github-qr.png']:
        source = ROOT / 'docs/presentation/defense-15min/assets' / filename
        copy2(source, ASSETS / filename)
        sources[filename] = {'source': str(source)}
    # Authentic, already-recorded demo screenshots from the prior presentation.
    from pptx import Presentation
    prior = Presentation(ROOT / 'docs/presentation/defense-20min/HUA_Μέρος_Β_20min.pptx')
    for number, filename in [(39, 'demo-proposal.png'), (52, 'demo-payment.png'), (54, 'demo-observer.png')]:
        pictures = [s for s in prior.slides[number - 1].shapes if s.shape_type == 13]
        picture = max(pictures, key=lambda s: len(s.image.blob))
        (ASSETS / filename).write_bytes(picture.image.blob)
        sources[filename] = {'presentation': 'defense-20min/HUA_Μέρος_Β_20min.pptx', 'slide': number, 'recorded_example': True}
    (ASSETS / 'sources.json').write_text(json.dumps(sources, ensure_ascii=False, indent=2) + '\n')
    print('Extracted original figures 9 and 17, wallet screenshot, and recorded demo images.')

if __name__ == '__main__':
    main()
