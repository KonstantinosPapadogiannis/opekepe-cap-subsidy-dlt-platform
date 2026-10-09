# -*- coding: utf-8 -*-
"""Ελέγχει αν το ΠΡΑΓΜΑΤΙΚΟ ύψος κάθε κειμένου χωράει μέσα στο κουτί που το περιβάλλει.

Ο `qa_geometry.py` συγκρίνει το κείμενο με το ΔΗΛΩΜΕΝΟ πλαίσιό του — που είναι συχνά
σκόπιμα κοντό (π.χ. 0,56") ενώ το κείμενο απλώνεται ελεύθερα προς τα κάτω, γιατί το
`auto_size` είναι κλειστό. Έτσι μια κάρτα δείχνει καθαρή στον έλεγχο αλλά ξεχειλίζει
οπτικά κάτω από το χρωματιστό φόντο της.

Εδώ: για κάθε κείμενο βρίσκουμε το ΣΤΕΝΟΤΕΡΟ διακοσμητικό κουτί που ξεκινά πάνω του και
το περιέχει οριζόντια — δηλαδή την κάρτα του — και ελέγχουμε αν το κείμενο, στο ύψος που
πραγματικά χρειάζεται, ξεπερνά τον πάτο της."""
import pathlib
import sys

from pptx import Presentation
from pptx.util import Emu

EMU = 914400.0
ADV = {'DejaVu Sans Mono': 0.602}
DEF_ADV = 0.50
PAD = 0.06          # ανοχή: πόσο κοντά στον πάτο της κάρτας επιτρέπεται να φτάσει

HERE = pathlib.Path(__file__).resolve().parent
P = Presentation(sys.argv[1] if len(sys.argv) > 1 else str(HERE / 'HUA_Μέρος_Β_15min_v3.pptx'))


def needed_height(sh, w):
    """Ύψος που θέλει πραγματικά το κείμενο, με τις μετρικές του LibreOffice."""
    tf = sh.text_frame
    need = 0.0
    for p in tf.paragraphs:
        runs = p.runs
        size = next((r.font.size.pt for r in runs if r.font.size), 12.0)
        font = next((r.font.name for r in runs if r.font.name), 'Arial')
        adv = ADV.get(font, DEF_ADV)
        ls = p.line_spacing
        lh = (ls.pt if isinstance(ls, Emu) or hasattr(ls, 'pt')
              else size * 1.2 * (ls if ls else 1.0))
        tw = len(p.text) * size * adv / 72.0
        nl = max(1, int(tw / w) + (1 if tw % w else 0)) if (tf.word_wrap and w > 0 and tw) else 1
        need += nl * lh / 72.0
        if p.space_after:
            need += p.space_after.pt / 72.0
    return need


issues = []
for n, s in enumerate(P.slides, 1):
    texts, decos = [], []
    for sh in s.shapes:
        if sh.left is None:
            continue
        r = (sh.left / EMU, sh.top / EMU, (sh.width or 0) / EMU, (sh.height or 0) / EMU)
        if sh.has_text_frame and sh.text_frame.text.strip():
            texts.append((r, sh))
        elif r[2] > 0.5 and r[3] > 0.3:
            decos.append(r)

    for (tx, ty, tw_, th), sh in texts:
        # η κάρτα του κειμένου: το στενότερο κουτί που το περιέχει οριζόντια
        # και ξεκινά πάνω από την κορυφή του
        host = None
        for d in decos:
            if not (d[0] <= tx + 0.02 and d[0] + d[2] >= tx + tw_ - 0.02 and d[1] <= ty + 0.02):
                continue
            # η κάρτα πρέπει να ξεκινά κοντά στο κείμενο (είναι το κουτί του, όχι το φόντο
            # της μισής διαφάνειας) και το κείμενο να ξεκινά μέσα στο ύψος της
            if ty - d[1] > 0.9 or ty > d[1] + d[3]:
                continue
            if host is None or d[2] * d[3] < host[2] * host[3]:
                host = d
        if host is None or host[3] > 3.0:
            continue
        need = needed_height(sh, tw_)
        bottom = ty + need
        limit = host[1] + host[3]
        if bottom > limit - PAD:
            issues.append((n, f'φτάνει {bottom:.2f}" · κάρτα ως {limit:.2f}" '
                              f'(θέλει {need:.2f}" σε πλαίσιο {th:.2f}")  '
                              f'«{sh.text_frame.text.strip()[:46]}…»'))

if not issues:
    print('✓ κανένα κείμενο δεν ξεχειλίζει από την κάρτα του')
for n, msg in issues:
    print(f'σ{n:02} · ΞΕΧΕΙΛΙΖΕΙ · {msg}')
print(f'\nσύνολο: {len(issues)}')
