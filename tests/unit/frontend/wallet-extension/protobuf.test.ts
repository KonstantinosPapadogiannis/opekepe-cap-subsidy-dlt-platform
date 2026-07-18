// Pure byte manipulation + TextDecoder — no Web Crypto, no IndexedDB — runs fine under the
// suite's default jsdom environment, unlike its neighbours in this folder.
//
// The encoder helpers below are an INDEPENDENT hand-rolled protobuf writer (the dual of
// parseProto's reader), built directly from the Fabric message shapes documented at the top of
// protobuf.js. They exist only to construct realistic wire-format fixtures — they are not
// imported from the source under test.

import { describe, it, expect } from 'vitest'
import { parseProto, decodeProposal, decodeEnvelopePayload, normalisePEM } from '../../../../frontends/wallet-extension/src/protobuf.js'

const enc = new TextEncoder()

function encVarint(n: bigint | number): Uint8Array {
  let v = BigInt(n)
  const out: number[] = []
  do {
    let b = Number(v & 0x7fn)
    v >>= 7n
    if (v > 0n) b |= 0x80
    out.push(b)
  } while (v > 0n)
  return Uint8Array.from(out)
}

function concat(parts: Uint8Array[]): Uint8Array {
  const total = parts.reduce((n, p) => n + p.length, 0)
  const out = new Uint8Array(total)
  let o = 0
  for (const p of parts) {
    out.set(p, o)
    o += p.length
  }
  return out
}

function tag(field: number, wire: number): Uint8Array {
  return encVarint((field << 3) | wire)
}

function bytesField(field: number, bytes: Uint8Array): Uint8Array {
  return concat([tag(field, 2), encVarint(bytes.length), bytes])
}

function strField(field: number, s: string): Uint8Array {
  return bytesField(field, enc.encode(s))
}

function varintField(field: number, n: bigint | number): Uint8Array {
  return concat([tag(field, 0), encVarint(n)])
}

// Build a realistic peer.Proposal wire buffer from the pieces decodeProposal expects.
function buildProposal(opts: {
  channelId?: string
  txId?: string
  type?: number
  mspId?: string
  certPEM?: string
  ccName?: string
  args?: string[]
  extraChannelHeaderFields?: Uint8Array[]
  channelIdField?: number
  includePayload?: boolean
}) {
  const {
    channelId = 'mychannel',
    txId = 'tx123',
    type = 3,
    mspId = 'FarmersMSP',
    certPEM = '-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----',
    ccName = 'subsidy-chaincode',
    args = ['RegisterApplication', '{"farmerId":"farmer_1"}'],
    extraChannelHeaderFields = [],
    channelIdField = 4,
    includePayload = true,
  } = opts

  const channelHeader = concat([
    varintField(1, type),
    strField(channelIdField, channelId),
    strField(5, txId),
    ...extraChannelHeaderFields,
  ])

  const serializedIdentity = concat([strField(1, mspId), strField(2, certPEM)])
  const signatureHeader = bytesField(1, serializedIdentity)
  const header = concat([bytesField(1, channelHeader), bytesField(2, signatureHeader)])

  const parts = [bytesField(1, header)]

  if (includePayload) {
    const chaincodeId = strField(2, ccName)
    const chaincodeInput = concat(args.map((a) => bytesField(1, enc.encode(a))))
    const chaincodeSpec = concat([bytesField(2, chaincodeId), bytesField(3, chaincodeInput)])
    const invocationSpec = bytesField(1, chaincodeSpec)
    const ccProposalPayload = bytesField(1, invocationSpec)
    parts.push(bytesField(2, ccProposalPayload))
  }

  return concat(parts)
}

describe('parseProto — wire-format primitives', () => {
  it('decodes single- and multi-byte varints (wire type 0)', () => {
    const buf = concat([varintField(1, 3), varintField(2, 300)]) // 300 needs 2 varint bytes
    const m = parseProto(buf)
    expect(m.get(1)?.[0]).toBe(3n)
    expect(m.get(2)?.[0]).toBe(300n)
  })

  it('decodes length-delimited fields (wire type 2)', () => {
    const buf = strField(7, 'hello')
    const m = parseProto(buf)
    expect(new TextDecoder().decode(m.get(7)?.[0] as Uint8Array)).toBe('hello')
  })

  it('skips 32-bit (wire type 5) and 64-bit (wire type 1) fields without misreading subsequent fields', () => {
    const fixed32 = concat([tag(9, 5), Uint8Array.from([1, 2, 3, 4])])
    const fixed64 = concat([tag(10, 1), Uint8Array.from([1, 2, 3, 4, 5, 6, 7, 8])])
    const buf = concat([fixed32, fixed64, strField(11, 'after')])
    const m = parseProto(buf)
    expect(m.has(9)).toBe(false) // skipped, not decoded — but didn't corrupt parsing
    expect(m.has(10)).toBe(false)
    expect(new TextDecoder().decode(m.get(11)?.[0] as Uint8Array)).toBe('after')
  })

  it('accumulates repeated fields under the same field number, in order', () => {
    const buf = concat([strField(1, 'RegisterApplication'), strField(1, '{"a":1}')])
    const m = parseProto(buf)
    const values = (m.get(1) ?? []).map((v) => new TextDecoder().decode(v as Uint8Array))
    expect(values).toEqual(['RegisterApplication', '{"a":1}'])
  })

  it('throws on unsupported wire types (3 = start-group, 4 = end-group)', () => {
    expect(() => parseProto(tag(1, 3))).toThrow(/unsupported protobuf wire type 3/)
    expect(() => parseProto(tag(1, 4))).toThrow(/unsupported protobuf wire type 4/)
  })

  it('throws on a varint truncated mid-continuation', () => {
    // 0x80 has the continuation bit set with no following byte.
    const buf = Uint8Array.from([0x80])
    expect(() => parseProto(buf)).toThrow(/truncated varint/)
  })

  it('does NOT throw when a length-delimited field declares more bytes than remain — clamps silently', () => {
    // field 1, wire 2, declared length 50, but only 3 content bytes actually follow.
    const buf = concat([tag(1, 2), encVarint(50), Uint8Array.from([9, 9, 9])])
    const m = parseProto(buf)
    const got = m.get(1)?.[0] as Uint8Array
    expect(got.length).toBe(3) // Uint8Array#subarray clamps to what's actually there
  })
})

