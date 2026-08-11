#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# build-portal.sh — χτίζει το farmer-portal ΠΑΝΩ ΣΤΟΝ ORACLE και το εγκαθιστά.
#
# ΤΡΕΞΕ ΣΤΟ ORACLE VM, μέσα από το repo (git clone).
#
# Αντικαθιστά το deploy-portal.sh, που έχτιζε στο laptop και έκανε rsync πάνω από
# SSH. Αυτό το μοντέλο καταργήθηκε ρητά σε όλο το έργο μαζί με το
# ship/build-and-ship.sh: κάθε μηχάνημα κρατάει το repo και χτίζει μόνο του, ώστε
# να μη χρειάζεται inbound SSH πουθενά και να μην υπάρχει «το laptop που ξέρει».
# Το παλιό script έκανε επιπλέον source δύο αρχεία (lib/colors.sh, lib/config.sh)
# που δεν υπάρχουν — πέθαινε στη δεύτερη γραμμή.
#
# Χρήση:
#   ./build-portal.sh --domain farmers.opekepe.gr
#   ./build-portal.sh --domain X --out /opt/opekepe/farmer-portal
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
PORTAL_SRC="${REPO_ROOT}/frontends/farmer-portal"

# Κανένα default domain. Το VITE_TAXISNET_URL και το VITE_OAUTH_REDIRECT_URI
# ΨΗΝΟΝΤΑΙ μέσα στο bundle: λάθος τιμή εδώ δεν είναι ρύθμιση που διορθώνεται μετά,
# είναι build που πρέπει να ξαναγίνει. Και δεν πρέπει να προκύπτει από default το
# domain ενός πραγματικού φορέα που δεν ελέγχουμε.
DOMAIN="${OPEKEPE_DOMAIN:-}"
OUT="${PORTAL_DIR:-/opt/opekepe/farmer-portal}"

RED=$'\033[0;31m'; GRN=$'\033[0;32m'; YEL=$'\033[1;33m'; BLU=$'\033[0;34m'; BLD=$'\033[1m'; NC=$'\033[0m'
ok()   { echo -e "${GRN}[OK]${NC}    $*"; }
warn() { echo -e "${YEL}[WARN]${NC}  $*"; }
die()  { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step() { echo -e "\n${BLD}${BLU}>>> $*${NC}"; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain) DOMAIN="$2"; shift 2 ;;
    --out)    OUT="$2";    shift 2 ;;
    *) die "Άγνωστο όρισμα: $1" ;;
  esac
done

[[ -n "$DOMAIN" ]] || die "Λείπει --domain <FQDN> — το ίδιο που δόθηκε στο setup-nginx-ssl.sh.
  Ψήνεται μέσα στο bundle (VITE_TAXISNET_URL, VITE_OAUTH_REDIRECT_URI)."
