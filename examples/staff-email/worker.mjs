// Bind only to a dedicated intake subdomain. No mailbox or calendar access.
export default {
  async email(message, env) {
    const to = message.to.toLowerCase()
    const [alias, domain] = to.split('@')
    if (!/^[0-9a-f]{40}$/.test(alias) || domain !== env.INBOX_DOMAIN || message.rawSize > 12 * 1024 * 1024) {
      message.setReject('Invalid destination or message too large')
      return
    }
    const endpoint = new URL(env.INBOX_URL)
    if (endpoint.protocol !== 'https:' || endpoint.pathname !== '/webhooks/staff-email' || !env.INBOX_KEY || env.INBOX_KEY.length < 32) throw Error('Inbox unavailable')
    const time = String(Math.floor(Date.now() / 1000))
    const encoder = new TextEncoder()
    const key = await crypto.subtle.importKey('raw', encoder.encode(env.INBOX_KEY), {name:'HMAC', hash:'SHA-256'}, false, ['sign'])
    const raw = await new Response(message.raw).arrayBuffer()
    const input = await new Blob([time, '\n', to, '\n', raw]).arrayBuffer()
    const signature = new Uint8Array(await crypto.subtle.sign('HMAC', key, input))
    const response = await fetch(endpoint, {
      method: 'POST', redirect: 'error', body: raw,
      headers: {
        'X-Inbox-To': to, 'X-Inbox-Time': time,
        'X-Inbox-Signature': Array.from(signature, n => n.toString(16).padStart(2, '0')).join(''),
      },
    })
    if (response.status !== 204) message.setReject('Could not accept these attachments. Check the destination and file types.')
  },
}
