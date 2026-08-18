/**
 * OPEKEPE Wallet — Service Worker (Background Script)
 *
 * Holds the farmer's self-custody identity (FarmersMSP) as an ECDSA P-256 key
 * pair in IndexedDB. The key never leaves the device UNLESS the farmer
 * explicitly runs the encrypted full-backup export (keystore.js) — everyday
 * signing never exports it.
 *
 * Responsibilities:
 *   • enrollment  — generate a key, build a PKCS#10 CSR (BUILD_CSR); the page sends
 *     the CSR to the OPEKEPE enrollment proxy and stores the issued cert (STORE_CERT).
 *   • signing     — SIGN_FABRIC decodes the EXACT bytes it is about to sign, verifies
 *     they belong to this wallet and match the intended action, and only THEN signs
 *     (low-S DER). The wallet never signs blindly what the server hands it.
 *   • backup      — EXPORT_FULL_BACKUP / IMPORT_FULL_BACKUP move the whole identity
 *     (private key + public key + cert) between devices via a file encrypted under
 *     the SAME wallet unlock password (lock.js) — re-verified, not re-created.
 */

import { generateKeyPair, exportPublicKey } from './src/crypto.js'
import { buildCSR, signFabric } from './src/der.js'
import { decodeProposal, decodeEnvelopePayload, normalisePEM } from './src/protobuf.js'
import {
  storePublicKey,
  getPublicKey,
  storePendingPrivateKey,
  getPendingPrivateKey,
  clearPendingPrivateKey,
  storeEncryptedPrivateKey,
  getEncryptedPrivateKeyEnvelope,
  clearKeys,
  storeCert,
  getCert,
  clearCert,
  isWalletReady,
} from './src/storage.js'
import {
  isSessionUnlocked, touchSession, lockSession, requireUnlocked,
  cacheKey, getCachedKey, AUTO_LOCK_ALARM,
} from './src/lock.js'
import { exportEncryptedKeystore, importEncryptedKeystore, encryptBytes, decryptBytes, toB64, fromB64 } from './src/keystore.js'

const ECDSA_PARAMS = { name: 'ECDSA', namedCurve: 'P-256' }

const FARMERS_MSP = 'FarmersMSP'
const REGISTER_APPLICATION_FN = 'ApplicationContract:RegisterApplication'

// Domain separation for the login challenge. The wallet signs THIS shape and
// nothing else, so a session signature can never be replayed as a Fabric
// signature (or the reverse) — the signed bytes simply do not overlap.
const SESSION_PREFIX = 'opekepe-farmer-session:'
// A server nonce is hex. Refusing anything else is what keeps SIGN_SESSION from
// becoming the blind-signing oracle that SIGN_FABRIC deliberately is not.
const NONCE_RE = /^[0-9a-f]{32,128}$/

// ─── Message handler ───────────────────────────────────────────────

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  handleMessage(message)
    .then(sendResponse)
    .catch((err) => sendResponse({ success: false, error: err.message ?? String(err) }))
  return true // keep the channel open for async work
})

async function handleMessage(message) {
  switch (message.type) {
    case 'GET_STATUS':
      return getStatus()
    case 'BUILD_CSR':
      return handleBuildCSR(message.payload)
    case 'STORE_CERT':
      return handleStoreCert(message.payload)
    case 'SIGN_FABRIC':
      return handleSignFabric(message.payload)
    case 'SIGN_SESSION':
      return handleSignSession(message.payload)
    case 'GET_CERT':
      return handleGetCert()
    case 'EXPORT_KEYSTORE':
      return handleExportKeystore()
    case 'EXPORT_FULL_BACKUP':
      return handleExportFullBackup(message.payload)
    case 'IMPORT_FULL_BACKUP':
      return handleImportFullBackup(message.payload)
    case 'CLEAR_WALLET':
      return handleClearWallet()
    case 'SET_PASSWORD':
      return handleSetPassword(message.payload)
    case 'UNLOCK':
      return handleUnlock(message.payload)
    case 'IS_UNLOCKED':
      return { success: true, unlocked: await isSessionUnlocked() }
    case 'LOCK_WALLET':
      await lockSession()
      broadcastState()
      return { success: true }
    default:
      throw new Error(`Unknown message type: ${message.type}`)
  }
}

