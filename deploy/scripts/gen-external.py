#!/usr/bin/env python3
"""
gen-external.py — bulk-provision the per-org EXTERNAL registries for the SAME
citizens that gen-citizens.py created in AADE, so any of them can drive the real
entitlement/ΕΑΕ chaincode flows end-to-end.

CONCEPT
-------
seed-citizens.sh populates AADE's *identity + fiscal* layer (tax_records +
taxisnet_accounts). But a full chaincode run also reads each authority's OWN
sovereign registry:

  • Regional (Περιφέρεια)  — land_holdings / land_parcels  (κτηματολόγιο)
  • OPEKEPE  (ΛΠΙΣ)        — lpis_holdings                 (εθνικό cross-check)
  • Bank                   — bank_accounts                 (core banking)
  • Ministry (Υπουργείο)   — national_reserve              (Εθνικό Απόθεμα)

This tool reuses gen-citizens.py's DETERMINISTIC generator (same --seed → exact
same ΑΦΜ set) and, for each citizen, provisions a matching land holding, the
national ΛΠΙΣ figures that confirm it (0-diff, so no penalty), and a working
bank account. It also configures the single global National Reserve once.

It calls each authority's own admin API — the same endpoints a clerk of that
authority would use — NOT the browser and NOT raw SQL:

  Regional  POST {regional}/api/admin/registry        body = LandRecord
  OPEKEPE   POST {opekepe}/api/admin/lpis-registry     body = LPISRecord
  Bank      POST {bank}/api/admin/registry             body = BankAccount
  Ministry  POST {ministry}/api/admin/reserve          body = ReserveConfig

Each authority trusts its OWN Keycloak realm, so the caller (seed-registries.sh)
mints one token per realm and passes them in as REGIONAL_TOKEN / OPEKEPE_TOKEN /
BANK_TOKEN / MINISTRY_TOKEN. A target whose URL is empty is skipped (its backend
is down). Every endpoint upserts, so re-running with the same seed is idempotent.
"""

import argparse
import importlib.util
import json
import os
import random
import sys
import urllib.error
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))


