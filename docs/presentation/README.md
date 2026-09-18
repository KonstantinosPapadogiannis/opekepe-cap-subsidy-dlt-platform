# Παρουσιάσεις υπεράσπισης — Μέρος Β

Δύο εκδόσεις του deck. Η ενεργή είναι η **defense-15min**.

| Φάκελος | Διαφάνειες | Προϋπολογισμός | Κατάσταση |
|---|---|---|---|
| [defense-15min](defense-15min/) | 20 | 15:00 διαφάνειες + 5:00 live demo + 10:00 ερωτήσεις | ενεργή |
| [defense-20min](defense-20min/) | 18 κύριες + 37 κρυφές | 19:00 συνολικά, 4:00 demo | προηγούμενη, διατηρείται |

## defense-15min

- `HUA_Μέρος_Β_15min_v2.pdf` — αυτό προβάλλεται.
- `HUA_Μέρος_Β_15min_v2.pptx` — μόνο για επεξεργασία.
- `DEMO_AND_REHEARSAL.md` — προετοιμασία, τα έξι βήματα του demo, ακρίβεια στη διατύπωση.
- `SPEAKER_NOTES.md` — χρονισμός ανά διαφάνεια και σημειώσεις ομιλητή, παράγεται από το `.pptx`.
- `build_defense_15min.py` — χτίζει το `.pptx` από το μηδέν. Διαβάζει τα σχήματα της έκθεσης από
  το `docs/figures/part-b/` και τα λογότυπα από το `assets/` δίπλα του.
- `qa_geometry.py` — στατικός έλεγχος γεωμετρίας πάνω στο παραγόμενο `.pptx`.
- `preview/` — οι 20 σελίδες ως PNG, για γρήγορη ματιά χωρίς άνοιγμα του PDF.

```bash
python docs/presentation/defense-15min/build_defense_15min.py
python docs/presentation/defense-15min/qa_geometry.py
soffice --headless --convert-to pdf --outdir docs/presentation/defense-15min \
        docs/presentation/defense-15min/HUA_Μέρος_Β_15min_v2.pptx
```

Απαιτήσεις: `python-pptx`, `Pillow`, LibreOffice, και οι γραμματοσειρές Arial (ή Liberation Sans)
και DejaVu Sans Mono. Δεν χρησιμοποιείται Calibri — δεν υπάρχει στο μηχάνημα και το LibreOffice
την υποκαθιστούσε σιωπηλά.
