import type { EligibilityPolicy } from '../types'

// Baseline ΚΑΠ 2023–2027 policy (CAP-2026-v1), mirrored from deploy/policies/cap-2026-v1.json.
// Used ONLY as a fallback when the ledger has no active policy yet (nothing seeded) or the
// read fails — so the farmer's informational pages still render sensible figures. Once the
// ΟΠΕΚΕΠΕ activates a policy, useActivePolicy() serves the live on-chain version instead.
export const DEFAULT_CAP_POLICY: EligibilityPolicy = {
  version: 'CAP-2026-v1',
  kapPeriod: '2023-2027',
  effectiveDate: '2026-01-01T00:00:00Z',
  expiryDate: '2027-12-31T23:59:59Z',
  eligibility: {
    minHectares: 0.5,
    maxHectares: 1000,
    minAge: 18,
    allowedFarmerCategories: ['PROFESSIONAL', 'YOUNG'],
    exclusionCriteria: [
      'OUTSTANDING_TAX_DEBT_OVER_5000_EUR',
      'PREVIOUS_FRAUD_CONVICTION',
      'NON_AGRICULTURAL_LAND_USE',
    ],
    maxDebtEuros: 5000,
  },
  youngFarmerBonus: {
    bonusFactor: 0.25,
    maxHectares: 90,
    maxAge: 40,
  },
  penaltyRules: [
    { maxDiffPercent: 0.03, penaltyFactor: 0.0 },
    { maxDiffPercent: 0.2, penaltyFactor: 0.5 },
    { maxDiffPercent: 0.5, penaltyFactor: 1.0 },
    { maxDiffPercent: 1.0, penaltyFactor: -1 },
  ],
  paymentSchemes: {
    BISS: { name: 'Βασική Εισοδηματική Στήριξη για την Αειφορία', baseValuePerHectare: 210, maxPaymentEuros: 100000 },
    CRISS: { name: 'Συμπληρωματική Αναδιανεμητική Εισοδηματική Στήριξη', baseValuePerHectare: 50, maxHectares: 50, maxPaymentEuros: 2500 },
    'CIS-YF': { name: 'Συμπληρωματική Εισοδηματική Στήριξη Νέων Γεωργών', maxHectares: 100, maxPaymentEuros: 5250 },
    'ECO-PRECISION': { name: 'Οικολογικό Σχήμα: Γεωργία Ακριβείας', baseValuePerHectare: 50, maxPaymentEuros: 25000 },
    'ECO-ORGANIC': { name: 'Οικολογικό Σχήμα: Βιολογική Γεωργία', baseValuePerHectare: 120, maxPaymentEuros: 50000 },
    'CIS-COTTON': { name: 'Συνδεδεμένη Εισοδηματική Στήριξη Βαμβακιού', baseValuePerHectare: 750, maxPaymentEuros: 150000 },
    'CIS-DURUM': { name: 'Συνδεδεμένη Εισοδηματική Στήριξη Σκληρού Σίτου', baseValuePerHectare: 60, maxPaymentEuros: 30000 },
    'CIS-TOMATO': { name: 'Συνδεδεμένη Εισοδηματική Στήριξη Βιομηχανικής Τομάτας', baseValuePerHectare: 400, maxPaymentEuros: 80000 },
    'CIS-PROTEIN': { name: 'Συνδεδεμένη Εισοδηματική Στήριξη Πρωτεϊνούχων Καλλιεργειών', baseValuePerHectare: 200, maxPaymentEuros: 40000 },
    ANC: { name: 'Ενίσχυση Περιοχών με Φυσικά Μειονεκτήματα', baseValuePerHectare: 150, maxPaymentEuros: 30000 },
    'ORG-MAINTAIN': { name: 'Πυλώνας ΙΙ: Διατήρηση Βιολογικής Γεωργίας', baseValuePerHectare: 450, maxHectares: 100, maxPaymentEuros: 45000 },
    'ORG-CONVERT': { name: 'Πυλώνας ΙΙ: Μετατροπή σε Βιολογική Γεωργία', baseValuePerHectare: 600, maxHectares: 100, maxPaymentEuros: 60000 },
  },
  entitlementRules: {
    baseValuePerHectare: 210,
    youngFarmerBonusFactor: 0.25,
    maxEntitlementsPerFarmer: 500,
  },
  escalation: {
    thresholdEuros: 100000,
  },
}
