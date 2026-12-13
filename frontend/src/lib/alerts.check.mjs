// Self-check for threshold alerts. Run:
// node --experimental-strip-types frontend/src/lib/alerts.check.mjs
import assert from 'node:assert/strict'
import { evaluateAlerts, DEFAULT_THRESHOLDS, normalizeThresholds, parseThresholds, serializeThresholds } from './alerts.ts'

let passed = 0
const ok = (name, fn) => { fn(); passed++; console.log(`ok  ${name}`) }

const row = (id, value, status = 'ok') => ({
  Sensor: { id, deviceId: 'd', metricKey: id, name: id, unit: '%', source: 'test' },
  Latest: { value, status, reason: '' },
  Stats: { count: 1, min: value, max: value, sum: value },
})

ok('unavailable reading never alerts', () => {
  assert.equal(evaluateAlerts([row('win:cpu:0/load.total', 0, 'unavailable')], 'en').length, 0)
  assert.equal(evaluateAlerts([row('win:cpu:0/load.total', null)], 'en').length, 0)
})

ok('high cpu and memory alert', () => {
  const alerts = evaluateAlerts([row('win:cpu:0/load.total', 97), row('win:mem:0/used.percent', 96)], 'en')
  assert.deepEqual(alerts.map((a) => a.id).sort(), ['cpu', 'mem'])
})

ok('low free space is critical', () => {
  const [a] = evaluateAlerts([row('win:disk:C/free.percent', 3)], 'en')
  assert.equal(a.severity, 'critical')
})

ok('battery only alerts while not charging', () => {
  const off = [row('win:power:0/charge.percent', 10), row('win:power:0/ac.online', 0)]
  const on = [row('win:power:0/charge.percent', 10), row('win:power:0/ac.online', 1)]
  assert.equal(evaluateAlerts(off, 'en').length, 1)
  assert.equal(evaluateAlerts(on, 'en').length, 0)
})

ok('alert text is localized', () => {
  const [en] = evaluateAlerts([row('win:cpu:0/load.total', 97)], 'en')
  const [ja] = evaluateAlerts([row('win:cpu:0/load.total', 97)], 'ja')
  assert.match(en.text, /CPU load/)
  assert.match(ja.text, /CPU 使用率/)
})

ok('output is capped', () => {
  const rows = [
    row('win:cpu:0/load.total', 99), row('win:mem:0/used.percent', 99),
    row('win:disk:C/free.percent', 1), row('win:disk:D/free.percent', 1),
    row('win:power:0/charge.percent', 2), row('win:power:0/ac.online', 0),
    row('win:storage:0/temp.composite', 80),
  ]
  assert.ok(evaluateAlerts(rows, 'en').length <= 4)
})

ok('thresholds are configurable', () => {
  const rows = [row('win:cpu:0/load.total', 90)]
  assert.equal(evaluateAlerts(rows, 'en', { ...DEFAULT_THRESHOLDS, cpu: 85 }).length, 1)
  assert.equal(evaluateAlerts(rows, 'en', { ...DEFAULT_THRESHOLDS, cpu: 95 }).length, 0)
})

ok('custom thresholds accept every key', () => {
  const rows = [
    row('win:mem:0/used.percent', 80), row('win:disk:C/free.percent', 20),
    row('win:power:0/charge.percent', 30), row('win:power:0/ac.online', 0),
    row('win:storage:0/temp.composite', 55),
  ]
  const custom = { cpu: 95, mem: 75, diskFree: 25, battery: 35, temp: 50 }
  const ids = evaluateAlerts(rows, 'en', custom).map((a) => a.id).sort()
  assert.deepEqual(ids, ['mem', 'battery', 'win:disk:C/free.percent', 'win:storage:0/temp.composite'].sort())
})

ok('threshold persistence normalizes bad data', () => {
  assert.deepEqual(parseThresholds(null), DEFAULT_THRESHOLDS)
  assert.deepEqual(parseThresholds('not json'), DEFAULT_THRESHOLDS)
  assert.deepEqual(parseThresholds('{"cpu":"high"}'), DEFAULT_THRESHOLDS)
  const merged = normalizeThresholds({ cpu: 500, temp: -5, mem: 80 })
  assert.equal(merged.cpu, 100)
  assert.equal(merged.temp, 1)
  assert.equal(merged.mem, 80)
  assert.equal(merged.diskFree, DEFAULT_THRESHOLDS.diskFree)
  assert.equal(JSON.parse(serializeThresholds({ cpu: 300 })).cpu, 100)
})

console.log(`\n${passed} checks passed`)