// ─── Handlers ──────────────────────────────────────────────────────

/**
 * SIGN_SESSION — prove to the ΟΠΕΚΕΠΕ connector which ΑΦΜ this wallet holds.
 *
 * Ο αγρότης δεν έχει κωδικό στον server: η ταυτότητά του ΕΙΝΑΙ το κλειδί που
 * κρατά εδώ. Για να διαβάσει τον φάκελό του, ο server του δίνει ένα τυχαίο,
 * μιας χρήσης nonce και ζητά υπογραφή — κλασικό challenge/response.
 *
 * ΓΙΑΤΙ ΞΕΧΩΡΙΣΤΟ ΜΗΝΥΜΑ ΚΑΙ ΟΧΙ «υπόγραψε αυτά τα bytes»: το SIGN_FABRIC
 * αποκωδικοποιεί και ΕΠΑΛΗΘΕΥΕΙ ό,τι υπογράφει, ακριβώς για να μην γίνει το
 * wallet μηχανή τυφλών υπογραφών. Ένα γενικό «sign(bytes)» θα ακύρωνε αυτή την
 * εγγύηση με μία γραμμή. Εδώ το σχήμα είναι κλειδωμένο σε δύο σημεία:
 *
 *   · το nonce πρέπει να είναι hex συμβολοσειρά (ό,τι εκδίδει ο server)
 *   · υπογράφεται ΠΑΝΤΑ ως SESSION_PREFIX + nonce
 *
 * Άρα το πολύ που μπορεί να πετύχει ένας κακόβουλος ιστότοπος είναι μια υπογραφή
 * πάνω σε ένα δικό του τυχαίο nonce — που δεν ανοίγει τίποτα, γιατί ο server
 * δέχεται μόνο nonce που εξέδωσε ο ίδιος και το ξοδεύει μία φορά.
 */
async function handleSignSession(payload) {
  await requireUnlocked()
  const nonce = payload?.nonce
  if (typeof nonce !== 'string' || !NONCE_RE.test(nonce)) {
    throw new Error('nonce must be a server-issued hex challenge — refusing to sign')
  }
  const certData = await getCert()
  if (!certData) throw new Error('Wallet not enrolled — no certificate found')
  const privateKey = await getUnlockedPrivateKey()
  const message = new TextEncoder().encode(SESSION_PREFIX + nonce)
  return {
    success: true,
    signature: await signFabric(privateKey, message), // low-S DER, ίδιο σχήμα με το Fabric
    cert: certData.pem,
    farmerId: certData.farmerId ?? null,
  }
}


async function getStatus() {
  const ready = await isWalletReady()
  if (!ready) return { success: true, isEnrolled: false }
  const certData = await getCert()
  // Before the one-shot password step, requireUnlockedOrFreshWallet() touches the
  // session (so BUILD_CSR/STORE_CERT aren't blocked by the lock gate) — that alone
  // makes isSessionUnlocked() true even though no password has ever been set. Callers
  // outside the extension (the portal) must never read that as "truly unlocked", so
  // isLocked stays forced true while needsSetup is true, regardless of the session flag.
  const needsSetup = !(await getEncryptedPrivateKeyEnvelope())
  return {
    success: true,
    isEnrolled: true,
    needsSetup,
    isLocked: needsSetup ? true : !(await isSessionUnlocked()),
    farmerId: certData?.farmerId ?? null,
    mspId: certData?.mspId ?? null,
    certStoredAt: certData?.storedAt ?? null,
    // Τι ξέρει να κάνει ΑΥΤΟ το build. Η πύλη το διαβάζει για να ξεχωρίσει
    // «η επέκταση είναι παλιά» από «το wallet είναι κλειδωμένο» — δύο εντελώς
    // διαφορετικά προβλήματα που αλλιώς φαίνονται ίδια (καμία απάντηση).
    //
    // Ένα unpacked extension ΔΕΝ ξαναφορτώνει μόνο του όταν αλλάξουν τα αρχεία:
    // ο χρήστης πρέπει να πατήσει «Reload» στο chrome://extensions. Χωρίς αυτό
    // το πεδίο, το μόνο σύμπτωμα ήταν μια σελίδα που δεν έδειχνε τίποτα.
    version: chrome.runtime.getManifest().version,
    capabilities: ['SIGN_FABRIC', 'SIGN_SESSION'],
  }
}

