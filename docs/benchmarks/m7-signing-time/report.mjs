/** Κοινή μορφοποίηση/καταγραφή αποτελεσμάτων για τους δύο runners του Μ-7. */
import { writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import os from 'node:os'
import { STAGES } from './bench-core.mjs'

export const HERE = dirname(fileURLToPath(import.meta.url))

export const STAGE_LABEL = {
  decode: '1. decodeProposal (αποκωδικοποίηση)',
  verify: '2. έλεγχοι MSP/cert/fn/ΑΦΜ',
  ecdsa: '3. crypto.subtle.sign (ECDSA P-256)',
  der: '4. rawSigToDer + toB64 (low-S DER)',
  total: '   ΣΥΝΟΛΟ σταδίων 1–4',
  signFabric: '   [έλεγχος] signFabric() ενιαία',
}

export function arg(name, fallback) {
  const i = process.argv.indexOf(`--${name}`)
  return i !== -1 && process.argv[i + 1] ? process.argv[i + 1] : fallback
}

export function hostEnvironment() {
  const cpus = os.cpus()
  return {
    platform: `${os.type()} ${os.release()} ${process.arch}`,
    cpu: cpus[0]?.model?.trim() ?? 'unknown',
    cpuCores: cpus.length,
    totalMemGB: +(os.totalmem() / 1024 ** 3).toFixed(1),
    hostname: os.hostname(),
    runAt: new Date().toISOString(),
  }
}

const pad = (v) => v.toFixed(4).padStart(9)

export function printTable(stages, title) {
  console.log(`\n▸ ${title}`)
  console.log('στάδιο                                 median      p95       min       max   (ms)')
  console.log('─'.repeat(82))
  for (const k of STAGES) {
    const s = stages[k]
    if (!s) continue
    if (k === 'total') console.log('─'.repeat(82))
    console.log(`${STAGE_LABEL[k].padEnd(36)}${pad(s.median)}${pad(s.p95)}${pad(s.min)}${pad(s.max)}`)
  }
}

/** Συμφωνούν οι δύο τρόποι μέτρησης; Πιστοποιεί ότι οι παρτίδες δεν παραμορφώνουν. */
export function printModeAgreement(result) {
  const a = result.modes['per-iteration'], b = result.modes.batched
  if (!a || !b) return
  console.log('\n▸ συμφωνία των δύο τρόπων μέτρησης (median, ms)')
  console.log('στάδιο                              per-iter   batched    διαφορά')
  console.log('─'.repeat(66))
  for (const k of STAGES) {
    const d = b[k].median - a[k].median
    console.log(`${STAGE_LABEL[k].padEnd(36)}${pad(a[k].median)}${pad(b[k].median)}${pad(d)}`)
  }
}

export function writeResults({ label, runner, environment, fixture, result }) {
  const written = []
  for (const [mode, samples] of Object.entries(result.raw)) {
    const n = samples.decode.length
    const rows = ['iteration,' + STAGES.join(',')]
    for (let i = 0; i < n; i++) {
      rows.push(`${i + 1},` + STAGES.map((s) => samples[s][i].toFixed(6)).join(','))
    }
    const p = join(HERE, 'data', `${label}-${runner}-${mode}-raw.csv`)
    writeFileSync(p, rows.join('\n') + '\n')
    written.push(p)
  }
  const p = join(HERE, 'data', `${label}-${runner}-summary.json`)
  writeFileSync(p, JSON.stringify({
    measurement: 'M-7 client-side signing time',
    runner, label, environment,
    fixture: {
      source: fixture.source, capturedAt: fixture.capturedAt,
      chaincode: fixture.chaincode, fn: fixture.fn,
      signBytesLength: fixture.signBytesLength, txId: fixture.txId,
    },
    meta: result.meta,
    modes: result.modes,
  }, null, 2))
  written.push(p)
  return written
}

export function printMeta(meta) {
  console.log('')
  console.log(`ανάλυση ρολογιού  : ${meta.clockResolutionMs.toFixed(6)} ms`)
  console.log(`έλεγχος ορθότητας : DER ${meta.derSignatureLength} bytes, έγκυρη=${meta.validDer}`)
  console.log(`αποκωδικοποιήθηκε : ${meta.decodedChaincode}:${meta.decodedFn} @ ${meta.decodedChannel}`)
}
