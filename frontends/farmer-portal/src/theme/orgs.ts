import type { OrgId } from '../types'

export interface OrgConfig {
  id: OrgId
  nameGr: string
  nameShort: string
  nameEn: string
  description: string
  primary: string
  dark: string
  light: string
  accent?: string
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
    primary: '#2E7D32',
    dark: '#1B5E20',
    light: '#E8F5E9',
    apiBase: 'http://localhost:8080',
    route: '/admin',
    navItems: [],
  },
  aade: {
    id: 'aade',
    nameGr: 'Ανεξάρτητη Αρχή Δημοσίων Εσόδων',
    nameShort: 'ΑΑΔΕ',
    nameEn: 'AADE',
    description: 'Φορολογικός Έλεγχος Αγροτών',
    primary: '#1565C0',
    dark: '#0D2137',
    light: '#E3F2FD',
    apiBase: 'http://localhost:8081',
    route: '/aade',
    navItems: [],
  },
  regional: {
    id: 'regional',
    nameGr: 'Αποκεντρωμένη Διοίκηση — Περιφερειακή Υπηρεσία Γης',
    nameShort: 'ΠΕΡΙΦΕΡΕΙΑ',
    nameEn: 'Regional Authority',
    description: 'Επαλήθευση Αγροτεμαχίων',
    primary: '#00695C',
    dark: '#004D40',
    light: '#E0F2F1',
    apiBase: 'http://localhost:8082',
    route: '/regional',
    navItems: [],
  },
  ministry: {
    id: 'ministry',
    nameGr: 'Υπουργείο Αγροτικής Ανάπτυξης & Τροφίμων',
    nameShort: 'ΥΠ.Α.Α.Τ.',
    nameEn: 'Ministry of Rural Development',
    description: 'Εθνική Κατανομή Δικαιωμάτων & Εγκρίσεις',
    primary: '#4A148C',
    dark: '#1A0533',
    light: '#F3E5F5',
    apiBase: 'http://localhost:8083',
    route: '/ministry',
    navItems: [],
  },
  bank: {
    id: 'bank',
    nameGr: 'Εθνική Τράπεζα της Ελλάδος',
    nameShort: 'ΕΤΕ',
    nameEn: 'National Bank of Greece',
    description: 'Εκτέλεση Εντολών Πληρωμής ΚΑΠ',
    primary: '#0D47A1',
    dark: '#0A1628',
    light: '#E3F2FD',
    apiBase: 'http://localhost:8084',
    route: '/bank',
    navItems: [],
  },
  observer: {
    id: 'observer',
    nameGr: 'Ευρωπαϊκή Επιτροπή — Παρατηρητής ΚΑΠ',
    nameShort: 'Ε.Ε.',
    nameEn: 'European Commission',
    description: 'Εποπτεία & Ελεγκτική Διαφάνεια',
    primary: '#003399',
    dark: '#001A4D',
    light: '#E8EAF6',
    accent: '#FFCC00',
    apiBase: 'http://localhost:8080',
    route: '/observer',
    navItems: [],
  },
  farmer: {
    id: 'farmer',
    nameGr: 'Πύλη Αγρότη — ΟΠΕΚΕΠΕ',
    nameShort: 'ΑΓΡΟΤΗΣ',
    nameEn: 'Farmer Portal',
    description: 'Υποβολή Αιτήσεων & Παρακολούθηση',
    primary: '#33691E',
    dark: '#1B5E20',
    light: '#F1F8E9',
    apiBase: 'http://localhost:8080',
    route: '/dashboard',
    navItems: [
      { label: 'Πίνακας μου', path: '/dashboard', icon: 'layout-dashboard' },
      { label: 'Αιτήσεις μου', path: '/applications', icon: 'file-text' },
      { label: 'Δικαιώματά μου', path: '/entitlements', icon: 'award' },
      { label: 'Νέα ΕΑΕ', path: '/apply', icon: 'plus-circle' },
    ],
  },
}
