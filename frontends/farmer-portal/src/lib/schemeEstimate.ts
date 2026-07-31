import type { PaymentScheme } from '../types'

/**
 * Ενδεικτικός υπολογισμός ενίσχυσης ανά καθεστώς, με τους κανόνες της ενεργής ΚΑΠ.
 *
 * ΑΥΘΕΝΤΙΚΟΣ ΥΠΟΛΟΓΙΣΜΟΣ ΕΙΝΑΙ ΤΟΥ CHAINCODE (`buildSchemeSupplements` στο
 * subsidy-chaincode/contracts/eligibility_contract.go). Εδώ αναπαράγεται ο ίδιος τύπος
 * μόνο για να δει ο αγρότης μια εκτίμηση ΠΡΙΝ υποβάλει — πάνω στα εκτάρια που δηλώνει
 * ο ίδιος. Το τελικό ποσό διαφέρει όταν:
 *   · η διασταύρωση με το ΛΠΙΣ επιβεβαιώσει μικρότερη έκταση,
 *   · επιβληθεί ποινή υπερ-δήλωσης,
 *   · τα ενεργά δικαιώματα είναι λιγότερα από τα εκτάρια (πλαφόν 1 δικαίωμα = 1 ha),
 *   · η Περιφέρεια δεν πιστοποιήσει κάποιο καθεστώς στα αγροτεμάχια.
 * Γι' αυτό η φόρμα το εμφανίζει πάντα ρητά ως «ενδεικτικό».
 */

/** BISS και CIS-YF δεν είναι συμπληρώματα: η βάση και η προσαύξηση νέου γεωργού. */
export function isBaseScheme(id: string): boolean {
  return id === 'BISS' || id === 'CIS-YF'
}

/**
 * Το ποσό που αποδίδει ένα καθεστώς για `hectares` εκτάρια — ίδιος τύπος με το
 * chaincode: πλαφόν εκταρίων πρώτα, πλαφόν ευρώ μετά.
 */
export function estimateSchemeAmount(ps: PaymentScheme | undefined, hectares: number): number {
  if (!ps || !ps.baseValuePerHectare || hectares <= 0) return 0
  let ha = hectares
  if (ps.maxHectares && ha > ps.maxHectares) ha = ps.maxHectares
  let amount = ha * ps.baseValuePerHectare
  if (ps.maxPaymentEuros && amount > ps.maxPaymentEuros) amount = ps.maxPaymentEuros
  return Math.round(amount * 100) / 100
}

/**
 * Ενδεικτική βασική ενίσχυση: τα εκτάρια επί την αξία δικαιώματος της ΚΑΠ. Το
 * `entitlementValue` προτιμάται όταν ο αγρότης έχει ήδη δικαιώματα με συγκεκριμένη αξία,
 * αλλιώς πέφτουμε στην τιμή του BISS.
 */
export function estimateBaseAmount(
  biss: PaymentScheme | undefined,
  hectares: number,
  entitlementValue?: number,
): number {
  const perHa = entitlementValue && entitlementValue > 0 ? entitlementValue : (biss?.baseValuePerHectare ?? 0)
  if (perHa <= 0 || hectares <= 0) return 0
  return Math.round(hectares * perHa * 100) / 100
}

/**
 * Ενδεικτική προσαύξηση νέου γεωργού (άρ. 30) — από το `youngFarmerBonus` της policy,
 * ΟΧΙ από τα πεδία του καθεστώτος CIS-YF, ακριβώς όπως στο chaincode.
 */
export function estimateYoungFarmerBonus(
  bonus: { bonusFactor: number; maxHectares: number } | undefined,
  hectares: number,
  perHectareValue: number,
): number {
  if (!bonus || bonus.bonusFactor <= 0 || hectares <= 0 || perHectareValue <= 0) return 0
  const ha = bonus.maxHectares > 0 ? Math.min(hectares, bonus.maxHectares) : hectares
  return Math.round(ha * perHectareValue * bonus.bonusFactor * 100) / 100
}

/** Οι αριθμοί που περιγράφουν ένα καθεστώς. Ό,τι λείπει δεν εμφανίζεται. */
export interface SchemeMeta {
  perHectare?: number
  bonusPercent?: number
  maxHectares?: number
  maxPaymentEuros?: number
}

/**
 * ΛΠ-11 — τι πρέπει να δει ο αγρότης για ένα καθεστώς, από την πηγή που ΠΛΗΡΩΝΕΙ.
 *
 * Για τα δέκα συμπληρωματικά καθεστώτα η πηγή είναι το ίδιο το `paymentSchemes` entry.
 * Για τα δύο βασικά όμως ΔΕΝ είναι, και τα δικά τους πεδία είναι νεκρά:
 *
 *   · BISS — η βάση υπολογίζεται στην αξία του δικαιώματος (`entitlementRules`), και
 *     δεν υπόκειται σε πλαφόν ευρώ· το `maxPaymentEuros: 100000` δεν εφαρμόζεται ποτέ.
 *   · CIS-YF — η προσαύξηση βγαίνει από το `youngFarmerBonus` (0,25 / 90 ha). Τα δικά
 *     του `maxHectares: 100` / `maxPaymentEuros` αντέφασκαν με το ζωντανό όριο.
 *
 * Δείχνοντας εδώ τα νεκρά πεδία, η πύλη υποσχόταν όρια που κανείς δεν επιβάλλει.
 */
export function schemeMeta(
  id: string,
  ps: PaymentScheme | undefined,
  policy?: {
    youngFarmerBonus?: { bonusFactor: number; maxHectares: number }
    entitlementRules?: { baseValuePerHectare: number }
  },
): SchemeMeta {
  if (id === 'CIS-YF') {
    const b = policy?.youngFarmerBonus
    if (!b || b.bonusFactor <= 0) return {}
    return {
      bonusPercent: Math.round(b.bonusFactor * 100),
      maxHectares: b.maxHectares > 0 ? b.maxHectares : undefined,
    }
  }
  if (id === 'BISS') {
    const perHa = policy?.entitlementRules?.baseValuePerHectare || ps?.baseValuePerHectare
    return { perHectare: perHa && perHa > 0 ? perHa : undefined }
  }
  if (!ps) return {}
  return {
    perHectare: ps.baseValuePerHectare || undefined,
    maxHectares: ps.maxHectares || undefined,
    maxPaymentEuros: ps.maxPaymentEuros || undefined,
  }
}

/**
 * Το ελληνικό όνομα του καθεστώτος χωρίς την αγγλική απόδοση στην παρένθεση — οι
 * ονομασίες της policy είναι δίγλωσσες («Βασική Εισοδηματική Στήριξη … (Basic Income
 * Support …)») και σε πίνακες/κάρτες χρειάζεται μόνο το πρώτο μέρος.
 */
export function schemeShortName(name: string | undefined, fallbackId: string): string {
  if (!name) return fallbackId
  const cut = name.indexOf(' (')
  return (cut > 0 ? name.slice(0, cut) : name).trim() || fallbackId
}
