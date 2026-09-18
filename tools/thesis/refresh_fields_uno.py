#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Ανανεώνει πίνακα περιεχομένων, καταλόγους και πεδία PAGEREF μέσω LibreOffice.

Χωρίς αυτό το βήμα, ο πίνακας περιεχομένων δεν δείχνει τη νέα ενότητα 9.12 και
τα Σχήματα 84-88 εμφανίζονται στον κατάλογο με σελίδα «0».
"""
import os
import subprocess
import sys
import time
from pathlib import Path

sys.path.insert(0, "/usr/lib/python3/dist-packages")
import uno
from com.sun.star.beans import PropertyValue


def prop(name, value):
    p = PropertyValue()
    p.Name, p.Value = name, value
    return p


def connect(tries=40):
    ctx = uno.getComponentContext()
    resolver = ctx.ServiceManager.createInstanceWithContext(
        "com.sun.star.bridge.UnoUrlResolver", ctx)
    url = "uno:socket,host=127.0.0.1,port=2002;urp;StarOffice.ComponentContext"
    for _ in range(tries):
        try:
            return resolver.resolve(url)
        except Exception:
            time.sleep(1)
    sys.exit("δεν συνδέθηκε στο LibreOffice")


def main(path):
    path = Path(path).resolve()
    profile = "/tmp/lo_profile_v84"
    subprocess.Popen([
        "soffice", "--headless", "--norestore", "--invisible",
        "-env:UserInstallation=file://" + profile,
        "--accept=socket,host=127.0.0.1,port=2002;urp;",
    ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    ctx = connect()
    desktop = ctx.ServiceManager.createInstanceWithContext(
        "com.sun.star.frame.Desktop", ctx)
    doc = desktop.loadComponentFromURL(
        uno.systemPathToFileUrl(str(path)), "_blank", 0,
        (prop("Hidden", True), prop("UpdateDocMode", 3)))

    for _ in range(3):
        doc.refresh()
        idx = doc.getDocumentIndexes()
        for i in range(idx.getCount()):
            idx.getByIndex(i).update()
        doc.getTextFields().refresh()
        cursor = doc.getText().createTextCursor()
        doc.getCurrentController().getViewCursor().gotoRange(cursor, False)
        time.sleep(1)

    doc.store()
    pages = doc.getCurrentController().PageCount

    if len(sys.argv) > 2:
        pdf = Path(sys.argv[2]).resolve()
        # χωρίς απώλειες: αλλιώς οι εικόνες πέφτουν σε JPEG και το αρχείο
        # βγαίνει στο μισό μέγεθος — αυτό είναι το σήμα αποτυχίας
        data = uno.Any("[]com.sun.star.beans.PropertyValue", (
            prop("UseLosslessCompression", True),
            prop("ReduceImageResolution", False),
            prop("Quality", 100),
            prop("ExportBookmarks", True),
            prop("ExportLinksRelativeFsys", False),
            prop("UseTaggedPDF", True),
        ))
        args = (prop("FilterName", "writer_pdf_Export"), PropertyValue())
        args[1].Name = "FilterData"
        args[1].Value = data
        doc.storeToURL(uno.systemPathToFileUrl(str(pdf)), args)
        print("pdf:", pdf)
    doc.close(False)
    try:
        desktop.terminate()
    except Exception:
        pass
    print("σελίδες:", pages)


if __name__ == "__main__":
    main(sys.argv[1])
