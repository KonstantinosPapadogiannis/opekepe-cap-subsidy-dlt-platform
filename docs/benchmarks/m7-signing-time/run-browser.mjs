/**
 * Μ-7 runner — πραγματικός Chromium μέσω Playwright.
 *
 * Αυτή είναι η μέτρηση που ΜΕΤΡΑΕΙ για την έκθεση: το wallet είναι επέκταση
 * περιηγητή, άρα ο χρόνος υπογραφής πρέπει να μετρηθεί στη μηχανή JavaScript και στην
 * υλοποίηση Web Crypto (BoringSSL) που όντως εκτελεί τον κώδικα — όχι στη Node
 * (OpenSSL). Ο runner της Node χρησιμεύει ως δεύτερο σημείο αναφοράς.
 *
 * ── Το πρόβλημα του ρολογιού ────────────────────────────────────────────────
 * Ο Chromium χονδροποιεί σκόπιμα το performance.now() στα 100 μs ως άμυνα απέναντι σε
 * επιθέσεις πλευρικού καναλιού τύπου Spectre. Σε σελίδα με cross-origin isolation
 * (κεφαλίδες COOP + COEP) η ανάλυση επανέρχεται στα 5 μs. Ο τοπικός διακομιστής εδώ
 * στέλνει αυτές τις κεφαλίδες· η πραγματική ανάλυση μετριέται και καταγράφεται.
 *
 *   node docs/benchmarks/m7-signing-time/run-browser.mjs [--label desktop]
 */
import { createServer } from 'node:http'
import { readFile, readFileSync } from 'node:fs'
import { join, extname, normalize } from 'node:path'
import { promisify } from 'node:util'
import { runBenchmark } from './bench-core.mjs'
import { HERE, arg, hostEnvironment, printTable, printModeAgreement, printMeta, writeResults, STAGE_LABEL } from './report.mjs'
import { STAGES } from './bench-core.mjs'

const readFileAsync = promisify(readFile)
const REPO = join(HERE, '..', '..', '..')

// Το Playwright ζει στο tests/node_modules (δεν υπάρχει package.json εδώ), οπότε
// επιλύεται ρητά από εκεί αντί για την κανονική αναζήτηση της Node.
const { chromium } = await import(new URL(`file://${join(REPO, 'tests/node_modules/@playwright/test/index.mjs')}`).href)

const label = arg('label', hostEnvironment().hostname)
const iterations = Number(arg('iterations', 1000))
const warmup = Number(arg('warmup', 100))
const batches = Number(arg('batches', 50))
const batchSize = Number(arg('batch-size', 200))

const fixture = JSON.parse(readFileSync(join(HERE, 'data', 'proposal-fixture.json'), 'utf8'))

// ── ελάχιστος στατικός διακομιστής στη ρίζα του αποθετηρίου ────────────────────
// Χρειάζεται επειδή τα ES modules δεν φορτώνονται από file:// (CORS). Μόνο ανάγνωση,
// σε τυχαία θύρα, κλείνει στο τέλος. Οι κεφαλίδες COOP/COEP ενεργοποιούν το
// cross-origin isolation ώστε το performance.now() να μη χονδροποιείται στα 100 μs.
const MIME = { '.mjs': 'text/javascript', '.js': 'text/javascript', '.json': 'application/json', '.html': 'text/html' }
const server = createServer(async (req, res) => {
  const path = normalize(decodeURIComponent(req.url.split('?')[0]))
  if (path.includes('..')) { res.writeHead(403).end(); return }
  try {
    const body = await readFileAsync(join(REPO, path))
    res.writeHead(200, {
      'Content-Type': MIME[extname(path)] ?? 'application/octet-stream',
      'Cross-Origin-Opener-Policy': 'same-origin',
      'Cross-Origin-Embedder-Policy': 'require-corp',
      'Cross-Origin-Resource-Policy': 'same-origin',
    })
    res.end(body)
  } catch { res.writeHead(404).end('not found') }
})
await new Promise((r) => server.listen(0, '127.0.0.1', r))
const origin = `http://127.0.0.1:${server.address().port}`

const browser = await chromium.launch()
const page = await browser.newPage({ viewport: { width: 1180, height: 760 } })
page.on('console', (m) => { if (m.type() === 'error') console.error('[page]', m.text()) })
page.on('pageerror', (e) => console.error('[page]', e.message))
await page.goto(`${origin}/docs/benchmarks/m7-signing-time/page.html`)

