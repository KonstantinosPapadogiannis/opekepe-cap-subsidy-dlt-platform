import { fmtHaExact, fmtNum } from './format'

/**
 * Γιατί τα εκτάρια των δικαιωμάτων διαφέρουν από τα εκτάρια της γης.
 *
 * Στη σελίδα «Τα δικαιώματά μου» ο αγρότης βλέπει δύο αριθμούς που μοιάζουν να
 * λένε το ίδιο πράγμα αλλά δεν το λένε:
 *
 *   • το πλακίδιο «Έκταση δικαιωμάτων» = πόσα δικαιώματα κατέχει (1 δικαίωμα = 1 ha)
 *   • οι κάρτες αγροτεμαχίων = η επιλέξιμη έκταση που επαλήθευσε η Περιφέρεια
 *
 * Σχεδόν ποτέ δεν συμπίπτουν, και κάθε φορά για διαφορετικό λόγο. Το κατάστιχο
 * χορηγεί `floor(min(δηλωμένα, επίσημα) × (1 − ποινή))` δικαιώματα, με ανώτατο
 * όριο ανά αγρότη, και ο νέος γεωργός παίρνει επιπλέον ποσοστό δικαιωμάτων
 * (βλ. entitlement_allocation_contract.go). Άρα η διαφορά μπορεί να είναι και
 * προς τις δύο κατευθύνσεις.
 *
 * Η συνάρτηση συνθέτει το ακριβές «γιατί» από τα ίδια δεδομένα που ήδη έχει η
 * σελίδα — δεν επινοεί τίποτα και δεν κάνει δικό της αίτημα.
 */

/** Ανοχή σε σφάλματα κινητής υποδιαστολής όταν συγκρίνονται εκτάρια. */
const EPS = 0.005

export interface EntitlementAreaInput {
  /** Εκτάρια που καλύπτονται από δικαιώματα (1 δικαίωμα = 1 ha). */
  entitlementHa: number
  /** Άθροισμα επιλέξιμων εκταρίων των επαληθευμένων αγροτεμαχίων. */
  parcelsHa: number
  /** Πλήθος δικαιωμάτων που κατέχει ο αγρότης. */
  totalCount: number
  /** Έκταση που δήλωσε ο ίδιος στην αίτηση χορήγησης δικαιωμάτων. */
  declaredHa?: number
  /** Έκταση που επιβεβαίωσε το ΛΠΙΣ για την ίδια αίτηση. */
  officialHa?: number
  /** Ποσοστό μείωσης λόγω υπερ-δήλωσης (0–1). */
  penaltyFraction?: number
  /** Ανώτατο όριο δικαιωμάτων ανά αγρότη από την ενεργή ΚΑΠ (0 = χωρίς όριο). */
  maxEntitlements?: number
  /**
   * ΛΠ-09 — η κατανομή έκοψε την έκταση στο `eligibility.maxHectares` της ενεργής
   * πολιτικής. Διαφορετικό όριο από το `maxEntitlements`: εκείνο κόβει το ΠΛΗΘΟΣ των
   * δικαιωμάτων, αυτό κόβει τα ΕΚΤΑΡΙΑ πάνω στα οποία υπολογίζονται.
   */
  cappedByMaxHectares?: boolean
  /** Το ίδιο το όριο εκταρίων της πολιτικής, για να αναφερθεί ο αριθμός στο μήνυμα. */
  maxHectares?: number
  /** Νέος γεωργός → έλαβε προσαύξηση δικαιωμάτων. */
  isYoung?: boolean
}

export interface EntitlementAreaNote {
  /** Θετική = τα δικαιώματα καλύπτουν λιγότερα εκτάρια από τη γη. */
  gapHa: number
  tone: 'info' | 'success'
  title: string
  reasons: string[]
  footer: string
}

function round2(v: number): number {
  return Math.round(v * 100) / 100
}

/**
 * Επιστρέφει την επεξήγηση της διαφοράς, ή `null` όταν δεν υπάρχει διαφορά που
 * να αξίζει να εξηγηθεί (ή όταν λείπουν τα δεδομένα για να εξηγηθεί σωστά —
 * προτιμούμε τη σιωπή από μια εικασία).
 */