def load_citizens_generator():
    """Import generate() from the sibling gen-citizens.py (hyphenated filename)."""
    path = os.path.join(HERE, "gen-citizens.py")
    spec = importlib.util.spec_from_file_location("gen_citizens", path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod.generate


# Region tag + a plausible block series for realistic parcel IDs (GR_<REG>_<block>).
REGIONS = ["LA", "KI", "TR", "SE", "DR", "KA", "IO", "HE", "ME", "AC", "EU", "PE", "FL", "GR", "RO"]
LAND_CATEGORIES = ["ARABLE_RAINFED", "ARABLE_IRRIGATED", "PERMANENT_CROP", "PASTURE"]
BANKS = [
    ("Εθνική Τράπεζα", "ETHNGRAA"),
    ("Τράπεζα Πειραιώς", "PIRBGRAA"),
    ("Alpha Bank", "CRBAGRAA"),
    ("Eurobank", "ERBKGRAA"),
]


def make_iban(rnd: random.Random) -> str:
    """A structurally valid Greek IBAN: GR + 25 digits (27 chars — passes ValidateIBAN)."""
    return "GR" + "".join(str(rnd.randint(0, 9)) for _ in range(25))


def derive_external(person: dict) -> dict:
    """Deterministic per-farmer land/ΛΠΙΣ/bank data, seeded by the ΑΦΜ so it is
    stable and independent of iteration order. Regional area == ΛΠΙΣ official area
    (0 diff) so the cross-check passes and no over-declaration penalty applies."""
    rnd = random.Random(int(person["afm"]))
    young = person["category"] == "YOUNG"

    # Young farmers tend to hold smaller parcels; professionals larger.
    ha = round(rnd.uniform(4, 25) if young else rnd.uniform(8, 60), 2)
    parcels = 1 if ha < 12 else rnd.randint(2, 4)

    reg = rnd.choice(REGIONS)
    block = rnd.randint(1000, 9999)
    plot = rnd.randint(1, 999)
    parcel_id = f"GR_{reg}_{block:04d}_{plot:04d}_001"
    category = rnd.choice(LAND_CATEGORIES)

    schemes = ["BISS"]
    if rnd.random() < 0.7:
        schemes.append("CRISS")

    bank_name, swift = rnd.choice(BANKS)

    return {
        "afm": person["afm"],
        "fullName": person["fullName"],
        # Regional land (both views set from one record; declared==validated==eligible).
        "land": {
            "afm": person["afm"],
            "eligibleHa": ha,
            "declaredHa": ha,
            "validatedHa": ha,
            "diffPct": 0,
            "landCategory": category,
            "schemes": schemes,
            "parcelId": parcel_id,
        },
        # National ΛΠΙΣ confirms the same area (0 diff → no penalty).
        "lpis": {
            "afm": person["afm"],
            "officialHa": ha,
            "parcelCount": parcels,
            "diffPct": 0,
        },
        # Core banking — a working account (successful first attempt).
        "bank": {
            "afm": person["afm"],
            "iban": make_iban(rnd),
            "bankName": bank_name,
            "swift": swift,
            "accountHolder": person["fullName"],
            "success": True,
            "bankReference": f"PROV-{person['afm']}",
        },
    }


def post(url: str, token: str, payload: dict, timeout: int = 20):
    body = json.dumps(payload).encode()
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, data=body, method="POST", headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()
    except Exception as e:  # noqa: BLE001 — surface any transport error to the caller
        return 0, str(e)


def main():
    ap = argparse.ArgumentParser(description="Provision per-org external registries for N deterministic citizens.")
    ap.add_argument("--count", type=int, default=100)
    ap.add_argument("--seed", type=int, default=20260715, help="RNG seed — MUST match seed-citizens for the same ΑΦΜ set.")
    ap.add_argument("--kap-period", default="2023-2027")
    ap.add_argument("--regional-url", default="", help="empty = skip Regional")
    ap.add_argument("--opekepe-url", default="", help="empty = skip ΛΠΙΣ")
    ap.add_argument("--bank-url", default="", help="empty = skip Bank")
    ap.add_argument("--ministry-url", default="", help="empty = skip Ministry reserve")
    args = ap.parse_args()

    regional = args.regional_url.rstrip("/")
    opekepe = args.opekepe_url.rstrip("/")
    bank = args.bank_url.rstrip("/")
    ministry = args.ministry_url.rstrip("/")

    reg_tok = os.environ.get("REGIONAL_TOKEN", "")
    lpis_tok = os.environ.get("OPEKEPE_TOKEN", "")
    bank_tok = os.environ.get("BANK_TOKEN", "")
    min_tok = os.environ.get("MINISTRY_TOKEN", "")

    generate = load_citizens_generator()
    people = generate(args.count, args.seed)

    # ── Ministry National Reserve (global, once) — capacity generous enough to
    # cover every seeded farmer's entitlements; reset the consumed counter so a
    # re-run starts clean. ─────────────────────────────────────────────────────
    if ministry:
        cap = max(10000, len(people) * 20)
        st, body = post(f"{ministry}/api/admin/reserve", min_tok, {
            "kapPeriod": args.kap_period,
            "capacity": cap,
            "entitlementValue": 350.0,
            "bonusRate": 0.25,
            "resetConsumed": True,
        })
        tag = "✓" if st == 200 else "✗"
        print(f"  {tag} Ministry national reserve [{args.kap_period}] capacity={cap} ({st})", file=sys.stderr)
        if st != 200:
            print(f"      {body[:160]}", file=sys.stderr)

    counters = {"regional": [0, 0], "lpis": [0, 0], "bank": [0, 0]}  # [ok, fail]

    def send(name, url, token, path, payload):
        if not url:
            return
        st, body = post(f"{url}{path}", token, payload)
        c = counters[name]
        if st == 200:
            c[0] += 1
        else:
            c[1] += 1
            print(f"  {payload['afm']} {name} FAIL ({st}): {body[:120]}", file=sys.stderr)

    for i, person in enumerate(people, 1):
        ext = derive_external(person)
        send("regional", regional, reg_tok, "/api/admin/registry", ext["land"])
        send("lpis", opekepe, lpis_tok, "/api/admin/lpis-registry", ext["lpis"])
        send("bank", bank, bank_tok, "/api/admin/registry", ext["bank"])
        if i % 20 == 0 or i == len(people):
            print(f"  … provisioned {i}/{len(people)}", file=sys.stderr)

    print("", file=sys.stderr)
    any_fail = False
    for name in ("regional", "lpis", "bank"):
        ok, fail = counters[name]
        if ok or fail:
            print(f"✓ {name}: ok={ok} fail={fail}", file=sys.stderr)
            any_fail = any_fail or fail > 0
    sys.exit(1 if any_fail else 0)


if __name__ == "__main__":
    main()
