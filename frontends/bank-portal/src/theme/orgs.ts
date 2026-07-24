import type { OrgId } from '../types'

export interface OrgConfig {
  id: OrgId
  nameGr: string
  nameShort: string
  nameEn: string
  description: string
  /** Εποπτεύουσα/μητρική αρχή — εμφανίζεται στο login (π.χ. "Ελληνική Δημοκρατία") */
  parentAuthority: string
  /** Ονομασία εσωτερικού πληροφοριακού συστήματος (intranet) */
  systemName: string
  /** Σύντομη περιγραφή ρόλου για τη σελίδα σύνδεσης */
  loginTagline: string
  /** MSP identity του οργανισμού στο Hyperledger Fabric */
  mspId: string
  /** Είναι read-only παρατηρητής; (δεν υπογράφει transactions) */
  readOnly?: boolean
  primary: string
  dark: string
  light: string
  accent?: string
  /** Deep institutional band for header/footer/sidebar masthead (falls back to `dark`) */
  masthead?: string
  /** A touch-deeper shade for the government micro-strip (falls back to `masthead`) */
  mastheadStrip?: string
  /** Hairline colour on the masthead band */
  mastheadLine?: string
  /** Paper working-area background (falls back to a neutral) */
  paper?: string
  apiBase: string
  route: string
  navItems: { label: string; path: string; icon: string }[]
}

