// แสดงนาฬิกาจากค่าที่เซิร์ฟเวอร์ส่งมา หน้าเว็บนับต่อเองเพื่อแสดงผลเท่านั้น
// การตัดสินหมดเวลาเป็นของเซิร์ฟเวอร์

import type { Color, GameId, StateMsg } from './protocol'

/** เวลาที่เหลือ (ms) ของแต่ละฝั่ง ณ ตอน `now` โดยนับต่อจาก state ที่ได้รับตอน `stateAt` */
export function clockAt(state: StateMsg, stateAt: number, now: number): Record<Color, number> {
  const sides = clockSides(state, stateAt, now)
  return { w: sides.w.ms, b: sides.b.ms }
}

/** นาฬิกาของฝั่งหนึ่ง: เวลาที่เหลือของช่วงที่กำลังใช้ และ (byo-yomi) จำนวนช่วงที่เหลือ กับอยู่ในช่วงแล้วหรือยัง */
export interface ClockSide {
  ms: number
  periods?: number
  inPeriod?: boolean
}

/**
 * นาฬิกาของทั้งสองฝั่ง ณ ตอน `now` นับต่อจาก state แบบเดียวกับเซิร์ฟเวอร์ (hub/clock.go)
 * byo-yomi: เวลาหลักหมดแล้วเข้าช่วง ใช้ช่วงหมดแล้วเสียไปหนึ่งช่วงและเริ่มช่วงถัดไป
 */
export function clockSides(state: StateMsg, stateAt: number, now: number): Record<Color, ClockSide> {
  // ช่วงโยนเหรียญตอนเริ่มเกม นาฬิกายังไม่นับจนกว่าจะพ้น delay
  const elapsed = Math.max(0, now - stateAt - (state.clock.delay ?? 0))
  const byo = state.clock.byo
  const side = (color: Color): ClockSide => {
    const spent = state.clock.running === color ? elapsed : 0
    const ms = state.clock[color]
    if (!byo) return { ms: Math.max(0, ms - spent) }
    const { periods, in: inPeriod = false } = byo[color]
    if (spent <= ms) return { ms: ms - spent, periods, inPeriod: inPeriod || periods === 0 }
    // ใช้เวลาของช่วงที่กำลังใช้หมดแล้ว: ช่วงถัดไปเต็มความยาว (ถ้ากำลังอยู่ในช่วง ช่วงปัจจุบันเสียไปหนึ่งช่วง)
    const over = spent - ms
    const used = Math.floor(over / byo.period) + (inPeriod ? 1 : 0)
    const left = periods - used
    if (left <= 0 || byo.period <= 0) return { ms: 0, periods: 0, inPeriod: true }
    return { ms: byo.period - (over % byo.period), periods: left, inPeriod: true }
  }
  return { w: side('w'), b: side('b') }
}

/** ต่ำกว่านี้ถือว่าเวลาใกล้หมด: แสดงทศนิยมและเปลี่ยนสี */
export const LOW_TIME_MS = 10_000

/** "9:59", "0:10" และเมื่อต่ำกว่า 10 วินาทีแสดงทศนิยม เช่น "0:09.4" */
export function formatClock(ms: number): string {
  if (ms <= 0) return '0:00.0'
  if (ms < LOW_TIME_MS) {
    const tenths = Math.floor(ms / 100)
    return `0:0${Math.floor(tenths / 10)}.${tenths % 10}`
  }
  // ปัดขึ้นเป็นวินาที เพื่อให้เวลาเริ่มต้น 10:00 แสดงเป็น 10:00 ไม่ใช่ 9:59
  const total = Math.ceil(ms / 1000)
  const minutes = Math.floor(total / 60)
  const seconds = total % 60
  return `${minutes}:${String(seconds).padStart(2, '0')}`
}

export interface TimeControlOption {
  value: string
  label: string
  hint: string
}

/** เวลาเล่นที่ให้เลือกตอนสร้างห้อง (นาทีต่อฝั่ง + วินาทีที่บวกหลังเดินแต่ละตา) */
/** ค่าของเวลาเล่นแบบไม่จับเวลา (ต้องตรงกับ NoTimeControl ฝั่งเซิร์ฟเวอร์) */
export const NO_TIME = 'none'

