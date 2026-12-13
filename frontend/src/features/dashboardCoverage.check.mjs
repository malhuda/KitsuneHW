// Self-check for dashboard coverage status rules. Run:
// node --experimental-strip-types frontend/src/features/dashboardCoverage.check.mjs
import assert from 'node:assert/strict'
import { coverageState, summarizeCoverage } from './dashboardCoverage.ts'

let passed = 0
const ok = (name, fn) => { fn(); passed++; console.log(`ok  ${name}`) }

const row = (deviceId, metricKey, value, status = 'ok') => ({
  Sensor: { id: `${deviceId}/${metricKey}`, deviceId, metricKey, name: metricKey, unit: '%', source: 'test' },
  Latest: { value, status, reason: status === 'ok' ? '' : 'drive unavailable' },
})

ok('all channels live is available', () => {
  assert.deepEqual(coverageState(2, 2), { state: 'available', tone: 'ok' })
})

ok('some channels live is partial', () => {
  assert.deepEqual(coverageState(1, 2), { state: 'partial', tone: 'warn' })
})

ok('declared but dead channels are unavailable, not partial', () => {
  assert.deepEqual(coverageState(0, 2), { state: 'unavailable', tone: 'warn' })
})

ok('no channels at all is unavailable and idle', () => {
  assert.deepEqual(coverageState(0, 0), { state: 'unavailable', tone: 'idle' })
})

ok('duplicate metrics per device count as one channel', () => {
  const list = [
    row('win:cpu:0', 'load', 10),
    row('win:cpu:0', 'load', 90),
    row('win:disk:C', 'free', 20),
    row('win:disk:C', 'free', 20),
  ]
  const s = summarizeCoverage(list)
  assert.equal(s.total, 2, 'load.total + load.coreN and free.percent + free.bytes are one channel each')
  assert.equal(s.ok, 2)
})

ok('one live sample rescues a channel', () => {
  const s = summarizeCoverage([
    row('win:cpu:0', 'load', 0, 'unavailable'),
    row('win:cpu:0', 'load', 12),
  ])
  assert.equal(s.total, 1)
  assert.equal(s.ok, 1)
})

ok('sources and reasons survive summarization', () => {
  const s = summarizeCoverage([row('win:disk:C', 'free', null, 'unavailable')])
  assert.equal(s.source, 'test')
  assert.equal(s.reason, 'drive unavailable')
})

console.log(`\n${passed} checks passed`)
