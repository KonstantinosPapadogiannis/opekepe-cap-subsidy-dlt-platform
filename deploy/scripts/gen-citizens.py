#!/usr/bin/env python3
"""
gen-citizens.py — bulk-provision realistic Greek citizens into AADE's registries.

CONCEPT
-------
In real life a farmer ALREADY has an ΑΦΜ and Taxisnet credentials issued by AADE —
they are not "created" by OPEKEPE. This tool pre-populates AADE's two sovereign
tables so many such pre-existing citizens are ready to log in and drive the real
onboarding themselves:

  1. tax_records        — the fiscal registry (is this a real taxpayer? compliant?)
  2. taxisnet_accounts  — the Taxisnet credential store (ΑΦΜ + bcrypt password)

It calls AADE's own admin API (the same endpoints a tax-authority clerk would use):
  POST /api/admin/registry            → upsert the tax record
  POST /api/admin/taxisnet/provision  → create the Taxisnet login (server bcrypts)

After this, each citizen can: log into the Taxisnet mock (:8182) with ΑΦΜ+password →
submit an OPEKEPE registration → receive the one-time wallet secret by email → enroll
their wallet. (A full ΕΑΕ additionally needs land in the Regional/ΛΠΙΣ registries —
out of scope here; this seeds the identity/auth layer only.)

Deterministic (fixed RNG seed) so re-runs produce the SAME citizens and the written
credentials file stays valid; both endpoints upsert, so re-running is idempotent.
"""

import argparse
import json
import os
import random
import sys
import urllib.error
import urllib.request

# (Greek display form, Greeklish form used to build a memorable password/email)
MALE = [
    ("Γεώργιος", "Georgios"), ("Ιωάννης", "Ioannis"), ("Κωνσταντίνος", "Konstantinos"),
    ("Δημήτριος", "Dimitrios"), ("Νικόλαος", "Nikolaos"), ("Παναγιώτης", "Panagiotis"),
    ("Βασίλειος", "Vasileios"), ("Χρήστος", "Christos"), ("Αθανάσιος", "Athanasios"),
    ("Αντώνιος", "Antonios"), ("Εμμανουήλ", "Emmanouil"), ("Σπυρίδων", "Spyridon"),
    ("Ευάγγελος", "Evangelos"), ("Στέφανος", "Stefanos"), ("Θεόδωρος", "Theodoros"),
    ("Απόστολος", "Apostolos"), ("Μιχαήλ", "Michail"), ("Χαράλαμπος", "Charalampos"),
    ("Ανδρέας", "Andreas"), ("Πέτρος", "Petros"), ("Σωτήριος", "Sotirios"),
    ("Ηλίας", "Ilias"), ("Αλέξανδρος", "Alexandros"), ("Θωμάς", "Thomas"),
    ("Φώτιος", "Fotios"),
]
FEMALE = [
    ("Μαρία", "Maria"), ("Ελένη", "Eleni"), ("Αικατερίνη", "Aikaterini"),
    ("Βασιλική", "Vasiliki"), ("Σοφία", "Sofia"), ("Αγγελική", "Angeliki"),
    ("Γεωργία", "Georgia"), ("Δήμητρα", "Dimitra"), ("Κωνσταντίνα", "Konstantina"),
    ("Παναγιώτα", "Panagiota"), ("Χριστίνα", "Christina"), ("Ιωάννα", "Ioanna"),
    ("Αναστασία", "Anastasia"), ("Παρασκευή", "Paraskevi"), ("Ευαγγελία", "Evangelia"),
    ("Θεοδώρα", "Theodora"), ("Δέσποινα", "Despoina"), ("Άννα", "Anna"),
    ("Ζωή", "Zoi"), ("Χρυσούλα", "Chrysoula"), ("Σταυρούλα", "Stavroula"),
    ("Φωτεινή", "Foteini"), ("Πηνελόπη", "Penelopi"), ("Καλλιόπη", "Kalliopi"),
    ("Αργυρώ", "Argyro"),
]
# Surnames as (male form, female form). Many Greek surnames are the indeclinable
# genitive (-ου) and identical for both genders; others inflect (-ος/-ου, -ης/-ου).
SURNAMES = [
    ("Παπαδόπουλος", "Παπαδοπούλου"), ("Παπαδημητρίου", "Παπαδημητρίου"),
    ("Οικονόμου", "Οικονόμου"), ("Γεωργίου", "Γεωργίου"), ("Βασιλείου", "Βασιλείου"),
    ("Νικολάου", "Νικολάου"), ("Αντωνίου", "Αντωνίου"), ("Δημητρίου", "Δημητρίου"),
    ("Κωνσταντίνου", "Κωνσταντίνου"), ("Αθανασίου", "Αθανασίου"), ("Παππάς", "Παππά"),
    ("Βλάχος", "Βλάχου"), ("Αγγελόπουλος", "Αγγελοπούλου"), ("Δημόπουλος", "Δημοπούλου"),
    ("Νικολόπουλος", "Νικολοπούλου"), ("Γιαννόπουλος", "Γιαννοπούλου"),
    ("Χριστόπουλος", "Χριστοπούλου"), ("Θεοδωρόπουλος", "Θεοδωροπούλου"),
    ("Παπανικολάου", "Παπανικολάου"), ("Καραγιάννης", "Καραγιάννη"), ("Μακρής", "Μακρή"),
    ("Στεφανίδης", "Στεφανίδου"), ("Παυλίδης", "Παυλίδου"), ("Σαββίδης", "Σαββίδου"),
    ("Ιωαννίδης", "Ιωαννίδου"), ("Κωνσταντινίδης", "Κωνσταντινίδου"), ("Χατζής", "Χατζή"),
    ("Μαυρίδης", "Μαυρίδου"), ("Τσιώνης", "Τσιώνη"), ("Καρανίκας", "Καρανίκα"),
]
TAX_OFFICES = [
    "ΔΟΥ Λάρισας", "ΔΟΥ Καρδίτσας", "ΔΟΥ Τρικάλων", "ΔΟΥ Βόλου", "ΔΟΥ Σερρών",
    "ΔΟΥ Δράμας", "ΔΟΥ Κιλκίς", "ΔΟΥ Κατερίνης", "ΔΟΥ Κοζάνης", "ΔΟΥ Ιωαννίνων",
    "ΔΟΥ Άρτας", "ΔΟΥ Αγρινίου", "ΔΟΥ Ηρακλείου", "ΔΟΥ Χανίων", "ΔΟΥ Ρόδου",
    "ΔΟΥ Λαμίας", "ΔΟΥ Ξάνθης", "ΔΟΥ Κομοτηνής", "ΔΟΥ Έδεσσας", "ΔΟΥ Βέροιας",
]
INSURANCE_CLASSES = ["ΕΦΚΑ Αγροτών", "ΟΓΑ 1", "ΟΓΑ 2", "ΕΦΚΑ Α", "ΕΦΚΑ Β"]
REJECTION_CODES = ["OUTSTANDING_TAX_DEBT", "NON_COMPLIANT_FILING", "AFM_INACTIVE"]
PASS_SYMBOLS = "!@#"

