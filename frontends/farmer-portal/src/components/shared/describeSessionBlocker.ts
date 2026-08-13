import { useSyncExternalStore } from 'react'
import { KeyRound, PlugZap, RefreshCw, ServerCrash } from 'lucide-react'
import { sessionBlocker, subscribeSessionBlocker, type SessionBlocker } from '../../api/session'

/**
 * Η τρέχουσα αιτία που η πύλη δεν μπορεί να αποδείξει ποιος είναι ο αγρότης.
 *
 * `useSyncExternalStore` και όχι state: ο λόγος γράφεται μέσα στον interceptor του
 * axios — έξω από κάθε React component — και πρέπει να φτάσει σε όποια σελίδα είναι
 * ανοιχτή τη στιγμή που θα αλλάξει.
 */
export function useSessionBlocker(): SessionBlocker {
  return useSyncExternalStore(subscribeSessionBlocker, sessionBlocker, () => null)
}

/** True όταν καμία ανάγνωση `/api/farmer/*` δεν πρόκειται να πετύχει τώρα. */
export function useSessionBlocked(): boolean {
  return useSessionBlocker() !== null
}

/**
 * Η διάγνωση σε κείμενο: τι φταίει ΚΑΙ τι να κάνει ο αγρότης.
 *
 * Οι τέσσερις αιτίες φαίνονται ίδιες από έξω (η σελίδα δεν δείχνει δεδομένα) και
 * έχουν τελείως διαφορετική λύση — γι' αυτό κάθε μία λέει ρητά την ενέργεια, αντί
 * για ένα γενικό «κάτι πήγε στραβά» που αφήνει τον χρήστη στο ίδιο σημείο.
 */
export function describeSessionBlocker(blocker: SessionBlocker) {
  switch (blocker) {
    case 'locked':
      return {
        icon: KeyRound,
        title: 'Το πορτοφόλι σας είναι κλειδωμένο',
        detail:
          'Τα στοιχεία σας διαβάζονται μόνο αφού το πορτοφόλι υπογράψει ότι είστε εσείς. ' +
          'Ανοίξτε την επέκταση ΟΠΕΚΕΠΕ Wallet, δώστε τον κωδικό σας και η σελίδα θα ενημερωθεί μόνη της.',
      }
    case 'no-wallet':
      return {
        icon: PlugZap,
        title: 'Η επέκταση ΟΠΕΚΕΠΕ Wallet δεν αποκρίνεται',
        detail:
          'Δεν εντοπίστηκε ενεργό πορτοφόλι σε αυτή τη σελίδα. Βεβαιωθείτε ότι η επέκταση είναι ' +
          'εγκατεστημένη και ενεργή, και ανανεώστε τη σελίδα (F5).',
      }
    case 'stale-extension':
      return {
        icon: RefreshCw,
        title: 'Η επέκταση που τρέχει είναι παλαιότερης έκδοσης',
        detail:
          'Το πορτοφόλι δεν υποστηρίζει ακόμη την υπογραφή σύνδεσης που απαιτεί η πύλη. ' +
          'Ανοίξτε chrome://extensions (ή brave://extensions), πατήστε «Reload» στην ΟΠΕΚΕΠΕ Wallet ' +
          'και ΜΕΤΑ ανανεώστε αυτή τη σελίδα — η ανανέωση της επέκτασης αφήνει τις ήδη ανοιχτές ' +
          'καρτέλες αποσυνδεδεμένες.',
      }
    case 'server':
      return {
        icon: ServerCrash,
        title: 'Δεν ήταν δυνατή η σύνδεση με τον ΟΠΕΚΕΠΕ',
        detail:
          'Η υπογραφή σας δεν έγινε δεκτή ή ο εξυπηρετητής δεν απάντησε. Η σελίδα ξαναπροσπαθεί ' +
          'αυτόματα· αν επιμείνει, ξεκλειδώστε ξανά το πορτοφόλι και ανανεώστε τη σελίδα.',
      }
    default:
      return null
  }
}