/** เกมนี้ไม่จับเวลา: ไม่มีนาฬิกาและไม่มีใครแพ้เพราะหมดเวลา */
export function isUntimed(tc: string): boolean {
  return tc === NO_TIME
}

export const TIME_CONTROLS: TimeControlOption[] = [
  { value: '5+3', label: '5 นาที', hint: 'เพิ่มตาละ 3 วิ' },
  { value: '10+0', label: '10 นาที', hint: 'กำลังดี' },
  { value: '15+10', label: '15 นาที', hint: 'เพิ่มตาละ 10 วิ' },
  { value: NO_TIME, label: 'ไม่จับเวลา', hint: 'เล่นสบาย ๆ' },
]

export const DEFAULT_TIME_CONTROL = '10+0'

/**
 * เวลาเล่นที่ให้เลือกของแต่ละเกม (เจ้าของโปรเจกต์สั่ง 2026-11-29 ให้แต่ละเกมมีเวลาของตัวเอง)
 * หมากรุกสากล หมากรุกไทย หมากฮอส: แบบเดิม หมากหนีบเกมสั้นจึงเวลาสั้นกว่า
 * โกะใช้ byo-yomi แบบเว็บโกะทั่วไป: เวลาหลัก แล้วช่วงละ 30 วินาที (เดินทันในช่วงไม่เสียช่วง)
 */
const GAME_TIME_CONTROLS: Partial<Record<GameId, { options: TimeControlOption[]; fallback: string }>> = {
  neeb: {
    options: [
      { value: '3+2', label: '3 นาที', hint: 'เพิ่มตาละ 2 วิ' },
      { value: '5+0', label: '5 นาที', hint: 'กำลังดี' },
      { value: '10+5', label: '10 นาที', hint: 'เพิ่มตาละ 5 วิ' },
      { value: NO_TIME, label: 'ไม่จับเวลา', hint: 'เล่นสบาย ๆ' },
    ],
    fallback: '5+0',
  },
  go: {
    options: [
      { value: '5b20x3', label: '5 นาที', hint: 'แล้ว 20 วิ × 3' },
      { value: '10b30x3', label: '10 นาที', hint: 'แล้ว 30 วิ × 3' },
      { value: '20b30x5', label: '20 นาที', hint: 'แล้ว 30 วิ × 5' },
      { value: NO_TIME, label: 'ไม่จับเวลา', hint: 'เล่นสบาย ๆ' },
    ],
    fallback: '10b30x3',
  },
}

/** เวลาเล่นที่ให้เลือกตอนสร้างห้องของเกมนี้ */
export function timeControlsFor(game: GameId): TimeControlOption[] {
  return GAME_TIME_CONTROLS[game]?.options ?? TIME_CONTROLS
}

/** เวลาเล่นที่เลือกไว้ให้ก่อนของเกมนี้ */
export function defaultTimeControl(game: GameId): string {
  return GAME_TIME_CONTROLS[game]?.fallback ?? DEFAULT_TIME_CONTROL
}

/** "5+3" → "ฝ่ายละ 5 นาที เพิ่มตาละ 3 วินาที", "10b30x3" → "ฝ่ายละ 10 นาที แล้วตาละ 30 วินาที 3 ช่วง" */
export function describeTimeControl(tc: string): string {
  if (isUntimed(tc)) return 'ไม่จับเวลา'
  const byo = /^(\d+)b(\d+)x(\d+)$/.exec(tc)
  if (byo) return `ฝ่ายละ ${byo[1]} นาที แล้วตาละ ${byo[2]} วินาที ${byo[3]} ช่วง`
  const match = /^(\d+)\+(\d+)$/.exec(tc)
  if (!match) return tc
  const [, minutes, increment] = match
  return increment === '0' ? `ฝ่ายละ ${minutes} นาที` : `ฝ่ายละ ${minutes} นาที เพิ่มตาละ ${increment} วินาที`
}
