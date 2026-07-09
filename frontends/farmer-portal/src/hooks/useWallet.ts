import { useState, useEffect, useCallback } from 'react'
import { useAuthStore } from '../store/auth'

const DEMO_CERT_KEY = 'opekepe-demo-cert'
const DEMO_KEY_KEY = 'opekepe-demo-key'

interface WalletState {
  isExtensionInstalled: boolean
  isEnrolled: boolean
  isLoading: boolean
  error: string | null
}

interface UseWalletReturn extends WalletState {
  enroll: (enrollmentSecret: string, farmerId: string) => Promise<void>
  sign: (payload: string) => Promise<string>
  getCert: () => string | null
  clearError: () => void
}

// Detect if the Chrome extension is installed
function detectExtension(): boolean {
  return typeof window !== 'undefined' &&
    typeof (window as unknown as Record<string, unknown>).opekepeWallet !== 'undefined'
}

// Software wallet fallback using Web Crypto in demo mode
async function generateDemoKeyPair(): Promise<CryptoKeyPair> {
  return crypto.subtle.generateKey(
    { name: 'ECDSA', namedCurve: 'P-256' },
    true,
    ['sign', 'verify'],
  )
}

async function exportPublicKeyPEM(publicKey: CryptoKey): Promise<string> {
  const exported = await crypto.subtle.exportKey('spki', publicKey)
  const b64 = btoa(String.fromCharCode(...new Uint8Array(exported)))
  const lines = b64.match(/.{1,64}/g)?.join('\n') ?? b64
  return `-----BEGIN PUBLIC KEY-----\n${lines}\n-----END PUBLIC KEY-----`
}

async function signWithDemoKey(payload: string): Promise<string> {
  const jwkStr = localStorage.getItem(DEMO_KEY_KEY)
  if (!jwkStr) throw new Error('No demo key found')
  const jwk = JSON.parse(jwkStr)
  const privateKey = await crypto.subtle.importKey(
    'jwk',
    jwk,
    { name: 'ECDSA', namedCurve: 'P-256' },
    false,
    ['sign'],
  )
  const encoded = new TextEncoder().encode(payload)
  const signature = await crypto.subtle.sign(
    { name: 'ECDSA', hash: { name: 'SHA-256' } },
    privateKey,
    encoded,
  )
  return btoa(String.fromCharCode(...new Uint8Array(signature)))
}

export function useWallet(): UseWalletReturn {
  const { cert, setCert, setFarmer, isEnrolled } = useAuthStore()
  const [state, setState] = useState<WalletState>({
    isExtensionInstalled: false,
    isEnrolled: isEnrolled,
    isLoading: false,
    error: null,
  })

  useEffect(() => {
    const extensionInstalled = detectExtension()
    const storedCert = localStorage.getItem(DEMO_CERT_KEY)
    setState((prev) => ({
      ...prev,
      isExtensionInstalled: extensionInstalled,
      isEnrolled: isEnrolled || !!storedCert,
    }))
  }, [isEnrolled])

  const enroll = useCallback(async (enrollmentSecret: string, farmerId: string) => {
    setState((prev) => ({ ...prev, isLoading: true, error: null }))
    try {
      if (detectExtension()) {
        // Forward to extension
        const resp = await new Promise<{ cert: string; farmerId: string }>((resolve, reject) => {
          window.postMessage(
            { type: 'OPEKEPE_ENROLL', payload: { enrollmentSecret, farmerId } },
            '*',
          )
          const handler = (event: MessageEvent) => {
            if (event.data?.type === 'OPEKEPE_ENROLL_RESPONSE') {
              window.removeEventListener('message', handler)
              if (event.data.error) reject(new Error(event.data.error))
              else resolve(event.data.payload)
            }
          }
          window.addEventListener('message', handler)
          setTimeout(() => {
            window.removeEventListener('message', handler)
            reject(new Error('Extension timeout'))
          }, 10000)
        })
        setCert(resp.cert)
        setFarmer(resp.farmerId, '')
      } else {
        // Demo software wallet
        await new Promise((r) => setTimeout(r, 1500))
        const keyPair = await generateDemoKeyPair()
        const publicKeyPEM = await exportPublicKeyPEM(keyPair.publicKey)

        // Export private key for demo storage
        const privateJwk = await crypto.subtle.exportKey('jwk', keyPair.privateKey)
        localStorage.setItem(DEMO_KEY_KEY, JSON.stringify(privateJwk))

        // Construct a mock X.509 PEM cert
        const mockCert = [
          '-----BEGIN CERTIFICATE-----',
          btoa(
            `MOCK-X509-CERT::CN=${farmerId}::OU=farmer::O=opekepe::L=Athens::C=GR::PUBKEY=${publicKeyPEM.replace(/\n/g, '')}`,
          ).match(/.{1,64}/g)?.join('\n') ?? '',
          '-----END CERTIFICATE-----',
        ].join('\n')

        localStorage.setItem(DEMO_CERT_KEY, mockCert)
        setCert(mockCert)
        setFarmer(farmerId, enrollmentSecret)
      }

      setState((prev) => ({ ...prev, isEnrolled: true, isLoading: false }))
    } catch (err) {
      setState((prev) => ({
        ...prev,
        isLoading: false,
        error: err instanceof Error ? err.message : 'Σφάλμα εγγραφής',
      }))
    }
  }, [setCert, setFarmer])

  const sign = useCallback(async (payload: string): Promise<string> => {
    if (detectExtension()) {
      return new Promise<string>((resolve, reject) => {
        window.postMessage({ type: 'OPEKEPE_SIGN', payload: { data: payload } }, '*')
        const handler = (event: MessageEvent) => {
          if (event.data?.type === 'OPEKEPE_SIGN_RESPONSE') {
            window.removeEventListener('message', handler)
            if (event.data.error) reject(new Error(event.data.error))
            else resolve(event.data.payload.signature)
          }
        }
        window.addEventListener('message', handler)
        setTimeout(() => {
          window.removeEventListener('message', handler)
          reject(new Error('Extension sign timeout'))
        }, 10000)
      })
    }
    // Demo mode
    return signWithDemoKey(payload)
  }, [])

  const getCert = useCallback((): string | null => {
    return cert ?? localStorage.getItem(DEMO_CERT_KEY)
  }, [cert])

  const clearError = useCallback(() => {
    setState((prev) => ({ ...prev, error: null }))
  }, [])

  return {
    ...state,
    isEnrolled: state.isEnrolled || isEnrolled,
    enroll,
    sign,
    getCert,
    clearError,
  }
}