# ΑΦΜ already used by the curated 7-scenario seed + the manual test citizen — never reuse.
RESERVED_AFMS = {
    "800123456", "600345678", "700234567", "711456789", "722567890",
    "633678901", "211789012", "090123456",
}


def afm_check_digit(base8: str) -> int:
    """Greek ΑΦΜ checksum: weighted sum of the first 8 digits, mod 11, mod 10."""
    s = sum(int(base8[i]) * (1 << (8 - i)) for i in range(8))
    return (s % 11) % 10


def make_afm(rnd: random.Random, used: set) -> str:
    """A valid 9-digit ΑΦΜ (real checksum), unique and not reserved."""
    while True:
        base = str(rnd.randint(1, 4)) + "".join(str(rnd.randint(0, 9)) for _ in range(7))
        afm = base + str(afm_check_digit(base))
        if afm not in used and afm not in RESERVED_AFMS:
            used.add(afm)
            return afm


def generate(n: int, seed: int):
    rnd = random.Random(seed)
    used = set()
    people = []
    for _ in range(n):
        male = rnd.random() < 0.6
        first_gr, first_lat = rnd.choice(MALE if male else FEMALE)
        sur = rnd.choice(SURNAMES)[0 if male else 1]
        afm = make_afm(rnd, used)

        young = rnd.random() < 0.15
        category = "YOUNG" if young else "PROFESSIONAL"
        birth = rnd.randint(1988, 2003) if young else rnd.randint(1956, 1985)

        compliant = rnd.random() > 0.08  # ~8% have a tax issue → staff-review path
        password = f"{first_lat}{rnd.choice(PASS_SYMBOLS)}{birth}"  # always >= 8 chars
        email = f"{first_lat.lower()}.{afm[-4:]}@citizen.gov.gr"

        dd, mm, yy = rnd.randint(1, 28), rnd.randint(1, 12), birth % 100
        amka = f"{dd:02d}{mm:02d}{yy:02d}{rnd.randint(0, 99999):05d}"

        people.append({
            "afm": afm,
            "fullName": f"{first_gr} {sur}",
            "firstName": first_gr,
            "lastName": sur,
            "password": password,
            "email": email,
            "category": category,
            "birthYear": birth,
            "taxCompliant": compliant,
            "confirmedCategory": category,
            "insuranceActive": compliant,
            "rejectionCode": "" if compliant else rnd.choice(REJECTION_CODES),
            "taxId": f"GR{afm}",
            "amka": amka,
            "annualIncome": round(rnd.uniform(8000, 42000), 2),
            "debtAmount": 0.0 if compliant else round(rnd.uniform(500, 6000), 2),
            "farmerSinceYear": rnd.randint(max(1985, birth + 18), 2022),
            "insuranceClass": rnd.choice(INSURANCE_CLASSES),
            "taxOffice": rnd.choice(TAX_OFFICES),
        })
    return people


