#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ee4-endorsement-inventory.sh — ΕΕ-4, ΔΕΥΤΕΡΟ ΣΤΡΩΜΑ: ENDORSEMENT POLICIES
#
# Το ee4_authorization_matrix_test.go ελέγχει το πρώτο στρώμα εξουσιοδότησης: τους
# ελέγχους που κάνει ο ίδιος ο κώδικας του συμβολαίου. Το mock stub όμως δεν
# αποτιμά endorsement policy, οπότε το δεύτερο στρώμα ΔΕΝ αποδεικνύεται εκεί.
#
# Αυτό το σενάριο δεν εκτελεί τίποτα και δεν γράφει στο ledger. Διαβάζει τον
# ορισμό του κάθε chaincode όπως έχει δεσμευτεί στο κανάλι και αποκωδικοποιεί την
# πολιτική έγκρισης, ώστε η διατύπωση της πτυχιακής να στηρίζεται στην πραγματική
# ρύθμιση και όχι σε ό,τι λέει ένα σχόλιο μέσα στον κώδικα.
#
# Η διάκριση έχει σημασία σε ένα συγκεκριμένο σημείο: το IssueEntitlements δεν
# κάνει κανέναν έλεγχο MSP στον κώδικα. Το σχόλιο από πάνω του επικαλείται
# endorsement policy AND(OpekepeMSP, MinistryMSP). Εδώ φαίνεται τι ισχύει.
#
# ΕΚΤΕΛΕΣΗ: μόνο στο dev δίκτυο, αποκλειστικά queries.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CHANNEL="${OPEKEPE_CHANNEL:-subsidychannel}"
OUT_DIR="${ROOT_DIR}/docs/benchmarks/ee4-authorization/data"
RAW_DIR="${ROOT_DIR}/docs/benchmarks/ee4-authorization/logs/raw"
mkdir -p "${OUT_DIR}" "${RAW_DIR}"

RUN_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
COMMIT="$(git -C "${ROOT_DIR}" rev-parse --short HEAD)"
HOSTNAME_="$(hostname)"

echo "═══ ΕΕ-4 · ENDORSEMENT POLICIES ΤΟΥ ΚΑΝΑΛΙΟΥ ${CHANNEL} ═══"
echo "    commit ${COMMIT} · ${RUN_AT} · ${HOSTNAME_}"
echo ""

TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"' EXIT

for cc in subsidy-chaincode entitlement-chaincode policy-chaincode; do
  docker exec opekepe-peer0-1 peer lifecycle chaincode querycommitted \
    -C "${CHANNEL}" -n "${cc}" --output json 2>/dev/null > "${TMP}/${cc}.json"
  cp "${TMP}/${cc}.json" "${RAW_DIR}/committed-${cc}.json"
done

python3 - "${TMP}" "${OUT_DIR}/ee4-endorsement-policies.json" \
  "${RUN_AT}" "${HOSTNAME_}" "${COMMIT}" "${CHANNEL}" <<'PY'
import base64, json, os, sys

tmp, out_path, run_at, host, commit, channel = sys.argv[1:7]

# ── Ελάχιστος αποκωδικοποιητής protobuf ───────────────────────────────────────
# Αρκετός για ApplicationPolicy/SignaturePolicyEnvelope/MSPPrincipal και γραμμένος
# ώστε να διαβάζεται: κάθε πεδίο είναι (αριθμός, τύπος καλωδίου, τιμή).
def fields(buf):
    i, out = 0, []
    while i < len(buf):
        key, i = varint(buf, i)
        num, wt = key >> 3, key & 7
        if wt == 0:
            v, i = varint(buf, i)
        elif wt == 2:
            n, i = varint(buf, i)
            v, i = buf[i:i+n], i+n
        else:
            raise ValueError(f"unsupported wire type {wt}")
        out.append((num, wt, v))
    return out

def varint(buf, i):
    r = s = 0
    while True:
        b = buf[i]; i += 1
        r |= (b & 0x7F) << s
        if not b & 0x80:
            return r, i
        s += 7

def get(buf, num, default=None):
    for n, _, v in fields(buf):
        if n == num:
            return v
    return default

ROLE = {0: "member", 1: "admin", 2: "client", 3: "peer", 4: "orderer"}

def principal(buf):
    # MSPPrincipal{1: classification, 2: principal bytes}; για ROLE (0) το
    # principal είναι MSPRole{1: msp_identifier, 2: role}.
    cls = get(buf, 1, 0)
    raw = get(buf, 2, b"")
    if cls == 0:
        mspid = get(raw, 1, b"").decode()
        role = get(raw, 2, 0)
        return f"{mspid}.{ROLE.get(role, role)}"
    return f"<classification {cls}>"

def rule(buf, ids):
    for n, _, v in fields(buf):
        if n == 1:            # signed_by
            return ids[v]
        if n == 2:            # n_out_of
            k = get(v, 1, 0)
            subs = [rule(s, ids) for m, _, s in fields(v) if m == 2]
            if k == 1:
                return "OR(" + ", ".join(subs) + ")"
            if k == len(subs):
                return "AND(" + ", ".join(subs) + ")"
            return f"OutOf({k}, " + ", ".join(subs) + ")"
    return "<empty rule>"

def decode_envelope(env):
    ids = [principal(p) for n, _, p in fields(env) if n == 3]
    r = get(env, 2)
    return (rule(r, ids) if r is not None else "<no rule>"), ids

def decode_application_policy(b64):
    buf = base64.b64decode(b64)
    env = get(buf, 1)
    if env is None:
        ref = get(buf, 2, b"").decode()
        return f"<channel config policy reference: {ref}>", []
    return decode_envelope(env)

