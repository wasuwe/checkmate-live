// โกะ (หมากล้อม) 9×9 ฝั่งหน้าเว็บ: อ่านตำแหน่ง แสดงผลล่วงหน้าตอนวาง และนับพื้นที่ไว้แสดงผล
// กติกาจริงอยู่ที่เซิร์ฟเวอร์ (server/internal/game/goban.go) ซึ่งส่งจุดที่วางได้มากับ state.legal.place
//
// FEN: "<กระดาน> <ฝ่ายที่ถึงตา> <ขาวกินได้> <ดำกินได้>" กระดานเรียงจากแถว 9 ลงมาแถว 1 คั่นด้วย /
// ตัวเลขคือจุดว่างติดกัน O = หมากขาว o = หมากดำ การวางส่ง from = to = จุด การผ่านส่ง from = to = "pass"

import type { Color } from './protocol'

export const GO_SIZE = 9
/** แต้มชดเชยของฝ่ายขาว (ต้องตรงกับ goKomi ของเซิร์ฟเวอร์) */
export const GO_KOMI = 7.5
export const GO_PASS = 'pass'
export const GO_START = '9/9/9/9/9/9/9/9/9 b 0 0'
/** จุดดาวของกระดาน 9×9 */
export const GO_STARS = ['c3', 'g3', 'e5', 'c7', 'g7']

export interface GoPosition {
  stones: Map<string, Color>
  turn: Color
  /** จำนวนเม็ดที่แต่ละฝ่ายกินได้ */
  caps: Record<Color, number>
}

export function goPointName(file: number, rank: number): string {
  return String.fromCharCode(97 + file) + String(rank + 1)
}

/** จุดทั้ง 81 จุด เรียงจาก a1 */
export const GO_POINTS: string[] = Array.from({ length: GO_SIZE * GO_SIZE }, (_, i) =>
  goPointName(i % GO_SIZE, Math.floor(i / GO_SIZE)),
)

export function isGoPoint(s: string): boolean {
  return /^[a-i][1-9]$/.test(s)
}

function coords(p: string): [number, number] {
  return [p.charCodeAt(0) - 97, Number(p[1]) - 1]
}

export function goNeighbors(p: string): string[] {
  const [f, r] = coords(p)
  const out: string[] = []
  if (r > 0) out.push(goPointName(f, r - 1))
  if (r < GO_SIZE - 1) out.push(goPointName(f, r + 1))
  if (f > 0) out.push(goPointName(f - 1, r))
  if (f < GO_SIZE - 1) out.push(goPointName(f + 1, r))
  return out
}

/** อ่านตำแหน่ง ถ้าอ่านไม่ได้คืนกระดานว่างที่ดำถึงตา */
export function parseGo(fen: string): GoPosition {
  const empty: GoPosition = { stones: new Map(), turn: 'b', caps: { w: 0, b: 0 } }
  const [board, turn, w, b] = fen.trim().split(/\s+/)
  const rows = board?.split('/') ?? []
  if (rows.length !== GO_SIZE || (turn !== 'w' && turn !== 'b')) return empty
  const stones = new Map<string, Color>()
  for (let i = 0; i < GO_SIZE; i++) {
    const rank = GO_SIZE - 1 - i
    let file = 0
    for (const ch of rows[i]) {
      if (ch >= '1' && ch <= '9') file += Number(ch)
      else if ((ch === 'O' || ch === 'o') && file < GO_SIZE) stones.set(goPointName(file++, rank), ch === 'O' ? 'w' : 'b')
      else return empty
    }
    if (file !== GO_SIZE) return empty
  }
  return { stones, turn, caps: { w: Number(w) || 0, b: Number(b) || 0 } }
}

export function formatGo(pos: GoPosition): string {
  const rows: string[] = []
  for (let rank = GO_SIZE - 1; rank >= 0; rank--) {
    let row = ''
    let gap = 0
    for (let file = 0; file < GO_SIZE; file++) {
      const stone = pos.stones.get(goPointName(file, rank))
      if (!stone) {
        gap++
        continue
      }
      if (gap) row += String(gap)
      gap = 0
      row += stone === 'w' ? 'O' : 'o'
    }
    rows.push(gap ? row + String(gap) : row)
  }
  return `${rows.join('/')} ${pos.turn} ${pos.caps.w} ${pos.caps.b}`
}

