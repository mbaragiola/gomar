import test from 'node:test'
import assert from 'node:assert/strict'
import { createHmac } from 'node:crypto'
import worker from './worker.mjs'

const env = {
  INBOX_DOMAIN: 'inbox.example.org',
  INBOX_URL: 'https://app.example.org/webhooks/staff-email',
  INBOX_KEY: 'x'.repeat(32),
}
const to = 'a'.repeat(40) + '@inbox.example.org'
const raw = Buffer.from('Subject: synthetic\r\n\r\n%PDF-1.7\r\n%%EOF')
test('the relay signs the recipient, time and exact bytes', async t => {
  const relay = t.mock.method(globalThis, 'fetch', async (url, options) => {
    assert.equal(url.href, env.INBOX_URL)
    assert.equal(options.redirect, 'error')
    assert.equal(options.headers['X-Inbox-To'], to)
    assert.deepEqual(Buffer.from(options.body), raw)
    const time = options.headers['X-Inbox-Time']
    const signature = createHmac('sha256', env.INBOX_KEY).update(time + '\n' + to + '\n').update(raw)
    assert.equal(options.headers['X-Inbox-Signature'], signature.digest('hex'))
    return { status: 204 }
  })
  await worker.email({ to, raw, rawSize: raw.length, setReject: assert.fail }, env)
  assert.equal(relay.mock.callCount(), 1)
})
test('reject wrong destinations and large messages before relay', async t => {
  t.mock.method(globalThis, 'fetch', assert.fail)
  const reject = t.mock.fn()
  for (const message of [{ to: 'help@example.org' }, { to, rawSize: 13000000 }, { to: to + '.net' }]) {
    await worker.email({ rawSize: 0, ...message, setReject: reject }, env)
  }
  assert.equal(reject.mock.callCount(), 3)
})