const isolated = await page.evaluate(() => globalThis.crossOriginIsolated === true)
const ua = await page.evaluate(() => navigator.userAgent)
const chromeVersion = (ua.match(/Chrome\/([\d.]+)/) ?? [, 'unknown'])[1]

const result = await page.evaluate(async (o) => {
  const { runBenchmark } = await import('/docs/benchmarks/m7-signing-time/bench-core.mjs')
  return runBenchmark(o.fixture, {
    mode: 'both', iterations: o.iterations, warmup: o.warmup,
    batches: o.batches, batchSize: o.batchSize,
  })
}, { fixture, iterations, warmup, batches, batchSize })

const environment = {
  runtime: `Chromium ${chromeVersion} (Playwright, headless)`,
  cryptoBackend: 'BoringSSL (Chromium Web Crypto)',
  crossOriginIsolated: isolated,
  clockResolutionMs: result.meta.clockResolutionMs,
  userAgent: ua,
  ...hostEnvironment(),
}

// ── εμφάνιση των αποτελεσμάτων στη σελίδα, για το αποδεικτικό screenshot ──────
await page.evaluate(({ result, env, labels, stages }) => {
  const f = (v) => v.toFixed(4)
  const table = (title, s, note) => `
    <h2>${title}</h2>${note ? `<p class="k">${note}</p>` : ''}
    <table><tr><th>στάδιο</th><th>median</th><th>p95</th><th>min</th><th>max</th></tr>
    ${stages.map((k) => `<tr${k === 'total' ? ' class="sum"' : ''}><td>${labels[k].trim()}</td>
      <td class="v">${f(s[k].median)}</td><td>${f(s[k].p95)}</td>
      <td>${f(s[k].min)}</td><td>${f(s[k].max)}</td></tr>`).join('')}
    </table>`
  document.getElementById('out').innerHTML =
    `<p>${env.runtime} · ${env.cryptoBackend}<br>${env.cpu}<br>
     crossOriginIsolated = <span class="v">${env.crossOriginIsolated}</span> ·
     ανάλυση ρολογιού = <span class="v">${env.clockResolutionMs.toFixed(4)} ms</span></p>
     <p class="k">fixture: ${result.meta.signBytesLength} bytes πραγματικού proposal ·
     ${result.meta.decodedChaincode}:${result.meta.decodedFn} @ ${result.meta.decodedChannel}<br>
     τιμές σε χιλιοστά του δευτερολέπτου (ms)</p>` +
    table(`per-iteration — ${result.meta.iterations} επαναλήψεις (+${result.meta.warmup} warm-up)`,
      result.modes['per-iteration'],
      'κβαντισμένο από την ανάλυση του ρολογιού· έγκυρο για τα μεγάλα στάδια') +
    table(`batched — ${result.meta.batches} παρτίδες × ${result.meta.batchSize} επαναλήψεις`,
      result.modes.batched) +
    `<p style="margin-top:1.5rem">έλεγχος ορθότητας: υπογραφή DER ${result.meta.derSignatureLength} bytes,
     έγκυρη = <span class="v">${result.meta.validDer}</span></p>`
}, { result, env: environment, labels: STAGE_LABEL, stages: STAGES })

const shot = join(HERE, 'screenshots', `${label}-chromium-run.png`)
await page.screenshot({ path: shot, fullPage: true })
await browser.close()
server.close()

console.log('══ Μ-7: χρόνος υπογραφής στην πλευρά του πελάτη — Chromium ═════════════')
console.log(`περιβάλλον : ${environment.runtime} · ${environment.cryptoBackend}`)
console.log(`CPU        : ${environment.cpu} (${environment.cpuCores} πυρήνες)`)
console.log(`isolation  : crossOriginIsolated=${isolated} → ανάλυση ρολογιού ${result.meta.clockResolutionMs.toFixed(4)} ms`)
console.log(`fixture    : ${fixture.signBytesLength} bytes πραγματικού proposal · ${fixture.fn}`)

printTable(result.modes['per-iteration'], `per-iteration (${iterations} επαναλήψεις) — κβαντισμένο από το ρολόι`)
printTable(result.modes.batched, `batched (${batchSize} επαναλήψεις ανά δείγμα)`)
printModeAgreement(result)
printMeta(result.meta)

console.log('')
for (const p of writeResults({ label, runner: 'chromium', environment, fixture, result })) {
  console.log(`γράφτηκε → ${p}`)
}
console.log(`screenshot → ${shot}`)
