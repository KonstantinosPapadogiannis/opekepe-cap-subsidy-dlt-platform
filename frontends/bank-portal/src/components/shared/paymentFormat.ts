/**
 * Κοινές μορφοποιήσεις για τις εντολές πληρωμής. Καθαρές συναρτήσεις — είναι οι
 * ίδιες που ζούσαν αντιγραμμένες σε κάθε σελίδα της τράπεζας, μαζεμένες εδώ ώστε
 * ο πίνακας, η ειδοποίηση και το έγγραφο της εντολής να δείχνουν ακριβώς τα ίδια.
 */

export function formatCurrency(n: number): string {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}

export function formatDateTime(iso: string): string {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: '2-digit', year: 'numeric',
    hour: '2-digit', minute: '2-digit',
  }).format(new Date(iso))
}

export function formatDateOnly(iso: string): string {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: '2-digit', year: 'numeric',
  }).format(new Date(iso))
}

export function formatTimeOnly(iso: string): string {
  return new Intl.DateTimeFormat('el-GR', { hour: '2-digit', minute: '2-digit' }).format(new Date(iso))
}

export function maskIBAN(iban: string): string {
  return iban.length < 8 ? iban : `${iban.slice(0, 6)}${'*'.repeat(iban.length - 10)}${iban.slice(-4)}`
}

/**
 * Ο κωδικός της αίτησης είναι 64 δεκαεξαδικοί χαρακτήρες: ολόκληρος μέσα σε
 * κελί πίνακα σπρώχνει τη στήλη της ενέργειας εκτός οθόνης. Στον πίνακα δείχνουμε
 * αρχή…τέλος (αρκεί για αναγνώριση, το πλήρες μένει στο title και στο έγγραφο).
 */
export function shortRef(id: string, head = 8, tail = 6): string {
  return id.length <= head + tail + 1 ? id : `${id.slice(0, head)}…${id.slice(-tail)}`
}

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

/** «πριν από 5 λεπτά» — για τη λίστα ειδοποιήσεων. */
export function relativeTime(iso: string, now: number = Date.now()): string {
  const diff = now - new Date(iso).getTime()
  if (!Number.isFinite(diff)) return ''
  const rtf = new Intl.RelativeTimeFormat('el-GR', { numeric: 'auto' })
  if (diff < MINUTE) return 'μόλις τώρα'
  if (diff < HOUR) return rtf.format(-Math.floor(diff / MINUTE), 'minute')
  if (diff < DAY) return rtf.format(-Math.floor(diff / HOUR), 'hour')
  if (diff < 30 * DAY) return rtf.format(-Math.floor(diff / DAY), 'day')
  return formatDateOnly(iso)
}
