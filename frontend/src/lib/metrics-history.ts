import {useEffect, useState} from 'react'

import {api, errorMessage, type DiskForecast, type MetricsPoint} from '@/lib/api'

const HISTORY_EVERY_MS = 60_000
const FORECAST_EVERY_MS = 10 * 60_000

export type MetricsHistory = {
    points: MetricsPoint[] | null
    error: string | null
}

export function useMetricsHistory(connectionId: string | undefined, minutes: number | null): MetricsHistory {
    const [result, setResult] = useState<MetricsHistory>({points: null, error: null})

    useEffect(() => {
        if (!connectionId || minutes == null) return
        let cancelled = false

        async function load(id: string, range: number) {
            try {
                const points = await api.metricsHistory(id, range)
                if (!cancelled) setResult({points, error: null})
            } catch (error) {
                if (!cancelled) setResult((previous) => ({...previous, error: errorMessage(error)}))
            }
        }

        void load(connectionId, minutes)
        const timer = setInterval(() => void load(connectionId, minutes), HISTORY_EVERY_MS)
        return () => {
            cancelled = true
            clearInterval(timer)
            setResult({points: null, error: null})
        }
    }, [connectionId, minutes])

    return result
}

export function useDiskForecast(connectionId: string | undefined, enabled: boolean): DiskForecast | null {
    const [forecast, setForecast] = useState<DiskForecast | null>(null)

    useEffect(() => {
        if (!connectionId || !enabled) return
        let cancelled = false

        async function load(id: string) {
            try {
                const next = await api.diskForecast(id)
                if (!cancelled) setForecast(next)
            } catch {
                if (!cancelled) setForecast(null)
            }
        }

        void load(connectionId)
        const timer = setInterval(() => void load(connectionId), FORECAST_EVERY_MS)
        return () => {
            cancelled = true
            clearInterval(timer)
            setForecast(null)
        }
    }, [connectionId, enabled])

    return forecast
}
