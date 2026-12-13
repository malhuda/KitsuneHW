import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const css = readFileSync(new URL('../src/styles/app.css', import.meta.url), 'utf8')
function luminance(hex) {
  const rgb = (hex.length === 3 ? [...hex].map(v => v + v).join('') : hex).match(/../g).map(v => parseInt(v, 16) / 255)
  const [r,g,b] = rgb.map(v => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)
  return 0.2126*r + 0.7152*g + 0.0722*b
}
const colorTokens = (block) => Object.fromEntries([...block.matchAll(/--color-([\w-]+):\s*#([\da-f]+)/gi)].map(m => [m[1], luminance(m[2])]))
const blocks = {
  light: css.split('@theme')[1].split('}')[0],
  dark: css.split(/:root\{/)[1].split('}')[0],
}
for (const [theme, block] of Object.entries(blocks)) {
  test(`${theme}: text and status tokens meet AA on workspace surfaces`, () => {
    const colors = colorTokens(block)
    for (const fg of ['fg','muted','accent','ok','warn','critical']) for (const bg of ['bg','surface','elevated']) {
      const a = colors[fg], b = colors[bg]
      assert.ok(a !== undefined && b !== undefined, `${theme} missing token ${fg}/${bg}`)
      assert.ok((Math.max(a,b)+0.05)/(Math.min(a,b)+0.05) >= 4.5, `${theme}: ${fg} on ${bg}`)
    }
  })
}