/** Allow crypto ops when unlocked, or before any at-rest vault exists yet (fresh wallet). */
async function requireUnlockedOrFreshWallet() {
  if (await isSessionUnlocked()) return
  if (!(await getEncryptedPrivateKeyEnvelope())) {
    await touchSession()
    return
  }
  await requireUnlocked()
}

/**
 * Generate a fresh key pair and build a CSR for it. The private key is held
 * in plaintext only for the brief window until the popup's setup screen
 * submits a password (SET_PASSWORD), which encrypts it at rest and clears
 * the plaintext copy — see storage.js's storePendingPrivateKey doc-comment.
 * @param {{ afm: string }} payload
 * @returns {{ success, csrPEM, fabricId, publicKeyPEM }}
 */
async function handleBuildCSR(payload) {
  await requireUnlockedOrFreshWallet()
  const { afm } = payload ?? {}
  if (!afm) throw new Error('afm is required')
  const fabricId = `farmer_${afm}`

  // ΜΙΑ ΤΑΥΤΟΤΗΤΑ ΑΝΑ WALLET — και ΠΟΤΕ σιωπηλή αντικατάστασή της.
  //
  // Οι τρεις γραμμές παρακάτω παράγουν νέο ζεύγος κλειδιών και ΓΡΑΦΟΥΝ ΠΑΝΩ στο
  // αποθηκευμένο δημόσιο κλειδί. Χωρίς αυτόν τον έλεγχο, ένα σκέτο BUILD_CSR
  // κατέστρεφε αμετάκλητα μια ζωντανή ταυτότητα:
  //
  //   · Αν το enroll που ακολουθεί ΑΠΟΤΥΧΕΙ (λάθος κωδικός, κλειστό παράθυρο), το
  //     πιστοποιητικό που είχε μείνει στο keystore αντιστοιχεί πλέον σε ΑΛΛΟ κλειδί.
  //     Το wallet δείχνει εγγεγραμμένο, κάθε υπογραφή του απορρίπτεται, και τίποτα
  //     στην οθόνη δεν εξηγεί γιατί.
  //   · Αν πετύχει, ο αγρότης απέκτησε ΔΕΥΤΕΡΗ ταυτότητα και έχασε την πρώτη —
  //     ακριβώς αυτό που έγινε: ίδιο ΑΦΜ, δύο enroll μέσα σε λίγα λεπτά.
  //   · Αν ήταν ΑΛΛΟΣ αγρότης στο ίδιο browser, μόλις πήρε τη θέση του πρώτου.
  //
  // Ο έλεγχος κοιτά το ΠΙΣΤΟΠΟΙΗΤΙΚΟ, όχι το κλειδί: η ύπαρξη πιστοποιητικού είναι
  // που σημαίνει «αυτή η ταυτότητα ολοκληρώθηκε». Ένα μισοτελειωμένο enroll (κλειδί
  // χωρίς πιστοποιητικό) πρέπει να μπορεί να ξαναδοκιμαστεί ελεύθερα.
  //
  // Η διέξοδος είναι ΡΗΤΗ ΑΝΘΡΩΠΙΝΗ ΠΡΑΞΗ: «Διαγραφή ταυτότητας» στο popup. Δεν
  // δίνεται flag παράκαμψης στη σελίδα — μια σελίδα δεν πρέπει να μπορεί να ζητήσει
  // τη διαγραφή του κλειδιού που φυλάει αυτή η επέκταση.
  const existing = await getCert()
  if (existing) {
    const heldAfm = String(existing.farmerId ?? '').replace(/^farmer_/, '')
    throw new Error(
      heldAfm === String(afm)
        ? `Αυτό το wallet κρατά ήδη ενεργή ψηφιακή ταυτότητα για το ΑΦΜ ${heldAfm}. ` +
          'Δεν εκδίδεται δεύτερη: θα αντικαθιστούσε οριστικά το κλειδί σας. Αν θέλετε να ' +
          'εκδώσετε νέα ταυτότητα (π.χ. μετά από ανάκτηση πρόσβασης), διαγράψτε πρώτα την ' +
          'υπάρχουσα από την επέκταση: «Διαγραφή ταυτότητας».'
        : `Αυτό το wallet κρατά ήδη την ταυτότητα του ΑΦΜ ${heldAfm}. Για να εγγραφεί ` +
          `άλλος αγρότης (ΑΦΜ ${afm}) σε αυτόν τον υπολογιστή, διαγράψτε πρώτα την υπάρχουσα ` +
          'ταυτότητα από την επέκταση («Διαγραφή ταυτότητας») ή χρησιμοποιήστε άλλο προφίλ ' +
          'του browser.',
    )
  }

  const keyPair = await generateKeyPair()
  await storePublicKey(keyPair.publicKey)
  await storePendingPrivateKey(keyPair.privateKey)

  const csrPEM = await buildCSR(keyPair, fabricId)
  const publicKeyPEM = await exportPublicKey(keyPair.publicKey)
  return { success: true, csrPEM, fabricId, publicKeyPEM }
}

