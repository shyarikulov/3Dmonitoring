/** @type {import('tailwindcss').Config} */
const v = (name) => `rgb(var(--${name}) / <alpha-value>)`
// glass surfaces: the token's own base alpha multiplied by any opacity modifier
const va = (name) => `rgb(var(--${name}) / calc(<alpha-value> * var(--${name}-a)))`
export default {
  darkMode: 'class',
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        bg: v('bg'), panel: va('panel'), panel2: va('panel2'), line: va('border'),
        fg: v('text'), muted: v('muted'), accent: v('accent'), accent2: v('accent2'),
        ok: v('ok'), warn: v('warn'), bad: v('bad'), solid: v('solid'),
      },
      fontFamily: {
        sans: ['Inter', 'Segoe UI', 'system-ui', '-apple-system', 'Roboto', 'sans-serif'],
        mono: ['JetBrains Mono', 'Cascadia Code', 'Consolas', 'monospace'],
      },
    },
  },
  plugins: [],
}
