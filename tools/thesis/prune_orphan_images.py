#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Πετάει τα ορφανά media ενός .docx.

Όταν αντικαθιστούμε την εικόνα μιας παραγράφου, το παλιό image part μένει μέσα
στο αρχείο: κανείς δεν το δείχνει, αλλά το βάρος του μένει. Εδώ κρατάμε μόνο
όσα media αναφέρονται πραγματικά από κάποιο relationship που χρησιμοποιείται.

    python3 tools/thesis/prune_orphan_images.py <docx>
"""
import re
import shutil
import sys
import zipfile
from pathlib import Path


def main(path):
    path = Path(path)
    src = zipfile.ZipFile(path)
    names = set(src.namelist())

    used_ids = {}
    for name in names:
        if name.endswith(".xml") and (name.startswith("word/") or name == "document.xml"):
            body = src.read(name).decode("utf-8", "ignore")
            used_ids[name] = set(re.findall(r'r:(?:embed|id|link|pict)="([^"]+)"', body))

    keep_media = set()
    drop_rel_by_part = {}
    for rels in [n for n in names if n.startswith("word/_rels/") and n.endswith(".rels")]:
        owner = "word/" + Path(rels).name[:-5]
        used = used_ids.get(owner, set())
        text = src.read(rels).decode("utf-8")
        drop = []
        for entry in re.findall(r"<Relationship\b[^>]*/>", text):
            target = re.search(r'Target="([^"]+)"', entry)
            rid = re.search(r'Id="([^"]+)"', entry)
            if not target or not rid:
                continue
            tgt = target.group(1)
            if "media/" not in tgt:
                continue
            part = "word/" + tgt.replace("../", "")
            if rid.group(1) in used:
                keep_media.add(part)
            else:
                drop.append(entry)
        if drop:
            drop_rel_by_part[rels] = drop

    media = {n for n in names if n.startswith("word/media/")}
    orphans = media - keep_media
    if not orphans:
        print("κανένα ορφανό media")
        return

    tmp = path.with_suffix(".pruned.docx")
    with zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED) as out:
        for item in src.infolist():
            if item.filename in orphans:
                continue
            data = src.read(item.filename)
            if item.filename in drop_rel_by_part:
                text = data.decode("utf-8")
                for entry in drop_rel_by_part[item.filename]:
                    target = re.search(r'Target="([^"]+)"', entry).group(1)
                    part = "word/" + target.replace("../", "")
                    if part in orphans:
                        text = text.replace(entry, "")
                data = text.encode("utf-8")
            out.writestr(item, data)
    src.close()
    before = path.stat().st_size
    shutil.move(str(tmp), str(path))
    print("ορφανά media: %d — %.1f MB → %.1f MB"
          % (len(orphans), before / 1e6, path.stat().st_size / 1e6))


if __name__ == "__main__":
    main(sys.argv[1])