describe('decodeProposal — never sign what you cannot verify', () => {
  it('decodes a well-formed proposal end to end', () => {
    const proposal = buildProposal({})
    const decoded = decodeProposal(proposal)
    expect(decoded).toEqual({
      type: 3,
      channelId: 'mychannel',
      txId: 'tx123',
      creatorMspId: 'FarmersMSP',
      creatorCertPEM: '-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----',
      ccName: 'subsidy-chaincode',
      fn: 'RegisterApplication',
      args: ['{"farmerId":"farmer_1"}'],
    })
  })

  it('faithfully reflects a tampered/substituted creator cert (decoder does not silently trust or normalise)', () => {
    const tamperedCert = '-----BEGIN CERTIFICATE-----\nTAMPERED\n-----END CERTIFICATE-----'
    const proposal = buildProposal({ certPEM: tamperedCert })
    const decoded = decodeProposal(proposal)
    expect(decoded.creatorCertPEM).toBe(tamperedCert)
  })

  it('does not pick up a field encoded under the wrong field number (channel_id under 99 instead of 4)', () => {
    const proposal = buildProposal({ channelIdField: 99 })
    const decoded = decodeProposal(proposal)
    expect(decoded.channelId).toBe('') // ignored — not silently coerced from field 99
  })

  it('ignores unknown extra fields mixed into channel_header without misreading known ones', () => {
    const proposal = buildProposal({
      extraChannelHeaderFields: [varintField(50, 999), strField(51, 'unexpected-extra-field')],
    })
    const decoded = decodeProposal(proposal)
    expect(decoded.channelId).toBe('mychannel')
    expect(decoded.txId).toBe('tx123')
  })

  it('degrades gracefully (no throw) on a proposal missing header and payload entirely', () => {
    const decoded = decodeProposal(new Uint8Array(0))
    expect(decoded).toEqual({
      type: null,
      channelId: '',
      txId: '',
      creatorMspId: '',
      creatorCertPEM: '',
      ccName: '',
      fn: '',
      args: [],
    })
  })

  it('degrades gracefully when payload is present but empty (no chaincode invocation)', () => {
    const proposal = buildProposal({ includePayload: false })
    const decoded = decodeProposal(proposal)
    expect(decoded.channelId).toBe('mychannel') // header still decodes
    expect(decoded.ccName).toBe('')
    expect(decoded.fn).toBe('')
    expect(decoded.args).toEqual([])
  })
})

describe('decodeEnvelopePayload', () => {
  it('decodes channelId/txId/type from a common.Payload, matching what decodeProposal saw earlier', () => {
    const channelHeader = concat([varintField(1, 3), strField(4, 'mychannel'), strField(5, 'tx123')])
    const header = bytesField(1, channelHeader) // common.Payload.header (field 1)
    const payload = bytesField(1, header)
    expect(decodeEnvelopePayload(payload)).toEqual({ type: 3, channelId: 'mychannel', txId: 'tx123' })
  })

  it('rejects binding to the wrong transaction by construction: different txId decodes to a different value', () => {
    const channelHeader = concat([varintField(1, 3), strField(4, 'mychannel'), strField(5, 'tx-OTHER')])
    const header = bytesField(1, channelHeader)
    const payload = bytesField(1, header)
    expect(decodeEnvelopePayload(payload).txId).not.toBe('tx123')
  })
})

describe('normalisePEM', () => {
  it('strips BEGIN/END markers and all whitespace', () => {
    const pem = '-----BEGIN CERTIFICATE-----\nAAAA\nBBBB\n-----END CERTIFICATE-----\n'
    expect(normalisePEM(pem)).toBe('AAAABBBB')
  })

  it('two PEMs that differ only in line-wrapping normalise to the same string', () => {
    const a = '-----BEGIN CERTIFICATE-----\nAAAABBBB\n-----END CERTIFICATE-----'
    const b = '-----BEGIN CERTIFICATE-----\nAAAA\nBBBB\n-----END CERTIFICATE-----'
    expect(normalisePEM(a)).toBe(normalisePEM(b))
  })

  it('handles null/undefined/empty input without throwing', () => {
    expect(normalisePEM('')).toBe('')
    // @ts-expect-error — deliberately exercising the `pem || ''` guard with a nullish input
    expect(normalisePEM(undefined)).toBe('')
  })
})
