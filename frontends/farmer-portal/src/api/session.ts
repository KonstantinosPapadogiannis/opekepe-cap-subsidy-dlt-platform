import axios from 'axios'
import { wallet } from './wallet'

/**
 * Η συνεδρία του αγρότη απέναντι στον connector του ΟΠΕΚΕΠΕ.
 *
 * ── ΤΟ ΠΡΟΒΛΗΜΑ ΠΟΥ ΛΥΝΕΙ ──────────────────────────────────────────────────
 *
 * Οι διαδρομές `/api/farmer/*` επιστρέφουν τα δεδομένα του αγρότη με βάση την
 * ΑΠΟΔΕΙΞΗ που φέρνει το αίτημα — ποτέ με βάση ένα `?afm=` που θα μπορούσε να
 * γράψει ο καθένας. Ο αγρότης έχει δύο τρόπους να αποδείξει ποιος είναι:
 *
 *   ① Taxisnet token — από τη σύνδεση στην ΑΑΔΕ. Ζει **μία ώρα**.
 *   ② farmer session — υπογράφει ένα nonce με το κλειδί του wallet.
 *
 * Ο ΕΓΓΕΓΡΑΜΜΕΝΟΣ αγρότης δεν ξανασυνδέεται με Taxisnet: μπαίνει ξεκλειδώνοντας
 * το wallet, που είναι καθαρά τοπική ενέργεια και δεν παράγει διαπιστευτήριο για
 * τον server. Μία ώρα μετά την εγγραφή, λοιπόν, ΔΕΝ είχε καμία απόδειξη — κάθε
 * ανάγνωση γύριζε 401, ο interceptor έσβηνε το αποθηκευμένο ΑΦΜ, η σελίδα
 * έδειχνε «δεν υπάρχει αίτηση» ενώ η αίτηση ήταν κανονικά στο ledger, και τα
 * queries ξαναδοκίμαζαν κάθε τρία δευτερόλεπτα για πάντα.
 *
 * Αυτό το module είναι ο κρίκος που έλειπε: παίρνει nonce, ζητά από το wallet να
 * το υπογράψει (ΜΟΝΟ αυτό το σχήμα — βλ. background.js::handleSignSession), και
 * ανταλλάσσει την υπογραφή με token δεμένο στο ΑΦΜ του πιστοποιητικού.
 */

const KEY = 'opekepe-farmer-session'
const SKEW_MS = 60_000 // ανανέωσε ένα λεπτό πριν λήξει, όχι την τελευταία στιγμή

/**
 * ΓΙΑΤΙ δεν έχουμε συνεδρία — για να το πει η σελίδα στον αγρότη αντί να δείχνει
 * «δεν υπάρχει αίτηση».
 *
 * Οι τρεις αιτίες μοιάζουν ίδιες από έξω (καμία απάντηση από τον server) και
 * έχουν τελείως διαφορετική λύση. Η χειρότερη είναι η `stale-extension`: ένα
 * unpacked extension ΔΕΝ ξαναφορτώνει μόνο του όταν αλλάξουν τα αρχεία του, οπότε
 * ο χρήστης βλέπει μια πύλη που «δεν δουλεύει» ενώ ο κώδικας στον δίσκο είναι
 * σωστός.
 */
export type SessionBlocker = 'no-wallet' | 'locked' | 'stale-extension' | 'server' | null
let blocker: SessionBlocker = null
export function sessionBlocker(): SessionBlocker {
  return blocker
}

// Ο λόγος πρέπει να ΦΤΑΝΕΙ στην οθόνη, αλλιώς δεν υπάρχει.
//
// Η πρώτη έκδοση κρατούσε τον λόγο σε μια απλή μεταβλητή που κανείς δεν διάβαζε:
// η πύλη έμενε σε ατέρμονο spinner, ξαναρωτούσε κάθε 3s και δεν έλεγε ποτέ ότι το
// wallet δεν αποκρίνεται — ακριβώς η αδιάγνωστη εικόνα που το `blocker` υποτίθεται
// ότι θα εξηγούσε. Ένα useSyncExternalStore χρειάζεται συνδρομή, οπότε η αλλαγή
// τιμής ειδοποιεί· χωρίς αυτό ο React δεν έχει τρόπο να μάθει ότι κάτι άλλαξε.
type Listener = () => void
const listeners = new Set<Listener>()

