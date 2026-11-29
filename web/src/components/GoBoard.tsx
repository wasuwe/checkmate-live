import { useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { FX_LEVEL, useFxPrefs } from '../lib/fx'
import { GO_POINTS, GO_SIZE, GO_STARS, goPlace, goScore, parseGo } from '../lib/go'
import { sideSets, useSetPrefs } from '../lib/pieceSets'
import type { Color, Promo, ScoreAction, StateMsg } from '../lib/protocol'
import { colorName } from '../lib/text'
import { FxBurst } from './Fx'

interface Props {
  state: StateMsg
  online: boolean
  errorSeq: number
  session: number
  sendMove: (from: string, to: string, promo: Promo) => boolean
  /** ช่วงนับ: กดหมากเพื่อสลับว่าตาย/เป็น */
  sendScore: (action: ScoreAction, at?: string) => boolean
}

/** การวางที่ส่งไปแล้วและกำลังรอเซิร์ฟเวอร์ยืนยัน */
interface Pending {
  fen: string
  point: string
  ply: number
  errorSeq: number
  session: number
}

// พิกัดบนภาพ (viewBox 0–100): เส้นแรกห่างขอบ MARGIN (เผื่อที่ให้หมากริมกระดานกับตัวเลขพิกัด) เส้นห่างกัน STEP
const MARGIN = 9.5
const STEP = (100 - 2 * MARGIN) / (GO_SIZE - 1)
const STONE_R = STEP * 0.47

/** ตำแหน่งของจุดบนภาพ: คอลัมน์ a อยู่ซ้าย แถว 1 อยู่ล่าง (กระดานโกะไม่มีหน้าหลัง ทุกคนเห็นเหมือนกัน) */
function xy(point: string): { x: number; y: number } {
  const file = point.charCodeAt(0) - 97
  const rank = Number(point[1]) - 1
  return { x: MARGIN + file * STEP, y: MARGIN + (GO_SIZE - 1 - rank) * STEP }
}

/**
 * กระดานโกะ 9×9 (เจ้าของโปรเจกต์เลือกเกมนี้ 2026-11-29): พื้นไม้ เส้นสีน้ำตาลเข้ม จุดดาว 5 จุด
 * กดจุดตัดที่วางได้เพื่อวาง (เซิร์ฟเวอร์ส่งรายการจุดที่วางได้มากับ state) ชี้แล้วเห็นเงาของหมากที่จะวาง
 * สีหมากมาจากชุดที่แต่ละฝ่ายเลือก: ดำใช้สีเข้มของชุดฝ่ายดำ ขาวใช้สีอ่อนของชุดฝ่ายขาว
 * ช่วงนับ (ผ่านติดกันสองตา): ผู้เล่นกดหมากเพื่อเลือกว่าทั้งกลุ่มตาย หมากที่ตายจางลงและมีกากบาท
 * จุดที่จะเป็นพื้นที่ของใครมีสี่เหลี่ยมเล็กสีของฝ่ายนั้น (เหมือนตอนเกมจบด้วยการนับ)
 */
export function GoBoard({ state, online, errorSeq, session, sendMove, sendScore }: Props) {
  const { set } = useSetPrefs()
  const sets = sideSets(set, state.players)
  const [hover, setHover] = useState<string | null>(null)
  const [pending, setPending] = useState<Pending | null>(null)

  const activePending =
    pending && pending.ply === state.ply && pending.errorSeq === errorSeq && pending.session === session ? pending : null
  const myColor = state.you.color
  const canPlace = online && state.status === 'playing' && myColor !== '' && myColor === state.turn && activePending === null
  const legal = useMemo(() => new Set(state.legal?.place ?? []), [state.legal])

  const fen = activePending?.fen ?? state.fen
  const { stones } = useMemo(() => parseGo(fen), [fen])
  const last = activePending?.point ?? (state.lastMove && state.lastMove.from !== 'pass' ? state.lastMove.to : null)
  const scoring = state.status === 'playing' ? (state.scoring ?? null) : null
  const dead = useMemo(() => new Set(scoring?.dead ?? []), [scoring])
  const canMark = online && scoring !== null && myColor !== ''
  const territory = useMemo(() => {
    if (scoring) return goScore(state.fen, scoring.dead).territory
    return state.status === 'finished' && state.reason === 'score' ? goScore(state.fen).territory : null
  }, [scoring, state.status, state.reason, state.fen])
  const fx = useCaptureFx(state)
  const prefs = useFxPrefs()

  const fill: Record<Color, string> = { b: sets.b.b, w: sets.w.w }
  const ghost = canPlace && hover && legal.has(hover) ? hover : null

  function place(point: string) {
    if (canMark) {
      if (stones.has(point)) sendScore('mark', point)
      return
    }
    if (!canPlace || !legal.has(point)) return
    const next = goPlace(state.fen, point)
    if (next === null) return
    if (sendMove(point, point, '')) setPending({ fen: next.fen, point, ply: state.ply, errorSeq, session })
  }

  return (
    <div className="board go-board">
      <div className="board-clip">
        <svg viewBox="0 0 100 100" className="go-svg" role="grid" aria-label="กระดานโกะ 9×9">
          <defs>
            <radialGradient id="go-shine" cx="35%" cy="30%" r="70%">
              <stop offset="0" stopColor="#fff" stopOpacity="0.55" />
              <stop offset="0.45" stopColor="#fff" stopOpacity="0.08" />
              <stop offset="1" stopColor="#000" stopOpacity="0.18" />
            </radialGradient>
          </defs>
          <rect width="100" height="100" className="go-wood" />
          {Array.from({ length: GO_SIZE }, (_, i) => {
            const at = MARGIN + i * STEP
            return (
              <g key={i} className="go-line">
                <line x1={MARGIN} y1={at} x2={100 - MARGIN} y2={at} />
                <line x1={at} y1={MARGIN} x2={at} y2={100 - MARGIN} />
              </g>
            )
          })}
          {GO_STARS.map((p) => (
            <circle key={p} {...cxcy(p)} r="1.05" className="go-star" />
          ))}
          {Array.from({ length: GO_SIZE }, (_, i) => (
            <g key={`c${i}`} className="go-coord">
              <text x={MARGIN + i * STEP} y={98.6}>
                {String.fromCharCode(97 + i)}
              </text>
              <text x={2.2} y={MARGIN + (GO_SIZE - 1 - i) * STEP + 0.9}>
                {i + 1}
              </text>
            </g>
          ))}

          {territory &&
            [...territory].map(([p, owner]) => {
              const { x, y } = xy(p)
              return (
                <rect
                  key={`t${p}`}
                  x={x - 1.9}
                  y={y - 1.9}
                  width="3.8"
                  height="3.8"
                  rx="0.6"
                  fill={fill[owner]}
                  className={`go-territory ${owner}`}
                />
              )
            })}

          {[...stones].map(([p, color]) => {
            const isDead = dead.has(p)
            const { x, y } = xy(p)
            const k = STONE_R * 0.45
            return (
              <g
                key={`${p}${color}`}
                className={`go-stone ${color}${p === activePending?.point ? ' pending' : ''}${isDead ? ' dead' : ''}`}
              >
                <circle {...cxcy(p)} r={STONE_R} fill={fill[color]} className="go-stone-body" />
                <circle {...cxcy(p)} r={STONE_R} fill="url(#go-shine)" />
                {isDead && <path d={`M${x - k} ${y - k}L${x + k} ${y + k}M${x + k} ${y - k}L${x - k} ${y + k}`} className="go-dead-mark" />}
              </g>
            )
          })}
          {last && stones.has(last) && (
            <circle {...cxcy(last)} r={STONE_R * 0.42} className={`go-last ${stones.get(last)}`} />
          )}
          {ghost && <circle {...cxcy(ghost)} r={STONE_R} fill={fill[state.turn]} className="go-ghost" />}

          {/* จุดที่กดได้: วงใสขนาดหนึ่งช่องรอบจุดตัด */}
          {GO_POINTS.map((p) => (
            <circle
              key={`hit${p}`}
              {...cxcy(p)}
              r={STEP / 2}
              className={`go-hit${(canPlace && legal.has(p)) || (canMark && stones.has(p)) ? ' can' : ''}`}
              role="gridcell"
              aria-label={pointLabel(p, stones.get(p))}
              onPointerEnter={() => setHover(p)}
              onPointerLeave={() => setHover((h) => (h === p ? null : h))}
              onClick={() => place(p)}
            />
          ))}
        </svg>
      </div>

      {fx && (
        <div key={fx.seq} className="fx-layer lv1" aria-hidden="true">
          {fx.points.map((p, i) => {
            const { x, y } = xy(p)
            const box: CSSProperties = { left: `${x - STEP / 2}%`, top: `${y - STEP / 2}%`, width: `${STEP}%`, height: `${STEP}%` }
            return (
              <div key={p} className="fx-square" style={box}>
                <span className="fx-impact" />
                <FxBurst type={prefs.capture} seed={fx.seq * 7 + i * 17} dist={90} level={1} />
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}

function cxcy(point: string): { cx: number; cy: number } {
  const { x, y } = xy(point)
  return { cx: x, cy: y }
}

function pointLabel(point: string, stone: Color | undefined): string {
  return stone ? `${point} หมาก${colorName(stone)}` : `${point} ว่าง`
}

/** หมากที่เพิ่งถูกกินในตาล่าสุด (เทียบกระดานก่อนและหลัง) ใช้เล่นเอฟเฟกต์การกิน หายเองเมื่อเล่นจบ */
function useCaptureFx(state: StateMsg): { points: string[]; seq: number } | null {
  const prev = useRef<StateMsg | null>(null)
  const [fx, setFx] = useState<{ points: string[]; seq: number } | null>(null)

  useEffect(() => {
    const before = prev.current
    prev.current = state
    if (!before || before.ply + 1 !== state.ply || before.fen === state.fen) return
    const was = parseGo(before.fen).stones
    const now = parseGo(state.fen).stones
    const points = [...was.keys()].filter((p) => !now.has(p))
    if (points.length === 0) return
    const seq = state.ply
    setFx({ points, seq })
    const timer = setTimeout(() => setFx((f) => (f?.seq === seq ? null : f)), FX_LEVEL.capture.ms)
    return () => clearTimeout(timer)
  }, [state])

  return fx
}
