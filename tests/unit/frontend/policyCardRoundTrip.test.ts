import { describe, it, expect } from 'vitest'
import {
  toForm,
  toPolicy,
  validate,
} from '../../../frontends/opekepe-portal/src/pages/admin/PolicyCard'
import type { EligibilityPolicy } from '../../../frontends/opekepe-portal/src/types'

// Η οθόνη «Αλλαγή πολιτικής ΚΑΠ» του ΟΠΕΚΕΠΕ διαβάζει την ενεργή πολιτική σε φόρμα
// (toForm) και τη γράφει πίσω ως ΝΕΑ έκδοση (toPolicy). Ό,τι δεν επιβιώνει αυτής της
// στρογγυλής διαδρομής χάνεται από το ledger σιωπηλά — χωρίς σφάλμα, χωρίς προειδοποίηση,
// και χωρίς να το προσέξει ο διαχειριστής που άλλαξε κάτι εντελώς άλλο.
//
// Ακριβώς αυτό συνέβαινε με το `youngFarmerBonus.maxAge`: το `eligibility` χτιζόταν με
// spread του base (άρα το `maxDebtEuros` επιβίωνε), αλλά το `youngFarmerBonus` χτιζόταν
// από το μηδέν με μόνο δύο πεδία. Με το πρώτο κιόλας «Ενεργοποίηση νέας έκδοσης» το
// ηλικιακό όριο νέου γεωργού έφευγε από την πολιτική και το entitlement-chaincode
// έπεφτε στην ενσωματωμένη προεπιλογή του (40) — ο κανόνας έπαυε να είναι ρυθμιζόμενος.
//
// Τα tests εδώ κλειδώνουν τη ΔΙΑΤΗΡΗΣΗ: κάθε πεδίο της πολιτικής που δεν επεξεργάζεται
// ρητά η φόρμα πρέπει να φτάνει αναλλοίωτο στην επόμενη έκδοση.

const POLICY: EligibilityPolicy = {
  version: 'CAP-2026-v1',
  kapPeriod: '2023-2027',
  effectiveDate: '2026-01-01T00:00:00Z',
  expiryDate: '2027-12-31T23:59:59Z',
  eligibility: {
    minHectares: 0.5,
    maxHectares: 1000,
    minAge: 18,
    allowedFarmerCategories: ['PROFESSIONAL', 'YOUNG'],
    exclusionCriteria: ['OUTSTANDING_TAX_DEBT_OVER_5000_EUR', 'PREVIOUS_FRAUD_CONVICTION'],
    maxDebtEuros: 5000,
  },
  youngFarmerBonus: { bonusFactor: 0.25, maxHectares: 90, maxAge: 40 },
  penaltyRules: [
    { maxDiffPercent: 0.03, penaltyFactor: 0 },
    { maxDiffPercent: 0.2, penaltyFactor: 0.5 },
    { maxDiffPercent: 0.5, penaltyFactor: 1 },
    { maxDiffPercent: 1, penaltyFactor: -1 },
  ],
  paymentSchemes: {
    BISS: { name: 'Βασική Εισοδηματική Στήριξη', baseValuePerHectare: 210, maxPaymentEuros: 100000 },
    CRISS: { name: 'Αναδιανεμητική', baseValuePerHectare: 50, maxHectares: 50, maxPaymentEuros: 2500 },
  },
  entitlementRules: { baseValuePerHectare: 210, youngFarmerBonusFactor: 0.25, maxEntitlementsPerFarmer: 500 },
  escalation: { thresholdEuros: 100000 },
}

/** Η στρογγυλή διαδρομή που κάνει το κουμπί «Αλλαγή πολιτικής» → «Ενεργοποίηση». */
const roundTrip = (p: EligibilityPolicy) => toPolicy(p, toForm(p, true))

