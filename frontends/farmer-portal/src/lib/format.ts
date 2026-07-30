/**
 * Ελληνική μορφοποίηση ποσών, αριθμών και ημερομηνιών (el-GR):
 * 1.234,56 € — dd/mm/yyyy. Χρησιμοποιείται σε όλες τις σελίδες ώστε ποτέ
 * να μην εμφανίζονται αγγλικές μορφές (1,234.56 / mm-dd-yyyy).
 */

const eur = new Intl.NumberFormat('el-GR', {
  style: 'currency',
  currency: 'EUR',
  minimumFractionDigits: 2,
})

const num = new Intl.NumberFormat('el-GR')

const dateShort = new Intl.DateTimeFormat('el-GR', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
})

const dateLong = new Intl.DateTimeFormat('el-GR', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
})

const dateTime = new Intl.DateTimeFormat('el-GR', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
})

export function fmtEUR(value: number): string {
  return eur.format(value)
}

export function fmtNum(value: number): string {
  return num.format(value)
}

/** Εκτάρια με 1 δεκαδικό: 12,5 ha */
export function fmtHa(value: number): string {
  return `${new Intl.NumberFormat('el-GR', { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(value)} ha`
}

/**
 * Εκτάρια με την ακρίβεια του κτηματολογίου (έως 2 δεκαδικά): 488,57 ha.
 * Χρησιμοποιείται όπου συγκρίνονται δύο κοντινές εκτάσεις (δηλωμένα vs
 * επαληθευμένα) — εκεί το ένα δεκαδικό του `fmtHa` θα τις εμφάνιζε ίδιες.
 */
export function fmtHaExact(value: number): string {
  return `${new Intl.NumberFormat('el-GR', { minimumFractionDigits: 1, maximumFractionDigits: 2 }).format(value)} ha`
}

export function fmtDate(value: string | number | Date): string {
  const d = value instanceof Date ? value : new Date(value)
  return Number.isNaN(d.getTime()) ? String(value) : dateShort.format(d)
}

export function fmtDateLong(value: string | number | Date): string {
  const d = value instanceof Date ? value : new Date(value)
  return Number.isNaN(d.getTime()) ? String(value) : dateLong.format(d)
}

export function fmtDateTime(value: string | number | Date): string {
  const d = value instanceof Date ? value : new Date(value)
  return Number.isNaN(d.getTime()) ? String(value) : dateTime.format(d)
}

/** Προθεσμία campaign (ΕΑΕ/δικαιώματα) σε αναγνώσιμη μορφή: «3 Σεπτεμβρίου 2026, 3:45 μ.μ.» */
export function fmtDeadline(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  return isNaN(d.getTime()) ? '' : d.toLocaleString('el-GR', { dateStyle: 'long', timeStyle: 'short' })
}

/**
 * Συντόμευση 64ψήφιων κωδικών (tx/application ids) σε 8…8 ώστε οι πίνακες και
 * τα breadcrumbs να μην «πνίγονται» — το πλήρες id μπαίνει σε title/tooltip.
 */
export function fmtId(id: string): string {
  if (id.length <= 20) return id
  return `${id.slice(0, 8)}…${id.slice(-8)}`
}
