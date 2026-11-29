import type { CSSProperties } from 'react'
import type { Kind } from '../lib/pieceSets'
import { PieceIcon } from './PieceIcon'

/**
 * ภาพตัวหมากของเกมในหน้าเลือกเกม (เจ้าของโปรเจกต์สั่ง 2026-11-29: ลดความเป็นการ์ดลง พื้นหลังน้อยลง เน้นตัวหมากกับตัวหนังสือ)
 * เดิมแต่ละเกมเป็นการ์ดสะสมทั้งใบ (กรอบทอง ดาว ริบบิ้น) ตอนนี้เหลือกลุ่มตัวหมากภาพวาดพื้นโปร่งใส วางบนวงสีอ่อนของเกมนั้นวงเดียว
 * ชื่อเกมกับคำอธิบายเป็นข้อความจริงใต้ภาพ (PlayPage) ไฟล์อยู่ที่ web/public/cards/pieces-<เกม>.webp
 */
const GAME_ART: Record<string, { src: string; tint: string }> = {
  chess: { src: '/cards/pieces-chess.webp', tint: '#3F5FB0' },
  makruk: { src: '/cards/pieces-makruk.webp', tint: '#C58A2E' },
  checkers: { src: '/cards/pieces-checkers.webp', tint: '#3E9160' },
  neeb: { src: '/cards/pieces-neeb.webp', tint: '#7D58B5' },
  go: { src: '/cards/pieces-go.webp', tint: '#B07A3A' },
}

/** เกมที่ยังไม่มีไฟล์ภาพ: ตัวหมากของเกมนั้นสองสีที่วาดในโค้ด */
const GAME_PIECES: Record<string, { set: string; piece: Kind; tint: string }> = {
  chess: { set: 'sky', piece: 'N', tint: '#3F5FB0' },
  makruk: { set: 'honey', piece: 'R', tint: '#C58A2E' },
  checkers: { set: 'mint', piece: 'H', tint: '#3E9160' },
  neeb: { set: 'lavender', piece: 'O', tint: '#7D58B5' },
  go: { set: 'classic', piece: 'O', tint: '#B07A3A' },
}

export function GameArt({ game }: { game: string }) {
  const art = GAME_ART[game]
  if (art) {
    return (
      <span className="game-art" style={{ '--tint': art.tint } as CSSProperties} aria-hidden="true">
        <img src={art.src} alt="" draggable={false} />
      </span>
    )
  }
  const theme = GAME_PIECES[game] ?? GAME_PIECES.chess
  return (
    <span className="game-art drawn" style={{ '--tint': theme.tint } as CSSProperties} aria-hidden="true">
      <PieceIcon kind={theme.piece} color="b" set={theme.set} />
      <PieceIcon kind={theme.piece} color="w" set={theme.set} />
    </span>
  )
}
