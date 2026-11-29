package hub

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/wasuwe/checkmate-live/server/internal/game"
)

// Store คือที่เก็บข้อมูลถาวรของห้องและเกม
// ทุก method ถูกเรียกจาก goroutine ของห้อง จึงต้องคืนทันทีโดยไม่รอฐานข้อมูล
// (ตัวจริงเข้าคิวแล้วเขียนเบื้องหลัง) ฐานข้อมูลช้าหรือล่มต้องไม่ทำให้เกมค้าง
type Store interface {
	// SaveRoom บันทึกสถานะล่าสุดของห้อง ใช้กู้ห้องคืนหลังเซิร์ฟเวอร์รีสตาร์ต
	SaveRoom(RoomSnapshot)
	// DeleteRoom ลบห้องที่ปิดแล้ว
	DeleteRoom(id string)
	// SaveGame บันทึกเกมที่จบแล้ว เรียกครั้งเดียวต่อเกม
	SaveGame(GameRecord)
}

// RoomSnapshot คือสถานะของห้องเท่าที่ต้องใช้สร้างห้องกลับมาใหม่
type RoomSnapshot struct {
	ID          string `json:"-"`
	Status      Status `json:"-"`
	CreatedBy   string `json:"-"`
	TimeControl string `json:"-"`
	// Variant คือชนิดของเกม ว่าง = หมากรุกสากล (ห้องที่บันทึกก่อนมีหลายเกม)
	Variant string `json:"variant,omitempty"`
	// Pending คือรูปแบบเก่า (ผู้เล่นคนแรกที่รอคู่) ยังอ่านได้ แต่ไม่เขียนแล้ว ใช้ Seats แทน
	Pending string `json:"pending,omitempty"`
	// Seats คือผู้เล่นที่นั่งรออยู่ในห้องรอ สูงสุด 2 คน (การกดพร้อมไม่ถูกเก็บ ต้องกดใหม่หลังเซิร์ฟเวอร์รีสตาร์ต)
	Seats []string `json:"seats,omitempty"`
	// Sets คือรหัสชุดหมากรุกที่ผู้เล่นแต่ละคนเลือกไว้ (user ID → รหัส)
	Sets       map[string]string `json:"sets,omitempty"`
	White      string            `json:"white,omitempty"`
	Black      string            `json:"black,omitempty"`
	Moves      []string          `json:"moves,omitempty"` // เช่น "e2e4", "e7e8q"
	ClockWhite int64             `json:"clockWhiteMs"`
	ClockBlack int64             `json:"clockBlackMs"`
	// PeriodsWhite/PeriodsBlack คือจำนวนช่วง byo-yomi ที่เหลือ (มีเฉพาะเวลาแบบ byo-yomi)
	PeriodsWhite int       `json:"periodsWhite,omitempty"`
	PeriodsBlack int       `json:"periodsBlack,omitempty"`
	StartedAt    time.Time `json:"startedAt,omitzero"`
}

// GameRecord คือเกมที่จบแล้ว ตรงกับตาราง games
type GameRecord struct {
	RoomID      string
	WhiteID     string // user ID ของผู้เล่น (guest ขึ้นต้นด้วย "guest_")
	BlackID     string
	PGN         string
	Result      string // "1-0", "0-1", "1/2-1/2"
	Reason      string
	TimeControl string
	Variant     string // "chess", "makruk"
	StartedAt   time.Time
	EndedAt     time.Time
}

// encodeMove เก็บตาเดินเป็นข้อความสั้น เช่น "e2e4", "e7e8q" ส่วนโกะที่ต้นทางกับปลายทางเป็นจุดเดียวกัน
// เก็บจุดเดียว เช่น "e5" และการผ่านเก็บเป็น "pass"
func encodeMove(m game.Move) string {
	if m.From == m.To && m.Promo == "" {
		return m.From
	}
	return m.From + m.To + m.Promo
}

