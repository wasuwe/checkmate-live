import { useEffect, useRef, useState } from 'react'
import { socketUrl } from '../lib/api'
import { GameSocket, type Snapshot } from '../lib/gameSocket'
import type { Promo, ScoreAction } from '../lib/protocol'
import { getToken } from '../lib/session'

const INITIAL: Snapshot = {
  connection: 'connecting',
  state: null,
  stateAt: 0,
  fatal: null,
  moveError: null,
  errorSeq: 0,
  session: 0,
  chat: [],
  chatLimitedSeq: 0,
  reported: [],
}

export interface GameConnection extends Snapshot {
  sendMove: (from: string, to: string, promo: Promo) => boolean
  sendResign: () => boolean
  /** ช่วงนับของโกะ */
  sendScore: (action: ScoreAction, at?: string) => boolean
  sendChat: (text: string) => boolean
  sendReport: (id: number) => boolean
  sendReady: (ready: boolean) => boolean
  sendKick: () => boolean
  sendSet: (set: string) => boolean
  sendRematch: () => boolean
  /** ย้ายมาเล่นที่เครื่องนี้ (เมื่อ state.you.elsewhere) */
  sendTakeover: () => boolean
}

/**
 * เชื่อมต่อกับห้องและคืน state ล่าสุดจากเซิร์ฟเวอร์
 * component ที่เรียกต้องมี key เป็น roomId เพื่อให้เปลี่ยนห้องแล้วเริ่ม state ใหม่
 */
export function useGameSocket(roomId: string): GameConnection {
  const [snapshot, setSnapshot] = useState<Snapshot>(INITIAL)
  const socketRef = useRef<GameSocket | null>(null)

  useEffect(() => {
    const socket = new GameSocket({
      roomId,
      createSocket: () => new WebSocket(socketUrl()),
      getToken,
      onChange: (next) => {
        if (socketRef.current === socket) setSnapshot(next)
      },
    })
    socketRef.current = socket
    socket.start()

    // ออกจากหน้า (รวมถึงกรณีหน้าถูกเก็บใน back/forward cache) ต้องปิด socket ให้เซิร์ฟเวอร์รู้
    const onHide = () => socket.pause()
    // กลับมาที่หน้า หรือเครือข่ายกลับมา: ตรวจว่าการเชื่อมต่อยังใช้ได้จริง แล้วต่อใหม่ถ้าไม่ได้
    // (มือถือที่จอดับ สลับแอป หรือสลับเครือข่าย มักทิ้ง socket ที่ตายแล้วไว้โดยไม่แจ้ง)
    const onWake = () => {
      if (document.visibilityState === 'visible') socket.wake()
    }
    window.addEventListener('pagehide', onHide)
    window.addEventListener('pageshow', onWake)
    window.addEventListener('focus', onWake)
    window.addEventListener('online', onWake)
    document.addEventListener('visibilitychange', onWake)
    return () => {
      window.removeEventListener('pagehide', onHide)
      window.removeEventListener('pageshow', onWake)
      window.removeEventListener('focus', onWake)
      window.removeEventListener('online', onWake)
      document.removeEventListener('visibilitychange', onWake)
      socketRef.current = null
      socket.stop()
    }
  }, [roomId])

  return {
    ...snapshot,
    sendMove: (from, to, promo) => socketRef.current?.sendMove(from, to, promo) ?? false,
    sendResign: () => socketRef.current?.sendResign() ?? false,
    sendScore: (action, at) => socketRef.current?.sendScore(action, at) ?? false,
    sendChat: (text) => socketRef.current?.sendChat(text) ?? false,
    sendReport: (id) => socketRef.current?.sendReport(id) ?? false,
    sendReady: (ready) => socketRef.current?.sendReady(ready) ?? false,
    sendKick: () => socketRef.current?.sendKick() ?? false,
    sendSet: (set) => socketRef.current?.sendSet(set) ?? false,
    sendRematch: () => socketRef.current?.sendRematch() ?? false,
    sendTakeover: () => socketRef.current?.sendTakeover() ?? false,
  }
}
