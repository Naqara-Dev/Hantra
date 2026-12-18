import { mount } from 'svelte'
import { Browser } from '@wailsio/runtime'
import './fonts.css'
import './app.css'
import App from './App.svelte'

// The desktop webview ignores target="_blank", so links to sites (Open site,
// docs) would do nothing. Hand every web link that should leave the app to
// the system browser.
document.addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0) return
  const a = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
  if (!a || a.target !== '_blank') return
  const url = new URL(a.href, location.href)
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return
  e.preventDefault()
  Browser.OpenURL(url.href)
})

mount(App, { target: document.getElementById('app')! })