describe('PolicyCard round-trip — διατήρηση πεδίων πολιτικής', () => {
  it('κρατά το youngFarmerBonus.maxAge (η ίδια η αιτία του σφάλματος)', () => {
    expect(roundTrip(POLICY).youngFarmerBonus.maxAge).toBe(40)
  })

  it('κρατά το eligibility.maxDebtEuros — το κατώφλι οφειλής της ΑΑΔΕ', () => {
    expect(roundTrip(POLICY).eligibility.maxDebtEuros).toBe(5000)
  })

  it('κρατά τα υπόλοιπα πεδία του youngFarmerBonus αναλλοίωτα', () => {
    const out = roundTrip(POLICY).youngFarmerBonus
    expect(out.bonusFactor).toBe(0.25)
    expect(out.maxHectares).toBe(90)
  })

  it('κρατά κριτήρια αποκλεισμού, κατηγορίες και κλίμακα ποινών', () => {
    const out = roundTrip(POLICY)
    expect(out.eligibility.allowedFarmerCategories).toEqual(['PROFESSIONAL', 'YOUNG'])
    expect(out.eligibility.exclusionCriteria).toEqual([
      'OUTSTANDING_TAX_DEBT_OVER_5000_EUR',
      'PREVIOUS_FRAUD_CONVICTION',
    ])
    expect(out.penaltyRules).toEqual(POLICY.penaltyRules)
  })

  it('δεν αλλάζει καμία από τις υπόλοιπες τιμές που ήδη δούλευαν', () => {
    const out = roundTrip(POLICY)
    expect(out.entitlementRules).toEqual(POLICY.entitlementRules)
    expect(out.escalation).toEqual(POLICY.escalation)
    expect(out.paymentSchemes).toEqual(POLICY.paymentSchemes)
    expect(out.kapPeriod).toBe('2023-2027')
    expect(out.effectiveDate).toBe('2026-01-01T00:00:00Z')
    expect(out.expiryDate).toBe('2027-12-31T23:59:59Z')
  })

  it('ανεβάζει την έκδοση — το chaincode απορρίπτει επανάχρηση της ίδιας', () => {
    expect(roundTrip(POLICY).version).toBe('CAP-2026-v2')
  })

  it('πολιτική ΧΩΡΙΣ maxAge δεν αποκτά ψεύτικο 0 — το πεδίο μένει απόν', () => {
    // 0 και «απόν» ΔΕΝ είναι ίδια: το chaincode διαβάζει το απόν ως «κράτα την
    // προεπιλογή 40», ενώ ένα γραμμένο 0 θα ήταν όριο που κανείς δεν ικανοποιεί.
    const noMaxAge: EligibilityPolicy = {
      ...POLICY,
      youngFarmerBonus: { bonusFactor: 0.25, maxHectares: 90 },
    }
    expect(roundTrip(noMaxAge).youngFarmerBonus.maxAge).toBeUndefined()
  })

  it('ο διαχειριστής μπορεί όντως να ΑΛΛΑΞΕΙ την ανώτατη ηλικία', () => {
    const form = { ...toForm(POLICY, true), bonusMaxAge: '45' }
    expect(toPolicy(POLICY, form).youngFarmerBonus.maxAge).toBe(45)
  })

  it('αδειάζοντας το πεδίο, το όριο επιστρέφει στην προεπιλογή του chaincode', () => {
    const form = { ...toForm(POLICY, true), bonusMaxAge: '' }
    expect(toPolicy(POLICY, form).youngFarmerBonus.maxAge).toBeUndefined()
  })

  // ΛΠ-08 — το κατώφλι οφειλής επιβίωνε μόνο επειδή τύχαινε να το κουβαλάει το spread
  // του base: δεν υπήρχε πεδίο φόρμας, άρα ο ΟΠΕΚΕΠΕ δεν μπορούσε ούτε να το δει ούτε
  // να το αλλάξει, κι ας είναι ο μόνος κανόνας της πολιτικής που απορρίπτει αγρότες.
  it('ο διαχειριστής μπορεί όντως να ΑΛΛΑΞΕΙ το κατώφλι οφειλής', () => {
    const form = { ...toForm(POLICY, true), maxDebtEuros: '8000' }
    expect(toPolicy(POLICY, form).eligibility.maxDebtEuros).toBe(8000)
  })

  it('αδειάζοντας το κατώφλι, δεν γράφεται 0 αλλά απουσία πεδίου', () => {
    // 0 και «απόν» δεν είναι ίδια: η ΑΑΔΕ διαβάζει το απόν ως «κανένα κατώφλι, κρίνε
    // από το μητρώο», ενώ κατώφλι 0 € θα απέκλειε κάθε οφειλή, όσο μικρή κι αν είναι.
    const form = { ...toForm(POLICY, true), maxDebtEuros: '' }
    expect(toPolicy(POLICY, form).eligibility.maxDebtEuros).toBeUndefined()
  })

  it('κατώφλι 0 που δηλώθηκε ΡΗΤΑ διατηρείται ως 0', () => {
    const form = { ...toForm(POLICY, true), maxDebtEuros: '0' }
    expect(toPolicy(POLICY, form).eligibility.maxDebtEuros).toBe(0)
  })
})

