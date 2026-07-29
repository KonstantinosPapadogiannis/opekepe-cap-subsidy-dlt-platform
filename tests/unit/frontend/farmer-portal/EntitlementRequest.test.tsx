import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'

// Ολόκληρο το api/farmer module mockάρεται (όχι μόνο το ./client) — τόσο η
// EntitlementRequest σελίδα ΟΣΟ ΚΑΙ το OrgLayout (μέσω useFarmer) διαβάζουν από
// εδώ, οπότε ένα module-level mock κρατάει και τα δύο συνεπή χωρίς να χρειάζεται
// πραγματικό react-query round-trip.
const useFarmerMock = vi.fn()
const useEntitlementsMock = vi.fn()
const useEntitlementCampaignMock = vi.fn()
const useEntitlementRequestDetailMock = vi.fn()
const submitMutateAsync = vi.fn()
const updateMutateAsync = vi.fn()

vi.mock('../../../../frontends/farmer-portal/src/api/farmer', () => ({
  KAP_PERIOD: '2023-2027',
  // Η σελίδα διαβάζει την ενεργή policy για την περίοδο ΚΑΠ· χωρίς αυτό το export το
  // mock module κατέρρεε πριν καν γίνει render (7/7 αποτυχίες, άσχετες με τη λογική).
  useActivePolicy: () => ({ data: undefined }),
  useFarmer: (...args: unknown[]) => useFarmerMock(...args),
  useEntitlements: (...args: unknown[]) => useEntitlementsMock(...args),
  useEntitlementCampaign: (...args: unknown[]) => useEntitlementCampaignMock(...args),
  useEntitlementRequestDetail: (...args: unknown[]) => useEntitlementRequestDetailMock(...args),
  useSubmitEntitlementRequest: () => ({
    mutateAsync: submitMutateAsync,
    mutateAsync2: undefined,
    isPending: false,
    isError: false,
    error: null,
    data: undefined,
  }),
  useUpdateEntitlementRequest: () => ({
    mutateAsync: updateMutateAsync,
    isPending: false,
    isError: false,
    error: null,
    data: undefined,
  }),
}))

const { default: EntitlementRequest } = await import(
  '../../../../frontends/farmer-portal/src/pages/EntitlementRequest'
)
const { useAuthStore } = await import('../../../../frontends/farmer-portal/src/store/auth')

function renderPage() {
  return render(
    <MemoryRouter>
      <EntitlementRequest />
    </MemoryRouter>,
  )
}

describe('EntitlementRequest — μη-φορτωμένη/gate κατάσταση', () => {
  beforeEach(() => {
    useFarmerMock.mockReturnValue({ data: undefined })
    useAuthStore.setState({ farmerId: '900000005', afm: '900000005', sessionActive: true })
  })

  it('δείχνει "Έχετε ήδη δικαιώματα" όταν ο αγρότης έχει ήδη εκδοθέντα δικαιώματα', () => {
    useEntitlementsMock.mockReturnValue({ data: { totalCount: 61 }, isLoading: false })
    useEntitlementCampaignMock.mockReturnValue({ data: { status: 'OPEN' }, isLoading: false })
    useEntitlementRequestDetailMock.mockReturnValue({ data: undefined, isLoading: false })

    renderPage()

    expect(screen.getByText('Έχετε ήδη δικαιώματα ενίσχυσης')).toBeInTheDocument()
  })

  it('δείχνει "Η προθεσμία έκλεισε" όταν το παράθυρο έκλεισε αλλά υπάρχει ήδη υποβεβλημένη αίτηση', () => {
    useEntitlementsMock.mockReturnValue({ data: undefined, isLoading: false })
    useEntitlementCampaignMock.mockReturnValue({ data: { status: 'CLOSED' }, isLoading: false })
    useEntitlementRequestDetailMock.mockReturnValue({
      data: { parcels: [{ parcelId: 'P1', hectares: 2, landUseCode: 'AC' }] },
      isLoading: false,
    })

    renderPage()

    expect(
      screen.getByText('Η προθεσμία έκλεισε — η αίτησή σας εξετάζεται'),
    ).toBeInTheDocument()
  })

  it('δείχνει "Δεν υπάρχει ανοιχτή περίοδος" όταν το παράθυρο είναι κλειστό και δεν υπάρχει καμία αίτηση', () => {
    useEntitlementsMock.mockReturnValue({ data: undefined, isLoading: false })
    useEntitlementCampaignMock.mockReturnValue({ data: { status: 'CLOSED' }, isLoading: false })
    useEntitlementRequestDetailMock.mockReturnValue({ data: undefined, isLoading: false })

    renderPage()

    expect(screen.getByText('Δεν υπάρχει ανοιχτή περίοδος υποβολής')).toBeInTheDocument()
  })
})

