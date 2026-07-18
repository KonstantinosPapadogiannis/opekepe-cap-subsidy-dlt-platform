/**
 * Minimal protobuf wire-format reader + Fabric proposal/envelope decoders.
 *
 * The wallet must NEVER sign bytes it cannot understand. Rather than trust the
 * server's description of a proposal, it decodes the exact bytes it is about to
 * sign and checks them against the farmer's own identity and intended action.
 *
 * We only need field extraction by number (no schema), so a tiny wire reader is
 * enough — and it keeps the extension a set of plain, unbundled files (important
 * for "Load unpacked"). Wire types handled: 0 (varint) and 2 (length-delimited).
 *
 * Fabric message shapes we walk (field numbers):
 *   peer.Proposal              { header:1(bytes), payload:2(bytes) }
 *   common.Header              { channel_header:1(bytes), signature_header:2(bytes) }
 *   common.ChannelHeader       { type:1(varint), channel_id:4(str), tx_id:5(str) }
 *   common.SignatureHeader     { creator:1(bytes = msp.SerializedIdentity) }
 *   msp.SerializedIdentity     { mspid:1(str), id_bytes:2(bytes = cert PEM) }
 *   ChaincodeProposalPayload   { input:1(bytes = ChaincodeInvocationSpec) }
 *   ChaincodeInvocationSpec    { chaincode_spec:1(bytes) }
 *   ChaincodeSpec              { chaincode_id:2(bytes), input:3(bytes = ChaincodeInput) }
 *   ChaincodeID                { name:2(str) }
 *   ChaincodeInput             { args:1(repeated bytes) }
 *   common.Payload             { header:1(bytes = common.Header) }   (envelope payload)
 */

const dec = new TextDecoder()

/**
 * Parse a protobuf buffer into a map: fieldNumber → array of values.
 * Varint fields yield BigInt; length-delimited fields yield Uint8Array.
 * @param {Uint8Array} buf
 * @returns {Map<number, Array<Uint8Array|bigint>>}
 */
export function parseProto(buf) {
  const out = new Map()
  let pos = 0
  const push = (field, val) => {
    if (!out.has(field)) out.set(field, [])
    out.get(field).push(val)
  }
  while (pos < buf.length) {
    let tag
    ;[tag, pos] = varint(buf, pos)
    const field = Number(tag >> 3n)
    const wire = Number(tag & 7n)
    if (wire === 0) {
      let v
      ;[v, pos] = varint(buf, pos)
      push(field, v)
    } else if (wire === 2) {
      let len
      ;[len, pos] = varint(buf, pos)
      const n = Number(len)
      push(field, buf.subarray(pos, pos + n))
      pos += n
    } else if (wire === 5) {
      pos += 4
    } else if (wire === 1) {
      pos += 8
    } else {
      throw new Error(`unsupported protobuf wire type ${wire}`)
    }
  }
  return out
}

function varint(buf, pos) {
  let result = 0n
  let shift = 0n
  let b
  do {
    if (pos >= buf.length) throw new Error('truncated varint')
    b = buf[pos++]
    result |= BigInt(b & 0x7f) << shift
    shift += 7n
  } while (b & 0x80)
  return [result, pos]
}

// Singular-field accessors — FAIL CLOSED on ambiguity.
//
// protobuf/Fabric resolve a repeated *singular* field to its LAST occurrence (scalars)
// or a merge (sub-messages). Reading the FIRST occurrence, as a naive reader does, means
// a hand-crafted proposal can show the wallet a benign value (first) while Fabric commits
// a different one (last) — a "parser differential" that quietly defeats the whole point of
// decoding-before-signing. A well-formed Fabric proposal NEVER repeats these singular
// fields, so rather than guess which occurrence Fabric will honour we refuse to decode an
// ambiguous message at all. handleSignFabric turns that throw into a clean "refusing to
// sign", keeping "never sign what you cannot verify" true end to end.
function singular(m, f) {
  const vals = m.get(f)
  if (!vals || vals.length === 0) return null
  if (vals.length > 1) {
    throw new Error(`ambiguous protobuf message: singular field ${f} appears ${vals.length} times — refusing to decode`)
  }
  return vals[0]
}
const firstBytes = (m, f) => {
  const v = singular(m, f)
  return v instanceof Uint8Array ? v : null
}
const firstStr = (m, f) => {
  const b = firstBytes(m, f)
  return b ? dec.decode(b) : ''
}
const firstNum = (m, f) => {
  const v = singular(m, f)
  return typeof v === 'bigint' ? Number(v) : null
}

