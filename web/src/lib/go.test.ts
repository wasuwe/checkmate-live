import { describe, expect, test } from 'vitest'
import { formatGo, GO_POINTS, GO_START, goGroup, goPass, goPlace, goScore, parseGo } from './go'

// ตำแหน่งเดียวกับ server/internal/game/goban_test.go ผลต้องตรงกัน

describe('go position', () => {
  test('empty start, black to play', () => {
    const pos = parseGo(GO_START)
    expect(pos.stones.size).toBe(0)
    expect(pos.turn).toBe('b')
    expect(formatGo(pos)).toBe(GO_START)
    expect(GO_POINTS).toHaveLength(81)
  })

  test('round trip and bad input', () => {
    const fen = '9/9/9/9/4o4/9/2O6/9/9 b 3 1'
    const pos = parseGo(fen)
    expect(pos.stones.get('e5')).toBe('b')
    expect(pos.stones.get('c3')).toBe('w')
    expect(pos.caps).toEqual({ w: 3, b: 1 })
    expect(formatGo(pos)).toBe(fen)
    for (const bad of ['', '9/9 b', '9/9/9/9/9/9/9/9/8x b', '9/9/9/9/9/9/9/9/9 x']) {
      expect(parseGo(bad).stones.size).toBe(0)
    }
  })

  test('placing alternates turns', () => {
    const after = goPlace(GO_START, 'e5')
    expect(after?.fen).toBe('9/9/9/9/4o4/9/9/9/9 w 0 0')
    expect(goPlace(after!.fen, 'e5')).toBeNull() // มีหมากอยู่แล้ว
    expect(goPlace(after!.fen, 'j5')).toBeNull()
    expect(goPass(after!.fen)).toBe('9/9/9/9/4o4/9/9/9/9 b 0 0')
  })
})

describe('go captures', () => {
  test('single stone and whole groups', () => {
    const one = goPlace('9/9/9/4o4/3oOo3/9/9/9/9 b 0 0', 'e4')
    expect(one?.captured).toEqual(['e5'])
    expect(one?.fen).toBe('9/9/9/4o4/3o1o3/4o4/9/9/9 w 0 1')
    const two = goPlace('9/9/9/9/9/9/9/o8/OOo6 b 0 0', 'b2')
    expect(two?.captured.sort()).toEqual(['a1', 'b1'])
    expect(two?.fen).toBe('9/9/9/9/9/9/9/oo7/2o6 w 0 2')
  })

  test('no suicide, unless the move captures', () => {
    expect(goPlace('9/9/9/9/9/9/9/o8/1o7 w 0 0', 'a1')).toBeNull()
    // a1 ปิดลมหายใจสุดท้ายของดำทั้ง a2 และ b1
    expect(goPlace('9/9/9/9/9/9/O8/oO7/1oO6 w 0 0', 'a1')?.captured.sort()).toEqual(['a2', 'b1'])
  })

  test('group liberties', () => {
    const { stones } = parseGo('9/9/9/9/9/9/9/o8/OOo6 b 0 0')
    expect(goGroup(stones, 'a1')).toEqual({ points: ['a1', 'b1'], liberties: 1 })
  })
})

describe('go score', () => {
  test('area with komi', () => {
    const s = goScore('9/9/9/9/9/OOOOOOOOO/ooooooooo/9/9 b 0 0')
    expect(s.black).toBe(27)
    expect(s.white).toBe(54 + 7.5)
    expect(s.territory.get('a1')).toBe('b')
    expect(s.territory.get('i9')).toBe('w')
  })

  test('points touching both colours belong to nobody', () => {
    const s = goScore('9/9/9/9/4o4/9/4O4/9/9 b 0 0')
    expect(s.black).toBe(1)
    expect(s.white).toBe(1 + 7.5)
    expect(s.territory.size).toBe(0)
  })
})

describe('go texts', () => {
  const base = {
    type: 'state',
    room: 'ABC234',
    game: 'go',
    ply: 2,
    tc: '10+0',
    clock: { w: 0, b: 0, running: '' },
  } as const

  test('status during play mentions a pass', async () => {
    const { statusText, goLiveText } = await import('./text')
    const state = {
      ...base,
      status: 'playing',
      fen: '9/9/9/9/4o4/9/9/9/9 b 0 0',
      turn: 'b',
      lastMove: { from: 'pass', to: 'pass' },
      you: { role: 'player', color: 'b' },
    } as unknown as Parameters<typeof statusText>[0]
    expect(statusText(state)).toBe('คู่แข่งผ่าน ตาคุณวาง')
    expect(goLiveText(state)).toBe('ถ้านับตอนนี้ ดำ 81 ขาว 7.5')
  })

  test('result by score gives both totals and the margin', async () => {
    const { resultParts, resultText } = await import('./text')
    const state = {
      ...base,
      status: 'finished',
      fen: '9/9/9/9/9/OOOOOOOOO/ooooooooo/9/9 b 0 0',
      turn: 'b',
      result: '1-0',
      reason: 'score',
      you: { role: 'player', color: 'b' },
    } as unknown as Parameters<typeof resultParts>[0]
    expect(resultParts(state)).toEqual({
      headline: 'คุณแพ้',
      reason: 'ดำ 27 ขาว 61.5 (รวมโคมิแล้ว) ต่างกัน 34.5 แต้ม',
      outcome: 'loss',
    })
    expect(resultText(state)).toBe('คุณแพ้ นับพื้นที่ได้น้อยกว่า 34.5 แต้ม')
  })
})

describe('go scoring phase', () => {
  test('dead stones are lifted before counting', () => {
    // เหมือน TestGoDeadStonesAreRemovedBeforeCounting ของเซิร์ฟเวอร์
    const fen = '9/9/9/9/OOOOOOOOO/ooooooooo/9/1O7/9 b 0 0'
    // ไม่ยกออก: เขตล่างแตะหมากขาว b2 จึงไม่เป็นของใคร ดำได้แค่หมาก 9 เม็ด
    expect(goScore(fen).black).toBe(9)
    const s = goScore(fen, ['b2'])
    expect(s.black).toBe(36)
    expect(s.white).toBe(45 + 7.5)
    expect(s.territory.get('b2')).toBe('b')
  })

  test('status and count while choosing dead stones', async () => {
    const { statusText, goLiveText } = await import('./text')
    const make = (accepted: ('w' | 'b')[], color: '' | 'w' | 'b') =>
      ({
        type: 'state',
        room: 'ABC234',
        game: 'go',
        ply: 9,
        tc: '10+0',
        clock: { w: 0, b: 0, running: '' },
        status: 'playing',
        fen: '9/9/9/9/OOOOOOOOO/ooooooooo/9/1O7/9 b 0 0',
        turn: 'b',
        scoring: { dead: ['b2'], accepted },
        you: { role: color ? 'player' : 'spectator', color },
      }) as unknown as Parameters<typeof statusText>[0]
    expect(statusText(make([], 'b'))).toBe('กดหมากที่ตายแล้วยืนยันผล')
    expect(statusText(make(['b'], 'b'))).toBe('รอคู่แข่งยืนยันผล')
    expect(statusText(make(['w'], 'b'))).toBe('คู่แข่งยืนยันผลแล้ว')
    expect(statusText(make([], ''))).toBe('กำลังนับ ผู้เล่นกำลังเลือกหมากที่ตาย')
    expect(goLiveText(make([], 'b'))).toBe('นับได้ ดำ 36 ขาว 52.5')
  })
})
