import { describe, it, expect } from 'vitest'
import {
  entitlementAreaNote,
  type EntitlementAreaInput,
} from '../../../frontends/farmer-portal/src/lib/entitlementArea'

// Η επεξήγηση εμφανίζεται στη σελίδα «Τα δικαιώματά μου» και λέει στον αγρότη
// γιατί τα εκτάρια των δικαιωμάτων του διαφέρουν από τα εκτάρια της γης του.
// Λάθος αιτιολόγηση εδώ είναι χειρότερη από καμία, γι' αυτό κλειδώνεται ποιος
// λόγος εμφανίζεται σε κάθε περίπτωση.

const base: EntitlementAreaInput = {
  entitlementHa: 487,
  parcelsHa: 488.57,
  totalCount: 487,
  declaredHa: 487.95,
  officialHa: 488.57,
  penaltyFraction: 0,
  maxEntitlements: 500,
  isYoung: false,
}

const joined = (i: EntitlementAreaInput) => (entitlementAreaNote(i)?.reasons ?? []).join(' | ')

describe('entitlementAreaNote — σιωπή όταν δεν υπάρχει τι να εξηγηθεί', () => {
  it('ταυτισμένα μεγέθη → καμία επεξήγηση', () => {
    expect(entitlementAreaNote({ ...base, entitlementHa: 20, parcelsHa: 20, totalCount: 20, declaredHa: 20, officialHa: 20 })).toBeNull()
  })

  it('διαφορά μικρότερη του εκατοστού του εκταρίου → καμία επεξήγηση', () => {
    expect(entitlementAreaNote({ ...base, entitlementHa: 20, parcelsHa: 20.004, totalCount: 20 })).toBeNull()
  })

  it('χωρίς φορτωμένα αγροτεμάχια ή δικαιώματα → καμία επεξήγηση', () => {
    expect(entitlementAreaNote({ ...base, parcelsHa: 0 })).toBeNull()
    expect(entitlementAreaNote({ ...base, entitlementHa: 0, totalCount: 0 })).toBeNull()
  })

  it('περισσότερα δικαιώματα από γη χωρίς ιδιότητα νέου γεωργού → σιωπή αντί εικασίας', () => {
    expect(entitlementAreaNote({ ...base, entitlementHa: 500, parcelsHa: 480, totalCount: 500, isYoung: false })).toBeNull()
  })
})

describe('entitlementAreaNote — λιγότερα δικαιώματα από γη', () => {
  it('η περίπτωση 900001179: υποδήλωση + στρογγυλοποίηση, καμία ποινή', () => {
    const note = entitlementAreaNote(base)!
    expect(note.tone).toBe('info')
    expect(note.gapHa).toBe(1.57)
    expect(note.title).toBe('Τα δικαιώματά σας καλύπτουν 487,0 ha από τα 488,57 ha της γης σας')
    expect(note.reasons).toHaveLength(2)
    expect(note.reasons[0]).toContain('δηλώσατε 487,95 ha')
    expect(note.reasons[0]).toContain('επαλήθευσε 488,57 ha')
    expect(note.reasons[1]).toContain('ακέραια')
    expect(joined(base)).not.toContain('μείωση')
    expect(joined(base)).not.toContain('ανώτατο όριο')
  })

  it('ακριβής δήλωση → μόνο η στρογγυλοποίηση', () => {
    const note = entitlementAreaNote({
      ...base,
      entitlementHa: 14,
      parcelsHa: 14.72,
      totalCount: 14,
      declaredHa: 14.72,
      officialHa: 14.72,
    })!
    expect(note.reasons).toHaveLength(1)
    expect(note.reasons[0]).toContain('ακέραια')
  })

  it('ποινή υπερ-δήλωσης → αναφέρεται το ποσοστό', () => {
    // Δήλωσε 25 ha, επαληθεύτηκαν 20 → ποινή 50% → floor(20 × 0,5) = 10 δικαιώματα.
    const note = entitlementAreaNote({
      ...base,
      entitlementHa: 10,
      parcelsHa: 20,
      totalCount: 10,
      declaredHa: 25,
      officialHa: 20,
      penaltyFraction: 0.5,
    })!
    expect(note.reasons[0]).toContain('μείωση 50%')
    // Υπερ-δήλωση, όχι υποδήλωση → δεν λέει «δηλώσατε λιγότερα».
    expect(note.reasons.join(' ')).not.toContain('μικρότερη από τις δύο')
  })

  it('πλαφόν δικαιωμάτων ανά αγρότη', () => {
    const note = entitlementAreaNote({
      ...base,
      entitlementHa: 500,
      parcelsHa: 670,
      totalCount: 500,
      declaredHa: 670,
      officialHa: 670,
      maxEntitlements: 500,
    })!
    expect(note.reasons).toHaveLength(1)
    expect(note.reasons[0]).toContain('ανώτατο όριο 500 δικαιωμάτων')
    // Στο πλαφόν δεν υπάρχει υπόλοιπο κλάσμα να εξηγηθεί.
    expect(note.reasons.join(' ')).not.toContain('ακέραια')
  })

  it('χωρίς στοιχεία αίτησης, κλασματικό υπόλοιπο → η στρογγυλοποίηση εξηγεί τα πάντα', () => {
    const note = entitlementAreaNote({
      entitlementHa: 12,
      parcelsHa: 12.8,
      totalCount: 12,
    })!
    expect(note.reasons).toHaveLength(1)
    expect(note.reasons[0]).toContain('ακέραια')
  })

  it('ανεξήγητο υπόλοιπο ≥ 1 ha → γενική διατύπωση, όχι ψευδής στρογγυλοποίηση', () => {
    const note = entitlementAreaNote({
      entitlementHa: 12,
      parcelsHa: 14,
      totalCount: 12,
    })!
    expect(note.reasons).toHaveLength(1)
    expect(note.reasons[0]).toContain('στρογγυλοποιημένη προς τα κάτω')
    expect(note.reasons[0]).not.toContain('κλάσμα του τελευταίου εκταρίου')
  })

  it('το υποσέλιδο εξηγεί ότι η ενίσχυση κόβεται στα δικαιώματα', () => {
    expect(entitlementAreaNote(base)!.footer).toContain('μόνο στα εκτάρια που καλύπτονται από δικαιώματα')
  })
})

describe('entitlementAreaNote — περισσότερα δικαιώματα από γη (νέος γεωργός)', () => {
  const young: EntitlementAreaInput = {
    entitlementHa: 5,
    parcelsHa: 4,
    totalCount: 5,
    declaredHa: 4,
    officialHa: 4,
    penaltyFraction: 0,
    maxEntitlements: 500,
    isYoung: true,
  }

  it('αποδίδεται στην προσαύξηση νέου γεωργού', () => {
    const note = entitlementAreaNote(young)!
    expect(note.tone).toBe('success')
    expect(note.gapHa).toBe(-1)
    expect(note.title).toBe('Κατέχετε 5 δικαιώματα για 4,0 ha γης')
    expect(note.reasons).toHaveLength(1)
    expect(note.reasons[0]).toContain('νέος γεωργός')
  })

  it('ξεκαθαρίζει ότι τα επιπλέον δικαιώματα δεν αυξάνουν την επιλέξιμη έκταση', () => {
    expect(entitlementAreaNote(young)!.footer).toContain('δεν αυξάνουν την επιλέξιμη έκταση')
  })
})
