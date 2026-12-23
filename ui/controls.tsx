import { mountSurfaces } from './surfaces'
import { RangeSlider } from '@/components/liquid-glass/controls/RangeSlider'
import { createRoot, type Root } from 'react-dom/client'
import { useLayoutEffect, useRef, useSyncExternalStore, type ReactNode } from 'react'
import { GlassButton, GlassLayer, GlassTabs } from '@/components/liquid-glass'

const controls = new WeakMap<HTMLElement, Root>()
function render(node: HTMLElement, component: ReactNode) {
  let root = controls.get(node)
  if (!root) {
    root = createRoot(node)
    controls.set(node, root)
  }
  root.render(component)
}

type Options = { label: string; value: string }[]
const narrow = matchMedia('(max-width: 465px)')
function subscribeWidth(change: () => void) {
  narrow.addEventListener('change', change)
  return () => narrow.removeEventListener('change', change)
}
function SourceTabs({
  options,
  value,
  change,
  label,
}: {
  options: Options
  value: string
  change: (s: string) => void
  label: string
}) {
  const scroller = useRef<HTMLDivElement>(null)
  const compact = useSyncExternalStore(subscribeWidth, () => narrow.matches)
  useLayoutEffect(() => {
    const node = scroller.current
    if (!node) return
    const reveal = () => {
      const tab = node.querySelector<HTMLElement>('[aria-checked=true]')
      if (!tab) return
      const box = node.getBoundingClientRect(),
        item = tab.getBoundingClientRect()
      if (item.left < box.left || item.right > box.right)
        node.scrollLeft += item.left - box.left + (item.width - box.width) / 2
    }
    reveal()
    const observer = new ResizeObserver(reveal)
    observer.observe(node)
    return () => observer.disconnect()
  }, [value, options, compact])
  return (
    <div
      data-glass-host=""
      className="source-glass relative isolate rounded-full min-w-0 max-w-full bg-white/60 dark:bg-neutral-900/65"
    >
      <GlassLayer material="clear" swell={false} backdrop=".hero, .category-filters" />
      <div className="source-scroller" ref={scroller}>
        <GlassTabs
          aria-label={label}
          size="md"
          options={
            compact
              ? options.map(({ label, value }) => ({
                  value,
                  label: label.replace(/音乐$/, ''),
                  'aria-label': label,
                }))
              : options
          }
          value={value}
          onValueChange={change}
          className="!bg-transparent dark:!bg-transparent [&_[aria-checked=false]]:text-neutral-700 dark:[&_[aria-checked=false]]:text-neutral-200 dark:[&_[aria-checked=true]]:text-neutral-900"
          highlightClassName="bg-white/80 shadow-sm"
        />
      </div>
    </div>
  )
}
const glass = {
  mountSurfaces,
  seek(node: HTMLElement, audio: HTMLAudioElement, duration: number) {
    node.inert = !duration
    render(
      node,
      <RangeSlider
        label="播放进度"
        value={audio.currentTime || 0}
        max={duration || 1}
        step={0.1}
        onChange={(value) => {
          if (duration) audio.currentTime = value
        }}
        size="sm"
        color="#eb5934"
        showValue={false}
      />,
    )
  },
  volume(node: HTMLElement, audio: HTMLAudioElement) {
    render(
      node,
      <RangeSlider
        label="音量"
        value={audio.muted ? 0 : audio.volume}
        max={1}
        step={0.01}
        onChange={(value) => {
          audio.volume = value
          audio.muted = false
        }}
        size="sm"
        color="#eb5934"
        showValue={false}
      />,
    )
  },
  tabs(node: HTMLElement, options: Options, value: string, change: (s: string) => void, label: string) {
    render(node, <SourceTabs {...{ options, value, change, label }} />)
  },
  manage(node: HTMLElement, open: () => void) {
    render(
      node,
      <GlassButton
        size="md"
        aria-label="管理音源"
        title="管理音源"
        aria-haspopup="dialog"
        onClick={open}
        className="w-10 !px-0"
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth={2.5}
          strokeLinecap="round"
          aria-hidden="true"
        >
          <path d="M12 4v16M4 12h16" />
        </svg>
      </GlassButton>,
    )
  },
  search(node: HTMLElement, label: string, run: () => void) {
    render(
      node,
      <GlassButton size="md" material="tinted" className="bg-[#d84120] text-white" onClick={run}>
        {label}
      </GlassButton>,
    )
  },
}
Object.assign(window, { musicGlass: glass })