export const ORG_CONFIGS: Record<OrgId, OrgConfig> = {
  opekepe: {
    id: 'opekepe',
    nameGr: 'Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων',
    nameShort: 'ΟΠΕΚΕΠΕ',
    nameEn: 'OPEKEPE',
    description: 'Κεντρική Διαχείριση Επιδοτήσεων ΚΑΠ',
    parentAuthority: 'Ελληνική Δημοκρατία · Υπ. Αγροτικής Ανάπτυξης & Τροφίμων',
    systemName: 'Εσωτερικό Δίκτυο Διαχείρισης ΚΑΠ',
    loginTagline:
      'Πληροφοριακό σύστημα διαχείρισης αιτήσεων, δικαιωμάτων και πληρωμών αγροτικών επιδοτήσεων της Κοινής Αγροτικής Πολιτικής, με καταγραφή στο δίκτυο Hyperledger Fabric.',
    mspId: 'OpekepeMSP',
    primary: '#2E7D32',
    dark: '#1B5E20',
    light: '#E8F5E9',
    apiBase: 'http://localhost:8080',
    route: '/admin',
    navItems: [
      { label: 'Πίνακας Ελέγχου', path: '/admin', icon: 'layout-dashboard' },
      { label: 'Αγρότες', path: '/admin/farmers', icon: 'users' },
      { label: 'Αιτήσεις', path: '/admin/applications', icon: 'file-text' },
      { label: 'Εκκρεμότητες', path: '/admin/escalations', icon: 'alert-circle' },
    ],
  },
  aade: {
    id: 'aade',
    nameGr: 'Ανεξάρτητη Αρχή Δημοσίων Εσόδων',
    nameShort: 'ΑΑΔΕ',
    nameEn: 'AADE',
    description: 'Φορολογικός Έλεγχος Αγροτών',
    parentAuthority: 'Ελληνική Δημοκρατία · Ανεξάρτητη Αρχή',
    systemName: 'Σύστημα Φορολογικών Επαληθεύσεων ΚΑΠ',
    loginTagline:
      'Επαλήθευση φορολογικής συμμόρφωσης, ενημερότητας και δηλωθέντων αγροτικών εισοδημάτων των δικαιούχων επιδοτήσεων ΚΑΠ.',
    mspId: 'AAADEMSP',
    primary: '#1565C0',
    dark: '#0D2137',
    light: '#E3F2FD',
    apiBase: 'http://localhost:8081',
    route: '/aade',
    navItems: [
      { label: 'Πίνακας Ελέγχου', path: '/aade', icon: 'layout-dashboard' },
      { label: 'Επαλήθευση Αγροτών', path: '/aade/entitlements', icon: 'user-check' },
      { label: 'Επαλήθευση ΕΑΕ', path: '/aade/applications', icon: 'file-check' },
    ],
  },
  regional: {
    id: 'regional',
    nameGr: 'Αποκεντρωμένη Διοίκηση — Περιφερειακή Υπηρεσία Γης',
    nameShort: 'ΠΕΡΙΦΕΡΕΙΑ',
    nameEn: 'Regional Authority',
    description: 'Επαλήθευση Αγροτεμαχίων',
    parentAuthority: 'Ελληνική Δημοκρατία · Αποκεντρωμένη Διοίκηση',
    systemName: 'Σύστημα Επαλήθευσης Αγροτεμαχίων',
    loginTagline:
      'Επαλήθευση αγροτεμαχίων, επιλέξιμων εκταρίων και χρήσεων γης βάσει των περιφερειακών αρχείων (Regional Land DB).',
    mspId: 'RegionalMSP',
    primary: '#00695C',
    dark: '#004D40',
    light: '#E0F2F1',
    apiBase: 'http://localhost:8082',
    route: '/regional',
    navItems: [
      { label: 'Πίνακας Ελέγχου', path: '/regional', icon: 'layout-dashboard' },
      { label: 'Αγροτεμάχια', path: '/regional/parcels', icon: 'map' },
      { label: 'Επαληθεύσεις', path: '/regional/validations', icon: 'check-square' },
    ],
  },
  ministry: {
    id: 'ministry',
    nameGr: 'Υπουργείο Αγροτικής Ανάπτυξης & Τροφίμων',
    nameShort: 'ΥΠ.Α.Α.Τ.',
    nameEn: 'Ministry of Rural Development',
    description: 'Εθνική Κατανομή Δικαιωμάτων & Εγκρίσεις',
    parentAuthority: 'Ελληνική Δημοκρατία · Κεντρική Διοίκηση',
    systemName: 'Σύστημα Εθνικής Κατανομής & Εγκρίσεων',
    loginTagline:
      'Διαχείριση εθνικού αποθεματικού δικαιωμάτων, εγκρίσεις κατανομών και συνυπογραφή αποφάσεων υψηλής αξίας (escalations).',
    mspId: 'MinistryMSP',
    primary: '#4A148C',
    dark: '#1A0533',
    light: '#F3E5F5',
    apiBase: 'http://localhost:8083',
    route: '/ministry',
    navItems: [
      { label: 'Πίνακας Ελέγχου', path: '/ministry', icon: 'layout-dashboard' },
      { label: 'Εθνικό Αποθεματικό', path: '/ministry/reserve', icon: 'database' },
      { label: 'Εγκρίσεις', path: '/ministry/approvals', icon: 'check-circle' },
      { label: 'Αποφάσεις', path: '/ministry/decisions', icon: 'clipboard' },
    ],
  },
  bank: {
    id: 'bank',
    nameGr: 'Εθνική Τράπεζα της Ελλάδος',
    nameShort: 'ΕΤΕ',
    nameEn: 'National Bank of Greece',
    description: 'Εκτέλεση Εντολών Πληρωμής ΚΑΠ',
    parentAuthority: 'Χρηματοπιστωτικό Ίδρυμα · Πληρωμές Δημοσίου',
    systemName: 'Σύστημα Εκτέλεσης Πληρωμών ΚΑΠ',
    loginTagline:
      'Εκτέλεση εντολών πληρωμής επιδοτήσεων ΚΑΠ προς τους δικαιούχους αγρότες και ενημέρωση κατάστασης συναλλαγών.',
    mspId: 'BankMSP',
    primary: '#0D47A1',
    dark: '#0A1628',
    light: '#E3F2FD',
    masthead: '#0A1728',
    mastheadStrip: '#060E1B',
    mastheadLine: '#1D3352',
    paper: '#F1F3F7',
    apiBase: 'http://localhost:8084',
    route: '/bank',
    navItems: [
      { label: 'Πίνακας Ελέγχου', path: '/bank', icon: 'layout-dashboard' },
      { label: 'Εντολές Πληρωμής', path: '/bank/orders', icon: 'credit-card' },
      { label: 'Ιστορικό', path: '/bank/history', icon: 'clock' },
    ],
  },
  observer: {
    id: 'observer',
    nameGr: 'Ευρωπαϊκή Επιτροπή — Παρατηρητής ΚΑΠ',
    nameShort: 'Ε.Ε.',
    nameEn: 'European Commission',
    description: 'Εποπτεία & Ελεγκτική Διαφάνεια',
    parentAuthority: 'Ευρωπαϊκή Ένωση · Ευρωπαϊκή Επιτροπή',
    systemName: 'Πλατφόρμα Εποπτείας & Διαφάνειας ΚΑΠ',
    loginTagline:
      'Ανεξάρτητη εποπτεία (read-only) της ροής επιδοτήσεων ΚΑΠ. Πρόσβαση μόνο ανάγνωσης στο αμετάβλητο ιστορικό του blockchain για ελεγκτική διαφάνεια.',
    mspId: 'EUObserverMSP',
    readOnly: true,
    primary: '#003399',
    dark: '#001A4D',
    light: '#E8EAF6',
    accent: '#FFCC00',
    apiBase: 'http://localhost:8080',
    route: '/observer',
    navItems: [
      { label: 'Επισκόπηση', path: '/observer', icon: 'eye' },
      { label: 'Αιτήσεις', path: '/observer/applications', icon: 'file-text' },
      { label: 'Συναλλαγές', path: '/observer/transactions', icon: 'activity' },
      { label: 'Εξαγωγή', path: '/observer/export', icon: 'download' },
    ],
  },
  farmer: {
    id: 'farmer',
    nameGr: 'Αγρότης',
    nameShort: 'ΑΓΡΟΤΗΣ',
    nameEn: 'Farmer',
    description: 'Υποβολή Αιτήσεων & Παρακολούθηση',
    parentAuthority: 'Πύλη Πολίτη · ΟΠΕΚΕΠΕ',
    systemName: 'Πύλη Αγρότη',
    loginTagline: 'Υποβολή αιτήσεων και παρακολούθηση επιδοτήσεων ΚΑΠ.',
    mspId: 'OpekepeMSP',
    primary: '#33691E',
    dark: '#1B5E20',
    light: '#F1F8E9',
    apiBase: 'http://localhost:8080',
    route: '/farmer',
    navItems: [
      { label: 'Πίνακας μου', path: '/farmer', icon: 'layout-dashboard' },
      { label: 'Αιτήσεις μου', path: '/farmer/applications', icon: 'file-text' },
      { label: 'Δικαιώματά μου', path: '/farmer/entitlements', icon: 'award' },
      { label: 'Νέα ΕΑΕ', path: '/farmer/apply', icon: 'plus-circle' },
    ],
  },
}
