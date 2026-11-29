import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { characterSvg, SETS, updateSetPrefs, useSetPrefs, withChosenSet, type BoardSet } from '../lib/pieceSets'

/**
 * เลือกชุดหมากรุกในห้องรอ (เจ้าของโปรเจกต์สั่ง 2026-11-29: ไม่เอาแถวปุ่มที่ต้องปัดซ้ายขวา ให้เห็นชุดที่ใช้อยู่ แล้วกดเปลี่ยนจากรายการในป็อปอัป)
 * ปุ่มเดียวแสดงชุดที่ใช้อยู่ กดแล้วเปิดรายการชุดทั้งหมด ชุดที่เก็บไว้อยู่บนสุด
 * มีผลกับหน้าจอของผู้เลือกและครึ่งกระดานของผู้เลือก คู่แข่งเห็นชุดของตัวเองฝั่งเขา
 */
export function PiecePicker() {
  const { slots, set } = useSetPrefs()
  const [open, setOpen] = useState(false)

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  const saved = slots.map((id) => SETS.find((s) => s.id === id)).filter((s): s is BoardSet => !!s)
  const others = SETS.filter((s) => !slots.includes(s.id))
  const choose = (id: string) => {
    updateSetPrefs((p) => withChosenSet(p, id))
    setOpen(false)
  }

  return (
    <>
      <button type="button" className="set-current" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        <SetFace set={set} />
        <span className="set-current-text">
          <b>{set.name}</b>
          <span className="tiny">กดเพื่อเปลี่ยนชุด</span>
        </span>
        <span className="set-current-arrow" aria-hidden="true">
          ›
        </span>
      </button>

      {/* วางที่ body: ปุ่มนี้อยู่ในแผงข้างที่นั่ง ซึ่งแผงอื่นจะทับป็อปอัปถ้าวางไว้ข้างใน */}
      {open &&
        createPortal(
          <div className="overlay" onClick={() => setOpen(false)}>
            <div
              className="dialog set-dialog"
              role="dialog"
              aria-modal="true"
              aria-labelledby="set-dialog-title"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="row">
                <h2 className="dialog-title grow" id="set-dialog-title">
                  เลือกชุดหมากรุก
                </h2>
                <button type="button" className="close" aria-label="ปิด" onClick={() => setOpen(false)}>
                  ✕
                </button>
              </div>
              <div className="set-dialog-body">
                <SetList title="ชุดของฉัน" sets={saved} current={set.id} onChoose={choose} />
                <SetList title="ชุดอื่น ๆ" sets={others} current={set.id} onChoose={choose} />
              </div>
            </div>
          </div>,
          document.body,
        )}
    </>
  )
}

function SetList({
  title,
  sets,
  current,
  onChoose,
}: {
  title: string
  sets: BoardSet[]
  current: string
  onChoose: (id: string) => void
}) {
  if (sets.length === 0) return null
  return (
    <section className="set-list" aria-label={title}>
      <h3 className="set-list-title">{title}</h3>
      <div className="set-list-items">
        {sets.map((s) => {
          const on = s.id === current
          return (
            <button
              key={s.id}
              type="button"
              className="set-option"
              aria-pressed={on}
              autoFocus={on}
              onClick={() => onChoose(s.id)}
            >
              <SetFace set={s} />
              <span className="set-option-text">
                <b>{s.name}</b>
                <span className="tiny">{on ? 'ใช้อยู่' : `“${s.tale}”`}</span>
              </span>
              {on && (
                <span className="set-option-check" aria-hidden="true">
                  ✓
                </span>
              )}
            </button>
          )
        })}
      </div>
    </section>
  )
}

/** หน้าของชุด: ตัวคิงภาพวาดสองฝั่งในวงกลมสีเข้มของชุด (หน้าตาเดียวกับที่นั่งในห้องรอ) */
function SetFace({ set }: { set: BoardSet }) {
  return (
    <span className="set-face" style={{ background: set.dark }} aria-hidden="true">
      {characterSvg(set, 'b', 'K', { className: 'hero-duo-back' })}
      {characterSvg(set, 'w', 'K', { className: 'hero-duo-front' })}
    </span>
  )
}
