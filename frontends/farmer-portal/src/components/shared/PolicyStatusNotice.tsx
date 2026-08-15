import type { EligibilityPolicy, PolicySource } from '../../types'
import { describePolicyStatus } from './describePolicyStatus'

/**
 * Λέει στον αγρότη πότε οι κανόνες που βλέπει δεν είναι οι κανόνες που θα εφαρμοστούν.
 *
 * Καλύπτει δύο ξεχωριστές αστοχίες που ήταν και οι δύο σιωπηλές:
 *  · ΛΠ-12 — το ledger δεν απάντησε και το portal δείχνει το ενσωματωμένο εφεδρικό
 *    αντίγραφο. Τα νούμερα φαίνονται κανονικά, αλλά μπορεί να είναι παλιά.
 *  · ΛΠ-10 — η ενεργή πολιτική είναι εκτός του παραθύρου ισχύος της. Τα chaincodes
 *    απορρίπτουν κάθε αξιολόγηση σε αυτή την κατάσταση, οπότε ο αγρότης πρέπει να το
 *    ξέρει ΠΡΙΝ συμπληρώσει αίτηση, όχι μετά την απόρριψη.
 *
 * Όταν όλα είναι εντάξει δεν εμφανίζει τίποτα — καμία διακόσμηση χωρίς λόγο.
 */
export function PolicyStatusNotice({
  policy,
  className,
}: {
  policy: (EligibilityPolicy & Partial<PolicySource>) | undefined
  className?: string
}) {
  if (!policy) return null

  const notice = describePolicyStatus(policy)
  if (!notice) return null

  const Icon = notice.icon
  const tone =
    notice.tone === 'red'
      ? 'border-rose/25 bg-rose/10 text-rose'
      : 'border-amber/25 bg-amber/10 text-amber'

  return (
    <div
      role="status"
      className={`flex items-start gap-3 rounded-2xl border p-4 ${tone} ${className ?? ''}`}
    >
      <Icon size={18} className="mt-0.5 shrink-0" aria-hidden="true" />
      <div className="min-w-0 text-sm">
        <p className="font-semibold">{notice.title}</p>
        <p className="mt-1 leading-relaxed opacity-90">{notice.detail}</p>
      </div>
    </div>
  )
}