function setBlocker(next: SessionBlocker): void {
  if (next === blocker) return // ίδια τιμή ⇒ κανένα render· το polling αλλιώς θα ξαναέβαφε κάθε 3s
  blocker = next
  listeners.forEach((l) => l())
}

export function subscribeSessionBlocker(l: Listener): () => void {
  listeners.add(l)
  return () => {
    listeners.delete(l)
  }
}

type Stored = { token: string; afm: string; expiresAt: number }

function read(): Stored | null {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return null
    const s = JSON.parse(raw) as Stored
    return s?.token && s.expiresAt > Date.now() + SKEW_MS ? s : null
  } catch {
    return null
  }
}

export function currentSession(): Stored | null {
  return read()
}

export function clearSession(): void {
  localStorage.removeItem(KEY)
}

/** Το ΑΦΜ που πιστοποιεί η τρέχουσα συνεδρία (ή null). */
export function sessionFarmerId(): string | null {
  return read()?.afm ?? null
}

// Μία και μόνη προσπάθεια τη φορά: τρεις σελίδες που φορτώνουν μαζί θα ζητούσαν
// τρία nonce και θα έκαιγαν δύο από αυτά (είναι μιας χρήσης).
let inFlight: Promise<string | null> | null = null

/**
 * Επιστρέφει έγκυρο session token, ανοίγοντας νέο αν χρειάζεται.
 * `null` σημαίνει «δεν μπορώ τώρα» (κλειδωμένο ή μη εγκατεστημένο wallet) —
 * ΟΧΙ σφάλμα: ο καλών απλώς δεν βάζει κεφαλίδα και ο server απαντά 401.
 */
export async function ensureSession(apiBase: string): Promise<string | null> {
  const live = read()
  if (live) return live.token
  if (inFlight) return inFlight

  inFlight = (async () => {
    try {
      const status = await wallet.getStatus().catch(() => null)
      if (!status?.isEnrolled) {
        setBlocker('no-wallet')
        return null
      }
      if (status.isLocked) {
        setBlocker('locked')
        return null
      }
      // Παλιό build της επέκτασης: δεν ξέρει SIGN_SESSION, άρα δεν μπορεί να
      // αποδείξει ταυτότητα. Το λέμε ΡΗΤΑ αντί να περιμένουμε ένα timeout.
      if (status.capabilities && !status.capabilities.includes('SIGN_SESSION')) {
        setBlocker('stale-extension')
        return null
      }

      const { data: ch } = await axios.post(`${apiBase}/api/farmer/session/challenge`)
      const nonce: string = ch?.nonce
      if (!nonce) {
        setBlocker('server')
        return null
      }

      const signed = await wallet.signSession(nonce).catch(() => null)
      if (!signed?.signature || !signed?.cert) {
        // Καμία απάντηση σε γνωστό μήνυμα ⇒ η επέκταση που τρέχει είναι παλιά.
        setBlocker(status.capabilities ? 'server' : 'stale-extension')
        return null
      }

      const { data } = await axios.post(`${apiBase}/api/farmer/session`, {
        cert: signed.cert,
        nonce,
        signature: signed.signature,
      })
      if (!data?.token) {
        setBlocker('server')
        return null
      }
      setBlocker(null)
      localStorage.setItem(
        KEY,
        JSON.stringify({
          token: data.token,
          afm: data.afm,
          expiresAt: new Date(data.expiresAt).getTime(),
        } satisfies Stored),
      )
      return data.token as string
    } catch {
      // Δεν πετάμε: το καλούν queries στο παρασκήνιο. Αλλά ΚΡΑΤΑΜΕ τον λόγο, ώστε
      // η σελίδα να δείξει κάτι χρήσιμο αντί για άδειο αποτέλεσμα.
      setBlocker(blocker ?? 'server')
      return null
    } finally {
      inFlight = null
    }
  })()
  return inFlight
}
