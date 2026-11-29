// Package hub ดูแลห้องเกมทั้งหมดและการเชื่อมต่อ WebSocket
package hub

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"math/big"
	mrand "math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/wasuwe/checkmate-live/server/internal/auth"
	"github.com/wasuwe/checkmate-live/server/internal/game"
	"github.com/wasuwe/checkmate-live/server/internal/ratelimit"
)

// Config คือค่าตั้งของ Hub ค่าที่เว้นว่างจะใช้ค่าเริ่มต้น
type Config struct {
	// OriginPatterns คือ origin ที่อนุญาตให้เปิด WebSocket นอกเหนือจาก origin เดียวกับเซิร์ฟเวอร์
	OriginPatterns []string
	// AuthTimeout คือเวลาที่ให้ client ส่งข้อความ auth หลังเชื่อมต่อ
	AuthTimeout time.Duration
	// IdleTTL คือเวลาที่ห้องว่าง (ไม่มีใครอยู่และไม่ได้กำลังเล่น) อยู่ได้ก่อนถูกลบ
	IdleTTL time.Duration
	// FinishedTTL คือเวลาที่ห้องยังเปิดอยู่หลังเกมจบ ให้ผู้เล่นดูกระดานและผล ครบแล้วห้องปิดเองแม้ยังมีคนอยู่
	// (ค่าเริ่มต้น 1 นาที เจ้าของโปรเจกต์กำหนด) หน้าเว็บนับถอยหลังแล้วเล่นภาพปิดม่าน
	FinishedTTL time.Duration
	// AbandonGrace คือเวลาที่ผู้เล่นซึ่งหลุดระหว่างเกมกลับเข้ามาได้ก่อนถูกปรับแพ้
	AbandonGrace time.Duration
	// ScoringLimit คือเวลาของช่วงนับของโกะ (ค่าเริ่มต้น 2 นาที) นับใหม่ทุกครั้งที่การเลือกหมากตายเปลี่ยน
	// ครบแล้วนับตามหมากที่เลือกไว้ตอนนั้น (เจ้าของโปรเจกต์สั่ง 2026-11-29 กันฝ่ายที่ไม่ยอมยืนยันและไม่เล่นต่อ)
	ScoringLimit time.Duration
	// StartDelay คือเวลาตั้งแต่เกมเริ่มจนนาฬิกาของฝ่ายที่เดินก่อนเริ่มนับ
	// ให้หน้าเว็บเล่นภาพโยนเหรียญหาคนเริ่มก่อนโดยไม่กินเวลาของใคร (0 = นับทันที)
	StartDelay time.Duration
	// Store คือที่เก็บข้อมูลถาวร ถ้าเป็น nil ทุกอย่างอยู่ใน memory อย่างเดียว
	Store Store
	// Profiles หาชื่อและรูปของผู้ใช้ตอนเชื่อมต่อ ถ้าเป็น nil ทุกคนไม่มีชื่อ
	// ถูกเรียกจาก goroutine ของ connection (ไม่ใช่ของห้อง) จึงรอฐานข้อมูลได้
	Profiles func(ctx context.Context, userID string) PlayerProfile
	// ClientIP คืนตัวระบุเครื่องของผู้ส่งคำขอ ใช้จำกัดจำนวน connection ต่อ IP
	// ถ้าเป็น nil ใช้ที่อยู่ของ connection
	ClientIP func(*http.Request) string
	// MaxConnsPerIP และ MaxConnsPerUser คือจำนวน WebSocket ที่เปิดพร้อมกันได้
	MaxConnsPerIP   int
	MaxConnsPerUser int
	// MessageRate คือความถี่ของข้อความที่รับต่อ connection
	MessageRate ratelimit.Rule
	// MaxRooms คือจำนวนห้องทั้งหมดที่เซิร์ฟเวอร์เก็บได้
	MaxRooms int
	// MaxOpenRoomsPerUser คือจำนวนห้องที่ยังไม่จบซึ่งผู้ใช้หนึ่งคนสร้างค้างไว้ได้
	MaxOpenRoomsPerUser int
	// Lobby เปิดห้องรอก่อนเกม: ผู้เล่นสองคนต้องกด "พร้อม" ทั้งคู่ แล้วนับถอยหลัง LobbyCountdown จึงเริ่มเกม
	// ถ้าเป็น false เกมเริ่มทันทีที่คนที่สองเข้าห้อง (พฤติกรรมเดิม ใช้ใน test ที่ไม่เกี่ยวกับห้องรอ)
	Lobby bool
	// LobbyCountdown คือเวลานับถอยหลังหลังทุกคนพร้อม (ค่าเริ่มต้น 3 วินาที ค่าติดลบ = ไม่นับ เริ่มทันที)
	LobbyCountdown time.Duration
	// JoinRate คือความถี่ที่ IP หนึ่งขอเข้าห้องได้ (นับทั้งรหัสที่ถูกและผิด) กันการไล่เดารหัสห้อง 6 หลัก
	JoinRate ratelimit.Rule
	// OnReport ถูกเรียกเมื่อมีคนรายงานข้อความแชท เรียกจาก goroutine ของห้อง จึงต้องคืนทันที
	OnReport func(ChatReport)
	// CoinFlip ใช้สุ่มสี คืน true เพื่อสลับให้คนที่เข้าทีหลังเป็นขาว (test กำหนดเองได้)
	CoinFlip func() bool
	Logger   *slog.Logger
}