/**
 * Store the X.509 certificate issued by the FarmersMSP CA.
 * @param {{ cert: string, farmerId: string, mspId?: string }} payload
 */
async function handleStoreCert(payload) {
  await requireUnlockedOrFreshWallet()
  const { cert, farmerId, mspId = FARMERS_MSP } = payload ?? {}
  if (!cert) throw new Error('cert is required')
  if (!farmerId) throw new Error('farmerId is required')
  // Ο ίδιος κανόνας από τη δεύτερη πόρτα. Το BUILD_CSR είναι το φυσιολογικό
  // πρώτο βήμα, αλλά δεν είναι το ΜΟΝΟ μονοπάτι προς αυτή τη γραμμή: μια σελίδα
  // μπορεί να στείλει STORE_CERT μόνο του. Ένας φύλακας που φυλάει μία από τις δύο
  // πόρτες δεν φυλάει τίποτα.
  const existing = await getCert()
  if (existing && String(existing.farmerId) !== String(farmerId)) {
    throw new Error(
      `Αυτό το wallet κρατά ήδη την ταυτότητα ${existing.farmerId}. Δεν αντικαθίσταται από ` +
        `πιστοποιητικό άλλου κατόχου (${farmerId}) — διαγράψτε πρώτα ρητά την υπάρχουσα ` +
        'ταυτότητα από την επέκταση.',
    )
  }
  await storeCert(cert, farmerId, mspId)
  // Η ΣΤΙΓΜΗ ΠΟΥ ΑΛΛΑΖΕΙ Η ΤΑΥΤΟΤΗΤΑ — και η σελίδα πρέπει να το μάθει ΤΩΡΑ.
  //
  // Το broadcastState έμπαινε σε unlock, lock, set-password, import και clear, αλλά
  // ΟΧΙ εδώ: στην ίδια την έκδοση του πιστοποιητικού, δηλαδή στο γεγονός που η πύλη
  // περιμένει περισσότερο από κάθε άλλο. Χωρίς αυτό, το μόνο που έμενε ήταν το
  // polling (1,5s) και η μικρή μνήμη του api/session.ts (2s) — ο αγρότης έβλεπε τη
  // ροή να «κολλάει» για ένα δύο δευτερόλεπτα μετά το «Έκδοση πιστοποιητικού»,
  // χωρίς κανέναν λόγο.
  //
  // Είναι επίσης το σημείο όπου η πύλη πρέπει να πετάξει κάθε παλιό session token:
  // το api/session.ts δένει τη συνεδρία στο ΑΦΜ που κρατά το wallet, και ακυρώνει
  // τη μνήμη του ακριβώς σε αυτό το μήνυμα.
  broadcastState()
  return { success: true }
}