[[ "$DOMAIN" =~ ^[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?$ ]] || die "Μη έγκυρο domain: ${DOMAIN}"
[[ -d "$PORTAL_SRC" ]] || die "Δεν βρέθηκε $PORTAL_SRC — λείπει από αυτό το checkout;"

# ── Διαχωρισμός δικαιωμάτων: build ως χρήστης, εγκατάσταση με sudo ─────────────
# Το script γράφει ΔΥΟ φορές: μέσα στο repo (.env.production, node_modules/, dist/)
# και μέσα στο /opt. Μόνο το δεύτερο θέλει root. Τρέχοντας ΟΛΟΚΛΗΡΟ το script με
# sudo — που ήταν ο μόνος τρόπος να περάσει το βήμα εγκατάστασης — το npm ci αφήνει
# το repo του χρήστη γεμάτο root-owned αρχεία· η επόμενη εκτέλεση ΧΩΡΙΣ sudo πεθαίνει
# με «Permission denied» πάνω σε αρχείο που έφτιαξε το ίδιο το script. Χειρότερα, το
# μήνυμα δείχνει το .env.production και όχι την αιτία, που είναι μια εκτέλεση πριν.
# Άρα: αρνούμαστε το root εδώ, και ανεβάζουμε δικαιώματα μόνο στο βήμα αντιγραφής.
if [[ $EUID -eq 0 ]]; then
  die "Μην τρέχεις ΟΛΟΚΛΗΡΟ το script με sudo — το npm ci θα γράψει root-owned αρχεία
  μέσα στο repo και η επόμενη εκτέλεση ως χρήστης θα σπάσει. Τρέξε το κανονικά:
    ./build-portal.sh --domain <FQDN>
  Η εγκατάσταση στο ${OUT} θα ζητήσει sudo μόνη της.
  Αν προηγούμενη εκτέλεση άφησε ήδη root-owned αρχεία:
    sudo chown -R \"\$(id -un):\$(id -gn)\" \"${REPO_ROOT}\""
fi

# Το repo πρέπει να είναι γραμμένο από ΕΜΑΣ, αλλιώς το build σκάει στη μέση (και το
# πρώτο σημείο που το δείχνει είναι ένα αρχείο, όχι η αιτία).
if [[ -e "${PORTAL_SRC}/.env.production" && ! -w "${PORTAL_SRC}/.env.production" ]] \
   || [[ ! -w "${PORTAL_SRC}" ]]; then
  die "Το ${PORTAL_SRC} δεν είναι εγγράψιμο από τον χρήστη $(id -un) — σχεδόν σίγουρα
  απομεινάρι μιας εκτέλεσης με sudo. Επανάφερε την ιδιοκτησία και ξαναδοκίμασε:
    sudo chown -R \"\$(id -un):\$(id -gn)\" \"${REPO_ROOT}\""
fi
# Vite 8 + React 19 θέλουν Node 20+. Το `apt install nodejs` σε Ubuntu 22.04 δίνει
# 12.22 — αρκετά παλιό ώστε το build να σκάσει με συντακτικά λάθη μέσα σε
# node_modules, μήνυμα που δεν λέει πουθενά «η έκδοση του Node σου είναι παλιά».
command -v npm >/dev/null || die "Λείπει το npm/node.
  ΜΗΝ βάλεις το nodejs του apt σε Ubuntu 22.04 — είναι 12.x και το build θα σκάσει.
    curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
    sudo apt install -y nodejs"

NODE_MAJOR=$(node -v 2>/dev/null | sed 's/^v\([0-9]*\).*/\1/')
if [[ -z "$NODE_MAJOR" || "$NODE_MAJOR" -lt 20 ]]; then
  die "Node $(node -v 2>/dev/null || echo '—') είναι πολύ παλιό (χρειάζεται 20+, το package.json έχει Vite 8 / React 19).
    curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
    sudo apt install -y nodejs"
fi

echo -e "\n${BLD}farmer-portal build (Oracle satellite)${NC}"
echo "  domain: ${DOMAIN}"
echo "  out:    ${OUT}"

# ── Build-time env ────────────────────────────────────────────────────────────
# VITE_API_BASE=/api  → same-origin· το nginx κάνει proxy στο backend του ΟΠΕΚΕΠΕ.
#   Έτσι δεν χρειάζεται CORS και, κυρίως, ο browser του πολίτη δεν μαθαίνει ποτέ
#   ότι από πίσω υπάρχει διεύθυνση 10.10.0.x.
# VITE_TAXISNET_URL → ΠΡΕΠΕΙ να δοθεί. Το login του αγρότη είναι OAuth redirect του
#   browser στον Taxisnet· ο default του oauth.ts είναι «ίδιος host, θύρα 8182»,
#   που ισχύει μόνο στο dev. Χωρίς αυτό, κάθε login παραγωγής ανακατευθύνεται σε
#   host που δεν υπάρχει.
step "Δημιουργία .env.production"
cat > "${PORTAL_SRC}/.env.production" <<EOF
VITE_API_BASE=/api
VITE_MOCK_MODE=false
VITE_APP_TITLE=ΟΠΕΚΕΠΕ — Πύλη Αγρότη
VITE_TAXISNET_URL=https://${DOMAIN}/taxisnet
VITE_OAUTH_REDIRECT_URI=https://${DOMAIN}/register/callback
EOF
ok ".env.production"

step "npm ci"
cd "$PORTAL_SRC"
npm ci
step "npm run build"
npm run build
[[ -d dist ]] || die "Το build δεν παρήγαγε dist/"
ok "build ολοκληρώθηκε"

step "Εγκατάσταση στο ${OUT}"
# Το μόνο βήμα που χρειάζεται root, και το ζητάει μόνο του: το /opt δεν ανήκει στον
# χρήστη, αλλά ένα --out σε δικό του path (ή ένα ήδη chown-αρισμένο /opt) δεν πρέπει
# να ζητάει τίποτα. Ο έλεγχος γίνεται στον ΙΔΙΟ τον προορισμό όταν υπάρχει: ένας
# φάκελος φτιαγμένος από παλιότερο sudo run δεν γράφεται, όσο εγγράψιμος κι αν είναι
# ο γονιός του.
SUDO=""
if [[ -e "$OUT" ]]; then
  [[ -w "$OUT" ]] || SUDO="sudo"
else
  [[ -w "$(dirname "$OUT")" ]] || SUDO="sudo"
fi
if [[ -n "$SUDO" ]]; then
  command -v sudo >/dev/null || die "Το ${OUT} θέλει root και δεν υπάρχει sudo.
  Δώσε --out σε path όπου γράφεις, ή τρέξε την αντιγραφή χειροκίνητα."
  warn "το ${OUT} θέλει root — η αντιγραφή θα ζητήσει sudo (το build έγινε ως $(id -un))"
fi
$SUDO mkdir -p "$OUT"
$SUDO rm -rf "${OUT:?}/"*
$SUDO cp -r dist/. "$OUT/"
ok "εγκαταστάθηκε"

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo -e "  ${BLD}https://${DOMAIN}${NC}  — ανανέωσε τη σελίδα"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "  Επαλήθευση:"
echo "    curl -sf https://${DOMAIN}/healthz                 # ο nginx του Oracle"
# ΟΧΙ /api/health: ο Oracle κάνει allowlist ΜΟΝΟ το /api/farmer/ και απαντά 404 σε
# κάθε άλλο /api/ (setup-nginx-ssl.sh). Το /api/health θα έβγαζε 404 ακόμη και με
# τον ΟΠΕΚΕΠΕ απολύτως υγιή — μια επαλήθευση που αποτυγχάνει πάντα δεν επαληθεύει
# τίποτα, απλώς εκπαιδεύει τον operator να την αγνοεί. Το /api/farmer/policy είναι
# δημόσια ανάγνωση (χωρίς bearer) και διασχίζει όλη τη διαδρομή: Oracle → mesh →
# backend του ΟΠΕΚΕΠΕ.
echo "    curl -sf https://${DOMAIN}/api/farmer/policy       # 200 = ο Oracle φτάνει τον ΟΠΕΚΕΠΕ"