func (c Config) withDefaults() Config {
	if c.AuthTimeout == 0 {
		c.AuthTimeout = 5 * time.Second
	}
	if c.IdleTTL == 0 {
		c.IdleTTL = 10 * time.Minute
	}
	if c.FinishedTTL == 0 {
		c.FinishedTTL = time.Minute
	}
	if c.AbandonGrace == 0 {
		c.AbandonGrace = 60 * time.Second
	}
	if c.ScoringLimit == 0 {
		c.ScoringLimit = 2 * time.Minute
	}
	if c.ClientIP == nil {
		c.ClientIP = func(r *http.Request) string { return ratelimit.ClientIP(r, "") }
	}
	if c.MaxConnsPerIP == 0 {
		c.MaxConnsPerIP = 40 // เผื่อหลายคนใช้อินเทอร์เน็ตเดียวกัน เช่น ในโรงเรียน
	}
	if c.MaxConnsPerUser == 0 {
		c.MaxConnsPerUser = 8
	}
	if c.MessageRate.Every == 0 {
		c.MessageRate = ratelimit.Rule{Every: 100 * time.Millisecond, Burst: 20}
	}
	if c.MaxRooms == 0 {
		c.MaxRooms = 1000
	}
	if c.LobbyCountdown == 0 {
		c.LobbyCountdown = 3 * time.Second
	}
	if c.JoinRate.Every == 0 {
		// 30 ครั้งรวด แล้ว 1 ครั้งทุก 4 วินาที (15 ครั้งต่อนาที) เผื่อหลายคนที่ใช้อินเทอร์เน็ตเดียวกัน
		c.JoinRate = ratelimit.Rule{Every: 4 * time.Second, Burst: 30}
	}
	if c.MaxOpenRoomsPerUser == 0 {
		c.MaxOpenRoomsPerUser = 5
	}
	if c.CoinFlip == nil {
		c.CoinFlip = func() bool { return mrand.IntN(2) == 0 }
	}
	if c.Logger == nil {
		c.Logger = slog.New(slog.DiscardHandler)
	}
	return c
}

var (
	// ErrClosed คือ Hub ถูกปิดแล้ว
	ErrClosed = errors.New("hub closed")
	// ErrServerFull คือจำนวนห้องทั้งเซิร์ฟเวอร์เต็มแล้ว
	ErrServerFull = errors.New("server is full")
	// ErrTooManyRooms คือผู้ใช้คนนี้มีห้องที่ยังไม่จบค้างอยู่ครบจำนวนแล้ว
	ErrTooManyRooms = errors.New("too many open rooms")
)

