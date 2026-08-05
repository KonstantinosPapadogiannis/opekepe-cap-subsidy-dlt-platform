/**
 * Μ-7 — Χρόνος υπογραφής στην πλευρά του πελάτη (client-side signing time).
 *
 * ΣΗΜΑΝΤΙΚΟ: αυτό το αρχείο ΔΕΝ τροποποιεί το wallet extension. Κάνει μόνο import
 * τις ΠΡΑΓΜΑΤΙΚΕΣ εξαγόμενες συναρτήσεις του (`src/crypto.js`, `src/der.js`,
 * `src/protobuf.js`) και τις χρονομετρεί απ' έξω. Καμία γραμμή του extension δεν
 * άλλαξε για τη μέτρηση — άρα η μέτρηση δεν μπορεί να επηρεάσει τη λειτουργία του.
 *
 * Τι μετριέται: το ίδιο ακριβώς μονοπάτι που εκτελεί ο handler SIGN_FABRIC του
 * `background.js` (γρ. 189–216) όταν ο αγρότης πατά «Υπογραφή»:
 *
 *   Στάδιο 1 (decode)  decodeProposal(bytes)         — το wallet αποκωδικοποιεί τα
 *                                                       bytes που θα υπογράψει
 *   Στάδιο 2 (verify)  έλεγχοι MSP / cert / fn / ΑΦΜ — «ποτέ τυφλή υπογραφή»
 *   Στάδιο 3 (ecdsa)   crypto.subtle.sign() P-256    — η ίδια η υπογραφή
 *   Στάδιο 4 (der)     rawSigToDer() + toB64()       — low-S DER κωδικοποίηση
 *
 * Τα στάδια 3+4 μαζί είναι ακριβώς η signFabric(), που χρονομετρείται και ενιαία
 * ως έλεγχος συνέπειας.
 *
 * ── Δύο τρόποι μέτρησης, και γιατί ──────────────────────────────────────────
 * per-iteration : ένα δείγμα ανά επανάληψη. Δίνει πραγματική κατανομή (median, p95)
 *                 αλλά απαιτεί ρολόι ακριβείας. Ισχύει στη Node (~ns).
 * batched       : Β επαναλήψεις μέσα σε ΕΝΑ παράθυρο χρονομέτρησης, δια Β. Απαραίτητο
 *                 στον περιηγητή: ο Chromium χονδροποιεί σκόπιμα το performance.now()
 *                 στα 100 μs (5 μs με cross-origin isolation) ως μέτρο άμυνας απέναντι
 *                 σε επιθέσεις πλευρικού καναλιού τύπου Spectre. Στάδια των ~10 μs
 *                 βρίσκονται ΚΑΤΩ από αυτή την ανάλυση και δεν μετρώνται μεμονωμένα.
 *                 Η διασπορά που αναφέρεται αφορά τότε τους μέσους όρους παρτίδων.
 *
 * Και οι δύο τρόποι εκτελούνται στη Node ώστε να επαληθευτεί ότι συμφωνούν — αυτό
 * πιστοποιεί ότι η μέτρηση σε παρτίδες δεν εισάγει συστηματικό σφάλμα.
 *
 * Μεθοδολογία (docs/19): warm-up που απορρίπτεται, ≥1000 επαναλήψεις, αναφορά
 * διαμέσου (median) και 95ου εκατοστημορίου — ΟΧΙ μέσου όρου, γιατί οι παύσεις του
 * garbage collector παράγουν ακραίες τιμές που τον παραμορφώνουν.
 */

const WALLET = '../../../frontends/wallet-extension/src'

// Ίδιες τιμές με το background.js (γρ. 45–46) — δεν εξάγονται από εκεί, οπότε
// επαναλαμβάνονται εδώ αυτούσιες.
export const FARMERS_MSP = 'FarmersMSP'
export const REGISTER_APPLICATION_FN = 'ApplicationContract:RegisterApplication'

export const STAGES = ['decode', 'verify', 'ecdsa', 'der', 'total', 'signFabric']

/** Φορτώνει τα ΠΡΑΓΜΑΤΙΚΑ αρθρώματα του wallet. Το base επιτρέπει διαφορετική ρίζα
 *  στον περιηγητή (http) από ό,τι στη Node (σχετική διαδρομή αρχείου). */
export async function loadWalletModules(base = WALLET) {
  const [crypto_, der, protobuf] = await Promise.all([
    import(`${base}/crypto.js`), import(`${base}/der.js`), import(`${base}/protobuf.js`),
  ])
  return { ...crypto_, ...der, ...protobuf }
}