func decodeMove(s string) (game.Move, error) {
	// โกะ: เล่นต่อจากช่วงนับ เก็บเป็น "resume" ตามด้วยสีของผู้ขอ
	if s == game.GoResume+"w" || s == game.GoResume+"b" {
		return game.Move{From: game.GoResume, To: s[len(game.GoResume):]}, nil
	}
	if s == game.GoPass || len(s) == 2 {
		if !squareRe.MatchString(s) {
			return game.Move{}, fmt.Errorf("bad move %q", s)
		}
		return game.Move{From: s, To: s}, nil
	}
	if len(s) != 4 && len(s) != 5 {
		return game.Move{}, fmt.Errorf("bad move %q", s)
	}
	m := game.Move{From: s[0:2], To: s[2:4], Promo: s[4:]}
	if !squareRe.MatchString(m.From) || !squareRe.MatchString(m.To) || !promoRe.MatchString(m.Promo) {
		return game.Move{}, fmt.Errorf("bad move %q", s)
	}
	return m, nil
}

// snapshot สร้าง RoomSnapshot จากสถานะปัจจุบัน
func (r *Room) snapshot(now time.Time) RoomSnapshot {
	moves := r.game.Moves()
	snap := RoomSnapshot{
		ID:           r.id,
		Status:       r.status,
		CreatedBy:    r.createdBy,
		TimeControl:  r.clock.tc.String(),
		Variant:      string(r.game.Variant()),
		Seats:        slices.Clone(r.seats),
		Sets:         maps.Clone(r.sets),
		White:        r.players[game.White],
		Black:        r.players[game.Black],
		Moves:        make([]string, len(moves)),
		ClockWhite:   r.clock.left(game.White, now).Milliseconds(),
		ClockBlack:   r.clock.left(game.Black, now).Milliseconds(),
		PeriodsWhite: r.clock.periodsLeft(game.White, now),
		PeriodsBlack: r.clock.periodsLeft(game.Black, now),
		StartedAt:    r.startedAt,
	}
	for i, m := range moves {
		snap.Moves[i] = encodeMove(m)
	}
	return snap
}

// persist ส่งสถานะล่าสุดไปเก็บ เรียกเมื่อที่นั่ง ตาเดิน หรือผลเกมเปลี่ยน
func (r *Room) persist() {
	if r.cfg.Store != nil {
		r.cfg.Store.SaveRoom(r.snapshot(time.Now()))
	}
}

// persistGame บันทึกเกมที่เพิ่งจบ
func (r *Room) persistGame(now time.Time) {
	if r.cfg.Store == nil {
		return
	}
	result, reason := r.game.Result()
	r.cfg.Store.SaveGame(GameRecord{
		RoomID:      r.id,
		WhiteID:     r.players[game.White],
		BlackID:     r.players[game.Black],
		PGN:         r.game.PGN(),
		Result:      result,
		Reason:      reason,
		TimeControl: r.clock.tc.String(),
		Variant:     string(r.game.Variant()),
		StartedAt:   r.startedAt,
		EndedAt:     now,
	})
}

// ErrBadSnapshot คือ snapshot ที่ใช้สร้างห้องกลับมาไม่ได้
var ErrBadSnapshot = errors.New("bad room snapshot")

// RestoreRoom สร้างห้องกลับมาจาก snapshot หลังเซิร์ฟเวอร์รีสตาร์ต
// เวลาที่เซิร์ฟเวอร์ดับไม่ถูกหักจากนาฬิกาของใคร
// ผู้เล่นทั้งสองถือว่าหลุดอยู่ และมีเวลา AbandonGrace ในการกลับเข้ามา
func (h *Hub) RestoreRoom(snap RoomSnapshot) error {
	room, err := h.roomFromSnapshot(snap)
	if err != nil {
		return err
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return ErrClosed
	}
	if _, exists := h.rooms[snap.ID]; exists {
		return fmt.Errorf("%w: room %s already exists", ErrBadSnapshot, snap.ID)
	}
	room.onFinish = h.roomFinished
	room.onRestart = h.roomRestarted
	room.publishActivity() // ยังไม่มี goroutine ของห้อง จึงเรียกจากตรงนี้ได้
	h.rooms[snap.ID] = room
	h.trackOpen(snap.ID, snap.CreatedBy)
	h.wg.Go(func() { room.run(h.stop) })
	return nil
}

