import { useState } from 'react'
import { createPortal } from 'react-dom'
import type { Promo, StateMsg } from '../lib/protocol'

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
                ผ่านแล้วนับพื้นที่?
              </h2>
              <p className="pretty">
                คู่แข่งเพิ่งผ่าน ถ้าคุณผ่านด้วย เกมจบและนับพื้นที่ทันที หมากทุกเม็ดที่อยู่บนกระดานถูกนับเป็นหมากเป็น
              </p>
              <div className="row wrap" style={{ justifyContent: 'center' }}>
                <button type="button" className="btn mint" autoFocus onClick={() => setConfirming(false)}>
                  วางต่อ
                </button>
                <button type="button" className="btn pink" onClick={pass}>
                  ผ่าน แล้วนับ
                </button>
              </div>
            </div>
          </div>,
          document.body,
        )}
    </>
  )
}