/** Decode a common.Header (bytes) → {type, channelId, txId, creatorMspId, creatorCertPEM}. */
function decodeHeader(headerBytes) {
  const h = parseProto(headerBytes)
  const chBytes = firstBytes(h, 1)
  const sigBytes = firstBytes(h, 2)
  const info = { type: null, channelId: '', txId: '', creatorMspId: '', creatorCertPEM: '' }
  if (chBytes) {
    const ch = parseProto(chBytes)
    info.type = firstNum(ch, 1)
    info.channelId = firstStr(ch, 4)
    info.txId = firstStr(ch, 5)
  }
  if (sigBytes) {
    const sh = parseProto(sigBytes)
    const creator = firstBytes(sh, 1)
    if (creator) {
      const si = parseProto(creator)
      info.creatorMspId = firstStr(si, 1)
      info.creatorCertPEM = firstStr(si, 2)
    }
  }
  return info
}

/**
 * Decode a peer.Proposal (the ProposalBytes signed at the endorse step).
 * @param {Uint8Array} proposalBytes
 * @returns {{channelId,txId,type,creatorMspId,creatorCertPEM,ccName,fn,args:string[]}}
 */
export function decodeProposal(proposalBytes) {
  const p = parseProto(proposalBytes)
  const header = decodeHeader(firstBytes(p, 1) ?? new Uint8Array())

  let ccName = ''
  const args = []
  const payload = firstBytes(p, 2)
  if (payload) {
    const cpp = parseProto(payload) // ChaincodeProposalPayload
    const inputBytes = firstBytes(cpp, 1)
    if (inputBytes) {
      const cis = parseProto(inputBytes) // ChaincodeInvocationSpec
      const specBytes = firstBytes(cis, 1)
      if (specBytes) {
        const spec = parseProto(specBytes) // ChaincodeSpec
        const idBytes = firstBytes(spec, 2)
        if (idBytes) ccName = firstStr(parseProto(idBytes), 2) // ChaincodeID.name
        const ciBytes = firstBytes(spec, 3)
        if (ciBytes) {
          const ci = parseProto(ciBytes) // ChaincodeInput
          for (const a of ci.get(1) ?? []) {
            if (a instanceof Uint8Array) args.push(dec.decode(a))
          }
        }
      }
    }
  }
  return { ...header, ccName, fn: args[0] ?? '', args: args.slice(1) }
}

/**
 * Decode a common.Payload (the Envelope.Payload signed at the submit step).
 * Only the channel header (channel + txId) is needed to bind this envelope to the
 * proposal the farmer already approved.
 * @param {Uint8Array} payloadBytes
 * @returns {{channelId,txId,type}}
 */
export function decodeEnvelopePayload(payloadBytes) {
  const pl = parseProto(payloadBytes)
  const { type, channelId, txId } = decodeHeader(firstBytes(pl, 1) ?? new Uint8Array())
  return { type, channelId, txId }
}

/** Normalise a PEM certificate for comparison (strip header/footer/whitespace). */
export function normalisePEM(pem) {
  return (pem || '')
    .replace(/-----BEGIN CERTIFICATE-----/g, '')
    .replace(/-----END CERTIFICATE-----/g, '')
    .replace(/\s+/g, '')
}