/**
 * Decode, VERIFY, then sign the exact bytes for one offline-signing step.
 * @param {{ signBytes: string, kind: 'proposal'|'transaction', expected?: object }} payload
 * @returns {{ success, signature, decoded }}
 */
async function handleSignFabric(payload) {
  await requireUnlocked()
  const { signBytes, kind, expected = {} } = payload ?? {}
  if (!signBytes) throw new Error('signBytes is required')

  const privateKey = await getUnlockedPrivateKey()
  const certData = await getCert()
  if (!certData) throw new Error('Wallet not enrolled — no certificate found')

  const bytes = b64ToBytes(signBytes)
  let decoded

  if (kind === 'transaction') {
    // Second signature: the endorsed transaction envelope. Bind it to the proposal
    // the farmer already approved by matching the transaction id.
    const env = decodeEnvelopePayload(bytes)
    if (expected.txId && env.txId !== expected.txId) {
      throw new Error('transaction id does not match the approved proposal — refusing to sign')
    }
    decoded = { channelId: env.channelId, txId: env.txId }
  } else {
    // First signature: the proposal. Verify creator == THIS wallet and that the
    // action/AFM are exactly what the farmer intends — never sign blindly.
    const p = decodeProposal(bytes)
    if (p.creatorMspId !== FARMERS_MSP) {
      throw new Error(`unexpected proposal MSP '${p.creatorMspId}' — refusing to sign`)
    }
    if (normalisePEM(p.creatorCertPEM) !== normalisePEM(certData.pem)) {
      throw new Error('proposal creator is not this wallet — refusing to sign')
    }
    const wantFn = expected.fn || REGISTER_APPLICATION_FN
    if (p.fn !== wantFn) {
      throw new Error(`unexpected chaincode function '${p.fn}' — refusing to sign`)
    }
    let appFarmerId = ''
    try {
      appFarmerId = JSON.parse(p.args[0] ?? '{}').farmerId ?? ''
    } catch {
      throw new Error('proposal payload is not a valid application — refusing to sign')
    }
    if (expected.afm && appFarmerId !== expected.afm) {
      throw new Error('application AFM does not match this wallet — refusing to sign')
    }
    if (certData.farmerId && appFarmerId && appFarmerId !== certData.farmerId) {
      throw new Error('application AFM does not match the enrolled identity — refusing to sign')
    }
    decoded = { channelId: p.channelId, txId: p.txId, fn: p.fn, farmerId: appFarmerId }
  }

  const signature = await signFabric(privateKey, bytes)
  return { success: true, signature, decoded }
}

async function handleGetCert() {
  const certData = await getCert()
  if (!certData) throw new Error('No certificate stored')
  return { success: true, cert: certData.pem, farmerId: certData.farmerId, mspId: certData.mspId }
}

/**
 * Export a PUBLIC keystore (cert + public key + metadata) — no passphrase, no
 * unlock required, safe to share. Deliberately never includes the private key,
 * regardless of whether the key happens to be extractable; use
 * EXPORT_FULL_BACKUP for an actual wallet backup/migration.
 * @returns {{ success, keystore }}
 */
