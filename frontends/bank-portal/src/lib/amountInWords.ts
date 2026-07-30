/**
 * Ολογράφως απόδοση χρηματικού ποσού στα ελληνικά — όπως γράφεται σε εντολή
 * πληρωμής / επιταγή δημοσίου.
 *
 * Δύο γένη χρειάζονται: τα «ευρώ» είναι ουδέτερα (τρία ευρώ, τετρακόσια ευρώ),
 * ενώ οι «χιλιάδες» είναι θηλυκές (τρεις χιλιάδες, τετρακόσιες χιλιάδες). Γι'
 * αυτό ο πολλαπλασιαστής των χιλιάδων κλίνεται στο θηλυκό και το υπόλοιπο στο
 * ουδέτερο.
 *
 * Τα λεπτά ΔΕΝ γράφονται ολογράφως αλλά ως κλάσμα («και 00/100»), που είναι η
 * καθιερωμένη τραπεζική γραφή και αποφεύγει κάθε αμφισημία.
 */

const UNITS_NEUTER = ['', 'ένα', 'δύο', 'τρία', 'τέσσερα', 'πέντε', 'έξι', 'επτά', 'οκτώ', 'εννέα']
const UNITS_FEMININE = ['', 'μία', 'δύο', 'τρεις', 'τέσσερις', 'πέντε', 'έξι', 'επτά', 'οκτώ', 'εννέα']

const TEENS_NEUTER = [
  'δέκα', 'έντεκα', 'δώδεκα', 'δεκατρία', 'δεκατέσσερα',
  'δεκαπέντε', 'δεκαέξι', 'δεκαεπτά', 'δεκαοκτώ', 'δεκαεννέα',
]
const TEENS_FEMININE = [
  'δέκα', 'έντεκα', 'δώδεκα', 'δεκατρείς', 'δεκατέσσερις',
  'δεκαπέντε', 'δεκαέξι', 'δεκαεπτά', 'δεκαοκτώ', 'δεκαεννέα',
]

const TENS = ['', '', 'είκοσι', 'τριάντα', 'σαράντα', 'πενήντα', 'εξήντα', 'εβδομήντα', 'ογδόντα', 'ενενήντα']

const HUNDREDS_NEUTER = [
  '', 'εκατόν', 'διακόσια', 'τριακόσια', 'τετρακόσια',
  'πεντακόσια', 'εξακόσια', 'επτακόσια', 'οκτακόσια', 'εννιακόσια',
]
const HUNDREDS_FEMININE = [
  '', 'εκατόν', 'διακόσιες', 'τριακόσιες', 'τετρακόσιες',
  'πεντακόσιες', 'εξακόσιες', 'επτακόσιες', 'οκτακόσιες', 'εννιακόσιες',
]

type Gender = 'neuter' | 'feminine'

/** 1–999 ολογράφως, στο ζητούμενο γένος. Το 0 δίνει κενό (το χειρίζεται ο καλών). */
function below1000(n: number, gender: Gender): string {
  const units = gender === 'feminine' ? UNITS_FEMININE : UNITS_NEUTER
  const teens = gender === 'feminine' ? TEENS_FEMININE : TEENS_NEUTER
  const hundreds = gender === 'feminine' ? HUNDREDS_FEMININE : HUNDREDS_NEUTER

  const parts: string[] = []
  const h = Math.floor(n / 100)
  const rest = n % 100

  // «εκατό» σκέτο, «εκατόν» όταν ακολουθεί κι άλλος αριθμός.
  if (h > 0) parts.push(h === 1 && rest === 0 ? 'εκατό' : hundreds[h])

  if (rest >= 10 && rest <= 19) {
    parts.push(teens[rest - 10])
  } else {
    const t = Math.floor(rest / 10)
    const u = rest % 10
    if (t > 0) parts.push(TENS[t])
    if (u > 0) parts.push(units[u])
  }

  return parts.join(' ')
}

/** Ακέραιος ολογράφως, στο ουδέτερο (συμφωνεί με «ευρώ»). */
export function integerToGreekWords(n: number): string {
  const value = Math.floor(Math.abs(n))
  if (value === 0) return 'μηδέν'

  const parts: string[] = []

  const millions = Math.floor(value / 1_000_000)
  const belowMillion = value % 1_000_000
  const thousands = Math.floor(belowMillion / 1000)
  const rest = belowMillion % 1000

  if (millions > 0) {
    parts.push(millions === 1 ? 'ένα εκατομμύριο' : `${below1000(millions, 'neuter')} εκατομμύρια`)
  }
  if (thousands > 0) {
    parts.push(thousands === 1 ? 'χίλια' : `${below1000(thousands, 'feminine')} χιλιάδες`)
  }
  if (rest > 0) {
    parts.push(below1000(rest, 'neuter'))
  }

  return parts.join(' ')
}

function capitalizeFirst(s: string): string {
  return s.length === 0 ? s : s[0].toUpperCase() + s.slice(1)
}

/**
 * Το ποσό όπως γράφεται στο σώμα της εντολής πληρωμής:
 * 4.950,00 € → «Τέσσερις χιλιάδες εννιακόσια πενήντα ευρώ και 00/100».
 */
export function amountInGreekWords(amount: number): string {
  const totalCents = Math.round(Math.abs(amount) * 100)
  const euros = Math.floor(totalCents / 100)
  const cents = totalCents % 100
  return `${capitalizeFirst(integerToGreekWords(euros))} ευρώ και ${String(cents).padStart(2, '0')}/100`
}
