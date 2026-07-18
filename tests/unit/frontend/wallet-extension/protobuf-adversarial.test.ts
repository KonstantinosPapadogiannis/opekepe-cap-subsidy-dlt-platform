// Adversarial hardening tests for the protobuf reader/decoders — the surface that
// implements "never sign what you cannot verify". Complements protobuf.test.ts (which
// covers the happy path + basic malformed input) with hostile inputs a malicious relay
// or compromised backend could hand the wallet.
//
// Pure byte manipulation + TextDecoder — runs under the suite's default jsdom env.

import { describe, it, expect } from 'vitest'
import { parseProto, decodeProposal, decodeEnvelopePayload } from '../../../../frontends/wallet-extension/src/protobuf.js'

const enc = new TextEncoder()
function encVarint(n: bigint | number): Uint8Array {
  let v = BigInt(n)
  const out: number[] = []
  do { let b = Number(v & 0x7fn); v >>= 7n; if (v > 0n) b |= 0x80; out.push(b) } while (v > 0n)
  return Uint8Array.from(out)
}
function concat(parts: Uint8Array[]): Uint8Array {
  const total = parts.reduce((n, p) => n + p.length, 0)
  const out = new Uint8Array(total)
  let o = 0
  for (const p of parts) { out.set(p, o); o += p.length }
  return out
}
const tag = (f: number, w: number) => encVarint((f << 3) | w)
const bytesField = (f: number, b: Uint8Array) => concat([tag(f, 2), encVarint(b.length), b])
const strField = (f: number, s: string) => bytesField(f, enc.encode(s))
const varintField = (f: number, n: bigint | number) => concat([tag(f, 0), encVarint(n)])

function buildHeader(fields: Uint8Array): Uint8Array {
  const si = concat([strField(1, 'FarmersMSP'), strField(2, 'CERT')])
  return concat([bytesField(1, fields), bytesField(2, bytesField(1, si))])
}

describe('parser differential — duplicated singular fields must FAIL CLOSED, never resolve to the first value', () => {
  it('rejects a channel_header whose channel_id (field 4) appears twice (benign-first / evil-last)', () => {
    // Fabric would commit the LAST channel_id; a first-wins reader would show the wallet the
    // benign first one. The hardened decoder refuses the ambiguous message outright.
    const ch = concat([varintField(1, 3), strField(4, 'mychannel'), strField(4, 'EVIL-CHANNEL'), strField(5, 'tx1')])
    const proposal = bytesField(1, buildHeader(ch))
    expect(() => decodeProposal(proposal)).toThrow(/ambiguous protobuf message: singular field 4/)
  })

  it('rejects a duplicated tx_id (field 5) — the value the envelope-binding step relies on', () => {
    const ch = concat([varintField(1, 3), strField(4, 'mychannel'), strField(5, 'tx-REAL'), strField(5, 'tx-SWAPPED')])
    const payload = bytesField(1, bytesField(1, ch)) // common.Payload { header { channel_header } }
    expect(() => decodeEnvelopePayload(payload)).toThrow(/singular field 5/)
  })

  it('rejects a duplicated creator identity (SignatureHeader.creator, field 1)', () => {
    const ch = concat([varintField(1, 3), strField(4, 'mychannel'), strField(5, 'tx1')])
    const si = concat([strField(1, 'FarmersMSP'), strField(2, 'CERT')])
    // signature_header carries creator (field 1) TWICE
    const sigHeader = concat([bytesField(1, si), bytesField(1, si)])
    const header = concat([bytesField(1, ch), bytesField(2, sigHeader)])
    expect(() => decodeProposal(bytesField(1, header))).toThrow(/singular field 1/)
  })

  it('rejects a duplicated mspid inside the serialized identity (field 1)', () => {
    const ch = concat([varintField(1, 3), strField(4, 'mychannel'), strField(5, 'tx1')])
    const si = concat([strField(1, 'FarmersMSP'), strField(1, 'OpekepeMSP'), strField(2, 'CERT')])
    const header = concat([bytesField(1, ch), bytesField(2, bytesField(1, si))])
    expect(() => decodeProposal(bytesField(1, header))).toThrow(/singular field 1/)
  })

  it('still accepts a genuinely well-formed proposal (regression: hardening did not break the happy path)', () => {
    const ch = concat([varintField(1, 3), strField(4, 'mychannel'), strField(5, 'tx1')])
    const chaincodeInput = concat([bytesField(1, enc.encode('Fn')), bytesField(1, enc.encode('{"farmerId":"800000123"}'))])
    const chaincodeSpec = concat([bytesField(2, strField(2, 'subsidy-chaincode')), bytesField(3, chaincodeInput)])
    const payload = bytesField(1, bytesField(1, chaincodeSpec))
    const proposal = concat([bytesField(1, buildHeader(ch)), bytesField(2, payload)])
    const decoded = decodeProposal(proposal)
    expect(decoded).toMatchObject({ channelId: 'mychannel', txId: 'tx1', fn: 'Fn', args: ['{"farmerId":"800000123"}'] })
  })

  it('repeated ChaincodeInput.args (the ONE legitimately-repeated field) are still read in order, not rejected', () => {
    // args is a `repeated bytes` — duplication is expected and must NOT trip the singular guard.
    const ch = concat([varintField(1, 3), strField(4, 'mychannel'), strField(5, 'tx1')])
    const chaincodeInput = concat([bytesField(1, enc.encode('Fn')), bytesField(1, enc.encode('a')), bytesField(1, enc.encode('b'))])
    const chaincodeSpec = concat([bytesField(2, strField(2, 'cc')), bytesField(3, chaincodeInput)])
    const payload = bytesField(1, bytesField(1, chaincodeSpec))
    const decoded = decodeProposal(concat([bytesField(1, buildHeader(ch)), bytesField(2, payload)]))
    expect(decoded.fn).toBe('Fn')
    expect(decoded.args).toEqual(['a', 'b'])
  })
})

describe('resource-exhaustion / malformed-length robustness', () => {
  it('a huge declared length does not allocate or hang — subarray clamps to the bytes that exist', () => {
    // field 1, wire 2, declared length ~1e9, but no content follows.
    const buf = concat([tag(1, 2), encVarint(1_000_000_000), Uint8Array.from([1, 2])])
    const m = parseProto(buf)
    const got = m.get(1)?.[0] as Uint8Array
    expect(got.length).toBe(2) // clamped, no 1e9 allocation
  })

  it('terminates on a maximally-padded varint tag (all continuation bits) without looping forever', () => {
    // 10 x 0xFF then a terminator would be a valid (if huge) varint; ensure it just parses/errs fast.
    const buf = Uint8Array.from([0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f])
    // No wire-type body follows → truncated somewhere; must throw, not spin.
    expect(() => parseProto(buf)).toThrow()
  })

  it('deeply nested garbage decodes without a stack overflow (bounded by message size)', () => {
    // Nest field-1 length-delimited wrappers 200 deep; decodeProposal walks a fixed depth,
    // so this must return gracefully (empty-ish), never blow the stack.
    let inner = new Uint8Array(0)
    for (let i = 0; i < 200; i++) inner = bytesField(1, inner)
    expect(() => decodeProposal(inner)).not.toThrow()
  })

  it('a truncated varint inside a nested message surfaces as a thrown error (not a silent misparse)', () => {
    const ch = concat([varintField(1, 3), strField(4, 'mychannel'), tag(9, 0), Uint8Array.from([0x80])]) // dangling varint
    expect(() => decodeProposal(bytesField(1, buildHeader(ch)))).toThrow(/truncated varint/)
  })
})
