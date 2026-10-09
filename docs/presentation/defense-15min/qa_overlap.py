# -*- coding: utf-8 -*-
"""Βρίσκει (α) κείμενο που πέφτει στη ζώνη του footer, (β) πλαίσια κειμένου που
επικαλύπτονται μεταξύ τους, και (γ) κείμενο που πέφτει μέσα σε ΞΕΝΟ διακοσμητικό
κουτί — δηλαδή σε κουτί που δεν το περιέχει ολόκληρο (φόντο/κάρτα του)."""
import sys
from pptx import Presentation

EMU = 914400.0
FOOTER_TOP = 6.98
TOL = 0.02

P = Presentation(sys.argv[1])
issues = []

def rect(sh):
    return (sh.left / EMU, sh.top / EMU, (sh.width or 0) / EMU, (sh.height or 0) / EMU)

def contains(outer, inner):
    ox, oy, ow, oh = outer
    ix, iy, iw, ih = inner
    return ox - TOL <= ix and oy - TOL <= iy and ox + ow + TOL >= ix + iw and oy + oh + TOL >= iy + ih

for n, s in enumerate(P.slides, 1):
    texts, decos = [], []
    for sh in s.shapes:
        if sh.left is None:
            continue
        r = rect(sh)
        has_text = sh.has_text_frame and sh.text_frame.text.strip()
        if has_text:
            label = sh.text_frame.text.strip().replace('\n', ' ')[:44]
            if r[1] >= FOOTER_TOP:
                continue
            if r[1] + r[3] > FOOTER_TOP + TOL:
                issues.append((n, 'ΖΩΝΗ FOOTER', f'φτάνει ως {r[1] + r[3]:.2f}"  «{label}…»'))
            texts.append((r, label))
        elif r[2] > 0.3 and r[3] > 0.15 and r[2] < 13.0:
            # διακοσμητικό κουτί αρκετά μεγάλο ώστε να μετράει (όχι λεπτή ράβδος/γραμμή)
            decos.append(r)

    for i in range(len(texts)):
        for j in range(i + 1, len(texts)):
            (ax, ay, aw, ah), al = texts[i]
            (bx, by, bw, bh), bl = texts[j]
            ox = min(ax + aw, bx + bw) - max(ax, bx)
            oy = min(ay + ah, by + bh) - max(ay, by)
            if ox > TOL and oy > TOL:
                issues.append((n, 'ΕΠΙΚΑΛΥΨΗ', f'{ox:.2f}"x{oy:.2f}"  «{al}…»  ⟷  «{bl}…»'))

    for tr, label in texts:
        for d in decos:
            if contains(d, tr):
                continue                      # το κείμενο κάθεται μέσα στο δικό του κουτί — εντάξει
            ox = min(d[0] + d[2], tr[0] + tr[2]) - max(d[0], tr[0])
            oy = min(d[1] + d[3], tr[1] + tr[3]) - max(d[1], tr[1])
            if ox > TOL and oy > TOL:
                issues.append((n, 'ΜΕΣΑ ΣΕ ΚΟΥΤΙ',
                               f'{ox:.2f}"x{oy:.2f}" σε κουτί @({d[0]:.2f},{d[1]:.2f}) '
                               f'{d[2]:.2f}x{d[3]:.2f}  «{label}…»'))

if not issues:
    print('✓ καμία επικάλυψη, καμία παραβίαση του footer')
for n, kind, msg in issues:
    print(f'σ{n:02} · {kind:14} · {msg}')
print(f'\nσύνολο: {len(issues)}')