// Hub เก็บห้องทั้งหมดและส่งต่อ connection ไปยังห้องที่ถูกต้อง
type Hub struct {
	cfg  Config
	auth auth.Authenticator

	ipConns   *ratelimit.Counter
	userConns *ratelimit.Counter
	joins     *ratelimit.Limiter // ต่อ IP

	mu    sync.Mutex
	rooms map[string]*Room
	// open คือห้องที่ยังไม่จบ (รหัสห้อง → ผู้สร้าง) และ openBy คือจำนวนต่อผู้สร้าง
	open   map[string]string
	openBy map[string]int
	closed bool
	stop   chan struct{}
	wg     sync.WaitGroup
}

// New สร้าง Hub
func New(cfg Config, authn auth.Authenticator) *Hub {
	cfg = cfg.withDefaults()
	return &Hub{
		cfg:       cfg,
		auth:      authn,
		ipConns:   ratelimit.NewCounter(cfg.MaxConnsPerIP),
		userConns: ratelimit.NewCounter(cfg.MaxConnsPerUser),
		joins:     ratelimit.New(cfg.JoinRate),
		rooms:     map[string]*Room{},
		open:      map[string]string{},
		openBy:    map[string]int{},
		stop:      make(chan struct{}),
	}
}

// CreateRoom สร้างห้องใหม่และคืนรหัสห้อง ถ้า tc เป็นค่าว่างจะใช้ DefaultTimeControl
func (h *Hub) CreateRoom(tc TimeControl) (string, error) {
	return h.CreateRoomBy(tc, "")
}

// CreateRoomBy เหมือน CreateRoom แต่บันทึก user ID ของผู้สร้างห้องไว้ด้วย
func (h *Hub) CreateRoomBy(tc TimeControl, createdBy string) (string, error) {
	return h.CreateGameRoom(game.VariantChess, tc, createdBy)
}

// CreateGameRoom สร้างห้องของเกมชนิดที่กำหนด
func (h *Hub) CreateGameRoom(variant game.Variant, tc TimeControl, createdBy string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return "", ErrClosed
	}
	if len(h.rooms) >= h.cfg.MaxRooms {
		return "", ErrServerFull
	}
	if createdBy != "" && h.openBy[createdBy] >= h.cfg.MaxOpenRoomsPerUser {
		return "", ErrTooManyRooms
	}

	var id string
	for {
		var err error
		if id, err = newRoomID(); err != nil {
			return "", err
		}
		if _, exists := h.rooms[id]; !exists {
			break
		}
	}

	room := newRoom(id, h.cfg, variant, tc, createdBy, h.removeRoom)
	room.onFinish = h.roomFinished
	room.onRestart = h.roomRestarted
	h.rooms[id] = room
	h.trackOpen(id, createdBy)
	room.persist() // ยังไม่มี goroutine ของห้อง จึงเรียกจากตรงนี้ได้
	h.wg.Go(func() { room.run(h.stop) })
	return id, nil
}

// RoomCount คืนจำนวนห้องที่ยังเปิดอยู่
func (h *Hub) RoomCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

// RoomExists บอกว่ามีห้องรหัสนี้เปิดอยู่หรือไม่ ให้หน้าแรกแจ้งได้ทันทีเมื่อกรอกรหัสที่ไม่มีห้อง
// ใช้โควตาเดียวกับการขอเข้าห้อง (ต่อ IP) จึงใช้ไล่เดารหัสห้องไม่ได้เร็วกว่าเดิม allowed เป็น false เมื่อเกินโควตา
func (h *Hub) RoomExists(r *http.Request, id string) (exists, allowed bool) {
	if !h.joins.Allow(h.cfg.ClientIP(r)) {
		return false, false
	}
	return roomIDRe.MatchString(id) && h.room(id) != nil, true
}

