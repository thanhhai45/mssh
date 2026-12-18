import React from 'react'
import {createRoot} from 'react-dom/client'
import './style.css'
import App from './App'

const container = document.getElementById('root')

const root = createRoot(container!)

// xterm measures the width of one character once, when a terminal opens, and
// lays out every cell from that. If JetBrains Mono is still loading at that
// moment it measures the fallback font instead, and every line comes out a
// little too wide or too narrow. Waiting for the font first costs a few
// milliseconds — it is bundled with the app, not downloaded. A font that fails
// to load must not keep the app from starting, hence the catch.
document.fonts
    .load('13px "JetBrains Mono Variable"')
    .catch(() => undefined)
    .then(() => {
        root.render(
            <React.StrictMode>
                <App/>
            </React.StrictMode>
        )
    })
