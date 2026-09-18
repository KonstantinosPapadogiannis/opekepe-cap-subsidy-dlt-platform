# -*- coding: utf-8 -*-
"""Παράγει το SPEAKER_NOTES.md από τις σημειώσεις του χτισμένου .pptx.
Μην επεξεργάζεσαι το .md με το χέρι — άλλαξε το build_defense_15min.py και ξαναχτίσε."""
import io, pathlib, re
from pptx import Presentation
from pptx.util import Emu

HERE = pathlib.Path(__file__).resolve().parent
DECK = HERE / 'HUA_Μέρος_Β_15min_v3.pptx'
P = Presentation(str(DECK))
DEMO_SEC = 300


def title_of(slide):
    """Ο τίτλος: το μεγαλύτερο bold κείμενο στη ζώνη τίτλου. Οι διαφάνειες χωρίς
    ζώνη τίτλου (εξώφυλλο, ευχαριστώ) ψάχνονται σε όλο το πάνω μισό."""
    def scan(limit):
        best, best_size = '', -1
        for sh in slide.shapes:
            if not sh.has_text_frame or not sh.text_frame.text.strip():
                continue
            if sh.top is None or sh.top > Emu(int(limit * 914400)):
                continue
            for para in sh.text_frame.paragraphs:
                for r in para.runs:
                    sz = r.font.size.pt if r.font.size else 0
                    if r.font.bold and sz > best_size:
                        best_size, best = sz, sh.text_frame.text.strip().replace('\n', ' ')
        return best
    return scan(1.05) or scan(4.5) or '(χωρίς τίτλο)'


rows, body, tot, words = [], [], 0, 0
for i, s in enumerate(P.slides, 1):
    raw = s.notes_slide.notes_text_frame.text
    head, _, note = raw.partition('\n\n')
    note = note.strip()
    hidden = s.element.get('show') == '0'
    m = re.search(r'(\d+)\s*sec', head)
    sec = int(m.group(1)) if m else 0
    ttl = title_of(s)
    if hidden:
        rows.append('| Β | %s | εφεδρική | — |' % ttl)
        body.append('### %s · %s  \n_εφεδρική διαφάνεια — δείχνεται μόνο σε ερώτηση_\n\n%s' % (head.strip(), ttl, note))
        continue
    tot += sec
    spoken = note
    for marker in ('ΠΡΙΝ', 'ΧΡΟΝΙΣΜΟΣ', 'ΑΝ ΚΟΛΛΗΣΕΙ', 'ΕΤΟΙΜΕΣ'):
        k = spoken.find(marker)
        if k > 0:
            spoken = spoken[:k]
    words += len(spoken.split())
    dur = 'live 5:00' if sec == DEMO_SEC else ('—' if sec == 0 else '%d:%02d' % (sec // 60, sec % 60))
    rows.append('| %d | %s | %s | %d:%02d |' % (i, ttl, dur, tot // 60, tot % 60))
    body.append('### %02d · %s  \n`%s`\n\n%s' % (i, ttl, dur, note))

slides_only = tot - DEMO_SEC
out = io.StringIO()
out.write('# Σημειώσεις ομιλητή — Μέρος Β\n\n')
out.write('Παράγεται από τις σημειώσεις του `%s` με το `gen_notes.py`. '
          'Μην το επεξεργάζεσαι με το χέρι: άλλαξε το `build_defense_15min.py` και ξαναχτίσε.\n\n' % DECK.name)
out.write('## Χρονισμός\n\n| # | Διαφάνεια | Διάρκεια | Σωρευτικά |\n|---|---|---|---|\n')
out.write('\n'.join(rows))
out.write('\n\n**Διαφάνειες %d:%02d · live demo 5:00 · σύνολο %d:%02d.** '
          'Μένουν 10 λεπτά για ερωτήσεις.\n\n' % (slides_only // 60, slides_only % 60, tot // 60, tot % 60))
out.write('Ο εκφωνούμενος λόγος είναι %d λέξεις (χωρίς τις λίστες ελέγχου και τις εφεδρικές διαφάνειες). Στις 120 λέξεις/λεπτό — αργός ρυθμός — βγαίνουν σε %d:%02d, '
          'συν περίπου 30 δευτερόλεπτα μεταβάσεων. Ο χρονισμός είναι προϋπολογισμός, όχι μετρημένη πρόβα: '
          'αν σε πρόβα με χρονόμετρο ξεπεράσει τα 15:00, κόβουμε περιεχόμενο — δεν ανεβάζουμε ρυθμό ομιλίας.\n\n'
          % (words, int(words / 120 * 60) // 60, int(words / 120 * 60) % 60))
out.write('Καμία αναφορά χρόνου δεν εμφανίζεται πάνω στις διαφάνειες.\n\n---\n\n## Ανά διαφάνεια\n\n')
out.write('\n\n'.join(body))
out.write('\n')
io.open(HERE / 'SPEAKER_NOTES.md', 'w', encoding='utf-8').write(out.getvalue())
print('SPEAKER_NOTES.md: %d διαφάνειες, ορατές %d:%02d, %d λέξεις' % (len(rows), tot // 60, tot % 60, words))