func (h *Hub) room(id string) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rooms[id]
}

func (h *Hub) removeRoom(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.rooms, id)
	h.untrackOpen(id)
}

// roomFinished ถูกเรียกเมื่อเกมในห้องจบ ห้องนั้นไม่นับเป็นห้องค้างของผู้สร้างอีก
func (h *Hub) roomFinished(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.untrackOpen(id)
}

// roomRestarted ถูกเรียกเมื่อห้องเริ่มเกมใหม่หลังเล่นต่อ ห้องนั้นกลับมานับเป็นห้องค้างของผู้สร้าง
func (h *Hub) roomRestarted(id, createdBy string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, tracked := h.open[id]; !tracked {
		h.trackOpen(id, createdBy)
	}
}

// trackOpen และ untrackOpen ต้องเรียกขณะถือ h.mu
func (h *Hub) trackOpen(id, createdBy string) {
	if createdBy == "" {
		return
	}
	h.open[id] = createdBy
	h.openBy[createdBy]++
}

func (h *Hub) untrackOpen(id string) {
	createdBy, ok := h.open[id]
	if !ok {
		return
	}
	delete(h.open, id)
	if h.openBy[createdBy] <= 1 {
		delete(h.openBy, createdBy)
	} else {
		h.openBy[createdBy]--
	}
}

// Close ปิดทุกห้องและรอจนทุก goroutine ของห้องจบ
func (h *Hub) Close() {
	h.mu.Lock()
	if !h.closed {
		h.closed = true
		close(h.stop)
	}
	h.mu.Unlock()
	h.wg.Wait()
}

// รหัสห้องเป็นตัวอักษรผสมตัวเลข 6 ตัว เช่น "K7Q 2XM" (เจ้าของโปรเจกต์กำหนด 2026-11-27 แทนตัวเลขล้วน 6 หลัก
// ที่มีแค่ 900,000 แบบและเดาได้ง่ายเกินไป)
//
//   - ใช้ตัวอักษรภาษาอังกฤษพิมพ์ใหญ่และตัวเลข ยกเว้นตัวที่สับสนกันง่าย: 0 O 1 I L (เหลือ 31 ตัว)
//   - ต้องมีทั้งตัวอักษรและตัวเลขอย่างน้อยอย่างละหนึ่งตัว จึงไม่ซ้ำกับคำภาษาอังกฤษหรือตัวเลขทั่วไปในข้อความ
//   - จำนวนรหัสที่เป็นไปได้: 31^6 − 23^6 − 8^6 ≈ 739 ล้านแบบ (เดิม 900,000) ร่วมกับการจำกัดจำนวนครั้งที่ IP หนึ่ง
//     ลองเข้าห้อง (Config.JoinRate) การสุ่มเดาให้เจอห้องที่เปิดอยู่จึงแทบเป็นไปไม่ได้
//   - คนที่เดาเข้ามาได้ก็ยังเป็นได้แค่ผู้ชม เว้นแต่ห้องยังรอคู่แข่งอยู่
//
// รหัสถูกนำกลับมาใช้ใหม่ได้หลังห้องปิด ตารางที่อ้างรหัสห้องจึงต้องไม่ถือว่ารหัสไม่ซ้ำตลอดกาล
const roomIDAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

const roomIDLength = 6

func newRoomID() (string, error) {
	max := big.NewInt(int64(len(roomIDAlphabet)))
	for {
		b := make([]byte, roomIDLength)
		for i := range b {
			n, err := rand.Int(rand.Reader, max)
			if err != nil {
				return "", err
			}
			b[i] = roomIDAlphabet[n.Int64()]
		}
		if id := string(b); roomIDRe.MatchString(id) && strings.ContainsAny(id, "23456789") && strings.IndexFunc(id, isLetter) >= 0 {
			return id, nil
		}
	}
}

func isLetter(r rune) bool { return r >= 'A' && r <= 'Z' }
