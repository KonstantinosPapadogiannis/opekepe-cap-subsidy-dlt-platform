import '@testing-library/jest-dom/vitest'
import { afterEach } from 'vitest'
import { cleanup } from '@testing-library/react'

// Χωρίς αυτό, render() από διαδοχικά it() blocks στο ΙΔΙΟ test file στοιβάζεται
// στο jsdom document (δεν υπάρχει unmount μεταξύ τους) — queries όπως getByText
// βρίσκουν πολλαπλά matches από ΠΡΟΗΓΟΥΜΕΝΑ tests και σκάνε με "multiple elements
// found". renderHook (οι regression tests) δεν επηρεάζονταν γιατί δεν κάνουν query
// πάνω στο DOM, γι' αυτό δεν είχε φανεί μέχρι τα πρώτα component-render tests.
afterEach(cleanup)

// jsdom δεν υλοποιεί scrollIntoView — αρκετές σελίδες (π.χ. EntitlementRequest)
// το καλούν μετά από αλλαγή βήματος για να γυρίσουν στην κορυφή. Guard με
// typeof γιατί κάποια test files (π.χ. wallet-extension/crypto.test.ts) τρέχουν
// με `@vitest-environment node` για πραγματικό Web Crypto — εκεί δεν υπάρχει Element.
if (typeof Element !== 'undefined' && !Element.prototype.scrollIntoView) {
  Element.prototype.scrollIntoView = () => {}
}
