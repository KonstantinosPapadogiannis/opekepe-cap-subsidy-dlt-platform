export interface SSEFrame {
  event: string
  data: string
}

export interface SSEParseResult {
  frames: SSEFrame[]
  buffer: string
}

/**
 * Incrementally parses text/event-stream framing (`event: <name>\ndata: <payload>\n\n`,
 * terminated by a blank line). Pure and stateless: the caller carries `buffer`
 * forward across calls so a frame split across two stream chunks reassembles
 * correctly. Comment lines (`: ...`, e.g. the server's keepalive ping) are
 * ignored rather than emitted as frames.
 */
export function parseSSEChunk(buffer: string, chunk: string): SSEParseResult {
  let data = buffer + chunk
  const frames: SSEFrame[] = []

  let sep = data.indexOf('\n\n')
  while (sep !== -1) {
    const frame = parseSSEFrame(data.slice(0, sep))
    if (frame) frames.push(frame)
    data = data.slice(sep + 2)
    sep = data.indexOf('\n\n')
  }

  return { frames, buffer: data }
}

function parseSSEFrame(raw: string): SSEFrame | null {
  let event = ''
  let data = ''
  for (const line of raw.split('\n')) {
    if (line === '' || line.startsWith(':')) continue
    if (line.startsWith('event: ')) event = line.slice('event: '.length)
    else if (line.startsWith('data: ')) data = line.slice('data: '.length)
  }
  if (!event && !data) return null
  return { event, data }
}
