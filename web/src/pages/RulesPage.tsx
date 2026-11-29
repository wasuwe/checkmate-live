import { useState } from 'react'
import { keepThaiWords } from '../lib/thaiBreak'
import { gameName, isGameId, PLAYABLE } from '../lib/games'
import { pieceSvg, useSetPrefs } from '../lib/pieceSets'
import type { GameId } from '../lib/protocol'
import { reach, RULES } from '../lib/rules'

interface Props {
  navigate: (to: string) => void
}

// พื้นการ์ดกติกาพื้นฐานเป็นสีจางโทนนิทาน: ทอง ฟ้าคราม มรกต
const BASIC_BG = ['#F6EAC8', '#E6E8F7', '#E3EEE6']

export function RulesPage({ navigate }: Props) {
  const { set } = useSetPrefs()
  // ลิงก์จากห้องเปิดกฎของเกมนั้นได้ตรง ๆ ด้วย /rules?game=makruk
  const [game, setGame] = useState<GameId>(() => {
    const wanted = new URLSearchParams(window.location.search).get('game')
    return isGameId(wanted) ? wanted : 'chess'
  })
  const rules = RULES[game]

  function pick(id: GameId) {
    setGame(id)
    window.history.replaceState(window.history.state, '', id === 'chess' ? '/rules' : `/rules?game=${id}`)
  }

  return (
    <main className="screen wide" style={{ gap: 20 }}>
      <h1 className="title">กติกา{gameName(game)}</h1>
      <div className="row wrap" role="group" aria-label="เลือกเกม" style={{ justifyContent: 'center' }}>
        {PLAYABLE.map((id) => (
          <button key={id} type="button" className="chip" aria-pressed={id === game} onClick={() => pick(id)}>
            {gameName(id)}
          </button>
        ))}
      </div>

      <div className="rule-grid">
        {rules.basics.map((b, i) => (
          <section key={b.title} className="rule-card" style={{ background: BASIC_BG[i % BASIC_BG.length] }}>
            <h2 className="card-title" style={{ fontWeight: 600 }}>
              {b.title}
            </h2>
            <p className="pretty" style={{ fontSize: 15, lineHeight: 1.6 }}>
              {keepThaiWords(b.body)}
            </p>
          </section>
        ))}
      </div>

      {rules.pieces.length > 0 && <h2 className="subtitle">หมากแต่ละตัวเดินยังไง</h2>}
      <div className="piece-grid">
        {rules.pieces.map((p) => (
          <section key={p.kind} className="card side piece-card">
            {/* กระดานตัวอย่างเป็นภาพประกอบ คำอธิบายข้าง ๆ บอกข้อมูลเดียวกันเป็นข้อความ */}
            <div className="mini-board five" aria-hidden="true">
              {Array.from({ length: 25 }, (_, i) => {
                const r = Math.floor(i / 5)
                const c = i % 5
                const mark = reach(p.kind, r - 2, c - 2, game)
                return (
                  <div key={i} style={{ background: (r + c) % 2 ? set.dark : set.light, color: set.w }}>
                    {i === 12 && pieceSvg(set, 'w', p.kind, { badge: false, className: 'mini-piece' })}
                    {mark === 'dot' && <span className="mini-dot" />}
                    {mark === 'ring' && <span className="mini-ring" />}
                  </div>
                )
              })}
            </div>
            <div className="stack" style={{ gap: 6, minWidth: 0 }}>
              <div className="row">
                <span className="badge-icon" aria-hidden="true">
                  {pieceSvg(set, 'b', p.kind, { badge: false, className: 'piece-icon' })}
                </span>
                <h3 className="card-title" style={{ fontWeight: 600 }}>
                  {p.name}
                </h3>
              </div>
              <p className="small pretty" style={{ lineHeight: 1.55 }}>
                {keepThaiWords(p.desc)}
              </p>
            </div>
          </section>
        ))}
      </div>

      {rules.examples && (
        <div className="piece-grid">
          {rules.examples.map((ex) => (
            <section key={ex.title} className="card side piece-card">
              {/* ภาพประกอบ คำอธิบายข้าง ๆ บอกข้อมูลเดียวกันเป็นข้อความ */}
              {rules.goBoard ? (
                <GoExample rows={ex.rows} />
              ) : (
                <div className="mini-board five" aria-hidden="true">
                  {ex.rows.flatMap((row, r) =>
                    [...row].map((ch, c) => (
                      <div
                        key={`${r}-${c}`}
                        style={{ background: (r + c) % 2 ? set.dark : set.light, color: ch === 'O' ? set.w : set.b }}
                      >
                        {ch !== '.' && pieceSvg(set, ch === 'O' ? 'w' : 'b', 'O', { badge: false, className: 'mini-piece' })}
                        {ch === 'x' && <span className="mini-ring" />}
                      </div>
                    )),
                )}
              </div>
              )}
              <div className="stack" style={{ gap: 6, minWidth: 0 }}>
                <h3 className="card-title" style={{ fontWeight: 600 }}>
                  {ex.title}
                </h3>
                <p className="small pretty" style={{ lineHeight: 1.55 }}>
                  {keepThaiWords(ex.caption)}
                </p>
              </div>
            </section>
          ))}
        </div>
      )}

      {rules.pieces.length > 0 && (
        <div className="legend">
          <span>
            <span className="mini-dot" style={{ position: 'static', width: 14, height: 14, borderWidth: 2 }} />
            ช่องที่เดินไปได้
          </span>
          <span>
            <span
              className="mini-ring"
              style={{ position: 'static', width: 16, height: 16, borderWidth: 3, borderRadius: 5 }}
            />
            ช่องที่กินได้
          </span>
        </div>
      )}

      <h2 className="subtitle">กติกาพิเศษ</h2>
      <div className="card side dashed-list">
        {rules.specials.map((r) => (
          <div key={r.title}>
            <h3 style={{ fontFamily: 'var(--font-body)', fontWeight: 700, fontSize: 16 }}>{r.title}</h3>
            <p className="pretty" style={{ fontSize: 15, lineHeight: 1.6 }}>
              {keepThaiWords(r.body)}
            </p>
          </div>
        ))}
      </div>

      <button
        type="button"
        className="btn pink strong"
        style={{ alignSelf: 'center', padding: '14px 30px' }}
        onClick={() => navigate('/play')}
      >
        เข้าใจแล้ว ไปเล่นกัน
      </button>
    </main>
  )
}

