import type { ReactNode } from 'react'
import { useEffect } from 'react'
import { Link } from 'react-router-dom'
import { BrandLockup } from '../web3/Brand'

interface AuthLayoutProps {
  children: ReactNode
  pageTitle?: string
}

/**
 * Κέλυφος για τη ροή onboarding (εγγραφή, callback, έλεγχος στοιχείων,
 * αναμονή, έγκριση, είσοδος, έκδοση πιστοποιητικού): χωρίς sidebar/hamburger
 * του dashboard — ο επισκέπτης δεν έχει ακόμη ενεργή σύνοδο, οπότε αυτό το
 * κέλυφος του δείχνει μόνο λογότυπο + περιεχόμενο, όπως ένα marketing/auth
 * surface (references/web3-dapp.md), όχι το console shell του OrgLayout.
 *
 * Το περιεχόμενο είναι σταθερά αγκυρωμένο κοντά στην κορυφή (όχι απόλυτο
 * vertical-center): σε βήματα με μεταβλητό ύψος (π.χ. όταν εμφανίζεται ένα
 * Alert σφάλματος στο Enrollment) το true centering θα μετακινούσε ολόκληρη
 * την κάρτα κάθε φορά που αλλάζει το ύψος της — γνωστό anti-pattern
 * («content jumping»). Σταθερό padding-top = προβλέψιμη θέση σε κάθε βήμα.
 *
 * Το padding-top είναι σκόπιμα ελάχιστο (όχι απλόχερο marketing hero spacing):
 * σελίδες όπως το RegisterApplication είναι πολυ-τμηματικές φόρμες όπου κάθε
 * extra pixel πριν την κορυφή σπρώχνει περιεχόμενο κάτω από το fold χωρίς
 * λόγο — ένα επαγγελματικό auth/onboarding UI (Stripe/Linear-style) κρατά τη
 * φόρμα σφιχτά κάτω από το header, όχι κεντραρισμένη με γενναιόδωρο κενό.
 * (Ρυθμίστηκε 2 φορές στο ίδιο 24ωρο βάσει feedback — αν ξαναφανεί «πολύ
 * χαμηλά», το πρόβλημα είναι πλέον πιθανότερα στην ίδια τη σελίδα/κάρτα, όχι
 * εδώ.)
 */
export function AuthLayout({ children, pageTitle }: AuthLayoutProps) {
  useEffect(() => {
    document.title = pageTitle ? `${pageTitle} · Πύλη Αγρότη` : 'Πύλη Αγρότη — ΟΠΕΚΕΠΕ'
  }, [pageTitle])

  return (
    <div className="relative flex min-h-screen flex-col overflow-x-clip bg-bg">
      <div className="mesh-bg" />

      <header className="relative z-10 mx-auto flex w-full max-w-6xl items-center justify-between px-5 py-3 md:px-8">
        <Link to="/" className="shrink-0 no-underline">
          <BrandLockup />
        </Link>
        <span className="hidden shrink-0 items-center gap-1.5 rounded-full border border-brand/25 bg-brand/10 px-2.5 py-1 text-xs font-semibold text-brand-bright sm:inline-flex">
          <span className="live-dot h-1.5 w-1.5 rounded-full bg-brand" aria-hidden="true" />
          Δίκτυο ενεργό
        </span>
      </header>

      <main className="relative z-10 flex-1 px-4 pt-3 pb-16 sm:px-6 sm:pt-4 md:pt-5">
        {children}
      </main>
    </div>
  )
}