async function handleExportKeystore() {
  const certData = await getCert()
  if (!certData) throw new Error('Wallet not enrolled — nothing to export')
  const publicKey = await getPublicKey()
  const publicKeyPEM = publicKey ? await exportPublicKey(publicKey) : null
  return {
    success: true,
    keystore: {
      type: 'OPEKEPE-Wallet-Public-Keystore',
      version: '1.0.0',
      farmerId: certData.farmerId,
      mspId: certData.mspId,
      algorithm: 'ECDSA P-256',
      certificatePEM: certData.pem,
      publicKeyPEM,
      storedAt: certData.storedAt,
      exportedAt: new Date().toISOString(),
      note: 'Public material only — no private key here. Use "Πλήρες αντίγραφο ασφαλείας" for a real backup.',
    },
  }
}

/**
 * Export the FULL wallet (private key + public key + cert) as one
 * encrypted bundle, for cold storage or moving to a new device. Encrypted
 * under the farmer's SAME wallet password (re-verified here against the
 * at-rest envelope, exactly like UNLOCK) — there is no separate backup
 * secret to create or remember.
 * @param {{ password: string }} payload
 * @returns {{ success, bundle }}
 */
async function handleExportFullBackup(payload) {
  await requireUnlocked()
  const envelope = await getEncryptedPrivateKeyEnvelope()
  if (!envelope) throw new Error('Δεν υπάρχει κρυπτογραφημένο κλειδί σε αυτή τη συσκευή')
  // Throws cleanly on a wrong password (AES-GCM auth-tag mismatch → keystore.js
  // Error) — proves the farmer knows the wallet password before it's reused.
  await decryptBytes(envelope, payload?.password)
  const cachedB64 = await getCachedKey()
  if (!cachedB64) throw new Error('Το πορτοφόλι χρειάζεται τον κωδικό πρόσβασης — ξεκλειδώστε ξανά')
  // Extractable, unlike getUnlockedPrivateKey()'s sign-only key: exportEncryptedKeystore
  // needs to read the raw pkcs8 bytes back out to build the backup bundle.
  const privateKey = await crypto.subtle.importKey('pkcs8', fromB64(cachedB64), ECDSA_PARAMS, true, ['sign'])
  const publicKey = await getPublicKey()
  const certData = await getCert()
  const bundle = await exportEncryptedKeystore({ privateKey, publicKey, certData }, payload?.password)
  return { success: true, bundle }
}

/**
 * Import a full wallet backup produced by EXPORT_FULL_BACKUP, restoring the
 * private key, public key and certificate on THIS device — ready to sign
 * immediately, no re-enrollment needed. The private key is re-encrypted at
 * rest under the SAME passphrase just used to decrypt the backup, and cached
 * for this session, so no extra passphrase prompt follows. Same gate as
 * first-time enrollment (BUILD_CSR/STORE_CERT): allowed when unlocked, or
 * before any at-rest vault exists yet (fresh device / freshly reset wallet).
 * @param {{ bundle: object, passphrase: string }} payload
 * @returns {{ success, farmerId, mspId }}
 */
async function handleImportFullBackup(payload) {
  await requireUnlockedOrFreshWallet()
  const passphrase = payload?.passphrase
  const result = await importEncryptedKeystore(payload?.bundle, passphrase)

  await storePublicKey(result.publicKey)
  await storeCert(result.certificatePEM, result.farmerId, result.mspId)
  const envelope = await encryptBytes(fromB64(result.privateKeyPKCS8B64), passphrase)
  await storeEncryptedPrivateKey(envelope)
  await clearPendingPrivateKey()
  await cacheKey(result.privateKeyPKCS8B64)
  await touchSession()

  broadcastState()
  return { success: true, farmerId: result.farmerId, mspId: result.mspId }
}

async function handleClearWallet() {
  await Promise.all([clearKeys(), clearCert()])
  await lockSession()
  broadcastState()
  return { success: true }
}

