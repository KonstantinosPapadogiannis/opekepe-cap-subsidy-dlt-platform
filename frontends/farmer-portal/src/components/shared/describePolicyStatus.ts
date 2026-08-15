import { AlertTriangle, CloudOff, Clock } from 'lucide-react'
import type { EligibilityPolicy, PolicySource } from '../../types'

/**
 * Η διάγνωση της κατάστασης πολιτικής, ΧΩΡΙΣ JSX — ώστε να δοκιμάζεται και να
 * επαναχρησιμοποιείται.
 *
 * Ζει σε δικό της αρχείο και όχι δίπλα στο <PolicyStatusNotice/>, επειδή ένα
 * module που εξάγει ΚΑΙ component ΚΑΙ σκέτη συνάρτηση σπάει το Fast Refresh: στο
 * hot reload ο bundler δεν μπορεί να ξεχωρίσει τι είναι component και τι όχι,
 * οπότε κάνει full page reload και χάνεται η κατάσταση της φόρμας — ακριβώς τη
 * στιγμή που ο προγραμματιστής δουλεύει πάνω σε αυτή τη φόρμα.
 */
export function describePolicyStatus(policy: EligibilityPolicy & Partial<PolicySource>) {
  if (policy.timeValidity === 'EXPIRED') {
    return {
      tone: 'red' as const,
      icon: AlertTriangle,
      title: `Η πολιτική ΚΑΠ ${policy.version} έχει λήξει`,
      detail: `Η ισχύς της έληξε στις ${fmtDay(policy.expiryDate)}. Μέχρι ο ΟΠΕΚΕΠΕ να θέσει σε ισχύ νέα έκδοση, καμία αίτηση δεν μπορεί να αξιολογηθεί ή να πληρωθεί.`,
    }
  }

  if (policy.timeValidity === 'NOT_YET_EFFECTIVE') {
    return {
      tone: 'red' as const,
      icon: Clock,
      title: `Η πολιτική ΚΑΠ ${policy.version} δεν ισχύει ακόμη`,
      detail: `Τίθεται σε ισχύ στις ${fmtDay(policy.effectiveDate)}. Μέχρι τότε οι αιτήσεις δεν αξιολογούνται με βάση αυτούς τους κανόνες.`,
    }
  }

  if (policy.isLive === false) {
    return {
      tone: 'amber' as const,
      icon: CloudOff,
      title: 'Οι κανόνες δεν διαβάστηκαν από το μητρώο',
      detail: `Δείχνουμε το εφεδρικό αντίγραφο της έκδοσης ${policy.version} που είναι ενσωματωμένο στην πύλη. Τα ποσά και τα όρια ενδέχεται να μην είναι τα τρέχοντα — δοκιμάστε ξανά σε λίγο πριν υποβάλετε.`,
    }
  }

  return null
}

function fmtDay(iso: string) {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleDateString('el-GR')
}
