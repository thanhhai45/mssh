import {useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode} from 'react'

import {cn} from '@/lib/utils'

const KEY_STEP = 16

type Limits = {
    initial: number
    min: number
    keep: number
}

function readWidth(storageKey: string, {initial, min}: Limits): number {
    const saved = Number(localStorage.getItem(storageKey))
    return Number.isFinite(saved) && saved >= min ? saved : initial
}

export function ResizableSide({storageKey, label, initial, min, keep, children}: Limits & {
    storageKey: string
    label: string
    children: ReactNode
}) {
    const box = useRef<HTMLDivElement>(null)
    const drag = useRef<{x: number; width: number} | null>(null)
    const [width, setWidth] = useState(() => readWidth(storageKey, {initial, min, keep}))
    const [dragging, setDragging] = useState(false)

    function clamp(wanted: number): number {
        const available = box.current?.parentElement?.clientWidth ?? Number.POSITIVE_INFINITY
        return Math.round(Math.max(min, Math.min(wanted, available - keep)))
    }

    function shownWidth(): number {
        return box.current?.offsetWidth ?? width
    }

    function save(next: number) {
        setWidth(next)
        localStorage.setItem(storageKey, String(next))
    }

    function handlePointerDown(event: PointerEvent<HTMLDivElement>) {
        if (event.button !== 0) return
        event.currentTarget.setPointerCapture(event.pointerId)
        drag.current = {x: event.clientX, width: shownWidth()}
        setDragging(true)
    }

    function handlePointerMove(event: PointerEvent<HTMLDivElement>) {
        if (!drag.current) return
        setWidth(clamp(drag.current.width + drag.current.x - event.clientX))
    }

    function endDrag(event: PointerEvent<HTMLDivElement>) {
        const from = drag.current
        if (!from) return
        drag.current = null
        setDragging(false)
        if (event.clientX !== from.x) save(shownWidth())
    }

    function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
        event.preventDefault()
        save(clamp(shownWidth() + (event.key === 'ArrowLeft' ? KEY_STEP : -KEY_STEP)))
    }

    return (
        <div
            ref={box}
            className="relative flex min-h-0 shrink-0"
            style={{width: `clamp(${min}px, ${width}px, max(${min}px, 100% - ${keep}px))`}}
        >
            <div
                role="separator"
                aria-orientation="vertical"
                aria-label={label}
                aria-valuenow={width}
                aria-valuemin={min}
                tabIndex={0}
                title="Drag to resize · double-click to reset"
                className={cn(
                    'absolute inset-y-0 -left-1 z-10 w-2 cursor-col-resize touch-none select-none outline-hidden',
                    'after:absolute after:inset-y-0 after:left-[3px] after:w-0.5 after:transition-colors hover:after:bg-primary/60 focus-visible:after:bg-primary',
                    dragging && 'after:bg-primary',
                )}
                onPointerDown={handlePointerDown}
                onPointerMove={handlePointerMove}
                onPointerUp={endDrag}
                onLostPointerCapture={endDrag}
                onDoubleClick={() => save(clamp(initial))}
                onKeyDown={handleKeyDown}
            />
            {children}
        </div>
    )
}
