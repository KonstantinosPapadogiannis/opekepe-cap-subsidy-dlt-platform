# -*- coding: utf-8 -*-
"""Στατικός έλεγχος γεωμετρίας: shapes εκτός διαφάνειας + κείμενο που ξεχειλίζει
από το δηλωμένο πλαίσιό του, με τις ίδιες μετρικές που χρησιμοποιεί το LibreOffice
(ύψος γραμμής ≈ size × 1.2 × multiplier, πλάτος χαρακτήρα ≈ 0.50 em Arial / 0.602 em mono)."""
import pathlib, sys
from pptx import Presentation
from pptx.util import Emu

EMU = 914400.0
SW, SH = 13.333, 7.5
ADV = {'DejaVu Sans Mono': 0.602}
DEF_ADV = 0.50          # Arial / Liberation Sans: μέσο πλάτος πεζών

HERE = pathlib.Path(__file__).resolve().parent
P = Presentation(sys.argv[1] if len(sys.argv) > 1 else str(HERE / 'HUA_Μέρος_Β_15min_v2.pptx'))
issues = []
for n, s in enumerate(P.slides, 1):
    for sh in s.shapes:
        if sh.left is None:
            continue
        x, y = sh.left / EMU, sh.top / EMU
        w, h = (sh.width or 0) / EMU, (sh.height or 0) / EMU
        if x < -0.01 or y < -0.01 or x + w > SW + 0.01 or y + h > SH + 0.01:
            issues.append((n, 'ΕΚΤΟΣ ΔΙΑΦΑΝΕΙΑΣ', f'{sh.shape_type} @ ({x:.2f},{y:.2f}) {w:.2f}x{h:.2f}'))
        if not sh.has_text_frame or not sh.text_frame.text.strip():
            continue
        tf = sh.text_frame
        need = 0.0
        widest = 0.0
        for p in tf.paragraphs:
            runs = p.runs
            size = next((r.font.size.pt for r in runs if r.font.size), 12.0)
            font = next((r.font.name for r in runs if r.font.name), 'Arial')
            adv = ADV.get(font, DEF_ADV)
            ls = p.line_spacing
            lh = (ls.pt if isinstance(ls, Emu) or hasattr(ls, 'pt')
                  else size * 1.2 * (ls if ls else 1.0))
            txt = p.text
            tw = len(txt) * size * adv / 72.0
            widest = max(widest, tw)
            if tf.word_wrap and w > 0:
                nl = max(1, -(-int(round(tw / w * 1000)) // 1000) if tw > w else 1)
                nl = max(1, int(tw / w) + (1 if tw % w else 0)) if tw else 1
            else:
                nl = 1
            need += nl * lh / 72.0
            if p.space_after:
                need += p.space_after.pt / 72.0
        if need > h + 0.05:
            issues.append((n, 'ΥΨΟΣ', f'χρειάζεται {need:.2f}" σε πλαίσιο {h:.2f}"  «{tf.text[:52]}…»'))
        if not tf.word_wrap and widest > w + 0.04:
            issues.append((n, 'ΠΛΑΤΟΣ', f'γραμμή {widest:.2f}" σε πλάτος {w:.2f}"  «{tf.text[:52]}…»'))

if not issues:
    print('✓ καμία υπερχείλιση')
for n, kind, msg in issues:
    print(f'σ{n:02} · {kind:16} · {msg}')
print(f'\nσύνολο: {len(issues)}')