result = {
    "measurement": "ΕΕ-4 — endorsement layer as committed on the live dev channel",
    "answers": ["ΕΕ-4"],
    "environment": {
        "runAt": run_at, "hostname": host, "gitCommit": commit,
        "command": "bash tests/research/ee4-endorsement-inventory.sh",
        "network": "dev (all orgs on one machine) — NOT the production mesh",
        "channel": channel,
        "seed": "n/a (read-only inspection of committed state)",
        "sampleSize": 3,
    },
    "note": ("This is the layer the unit tests cannot reach. The mock stub does not "
             "evaluate endorsement policy, so an operation with no MSP guard in its "
             "contract code is protected — if at all — only by what is listed here."),
    "chaincodes": [],
}

for cc in ("subsidy-chaincode", "entitlement-chaincode", "policy-chaincode"):
    d = json.load(open(os.path.join(tmp, cc + ".json")))
    pol, ids = decode_application_policy(d["validation_parameter"])
    entry = {
        "chaincode": cc,
        "sequence": d["sequence"],
        "version": d["version"],
        "endorsementPolicy": pol,
        "principals": ids,
        "approvals": d["approvals"],
        "approvedBy": sorted(k for k, v in d["approvals"].items() if v),
        "notApprovedBy": sorted(k for k, v in d["approvals"].items() if not v),
        "collections": [],
    }
    for c in (d.get("collections") or {}).get("config", []):
        sc = c["Payload"]["StaticCollectionConfig"]
        mo = sc["member_orgs_policy"]["Payload"]
        # Το querycommitted δίνει ήδη δομημένη την πολιτική· χρειάζεται μόνο η
        # αποκωδικοποίηση των ταυτοτήτων και η επαναδιατύπωση σε αναγνώσιμη μορφή.
        names = [base64.b64decode(i["principal"]) for i in mo["SignaturePolicy"]["identities"]]
        names = [get(n, 1, b"").decode() + "." + ROLE.get(get(n, 2, 0), "member") for n in names]
        nout = mo["SignaturePolicy"]["rule"]["Type"]["NOutOf"]
        k = nout.get("n", 0) or 0
        members = [names[r["Type"]["SignedBy"]] for r in nout["rules"]]
        expr = ("OR(" if k <= 1 else "AND(") + ", ".join(members) + ")"
        entry["collections"].append({
            "name": sc["name"],
            "memberOrgsPolicy": expr,
            "memberOnlyRead": sc.get("member_only_read", False),
            "memberOnlyWrite": sc.get("member_only_write", False),
            "requiredPeerCount": sc.get("required_peer_count", 0),
            "maximumPeerCount": sc.get("maximum_peer_count", 0),
            "blockToLive": sc.get("block_to_live", 0),
        })
    result["chaincodes"].append(entry)
    print(f"── {cc}  (sequence {d['sequence']}, version {d['version']})")
    print(f"    endorsement policy : {pol}")
    print(f"    ενέκριναν          : {', '.join(entry['approvedBy'])}")
    print(f"    δεν ενέκριναν      : {', '.join(entry['notApprovedBy']) or '—'}")
    for c in entry["collections"]:
        print(f"    συλλογή {c['name']}")
        print(f"        μέλη {c['memberOrgsPolicy']}  read-only-members={c['memberOnlyRead']} write-only-members={c['memberOnlyWrite']}")
    print()


# ── Συμφιλίωση των δύο στρωμάτων ──────────────────────────────────────────────
# Μια λειτουργία γραφής χωρίς έλεγχο MSP στον κώδικα δεν είναι απαραίτητα
# απροστάτευτη: μπορεί να την καλύπτει η endorsement policy. Απροστάτευτη είναι
# όταν ΚΑΝΕΝΑ από τα δύο στρώματα δεν περιορίζει. Ο έλεγχος γίνεται εδώ
# μηχανικά, διαβάζοντας το artifact της σάρωσης κώδικα.
findings = []
matrix_path = os.path.join(os.path.dirname(out_path), "ee4-authorization-matrix.json")
if os.path.exists(matrix_path):
    gaps = json.load(open(matrix_path)).get("unguardedWritePaths", [])
    bycc = {c["chaincode"]: c for c in result["chaincodes"]}
    for g in gaps:
        cc = bycc.get(g["chaincode"])
        if not cc:
            continue
        pol = cc["endorsementPolicy"]
        restrictive = pol.startswith("AND(") or pol.startswith("OutOf(")
        findings.append({
            "operation": g["operation"],
            "chaincode": g["chaincode"],
            "contractCodeGuard": "none",
            "endorsementPolicy": pol,
            "endorsementRestrictsToSpecificOrgs": restrictive,
            "verdict": ("restricted by the endorsement policy alone — no contract-level check"
                        if restrictive else
                        "NOT restricted at either layer: no MSP check in the contract and a "
                        "permissive OR endorsement policy, so any single approving org can endorse it"),
        })
    result["crossLayerFindings"] = findings
    result["unprotectedWritePaths"] = [f["operation"] for f in findings
                                       if not f["endorsementRestrictsToSpecificOrgs"]]
    print("── Συμφιλίωση στρωμάτων ─────────────────────────────────────────────")
    for f in findings:
        mark = "ΚΕΝΟ" if not f["endorsementRestrictsToSpecificOrgs"] else "καλύπτεται"
        print(f"    {f['operation']:<24} κώδικας: κανένας έλεγχος · endorsement: {f['endorsementPolicy']}")
        print(f"        → {mark}")
    print()

json.dump(result, open(out_path, "w"), ensure_ascii=False, indent=2)
open(out_path, "a").write("\n")
print(f"→ {out_path}")
PY
