/**
 * Μ-7 runner — Node.js (δεύτερο σημείο αναφοράς, υλοποίηση OpenSSL).
 *
 * Η Node έχει ρολόι ακριβείας (~ns), οπότε εδώ εκτελούνται ΚΑΙ ΟΙ ΔΥΟ τρόποι
 * μέτρησης. Η μεταξύ τους συμφωνία πιστοποιεί ότι η μέτρηση σε παρτίδες — που είναι
 * υποχρεωτική στον περιηγητή — δεν εισάγει συστηματικό σφάλμα.
 *
 *   node docs/benchmarks/m7-signing-time/run-node.mjs [--label desktop] [--iterations 1000]
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { runBenchmark } from './bench-core.mjs'
import { HERE, arg, hostEnvironment, printTable, printModeAgreement, printMeta, writeResults } from './report.mjs'

const label = arg('label', hostEnvironment().hostname)
const iterations = Number(arg('iterations', 1000))
const warmup = Number(arg('warmup', 100))
const batches = Number(arg('batches', 50))
const batchSize = Number(arg('batch-size', 200))

const fixture = JSON.parse(readFileSync(join(HERE, 'data', 'proposal-fixture.json'), 'utf8'))
const environment = {
  runtime: `Node.js ${process.version}`,
  cryptoBackend: 'OpenSSL (Node WebCrypto)',
  ...hostEnvironment(),
}

console.log('══ Μ-7: χρόνος υπογραφής στην πλευρά του πελάτη — Node.js ══════════════')
console.log(`περιβάλλον : ${environment.runtime} · ${environment.cryptoBackend}`)
console.log(`CPU        : ${environment.cpu} (${environment.cpuCores} πυρήνες)`)
console.log(`fixture    : ${fixture.signBytesLength} bytes πραγματικού proposal · ${fixture.fn}`)
console.log(`per-iter   : ${iterations} επαναλήψεις (+${warmup} warm-up)`)
console.log(`batched    : ${batches} παρτίδες × ${batchSize} επαναλήψεις`)

const result = await runBenchmark(fixture, { mode: 'both', iterations, warmup, batches, batchSize })

printTable(result.modes['per-iteration'], 'per-iteration (ένα δείγμα ανά υπογραφή)')
printTable(result.modes.batched, `batched (${batchSize} επαναλήψεις ανά δείγμα)`)
printModeAgreement(result)
printMeta(result.meta)

console.log('')
for (const p of writeResults({ label, runner: 'node', environment, fixture, result })) {
  console.log(`γράφτηκε → ${p}`)
}
