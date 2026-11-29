import { describe, expect, test } from 'vitest'
import { clockSides, defaultTimeControl, describeTimeControl, timeControlsFor } from './clock'
import { resultParts, resultText } from './text'
import type { StateMsg } from './protocol'

const base = {
  type: 'state',
  room: 'ABC234',
  game: 'go',
  fen: '9/9/9/9/9/9/9/9/9 b 0 0',
  turn: 'b',
  ply: 0,
  status: 'playing',
  you: { role: 'player', color: 'b' },
} as const

function withClock(clock: StateMsg['clock'], tc = '1b10x3'): StateMsg {
  return { ...base, tc, clock } as unknown as StateMsg
}

describe('byo-yomi countdown (same rules as hub/clock.go)', () => {
  const byo = (b: { periods: number; in?: boolean }) => ({ period: 10_000, w: { periods: 3 }, b })

  test('main time, then periods', () => {
    const state = withClock({ w: 60_000, b: 60_000, running: 'b', byo: byo({ periods: 3 }) })
    expect(clockSides(state, 0, 40_000).b).toEqual({ ms: 20_000, periods: 3, inPeriod: false })
    // 75 วินาที: เวลาหลักหมด ช่วงแรกหมดไป อยู่ในช่วงที่สอง เหลือ 5 วินาที 2 ช่วง
    expect(clockSides(state, 0, 75_000).b).toEqual({ ms: 5_000, periods: 2, inPeriod: true })
    expect(clockSides(state, 0, 95_000).b).toEqual({ ms: 0, periods: 0, inPeriod: true })
    // ฝั่งที่ไม่ได้เดินไม่เปลี่ยน
    expect(clockSides(state, 0, 75_000).w).toEqual({ ms: 60_000, periods: 3, inPeriod: false })
  })

  test('already inside a period', () => {
    const state = withClock({ w: 0, b: 4_000, running: 'b', byo: byo({ periods: 2, in: true }) })
    expect(clockSides(state, 0, 3_000).b).toEqual({ ms: 1_000, periods: 2, inPeriod: true })
    // เลยช่วงปัจจุบันไป 1 วินาที: เสียหนึ่งช่วง ช่วงใหม่เหลือ 9 วินาที
    expect(clockSides(state, 0, 5_000).b).toEqual({ ms: 9_000, periods: 1, inPeriod: true })
    expect(clockSides(state, 0, 14_000).b).toEqual({ ms: 0, periods: 0, inPeriod: true })
  })

  test('fischer clocks have no periods', () => {
    const state = withClock({ w: 300_000, b: 300_000, running: 'w' }, '5+3')
    expect(clockSides(state, 0, 1_000).w).toEqual({ ms: 299_000 })
  })
})

describe('time options per game', () => {
  test('go uses byo-yomi, neeb is shorter, others unchanged', () => {
    expect(defaultTimeControl('go')).toBe('10b30x3')
    expect(timeControlsFor('go').map((t) => t.value)).toEqual(['5b20x3', '10b30x3', '20b30x5', 'none'])
    expect(defaultTimeControl('neeb')).toBe('5+0')
    expect(defaultTimeControl('chess')).toBe('10+0')
    expect(timeControlsFor('makruk').map((t) => t.value)).toEqual(['5+3', '10+0', '15+10', 'none'])
    for (const game of ['chess', 'makruk', 'checkers', 'neeb', 'go'] as const) {
      expect(timeControlsFor(game).map((t) => t.value)).toContain(defaultTimeControl(game))
    }
  })

  test('descriptions', () => {
    expect(describeTimeControl('10b30x3')).toBe('ฝ่ายละ 10 นาที แล้วตาละ 30 วินาที 3 ช่วง')
    expect(describeTimeControl('5+3')).toBe('ฝ่ายละ 5 นาที เพิ่มตาละ 3 วินาที')
  })
})

test('a chess timeout against a lone king is a draw', () => {
  const state = {
    ...base,
    game: 'chess',
    fen: '4k3/8/8/8/8/8/8/R3K3 w - - 0 1',
    status: 'finished',
    result: '1/2-1/2',
    reason: 'timeout',
    tc: '5+3',
    clock: { w: 0, b: 1000, running: '' },
  } as unknown as StateMsg
  expect(resultParts(state)).toEqual({ headline: 'เสมอ', reason: 'หมดเวลา แต่ฝ่ายที่เหลือเวลามีหมากไม่พอจะรุกจน', outcome: 'draw' })
  expect(resultText(state)).toBe('เสมอเพราะหมดเวลา แต่ฝ่ายที่เหลือเวลามีหมากไม่พอจะรุกจน')
})
