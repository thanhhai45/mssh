export const OPEN_PALETTE_EVENT = 'mssh:open-palette'

export function openCommandPalette() {
    window.dispatchEvent(new Event(OPEN_PALETTE_EVENT))
}