export function entitlementAreaNote(i: EntitlementAreaInput): EntitlementAreaNote | null {
  if (!(i.parcelsHa > 0) || !(i.entitlementHa > 0)) return null

  const gapHa = round2(i.parcelsHa - i.entitlementHa)
  if (Math.abs(gapHa) < 0.01) return null

  // ── Περισσότερα δικαιώματα από γη ────────────────────────────────────────
  // Μόνο η προσαύξηση νέου γεωργού το πετυχαίνει αυτό. Αν δεν είναι νέος
  // γεωργός, κάτι δεν ξέρουμε (π.χ. τεμάχια που δεν έχουν φορτώσει ακόμη) —
  // δεν λέμε τίποτα παρά να πούμε λάθος.
  if (gapHa < 0) {
    if (!i.isYoung) return null
    return {
      gapHa,
      tone: 'success',
      title: `Κατέχετε ${fmtNum(i.totalCount)} δικαιώματα για ${fmtHaExact(i.parcelsHa)} γης`,
      reasons: [
        'Ως νέος γεωργός λάβατε προσαύξηση στον αριθμό των δικαιωμάτων σας, γι’ αυτό τα δικαιώματα ξεπερνούν την έκταση των αγροτεμαχίων σας.',
      ],
      footer:
        'Τα επιπλέον δικαιώματα δεν αυξάνουν την επιλέξιμη έκταση: η ενίσχυση υπολογίζεται στα εκτάρια που δηλώνετε στην Ενιαία Αίτηση Ενίσχυσης. Λειτουργούν ως περιθώριο αν αποκτήσετε επιπλέον γη.',
    }
  }

  // ── Λιγότερα δικαιώματα από γη ───────────────────────────────────────────
  const reasons: string[] = []
  const declared = i.declaredHa ?? 0
  const official = i.officialHa ?? 0
  const penaltyFraction = i.penaltyFraction ?? 0

  if (declared > 0 && official > 0 && declared < official - EPS) {
    reasons.push(
      `Στην αίτηση χορήγησης δηλώσατε ${fmtHaExact(declared)} ενώ η Περιφέρεια επαλήθευσε ${fmtHaExact(official)}. ` +
        'Τα δικαιώματα χορηγούνται πάντα στη μικρότερη από τις δύο εκτάσεις.',
    )
  }

  const penaltyPct = Math.round(penaltyFraction * 100)
  if (penaltyPct > 0) {
    reasons.push(`Εφαρμόστηκε μείωση ${penaltyPct}% λόγω υπερ-δήλωσης εκταρίων.`)
  }

  // ΛΠ-09 — το πλαφόν εκταρίων εφαρμόζεται ΠΡΙΝ την ποινή (βλ. entitlement_allocation_contract.go),
  // γι' αυτό μπαίνει εδώ στη βάση και όχι στο τελικό πλήθος.
  if (i.cappedByMaxHectares) {
    reasons.push(
      i.maxHectares
        ? `Η επιλέξιμη έκτασή σας ξεπερνά το ανώτατο όριο ${fmtHaExact(i.maxHectares)} ανά αγρότη που ορίζει η ενεργή πολιτική ΚΑΠ — τα δικαιώματα χορηγήθηκαν έως το όριο αυτό.`
        : 'Η επιλέξιμη έκτασή σας ξεπερνά το ανώτατο όριο εκταρίων ανά αγρότη της ενεργής πολιτικής ΚΑΠ — τα δικαιώματα χορηγήθηκαν έως το όριο αυτό.',
    )
  }

  const capped = !!i.maxEntitlements && i.maxEntitlements > 0 && i.totalCount >= i.maxEntitlements
  if (capped) {
    reasons.push(
      `Ισχύει ανώτατο όριο ${fmtNum(i.maxEntitlements!)} δικαιωμάτων ανά αγρότη για την περίοδο ΚΑΠ.`,
    )
  }

  // Ό,τι απομένει μετά τους παραπάνω λόγους είναι η στρογγυλοποίηση: τα
  // δικαιώματα είναι ακέραια, το κλάσμα του τελευταίου εκταρίου δεν χορηγείται.
  // Υπόλοιπο ≥ 1 εκταρίου ΔΕΝ είναι στρογγυλοποίηση — τότε προτιμάμε τη γενική
  // διατύπωση παρακάτω από μια εξήγηση που δεν στέκει αριθμητικά.
  let basis = declared > 0 && official > 0 ? Math.min(declared, official) : i.parcelsHa
  if (i.cappedByMaxHectares && i.maxHectares) basis = Math.min(basis, i.maxHectares)
  let expected = basis * (1 - penaltyFraction)
  if (capped) expected = Math.min(expected, i.maxEntitlements!)
  const residual = expected - i.entitlementHa
  if (residual > EPS && residual < 1) {
    reasons.push('Τα δικαιώματα είναι ακέραια — το κλάσμα του τελευταίου εκταρίου δεν χορηγείται.')
  }

  if (reasons.length === 0) {
    reasons.push(
      'Τα δικαιώματα χορηγήθηκαν με βάση την έκταση της αίτησης χορήγησης, στρογγυλοποιημένη προς τα κάτω σε ακέραια δικαιώματα.',
    )
  }

  return {
    gapHa,
    tone: 'info',
    title: `Τα δικαιώματά σας καλύπτουν ${fmtHaExact(i.entitlementHa)} από τα ${fmtHaExact(i.parcelsHa)} της γης σας`,
    reasons,
    footer:
      'Η ενίσχυση υπολογίζεται μόνο στα εκτάρια που καλύπτονται από δικαιώματα, ακόμη κι αν δηλώσετε μεγαλύτερη έκταση στην Ενιαία Αίτηση Ενίσχυσης.',
  }
}
