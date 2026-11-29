import { useState } from 'react'
import { createPortal } from 'react-dom'
import type { Promo, ScoreAction, StateMsg } from '../lib/protocol'

interface Props {
  state: StateMsg
  online: boolean
  sendMove: (from: string, to: string, promo: Promo) => boolean
}

/**
 * ปุ่มผ่านของโกะ (ไม่วางหมากในตานี้) กดได้เฉพาะตอนถึงตาเรา
 * ถ้าคู่แข่งเพิ่งผ่าน การผ่านอีกตาทำให้เกมจบและนับพื้นที่ทันที จึงถามยืนยันก่อน
 */
export function PassButton({ state, online, sendMove }: Props) {
  const [confirming, setConfirming] = useState(false)
  const myTurn = state.you.color !== '' && state.you.color === state.turn
  const ends = state.lastMove?.from === 'pass'
  const pass = () => {
    setConfirming(false)
    sendMove('pass', 'pass', '')
  }

  return (
    <>
      <button
        type="button"
        className="btn mini"
        disabled={!online || !myTurn}
        onClick={() => (ends ? setConfirming(true) : pass())}
      >
        ผ่าน
      </button>
      {confirming &&
        createPortal(
          <div className="overlay" onClick={() => setConfirming(false)}>
            <div
              className="dialog narrow"
              role="dialog"
              aria-modal="true"
              aria-labelledby="pass-title"
              onClick={(e) => e.stopPropagation()}
            >
              <h2 className="dialog-title" id="pass-title">
                ผ่านแล้วไปนับ?
              </h2>
              <p className="pretty">
                คู่แข่งเพิ่งผ่าน ถ้าคุณผ่านด้วยจะเข้าช่วงนับ ทั้งสองฝ่ายเลือกหมากที่ตายแล้วยืนยันผลร่วมกัน
                ถ้าไม่เห็นด้วยกันกดเล่นต่อได้
              </p>
              <div className="row wrap" style={{ justifyContent: 'center' }}>
                <button type="button" className="btn mint" autoFocus onClick={() => setConfirming(false)}>
                  วางต่อ
                </button>
                <button type="button" className="btn pink" onClick={pass}>
                  ผ่าน ไปนับ
                </button>
              </div>
            </div>
          </div>,
          document.body,
        )}
    </>
  )
}

/**
 * ปุ่มในช่วงนับของโกะ: ยืนยันผล (เมื่อเห็นตรงกันว่าหมากที่ถูกเลือกตายจริง) หรือเล่นต่อ (ไม่เห็นด้วย กลับไปวางต่อ
 * อีกฝ่ายได้วางก่อน) ทั้งสองฝ่ายกดได้โดยไม่ต้องรอตา เปลี่ยนการเลือกหมากตายแล้วการยืนยันของทั้งสองฝ่ายถูกล้าง
 */
export function ScoringButtons({
  state,
  online,
  sendScore,
}: {
  state: StateMsg
  online: boolean
  sendScore: (action: ScoreAction) => boolean
}) {
  const accepted = state.you.color !== '' && (state.scoring?.accepted ?? []).includes(state.you.color)
  return (
    <>
      <button type="button" className="btn mini score-btn" disabled={!online} onClick={() => sendScore('resume')}>
        เล่นต่อ
      </button>
      <button
        type="button"
        className="btn mini pink score-btn"
        disabled={!online || accepted}
        onClick={() => sendScore('accept')}
      >
        {accepted ? 'ยืนยันแล้ว' : 'ยืนยันผล'}
      </button>
    </>
  )
}