function b64ToBytes(b64) {
  const bin = atob(b64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

function quantile(sorted, q) {
  if (!sorted.length) return NaN
  const pos = (sorted.length - 1) * q
  const lo = Math.floor(pos), hi = Math.ceil(pos)
  return lo === hi ? sorted[lo] : sorted[lo] + (sorted[hi] - sorted[lo]) * (pos - lo)
}

/** median / p95 / min / max σε χιλιοστά του δευτερολέπτου. */
export function summarise(samples) {
  const s = [...samples].sort((a, b) => a - b)
  return {
    n: s.length, min: s[0], median: quantile(s, 0.5), p95: quantile(s, 0.95),
    max: s[s.length - 1],
    mean: s.reduce((t, v) => t + v, 0) / s.length, // μόνο για διαφάνεια, ΔΕΝ αναφέρεται
  }
}

/** Πραγματική ανάλυση του ρολογιού: η μικρότερη μη-μηδενική διαφορά που παρατηρείται. */
export function clockResolutionMs() {
  let smallest = Infinity
  for (let i = 0; i < 200000; i++) {
    const a = performance.now(), b = performance.now()
    const d = b - a
    if (d > 0 && d < smallest) smallest = d
  }
  return smallest === Infinity ? NaN : smallest
}

/** Στήνει το κοινό περιβάλλον της μέτρησης (κλειδί, bytes, έλεγχοι). */
async function prepare(fixture, moduleBase) {
  const M = await loadWalletModules(moduleBase)
  const signBytes = b64ToBytes(fixture.signBytesB64)
  const walletCertPEM = fixture.certPEM
  const expectedAfm = fixture.expectedFarmerId

  // Το ΠΡΑΓΜΑΤΙΚΟ κλειδί του wallet, παραγμένο από τη δική του generateKeyPair().
  // Δεν αντιστοιχεί στο πιστοποιητικό του fixture — αδιάφορο για τη μέτρηση, γιατί το
  // κόστος της ECDSA P-256 δεν εξαρτάται από την τιμή του κλειδιού. Δηλώνεται ρητά.
  const { privateKey } = await M.generateKeyPair()

  // Ακριβώς οι έλεγχοι του background.js — «ποτέ τυφλή υπογραφή».
  const verifyGuards = (p) => {
    if (p.creatorMspId !== FARMERS_MSP) throw new Error('MSP mismatch')
    if (M.normalisePEM(p.creatorCertPEM) !== M.normalisePEM(walletCertPEM))
      throw new Error('creator is not this wallet')
    if (p.fn !== REGISTER_APPLICATION_FN) throw new Error(`unexpected fn ${p.fn}`)
    const afm = JSON.parse(p.args[0] ?? '{}').farmerId ?? ''
    if (expectedAfm && afm !== expectedAfm) throw new Error('AFM mismatch')
    return afm
  }

  const ecdsaSign = () => crypto.subtle.sign(
    { name: 'ECDSA', hash: { name: 'SHA-256' } }, privateKey, signBytes,
  )

  return { M, signBytes, privateKey, verifyGuards, ecdsaSign }
}

/** Ένα δείγμα ανά επανάληψη. Απαιτεί ρολόι ακριβείας (Node). */
async function measurePerIteration(ctx, iterations, warmup) {
  const { M, signBytes, privateKey, verifyGuards, ecdsaSign } = ctx
  const s = Object.fromEntries(STAGES.map((k) => [k, []]))

  const once = async (keep) => {
    const t0 = performance.now()
    const p = M.decodeProposal(signBytes)
    const t1 = performance.now()
    verifyGuards(p)
    const t2 = performance.now()
    const raw = await ecdsaSign()
    const t3 = performance.now()
    M.toB64(M.rawSigToDer(raw))
    const t4 = performance.now()
    const a = performance.now()
    await M.signFabric(privateKey, signBytes)
    const b = performance.now()
    if (keep) {
      s.decode.push(t1 - t0); s.verify.push(t2 - t1); s.ecdsa.push(t3 - t2)
      s.der.push(t4 - t3); s.total.push(t4 - t0); s.signFabric.push(b - a)
    }
  }
  for (let i = 0; i < warmup; i++) await once(false)
  for (let i = 0; i < iterations; i++) await once(true)
  return s
}

/**
 * Β επαναλήψεις ανά παράθυρο χρονομέτρησης, δια Β. Απαραίτητο όταν η ανάλυση του
 * ρολογιού είναι μεγαλύτερη από τη διάρκεια του σταδίου (περιηγητής).
 */
async function measureBatched(ctx, batches, batchSize, warmupBatches) {
  const { M, signBytes, privateKey, verifyGuards, ecdsaSign } = ctx
  const s = Object.fromEntries(STAGES.map((k) => [k, []]))
  let sink = 0 // εμποδίζει τη μηχανή JS να «σβήσει» ως νεκρό τον μετρούμενο κώδικα

  const runBatch = async (keep) => {
    // 1 · decode
    let t = performance.now()
    for (let i = 0; i < batchSize; i++) sink += M.decodeProposal(signBytes).fn.length
    const dDecode = (performance.now() - t) / batchSize
    // 2 · verify
    const decoded = M.decodeProposal(signBytes)
    t = performance.now()
    for (let i = 0; i < batchSize; i++) sink += verifyGuards(decoded).length
    const dVerify = (performance.now() - t) / batchSize
    // 3 · ecdsa
    t = performance.now()
    for (let i = 0; i < batchSize; i++) sink += (await ecdsaSign()).byteLength
    const dEcdsa = (performance.now() - t) / batchSize
    // 4 · der
    const raw = await ecdsaSign()
    t = performance.now()
    for (let i = 0; i < batchSize; i++) sink += M.toB64(M.rawSigToDer(raw)).length
    const dDer = (performance.now() - t) / batchSize
    // έλεγχος · signFabric ενιαία
    t = performance.now()
    for (let i = 0; i < batchSize; i++) sink += (await M.signFabric(privateKey, signBytes)).length
    const dSign = (performance.now() - t) / batchSize

    if (keep) {
      s.decode.push(dDecode); s.verify.push(dVerify); s.ecdsa.push(dEcdsa)
      s.der.push(dDer); s.total.push(dDecode + dVerify + dEcdsa + dDer); s.signFabric.push(dSign)
    }
  }
  for (let i = 0; i < warmupBatches; i++) await runBatch(false)
  for (let i = 0; i < batches; i++) await runBatch(true)
  if (sink < 0) throw new Error('unreachable') // κρατά το sink «ζωντανό»
  return s
}

/**
 * Εκτελεί το Μ-7.
 * @param {object} fixture proposal-fixture.json (πραγματικά bytes από το ζωντανό σύστημα)
 * @param {object} opts    { mode:'per-iteration'|'batched'|'both', iterations, warmup,
 *                           batches, batchSize, warmupBatches, moduleBase }
 */
export async function runBenchmark(fixture, opts = {}) {
  const mode = opts.mode ?? 'both'
  const iterations = opts.iterations ?? 1000
  const warmup = opts.warmup ?? 100
  const batchSize = opts.batchSize ?? 200
  const batches = opts.batches ?? 50
  const warmupBatches = opts.warmupBatches ?? 5

  const clockResolution = clockResolutionMs()
  const ctx = await prepare(fixture, opts.moduleBase)

  const out = { modes: {}, raw: {} }
  if (mode === 'per-iteration' || mode === 'both') {
    const s = await measurePerIteration(ctx, iterations, warmup)
    out.modes['per-iteration'] = Object.fromEntries(STAGES.map((k) => [k, summarise(s[k])]))
    out.raw['per-iteration'] = s
  }
  if (mode === 'batched' || mode === 'both') {
    const s = await measureBatched(ctx, batches, batchSize, warmupBatches)
    out.modes.batched = Object.fromEntries(STAGES.map((k) => [k, summarise(s[k])]))
    out.raw.batched = s
  }

  // Λειτουργικός έλεγχος: η υπογραφή είναι έγκυρη low-S DER και το proposal που
  // αποκωδικοποιήθηκε είναι όντως αυτό που περιμέναμε.
  const derBytes = b64ToBytes(await ctx.M.signFabric(ctx.privateKey, ctx.signBytes))
  const decoded = ctx.M.decodeProposal(ctx.signBytes)

  out.meta = {
    mode, iterations, warmup, batches, batchSize,
    clockResolutionMs: clockResolution,
    signBytesLength: ctx.signBytes.length,
    derSignatureLength: derBytes.length,
    validDer: derBytes[0] === 0x30 && derBytes.length >= 68 && derBytes.length <= 72,
    decodedChannel: decoded.channelId,
    decodedFn: decoded.fn,
    decodedChaincode: decoded.ccName,
    decodedTxId: decoded.txId,
  }
  return out
}
