import { createPortal } from 'react-dom'
import { createRoot } from 'react-dom/client'
import { GlassLayer, type GlassLayerProps } from '@/components/liquid-glass'

// Keep the native controls, their event handlers and keyboard focus. Each toolbar
// shares a layer. A single React root owns the layers on the visible controls.
const surfaces = {
  bar: { material: 'clear', tint: 0.66, swell: false, except: 'main, footer, dialog, #toast' },
  search: {
    material: 'clear',
    tint: 0.84,
    blur: 6,
    swell: false,
    backdrop: '.hero',
    except: '#search,.source-strip',
  },
  player: {
    material: 'clear',
    tint: 0.84,
    blur: 14,
    swell: false,
    except: 'footer, dialog, #toast, .matrix',
  },
  // These surfaces can overlap buttons on another plane (player over the
  // track list, modal over the page). Keep their rims independent.
  group: { material: 'tinted', swell: false },
  modal: { material: 'tinted', swell: false },
  button: { material: 'tinted', pull: false },
} satisfies Record<string, GlassLayerProps>
type Kind = keyof typeof surfaces
const groups: [string, Kind][] = [
  ['nav, .tools, .tabs, .picks .select', 'bar'],
  ['#search', 'search'],
  ['.player', 'player'],
  ['dialog button', 'modal'],
  ['.row-actions, .file-tools label, .file-tools .select', 'group'],
  [
    '.tabs [aria-pressed="true"],nav [aria-current="page"],.player button,.collection > button,.load-more,.directory button,.file-tools button,.empty button,#back,#playlist-pages button',
    'button',
  ],
]
const selector = groups.map(([match]) => match).join(',')
type Entry = { id: number; kind: Kind; layer: HTMLElement }

export function mountSurfaces() {
  const root = createRoot(document.createDocumentFragment())
  const layers = new Map<HTMLElement, Entry>()
  const visible = new Set<HTMLElement>()
  let serial = 0
  function paint() {
    root.render(
      [...visible].map((node) => {
        const entry = layers.get(node)!
        return createPortal(
          <GlassLayer {...surfaces[entry.kind]} trigger="[data-liquid]" />,
          entry.layer,
          entry.id,
        )
      }),
    )
  }
  const viewport = new IntersectionObserver(
    (records) => {
      for (const { target, isIntersecting } of records) {
        const node = target as HTMLElement
        if (isIntersecting && layers.has(node)) visible.add(node)
        else visible.delete(node)
      }
      paint()
    },
    { rootMargin: '90px' },
  )
  function remove(node: HTMLElement) {
    const entry = layers.get(node)
    if (!entry) return
    viewport.unobserve(node)
    layers.delete(node)
    entry.layer.remove()
    delete node.dataset.liquid
    if (visible.delete(node)) paint()
  }
  function sync(node: HTMLElement) {
    const existing = layers.get(node)
    if (existing && node.isConnected && node.matches(selector)) {
      // A busy label or a new playback icon may replace the button contents.
      if (existing.layer.parentNode !== node) node.prepend(existing.layer)
      return
    }
    if (existing) remove(node)
    if (!node.isConnected || node.closest('[data-glass-host],.source-slot')) return
    const kind = groups.find(([match]) => node.matches(match))?.[1]
    if (!kind) return
    const layer = document.createElement('span')
    layer.className = 'liquid-layer'
    layer.setAttribute('aria-hidden', 'true')
    layer.setAttribute('data-glass-host', '')
    node.dataset.liquid = kind
    node.prepend(layer)
    layers.set(node, { id: ++serial, kind, layer })
    viewport.observe(node)
  }
  function visit(node: HTMLElement) {
    if (node.matches(selector)) sync(node)
    node.querySelectorAll<HTMLElement>(selector).forEach(sync)
  }
  visit(document.body)
  // Update only controls affected by a view change, including paginated results.
  new MutationObserver((records) => {
    for (const record of records) {
      const target = record.target as HTMLElement
      if (record.type === 'attributes' || layers.has(target)) sync(target)
      for (const child of record.removedNodes) {
        if (!(child instanceof HTMLElement) || child.isConnected) continue
        remove(child)
        child.querySelectorAll<HTMLElement>('[data-liquid]').forEach(remove)
      }
      for (const child of record.addedNodes) {
        if (child instanceof HTMLElement && child.isConnected && !child.closest('[data-glass-host]'))
          visit(child)
      }
    }
  }).observe(document.body, {
    childList: true,
    subtree: true,
    attributeFilter: ['aria-pressed', 'aria-current'],
  })
}
