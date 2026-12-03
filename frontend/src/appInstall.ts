const manifestURL = '/static/pwa/gomar.webmanifest'

export function addStaffManifest(browser: Window) {
  const head = browser.document.head
  if (browser.location.pathname !== '/' || head.querySelector('link[rel="manifest"]')) return
  const manifest = browser.document.createElement('link')
  manifest.rel = 'manifest'
  manifest.href = manifestURL
  head.append(manifest)
}
