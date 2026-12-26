import {useEffect} from 'react'

import {useTheme} from '@/components/theme-provider'
import {useSettings} from '@/lib/settings-store'
import {applyTerminalSettings} from '@/lib/terminal-session'
import {terminalTheme} from '@/lib/terminal-themes'

/**
 * Pushes settings into the terminal store whenever they change.
 *
 * It renders nothing. Terminals live outside React, so something has to carry
 * changes across that line, and a component is the only thing that can watch
 * React state. Keeping it separate leaves SettingsProvider unaware that
 * terminals exist at all.
 */
export function TerminalSettingsSync() {
    const {settings} = useSettings()
    // 'auto' follows the app, so the app switching is a change to carry over too.
    const {resolvedTheme} = useTheme()

    useEffect(() => {
        const theme = terminalTheme(settings['terminal.theme'], resolvedTheme)

        applyTerminalSettings({
            fontFamily: settings['terminal.fontFamily'],
            fontSize: Number(settings['terminal.fontSize']),
            lineHeight: Number(settings['terminal.lineHeight']),
            cursorStyle: settings['terminal.cursorStyle'] as 'block' | 'underline' | 'bar',
            theme,
        })

        const root = document.documentElement.style
        root.setProperty('--terminal-background', theme.background ?? '#000000')
        root.setProperty('--terminal-foreground', theme.foreground ?? '#ffffff')
        root.setProperty('--terminal-warn', theme.yellow ?? '#d29922')
        root.setProperty('--terminal-bad', theme.brightRed ?? theme.red ?? '#ff7b72')
    }, [settings, resolvedTheme])

    return null
}
