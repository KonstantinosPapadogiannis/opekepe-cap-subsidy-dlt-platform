import { describeSessionBlocker, useSessionBlocker } from './describeSessionBlocker'

/**
 * Λέει στον αγρότη ΓΙΑΤΙ η πύλη δεν βλέπει τα δεδομένα του.
 *
 * ── ΤΟ ΠΡΟΒΛΗΜΑ ΠΟΥ ΛΥΝΕΙ ──────────────────────────────────────────────────
 *
 * Κάθε ανάγνωση στο `/api/farmer/*` απαιτεί απόδειξη ταυτότητας: ένα session
 * token που παράγεται μόνο αν το wallet υπογράψει το nonce του server. Όταν αυτό
 * δεν γίνει, ο server απαντά — σωστά — 401, και η πύλη δεν είχε τίποτα να δείξει.
 *
 * Το αποτέλεσμα ήταν το χειρότερο είδος σφάλματος: ένα ατέρμονο «Φόρτωση
 * δεδομένων…», με τα queries να ξαναρωτούν κάθε 3 δευτερόλεπτα, ενώ τα δικαιώματα
 * ήταν κανονικά εκδομένα στο ledger. Η αιτία υπήρχε ήδη καταγεγραμμένη
 * (`sessionBlocker()`) — απλώς δεν την εμφάνιζε ΚΑΝΕΝΑ component, οπότε δεν
 * υπήρχε: ούτε ο αγρότης ούτε όποιος έψαχνε το πρόβλημα είχε τρόπο να τη δει.
 */
export function SessionBlockedNotice() {
  const d = describeSessionBlocker(useSessionBlocker())
  if (!d) return null

  const Icon = d.icon
  return (
    <div
      role="status"
      className="mb-5 flex items-start gap-3 rounded-xl border border-amber-500/30 bg-amber-500/[0.07] px-4 py-3"
    >
      <Icon className="mt-0.5 h-5 w-5 shrink-0 text-amber-400" aria-hidden="true" />
      <div className="min-w-0">
        <p className="m-0 text-sm font-semibold text-ink">{d.title}</p>
        <p className="m-0 mt-1 text-sm leading-relaxed text-ink-muted">{d.detail}</p>
      </div>
    </div>
  )
}