describe('EntitlementRequest — edit mode: prefill από existingReq', () => {
  beforeEach(() => {
    useFarmerMock.mockReturnValue({ data: undefined })
    useEntitlementsMock.mockReturnValue({ data: undefined, isLoading: false })
    useEntitlementCampaignMock.mockReturnValue({ data: { status: 'OPEN', deadline: '' }, isLoading: false })
    useEntitlementRequestDetailMock.mockReturnValue({
      data: {
        parcels: [{ parcelId: 'GR_LA_1000_0001_001', hectares: 3.5, landUseCode: 'PC' }],
      },
      isLoading: false,
    })
    useAuthStore.setState({ farmerId: '900000005', afm: '900000005', sessionActive: true })
  })

  it('προγεμίζει τη φόρμα με τα ήδη δηλωμένα αγροτεμάχια όταν το παράθυρο είναι ανοιχτό', () => {
    renderPage()

    expect(screen.getByText('Επεξεργασία αίτησης δικαιωμάτων')).toBeInTheDocument()
    expect(screen.getByDisplayValue('GR_LA_1000_0001_001')).toBeInTheDocument()
    expect(screen.getByDisplayValue('3.5')).toBeInTheDocument()
  })
})

describe('EntitlementRequest — ανοιχτό παράθυρο: validate() στη φόρμα', () => {
  beforeEach(() => {
    useFarmerMock.mockReturnValue({ data: undefined })
    useEntitlementsMock.mockReturnValue({ data: undefined, isLoading: false })
    useEntitlementCampaignMock.mockReturnValue({ data: { status: 'OPEN', deadline: '' }, isLoading: false })
    useEntitlementRequestDetailMock.mockReturnValue({ data: undefined, isLoading: false })
    useAuthStore.setState({ farmerId: '900000005', afm: '900000005', sessionActive: true })
    submitMutateAsync.mockReset()
  })

  it('εμφανίζει σφάλματα για κενό κωδικό ΛΠΙΣ και μη έγκυρη έκταση κατά την υποβολή κενής φόρμας', () => {
    renderPage()

    fireEvent.click(screen.getByText('Συνέχεια στον έλεγχο'))

    // ΟΧΙ getByRole('alert') — το πάντα-ορατό info Alert της φόρμας ("Τα
    // δικαιώματα χορηγούνται...") έχει το ΙΔΙΟ role, οπότε θα υπάρχουν πάντα
    // ≥2 στοιχεία με role="alert". Το error-summary έχει σταθερό id.
    const summary = document.getElementById('error-summary') as HTMLElement
    expect(summary).toBeInTheDocument()
    expect(within(summary).getByText('Αγροτεμάχιο 1: κωδικός ΛΠΙΣ')).toBeInTheDocument()
    expect(within(summary).getByText('Αγροτεμάχιο 1: έγκυρη έκταση')).toBeInTheDocument()
    // Δεν προχώρησε ποτέ στο review — δεν κλήθηκε το mutation.
    expect(submitMutateAsync).not.toHaveBeenCalled()
  })

  it('θεωρεί μηδενική ή αρνητική έκταση μη έγκυρη', () => {
    renderPage()

    fireEvent.change(screen.getByLabelText('Κωδικός ΛΠΙΣ'), { target: { value: '4110212300457' } })
    fireEvent.change(screen.getByLabelText('Έκταση (εκτάρια)'), { target: { value: '0' } })
    fireEvent.click(screen.getByText('Συνέχεια στον έλεγχο'))

    const summary = document.getElementById('error-summary') as HTMLElement
    expect(within(summary).getByText('Αγροτεμάχιο 1: έγκυρη έκταση')).toBeInTheDocument()
  })

  it('προχωράει στο βήμα ελέγχου (review) όταν όλα τα πεδία είναι έγκυρα', () => {
    renderPage()

    fireEvent.change(screen.getByLabelText('Κωδικός ΛΠΙΣ'), { target: { value: '4110212300457' } })
    fireEvent.change(screen.getByLabelText('Έκταση (εκτάρια)'), { target: { value: '2.5' } })
    fireEvent.click(screen.getByText('Συνέχεια στον έλεγχο'))

    expect(screen.getByText('Ελέγξτε τα στοιχεία πριν την υπογραφή')).toBeInTheDocument()
    // Το error-summary (λίστα σφαλμάτων validate()) δεν πρέπει να υπάρχει πια —
    // ΟΧΙ queryByRole('alert'), γιατί το info Alert του review step ("Ψηφιακή
    // υπογραφή") χρησιμοποιεί ΚΙ ΑΥΤΟ role="alert" σε αυτό το component.
    expect(document.getElementById('error-summary')).toBeNull()
  })
})