/** หมากทุกเม็ดในกลุ่มเดียวกับเม็ดที่จุด `start` และจำนวนลมหายใจของกลุ่ม */
export function goGroup(stones: Map<string, Color>, start: string): { points: string[]; liberties: number } {
  const color = stones.get(start)
  const seen = new Set([start])
  const libs = new Set<string>()
  const stack = [start]
  const points: string[] = []
  while (stack.length) {
    const at = stack.pop()!
    points.push(at)
    for (const n of goNeighbors(at)) {
      const c = stones.get(n)
      if (!c) libs.add(n)
      else if (c === color && !seen.has(n)) {
        seen.add(n)
        stack.push(n)
      }
    }
  }
  return { points, liberties: libs.size }
}

/**
 * วางหมากของฝ่ายที่ถึงตาที่จุด `point` คืนตำแหน่งหลังวางและจุดของหมากที่ถูกกิน
 * หรือ null ถ้าวางไม่ได้ (มีหมากอยู่แล้ว หรือฆ่าตัวตาย) กฎโคดูจากรายการที่เซิร์ฟเวอร์ส่งมา
 */
export function goPlace(fen: string, point: string): { fen: string; captured: string[] } | null {
  const pos = parseGo(fen)
  if (!isGoPoint(point) || pos.stones.has(point)) return null
  const mover = pos.turn
  const enemy: Color = mover === 'w' ? 'b' : 'w'
  const stones = new Map(pos.stones)
  stones.set(point, mover)
  const captured: string[] = []
  for (const n of goNeighbors(point)) {
    if (stones.get(n) !== enemy) continue
    const group = goGroup(stones, n)
    if (group.liberties === 0) {
      for (const p of group.points) {
        stones.delete(p)
        captured.push(p)
      }
    }
  }
  if (goGroup(stones, point).liberties === 0) return null
  const caps = { ...pos.caps, [mover]: pos.caps[mover] + captured.length }
  return { fen: formatGo({ stones, turn: enemy, caps }), captured }
}

/** ตำแหน่งหลังผ่าน: แค่เปลี่ยนฝ่ายที่ถึงตา */
export function goPass(fen: string): string {
  const pos = parseGo(fen)
  return formatGo({ ...pos, turn: pos.turn === 'w' ? 'b' : 'w' })
}

export interface GoScore {
  /** พื้นที่ของดำ และของขาวรวมโคมิแล้ว */
  black: number
  white: number
  /** เจ้าของจุดว่างแต่ละจุด (จุดที่ไม่อยู่ในนี้ไม่เป็นของใคร) */
  territory: Map<string, Color>
}

/**
 * นับพื้นที่แบบเดียวกับเซิร์ฟเวอร์: หมากบนกระดาน + จุดว่างที่ล้อมไว้ฝ่ายเดียว ฝ่ายขาวบวกโคมิ
 * `dead` คือหมากที่ถูกเลือกว่าตายในช่วงนับ ถูกยกออกก่อนนับ (จุดนั้นกลายเป็นพื้นที่ของฝ่ายที่ล้อม)
 */
export function goScore(fen: string, dead: string[] = []): GoScore {
  const { stones } = parseGo(fen)
  for (const p of dead) stones.delete(p)
  const territory = new Map<string, Color>()
  const count: Record<Color, number> = { w: 0, b: 0 }
  for (const c of stones.values()) count[c]++
  const seen = new Set<string>()
  for (const start of GO_POINTS) {
    if (stones.has(start) || seen.has(start)) continue
    const region: string[] = []
    const touches = new Set<Color>()
    const stack = [start]
    seen.add(start)
    while (stack.length) {
      const at = stack.pop()!
      region.push(at)
      for (const n of goNeighbors(at)) {
        const c = stones.get(n)
        if (c) touches.add(c)
        else if (!seen.has(n)) {
          seen.add(n)
          stack.push(n)
        }
      }
    }
    if (touches.size === 1) {
      const owner = [...touches][0]
      count[owner] += region.length
      for (const p of region) territory.set(p, owner)
    }
  }
  return { black: count.b, white: count.w + GO_KOMI, territory }
}

/** ตัวเลขแต้มแบบอ่านง่าย: 7.5 คงทศนิยม 47 ไม่มี .0 */
export function formatPoints(n: number): string {
  return Number.isInteger(n) ? String(n) : n.toFixed(1)
}