/**
 * First-time setup only: encrypt the just-generated pending private key under
 * the farmer's chosen password, persist the ciphertext envelope, and cache
 * the decrypted key for this session so signing works immediately.
 * @param {{ password: string }} payload
 */
async function handleSetPassword(payload) {
  await requireUnlockedOrFreshWallet()
  const pendingKey = await getPendingPrivateKey()
  if (!pendingKey) throw new Error('Δεν βρέθηκε προσωρινό κλειδί προς κρυπτογράφηση')

  const pkcs8 = new Uint8Array(await crypto.subtle.exportKey('pkcs8', pendingKey))
  const envelope = await encryptBytes(pkcs8, payload?.password)
  await storeEncryptedPrivateKey(envelope)
  await clearPendingPrivateKey()
  await cacheKey(toB64(pkcs8))
  await touchSession()

  broadcastState()
  return { success: true }
}

/**
 * Unlock the wallet: decrypt the at-rest envelope with the farmer's password
 * and (re)populate the decrypted-key session cache. Runs identically whether
 * the trigger was an explicit Lock, the auto-lock alarm, or a browser restart
 * — a wrong password fails cleanly (AES-GCM auth-tag mismatch surfaced as a
 * plain Error by keystore.js).
 * @param {{ password: string }} payload
 */
async function handleUnlock(payload) {
  const envelope = await getEncryptedPrivateKeyEnvelope()
  if (!envelope) throw new Error('Δεν υπάρχει κρυπτογραφημένο κλειδί σε αυτή τη συσκευή')
  const pkcs8 = await decryptBytes(envelope, payload?.password)
  await cacheKey(toB64(pkcs8))
  await touchSession()
  broadcastState()
  return { success: true }
}

/**
 * Reconstruct the usable (non-extractable) private CryptoKey from the
 * session cache populated by SET_PASSWORD/UNLOCK.
 * @returns {Promise<CryptoKey>}
 */
async function getUnlockedPrivateKey() {
  const cachedB64 = await getCachedKey()
  if (!cachedB64) throw new Error('Το πορτοφόλι χρειάζεται τον κωδικό πρόσβασης — ξεκλειδώστε ξανά')
  return crypto.subtle.importKey('pkcs8', fromB64(cachedB64), ECDSA_PARAMS, false, ['sign'])
}

/**
 * Ενημερώνει ΑΜΕΣΑ κάθε ανοιχτή καρτέλα της πύλης όταν αλλάζει η κατάσταση
 * κλειδώματος (unlock/lock/setPassword/clear). Έτσι το portal δεν περιμένει το
 * επόμενο polling — ο συγχρονισμός είναι ακαριαίος. Στέλνει σε content scripts·
 * καρτέλες χωρίς το content script απλώς αγνοούνται.
 */
async function broadcastState() {
  try {
    const status = await getStatus()
    const tabs = await chrome.tabs.query({})
    for (const t of tabs) {
      if (!t.id) continue
      try {
        chrome.tabs.sendMessage(t.id, { type: 'WALLET_STATE_CHANGED', status }).catch(() => {})
      } catch {
        /* καρτέλα χωρίς content script — αγνόησε */
      }
    }
  } catch {
    /* ignore */
  }
}

// ─── helpers ────────────────────────────────────────────────────────
function b64ToBytes(b64) {
  return Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))
}

// ─── Proactive auto-lock ────────────────────────────────────────────
// Wakes even an evicted service worker at the scheduled deadline (see
// touchSession() in lock.js) so the key doesn't sit in memory past its window.
chrome.alarms.onAlarm.addListener(async (alarm) => {
  if (alarm.name !== AUTO_LOCK_ALARM) return
  await lockSession()
  broadcastState()
})

// ─── Install / startup ─────────────────────────────────────────────
chrome.runtime.onInstalled.addListener(({ reason }) => {
  if (reason === 'install') console.log('[OPEKEPE Wallet] Extension installed.')
})
console.log('[OPEKEPE Wallet] Service worker started.')
