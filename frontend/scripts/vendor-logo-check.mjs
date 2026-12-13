// Run with Node 22: node --experimental-strip-types frontend/scripts/vendor-logo-check.mjs
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { artwork, boardArtwork, osArtwork, matchArtwork, matchBoardArtwork, matchOSArtwork } from '../src/lib/vendorArtwork.ts'

const cases = [
  ['AMD Ryzen Threadripper PRO 7995WX', 'AMD Threadripper'],
  ['AMD Ryzen 5 5600G with Radeon Graphics', 'AMD Ryzen'], ['AMD EPYC 7763', 'AMD EPYC'],
  ['AMD Athlon 3000G with Radeon Vega Graphics', 'AMD Athlon'],
  ['Radeon (TM) RX Vega 64', 'AMD Radeon RX Vega'], ['AMD Radeon RX 7900 XTX', 'AMD Radeon'],
  ['AMD Radeon Vega 8 Graphics', 'AMD Radeon'], ['AMD Phenom II', 'AMD'],
  ['GeForce RTX 4090', 'NVIDIA'], ['NVIDIA Quadro RTX 6000', 'NVIDIA'], ['Tesla T4', 'NVIDIA'],
  ['Intel(R) Graphics', 'Intel'], ['Intel(R) Atom(TM) x5-Z8350', 'Intel Atom'],
  ['Intel Celeron N4020', 'Intel Celeron'], ['Intel Pentium Gold G6400', 'Intel Pentium'],
  ['Intel Core Duo T2300', 'Intel Core'], ['Intel(R) Xeon(R) Platinum 8380', 'Intel Xeon'],
  ...[3,5,7,9].map(n => [`12th Gen Intel(R) Core(TM) i${n}-12345`, `Intel Core i${n}`]),
  ...[3,5,7].map(n => [`Intel® Core™ ${n} processor`, `Intel Core ${n}`]),
  ...[5,7,9].map(n => [`Intel(R) Core(TM) Ultra ${n} 155H`, `Intel Core Ultra ${n}`]),
  ['Qualcomm Snapdragon 8cx', 'Snapdragon'], ['Qualcomm QCS6490', 'Qualcomm'], ['ARM Cortex-A78', 'Arm'],
  ['Demo CPU 4C/8T', undefined], ['8-Core Processor', undefined],
]
for (const [model, label] of cases) assert.equal(matchArtwork(model)?.label, label, model)
const boards = [
  ['Micro-Star International Co., Ltd.', 'MSI'], ['Super Micro Computer, Inc.', 'Supermicro'],
  ['LENOVO', 'Lenovo'], ['ASRock Rack', 'ASRock'], ['ASUSTeK COMPUTER INC.', 'ASUS'],
  ['Arktek', 'Arktek'], ['BIOSTAR Group', 'BIOSTAR'], ['Digital Alliance', 'Digital Alliance'],
  ['Elitegroup Computer Systems', 'ECS'], ['GALAX', 'GALAX'], ['Gigabyte Technology Co., Ltd.', 'Gigabyte'],
  ['MAXSUN', 'MAXSUN'], ['NZXT', 'NZXT'], ['Venom RX', 'VenomRX'],
]
for (const [manufacturer, label] of boards) assert.equal(matchBoardArtwork('B650', manufacturer)?.label, label, manufacturer)
assert.equal(matchBoardArtwork('ASRock B650', 'Micro-Star International')?.label, 'MSI')
assert.equal(matchBoardArtwork('ASUS PRIME B650')?.label, 'ASUS')
assert.equal(matchBoardArtwork('Intel B760', 'Default string'), undefined)
assert.equal(matchArtwork('GALAX GeForce RTX 4090')?.label, 'NVIDIA')
const osCases = [['Windows 11', 'Windows'], ['Ubuntu 24.04 LTS', 'Ubuntu'], ['Fedora Linux', 'Fedora'], ['Arch Linux', 'Arch Linux'], ['Manjaro Linux', 'Manjaro'], ['EndeavourOS', 'EndeavourOS'], ['Garuda Linux', 'Linux'], ['macOS 15', 'Apple'], ['Darwin', 'Apple'], ['Linux', 'Linux']]
for (const [name, label] of osCases) assert.equal(matchOSArtwork(name)?.label, label, name)
for (const {file} of [...artwork, ...boardArtwork, ...osArtwork]) {
  const data = readFileSync(new URL(`../public/vendor/${file}`, import.meta.url))
  if (file.endsWith('.svg')) assert.match(data.toString(), /<svg\b/i, file)
  else if (file.endsWith('.webp')) {
    assert.equal(data.toString('ascii', 0, 4), 'RIFF', file)
    assert.equal(data.toString('ascii', 8, 12), 'WEBP', file)
  } else assert.ok(file.endsWith('.jpg') ? data.readUInt16BE() === 0xffd8 : data.subarray(0,8).toString('hex') === '89504e470d0a1a0a', file)
}
console.log(`${cases.length} CPU/GPU model cases, ${boards.length} motherboard vendors and ${artwork.length + boardArtwork.length} assets verified`)