func (h *Hub) roomFromSnapshot(snap RoomSnapshot) (*Room, error) {
	if !roomIDRe.MatchString(snap.ID) {
		return nil, fmt.Errorf("%w: id %q", ErrBadSnapshot, snap.ID)
	}
	tc, err := ParseTimeControl(snap.TimeControl)
	if err != nil {
		return nil, fmt.Errorf("%w: time control %q", ErrBadSnapshot, snap.TimeControl)
	}

	variant, ok := game.ParseVariant(snap.Variant)
	if !ok {
		return nil, fmt.Errorf("%w: game %q", ErrBadSnapshot, snap.Variant)
	}

	moves := make([]game.Move, len(snap.Moves))
	for i, s := range snap.Moves {
		if moves[i], err = decodeMove(s); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadSnapshot, err)
		}
	}
	g, err := game.ReplayVariant(variant, moves)
	if err != nil {
		return nil, fmt.Errorf("%w: replay: %v", ErrBadSnapshot, err)
	}

	room := newRoom(snap.ID, h.cfg, variant, tc, snap.CreatedBy, h.removeRoom)
	room.game = g
	for id, set := range snap.Sets {
		if setIDRe.MatchString(set) {
			room.sets[id] = set
		}
	}
	now := time.Now()

	switch snap.Status {
	case StatusWaiting:
		if len(moves) != 0 || snap.White != "" || snap.Black != "" {
			return nil, fmt.Errorf("%w: waiting room with a game in progress", ErrBadSnapshot)
		}
		seats := snap.Seats
		if len(seats) == 0 && snap.Pending != "" {
			seats = []string{snap.Pending}
		}
		if len(seats) > 2 || (len(seats) == 2 && seats[0] == seats[1]) || slices.Contains(seats, "") {
			return nil, fmt.Errorf("%w: bad lobby seats", ErrBadSnapshot)
		}
		room.seats = slices.Clone(seats)

	case StatusPlaying:
		if snap.White == "" || snap.Black == "" || snap.White == snap.Black || g.Over() {
			return nil, fmt.Errorf("%w: playing room without a live game", ErrBadSnapshot)
		}
		// byo-yomi: เวลาหลักเป็น 0 ได้ ยังมีช่วงเหลืออยู่
		outOfTime := func(ms int64, periods int) bool { return ms <= 0 && (tc.Periods == 0 || periods <= 0) }
		if !tc.Unlimited && (outOfTime(snap.ClockWhite, snap.PeriodsWhite) || outOfTime(snap.ClockBlack, snap.PeriodsBlack)) {
			return nil, fmt.Errorf("%w: clock already expired", ErrBadSnapshot)
		}
		room.status = StatusPlaying
		room.players[game.White] = snap.White
		room.players[game.Black] = snap.Black
		room.startedAt = snap.StartedAt
		room.clock.remaining[game.White] = time.Duration(snap.ClockWhite) * time.Millisecond
		room.clock.remaining[game.Black] = time.Duration(snap.ClockBlack) * time.Millisecond
		if tc.Periods > 0 {
			room.clock.periods[game.White] = min(snap.PeriodsWhite, tc.Periods)
			room.clock.periods[game.Black] = min(snap.PeriodsBlack, tc.Periods)
		}
		// โกะที่อยู่ในช่วงนับ: นาฬิกาหยุดอยู่ (หมากที่เลือกว่าตายไม่ได้บันทึกไว้ ต้องเลือกใหม่)
		if sc, ok := g.(game.Scorer); !ok || !sc.Scoring() {
			room.clock.start(g.Turn(), now)
		} else {
			room.scoringUntil = now.Add(h.cfg.ScoringLimit)
		}
		// ยังไม่มีใครเชื่อมต่อ: ทั้งสองฝั่งเริ่มนับเวลาผ่อนผันพร้อมกัน
		room.abandonAt[game.White] = now.Add(h.cfg.AbandonGrace)
		room.abandonAt[game.Black] = now.Add(h.cfg.AbandonGrace)

	default:
		return nil, fmt.Errorf("%w: status %q", ErrBadSnapshot, snap.Status)
	}
	return room, nil
}