/** ตัวอย่างกระดานโกะ 5×5: เส้นตัดกัน หมากวางบนจุดตัด (O = หมากขาวของเรา, o/x = หมากดำ, x = ถูกกิน, + = จุดที่ชี้ให้ดู) */
function GoExample({ rows }: { rows: string[] }) {
  const at = (i: number) => 10 + i * 20
  return (
    <svg className="mini-board go-example" viewBox="0 0 100 100" aria-hidden="true">
      <rect width="100" height="100" rx="8" fill="#E7C48A" />
      {[0, 1, 2, 3, 4].map((i) => (
        <g key={i} stroke="#6B4A22" strokeWidth="1.2">
          <line x1={at(0)} y1={at(i)} x2={at(4)} y2={at(i)} />
          <line x1={at(i)} y1={at(0)} x2={at(i)} y2={at(4)} />
        </g>
      ))}
      {rows.flatMap((row, r) =>
        [...row].map((ch, c) => {
          const x = at(c)
          const y = at(r)
          if (ch === '+') return <circle key={`${r}-${c}`} cx={x} cy={y} r="4" fill="#F2B33D" stroke="#8A5A1E" strokeWidth="1.2" />
          if (ch === '.') return null
          const white = ch === 'O'
          return (
            <g key={`${r}-${c}`} opacity={ch === 'x' ? 0.55 : 1}>
              <circle cx={x} cy={y} r="8.6" fill={white ? '#FBF8F1' : '#2B2A33'} stroke="#2B2A33" strokeWidth="1.4" />
              {ch === 'x' && <circle cx={x} cy={y} r="11" fill="none" stroke="#D9473B" strokeWidth="2.4" />}
            </g>
          )
        }),
      )}
    </svg>
  )
}
