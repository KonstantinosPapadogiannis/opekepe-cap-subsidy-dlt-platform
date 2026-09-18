# -*- coding: utf-8 -*-
"""Παράγει το SPEAKER_NOTES.md από τις σημειώσεις του χτισμένου .pptx.
Μην επεξεργάζεσαι το .md με το χέρι — άλλαξε το build_defense_15min.py."""
import io, pathlib, re
from pptx import Presentation

HERE = pathlib.Path(__file__).resolve().parent
P = Presentation(str(HERE / 'HUA_Μέρος_Β_15min_v2.pptx'))
OLD = io.open(HERE / 'SPEAKER_NOTES.md', encoding='utf-8').read()

rows, body, tot = [], [], 0
for i, s in enumerate(P.slides, 1):
    raw = s.notes_slide.notes_text_frame.text
    head, _, note = raw.partition('\n\n')
    m = re.search(r'(\d+)\s*sec', head)
    sec = int(m.group(1)) if m else 0
    # ο τίτλος είναι το πρώτο μπλε bold κείμενο της διαφάνειας
    ttl = ''
    for sh in s.shapes:
        if sh.has_text_frame and sh.text_frame.text.strip():
            t = sh.text_frame.text.strip()
            if len(t) > 6 and not t.isdigit():
                ttl = t.replace('\n', ' '); break
    tot += sec
    rows.append('| %d | %s | %d:%02d | %d:%02d |' % (i, ttl, sec // 60, sec % 60, tot // 60, tot % 60))
    body.append('### %02d · %s  \n`%d:%02d`\n\n%s' % (i, ttl, sec // 60, sec % 60, note.strip()))

pre  = OLD.split('| # | Διαφάνεια')[0]
mid  = OLD.split('**Σύνολο 20:00**')[1].split('## Ανά διαφάνεια')[0]
post = OLD.split('---\n\n## Ερωτήσεις')[1] if '---\n\n## Ερωτήσεις' in OLD else ''

out = (pre + '| # | Διαφάνεια | Διάρκεια | Σωρευτικά |\n|---|---|---|---|\n'
       + '\n'.join(rows) + '\n\n**Σύνολο 20:00**' + mid
       + '## Ανά διαφάνεια\n\n' + '\n\n'.join(body)
       + ('\n\n---\n\n## Ερωτήσεις' + post if post else '\n'))
io.open(HERE / 'SPEAKER_NOTES.md', 'w', encoding='utf-8').write(out)
print('SPEAKER_NOTES.md: %d διαφάνειες, σύνολο %d:%02d' % (len(rows), tot // 60, tot % 60))