def post(url: str, token: str, payload: dict, timeout: int = 20):
    body = json.dumps(payload).encode()
    req = urllib.request.Request(url, data=body, method="POST",
                                 headers={"Content-Type": "application/json",
                                          "Authorization": f"Bearer {token}"})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()
    except Exception as e:  # noqa: BLE001 — surface any transport error to the caller
        return 0, str(e)


def main():
    ap = argparse.ArgumentParser(description="Provision N realistic Greek Taxisnet citizens.")
    ap.add_argument("--count", type=int, default=100)
    ap.add_argument("--seed", type=int, default=20260715, help="RNG seed (determinism).")
    ap.add_argument("--aade-url", default="http://localhost:8091")
    ap.add_argument("--creds-file", required=True)
    args = ap.parse_args()

    token = os.environ.get("AADE_TOKEN", "")
    aade = args.aade_url.rstrip("/")
    people = generate(args.count, args.seed)

    ok, tax_fail, tn_fail = 0, 0, 0
    lines = [
        "# ─────────────────────────────────────────────────────────────────────",
        "# Taxisnet CITIZEN credentials — generated by seed-citizens.sh (DEV ONLY)",
        "# ΜΗΝ το κάνετε commit. Login: http://localhost:8182  (ΑΦΜ + κωδικός)",
        f"# count: {len(people)}",
        "#",
        "# {:<11} {:<18} {:<28} {:<12} {}".format("ΑΦΜ", "ΚΩΔΙΚΟΣ", "ΟΝΟΜΑ", "ΚΑΤΗΓΟΡΙΑ", "TAX"),
    ]

    for i, p in enumerate(people, 1):
        # 1) tax record (the taxpayer must exist before a Taxisnet login can be provisioned)
        rec = {k: p[k] for k in (
            "afm", "taxCompliant", "confirmedCategory", "insuranceActive", "rejectionCode",
            "taxId", "amka", "annualIncome", "debtAmount", "farmerSinceYear",
            "insuranceClass", "taxOffice")}
        rec["clearanceDate"] = ""
        st1, body1 = post(f"{aade}/api/admin/registry", token, rec)
        if st1 != 200:
            tax_fail += 1
            print(f"  [{i}/{len(people)}] {p['afm']} tax-record FAIL ({st1}): {body1[:120]}", file=sys.stderr)
            continue

        # 2) Taxisnet credential (server bcrypts the password, sets status=active)
        st2, body2 = post(f"{aade}/api/admin/taxisnet/provision", token, {
            "afm": p["afm"], "fullName": p["fullName"], "email": p["email"],
            "password": p["password"]})
        if st2 != 200:
            tn_fail += 1
            print(f"  [{i}/{len(people)}] {p['afm']} taxisnet FAIL ({st2}): {body2[:120]}", file=sys.stderr)
            continue

        ok += 1
        lines.append("{:<13} {:<18} {:<28} {:<12} {}".format(
            p["afm"], p["password"], p["fullName"], p["category"],
            "compliant" if p["taxCompliant"] else "NON-COMPLIANT"))
        if i % 20 == 0 or i == len(people):
            print(f"  … provisioned {i}/{len(people)}", file=sys.stderr)

    with open(args.creds_file, "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")

    print(f"\n✓ provisioned={ok}  tax_fail={tax_fail}  taxisnet_fail={tn_fail}", file=sys.stderr)
    print(f"✓ credentials → {args.creds_file}", file=sys.stderr)
    sys.exit(0 if ok > 0 and tax_fail == 0 and tn_fail == 0 else 1)


if __name__ == "__main__":
    main()
