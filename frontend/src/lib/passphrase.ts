import {errorMessage, TOO_SOON, WRONG_KEY} from '@/lib/api'

export const MIN_PASSPHRASE_LENGTH = 12

export const PASSPHRASE_HINT = 'Four or five random words are easy to remember and hard to guess.'

export function passphraseProblem(passphrase: string): string | null {
    const characters = Array.from(passphrase.toLowerCase())
    if (characters.length < MIN_PASSPHRASE_LENGTH) {
        return `Use at least ${MIN_PASSPHRASE_LENGTH} characters.`
    }
    if (new Set(characters).size === 1) return 'One character repeated is too easy to guess.'
    if (isRun(characters)) return 'A run like 123456789012 or abcdefghijkl is too easy to guess.'
    return null
}

function stepBetween(from: string, to: string): number {
    if (/\d/.test(from) && /\d/.test(to)) {
        const forward = (Number(to) - Number(from) + 10) % 10
        return forward === 9 ? -1 : forward
    }
    return (to.codePointAt(0) ?? 0) - (from.codePointAt(0) ?? 0)
}

function isRun(characters: string[]): boolean {
    const step = stepBetween(characters[0], characters[1])
    if (step !== 1 && step !== -1) return false
    for (let index = 2; index < characters.length; index++) {
        if (stepBetween(characters[index - 1], characters[index]) !== step) return false
    }
    return true
}

export function passphraseError(err: unknown): string {
    const message = errorMessage(err)
    if (message.includes(WRONG_KEY)) return 'That passphrase is not right.'
    if (message.includes(TOO_SOON)) return 'Too many wrong tries. Wait a little, then try again.'
    return message
}