describe('PolicyCard validate — ανώτατη ηλικία νέου γεωργού', () => {
  const form = (over: Partial<ReturnType<typeof toForm>>) => ({ ...toForm(POLICY, true), ...over })

  it('δέχεται κενό (προαιρετικό πεδίο)', () => {
    expect(validate(form({ bonusMaxAge: '' }), POLICY, false)).toBeNull()
  })

  it('δέχεται έγκυρη ηλικία', () => {
    expect(validate(form({ bonusMaxAge: '40' }), POLICY, false)).toBeNull()
  })

  it('απορρίπτει μη ακέραιη ηλικία', () => {
    expect(validate(form({ bonusMaxAge: '40.5' }), POLICY, false)).toMatch(/ακέραιος/)
  })

  it('απορρίπτει μηδέν και αρνητικές τιμές', () => {
    expect(validate(form({ bonusMaxAge: '0' }), POLICY, false)).toMatch(/θετικός ακέραιος/)
    expect(validate(form({ bonusMaxAge: '-5' }), POLICY, false)).toMatch(/θετικός ακέραιος/)
  })

  it('απορρίπτει ανώτατη ηλικία κάτω από την ελάχιστη — αλλιώς κανείς δεν επιλέγεται', () => {
    expect(validate(form({ bonusMaxAge: '17', minAge: '18' }), POLICY, false)).toMatch(
      /μεγαλύτερη από την ελάχιστη/,
    )
  })

  it('δέχεται κενό κατώφλι οφειλής (προαιρετικό πεδίο)', () => {
    expect(validate(form({ maxDebtEuros: '' }), POLICY, false)).toBeNull()
  })

  it('δέχεται έγκυρο κατώφλι οφειλής', () => {
    expect(validate(form({ maxDebtEuros: '5000' }), POLICY, false)).toBeNull()
    expect(validate(form({ maxDebtEuros: '0' }), POLICY, false)).toBeNull()
  })

  it('απορρίπτει αρνητικό κατώφλι οφειλής — θα απέκλειε τους πάντες', () => {
    expect(validate(form({ maxDebtEuros: '-1' }), POLICY, false)).toMatch(/μη-αρνητικό ποσό/)
  })

  it('δεν χαλάει κανέναν από τους προϋπάρχοντες ελέγχους', () => {
    expect(validate(form({ version: '' }), POLICY, false)).toMatch(/έκδοση/)
    expect(validate(form({ kapPeriod: 'λάθος' }), POLICY, false)).toMatch(/ΚΑΠ/)
    expect(validate(form({ maxHectares: '0.1' }), POLICY, false)).toMatch(/μέγιστα εκτάρια/)
  })
})
