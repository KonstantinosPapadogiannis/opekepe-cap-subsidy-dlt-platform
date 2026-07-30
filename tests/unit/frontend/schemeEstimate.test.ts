import { describe, it, expect } from 'vitest'
import {
  isBaseScheme,
  estimateSchemeAmount,
  estimateBaseAmount,
  estimateYoungFarmerBonus,
  schemeShortName,
} from '../../../frontends/farmer-portal/src/lib/schemeEstimate'

// Η ενδεικτική εκτίμηση που βλέπει ο αγρότης στη φόρμα ΕΑΕ πριν υποβάλει. Ο αυθεντικός
// υπολογισμός είναι του chaincode (buildSchemeSupplements) — τα tests εδώ κλειδώνουν ότι
// ο τύπος του UI είναι Ο ΙΔΙΟΣ, με τα ίδια νούμερα και την ίδια σειρά πλαφόν
// (πλαφόν εκταρίων πρώτα, πλαφόν ευρώ μετά). Αν αποκλίνουν, ο αγρότης βλέπει ένα ποσό
// και πληρώνεται άλλο.

const CRISS = { name: 'Συμπληρωματική Αναδιανεμητική (CRISS)', baseValuePerHectare: 50, maxHectares: 50, maxPaymentEuros: 2500 }
const ECO_ORGANIC = { name: 'Βιολογική Γεωργία (Organic)', baseValuePerHectare: 120, maxPaymentEuros: 50000 }
const COTTON = { name: 'Βαμβάκι (Cotton)', baseValuePerHectare: 750, maxPaymentEuros: 1000 }
const BISS = { name: 'Βασική Εισοδηματική Στήριξη (BISS)', baseValuePerHectare: 210, maxPaymentEuros: 100000 }
const CIS_YF = { name: 'Νέοι Γεωργοί (Young Farmer)', bonusFactor: 0.25, maxHectares: 100, maxPaymentEuros: 5250 }

describe('isBaseScheme', () => {
  it('ξεχωρίζει τη βάση και την προσαύξηση νέου γεωργού από τα συμπληρώματα', () => {
    expect(isBaseScheme('BISS')).toBe(true)
    expect(isBaseScheme('CIS-YF')).toBe(true)
    expect(isBaseScheme('ECO-ORGANIC')).toBe(false)
    expect(isBaseScheme('CRISS')).toBe(false)
  })
})

describe('estimateSchemeAmount', () => {
  it('πολλαπλασιάζει εκτάρια × τιμή ανά εκτάριο', () => {
    expect(estimateSchemeAmount(ECO_ORGANIC, 20)).toBe(2400)
    expect(estimateSchemeAmount(CRISS, 20)).toBe(1000)
  })

  it('εφαρμόζει το πλαφόν εκταρίων', () => {
    // 95 ha, αλλά το CRISS πληρώνει έως 50 ha → 2.500 €, όχι 4.750 €
    expect(estimateSchemeAmount(CRISS, 95)).toBe(2500)
  })

  it('εφαρμόζει το πλαφόν ευρώ μετά το πλαφόν εκταρίων', () => {
    // 20 ha × 750 = 15.000 € → κόβεται στο ανώτατο 1.000 €
    expect(estimateSchemeAmount(COTTON, 20)).toBe(1000)
  })

  it('δίνει 0 για καθεστώς χωρίς τιμή, άγνωστο καθεστώς ή μηδενικά εκτάρια', () => {
    expect(estimateSchemeAmount(CIS_YF, 20)).toBe(0) // bonusFactor, όχι €/ha
    expect(estimateSchemeAmount(undefined, 20)).toBe(0)
    expect(estimateSchemeAmount(ECO_ORGANIC, 0)).toBe(0)
    expect(estimateSchemeAmount(ECO_ORGANIC, -5)).toBe(0)
  })

  it('στρογγυλοποιεί στα δύο δεκαδικά, όπως το chaincode', () => {
    expect(estimateSchemeAmount({ name: 'x', baseValuePerHectare: 33.333 }, 3.7)).toBe(123.33)
  })
})

describe('estimateBaseAmount', () => {
  it('προτιμά την πραγματική αξία δικαιώματος του αγρότη', () => {
    expect(estimateBaseAmount(BISS, 20, 150)).toBe(3000)
  })

  it('πέφτει στην τιμή του BISS όταν ο αγρότης δεν έχει ακόμη δικαιώματα', () => {
    expect(estimateBaseAmount(BISS, 20, undefined)).toBe(4200)
    expect(estimateBaseAmount(BISS, 20, 0)).toBe(4200)
  })

  it('δίνει 0 χωρίς τιμή ή χωρίς εκτάρια', () => {
    expect(estimateBaseAmount(undefined, 20, undefined)).toBe(0)
    expect(estimateBaseAmount(BISS, 0, 150)).toBe(0)
  })
})

describe('estimateYoungFarmerBonus', () => {
  it('υπολογίζει 25% πάνω στα εκτάρια, με το δικό του πλαφόν εκταρίων', () => {
    expect(estimateYoungFarmerBonus({ bonusFactor: 0.25, maxHectares: 90 }, 4, 210)).toBe(210)
    // 95 ha αλλά όριο 90 → 90 × 210 × 0,25
    expect(estimateYoungFarmerBonus({ bonusFactor: 0.25, maxHectares: 90 }, 95, 210)).toBe(4725)
  })

  it('χωρίς όριο εκταρίων μετράει όλα τα εκτάρια', () => {
    expect(estimateYoungFarmerBonus({ bonusFactor: 0.25, maxHectares: 0 }, 95, 210)).toBe(4987.5)
  })

  it('δίνει 0 όταν η πολιτική δεν προβλέπει προσαύξηση', () => {
    expect(estimateYoungFarmerBonus({ bonusFactor: 0, maxHectares: 90 }, 20, 210)).toBe(0)
    expect(estimateYoungFarmerBonus(undefined, 20, 210)).toBe(0)
  })
})

describe('schemeShortName', () => {
  it('κρατά μόνο το ελληνικό μέρος της δίγλωσσης ονομασίας', () => {
    expect(schemeShortName('Οικολογικό Σχήμα: Βιολογική Γεωργία (Eco-scheme: Organic Farming)', 'ECO-ORGANIC')).toBe(
      'Οικολογικό Σχήμα: Βιολογική Γεωργία',
    )
  })

  it('αφήνει άθικτη μια ονομασία χωρίς παρένθεση', () => {
    expect(schemeShortName('Ενίσχυση Ορεινών Περιοχών', 'ANC')).toBe('Ενίσχυση Ορεινών Περιοχών')
  })

  it('πέφτει στον κωδικό όταν λείπει η ονομασία', () => {
    expect(schemeShortName(undefined, 'CIS-DURUM')).toBe('CIS-DURUM')
    expect(schemeShortName('', 'CIS-DURUM')).toBe('CIS-DURUM')
  })
})
