package hub

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"

	"github.com/wasuwe/checkmate-live/server/internal/game"
)

// ---------- Client → Server ----------

// ชนิดข้อความขาเข้า
const (
	msgAuth     = "auth"
	msgJoin     = "join"
	msgMove     = "move"
	msgResign   = "resign"
	msgChat     = "chat"
	msgReport   = "report"
	msgReady    = "ready"
	msgKick     = "kick"
	msgSet      = "set"
	msgRematch  = "rematch"
	msgPing     = "ping"
	msgTakeover = "takeover"
	// msgScore คือการกระทำในช่วงนับของโกะ: action = "mark" (สลับหมากที่จุด at ว่าตาย/เป็น) "accept" หรือ "resume"
	msgScore = "score"
)

// inbound คือข้อความขาเข้าทุกชนิดรวมกัน field ที่ไม่รู้จักจะถูกปฏิเสธ
type inbound struct {
	Type   string `json:"type"`
	Token  string `json:"token,omitempty"`
	Room   string `json:"room,omitempty"`
	Ply    *int   `json:"ply,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Promo  string `json:"promo,omitempty"`
	Text   string `json:"text,omitempty"`
	ID     *int   `json:"id,omitempty"`
	Ready  *bool  `json:"ready,omitempty"`
	Set    string `json:"set,omitempty"`
	Device string `json:"device,omitempty"`
	Action string `json:"action,omitempty"`
	At     string `json:"at,omitempty"`
}

var (
	errBadMessage = errors.New("bad message")

	// ช่องของกระดาน 8×8 หรือจุดบนกระดานโกะ 9×9 (a1–i9) หรือ "pass" (ผ่านของโกะ) กติกาของแต่ละเกมตรวจอีกชั้นว่าใช้ได้ไหม
	squareRe = regexp.MustCompile(`^(?:[a-i][1-9]|pass)$`)
	promoRe  = regexp.MustCompile(`^[qrbn]?$`)
	// รหัสชุดหมากรุกที่ผู้เล่นเลือก หน้าเว็บเป็นผู้รู้ว่ารหัสไหนคือชุดอะไร (รหัสที่ไม่รู้จักใช้ชุดของผู้ดูแทน)
	setIDRe = regexp.MustCompile(`^[a-z0-9-]{1,24}$`)
	// ตัวอักษรผสมตัวเลข 6 ตัว (ดู newRoomID) หรือรหัสตัวเลข 6 หลักแบบเดิม ซึ่งยังรับไว้ให้ห้องที่เปิดค้างก่อนเปลี่ยน
	// กู้คืนและเข้าได้จนกว่าจะปิดไปเอง
	roomIDRe = regexp.MustCompile(`^(?:[A-HJKMNP-Z2-9]{6}|[1-9][0-9]{5})$`)
	// รหัสเครื่องที่หน้าเว็บสุ่มเองและเก็บไว้ในเบราว์เซอร์ ใช้แยกว่าผู้ใช้คนเดียวกันเข้าห้องจากเครื่องอื่นหรือแท็บอื่นของเครื่องเดิม
	deviceRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,40}$`)
)

// decodeInbound แปลงและตรวจรูปแบบข้อความ ห้ามมี field แปลกปลอมหรือข้อมูลต่อท้าย
func decodeInbound(data []byte) (inbound, error) {
	var m inbound
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return inbound{}, errBadMessage
	}
	if _, err := dec.Token(); err != io.EOF {
		return inbound{}, errBadMessage
	}

	// inbound เป็น struct รวมของทุกชนิดข้อความ จึงต้องตรวจเองว่าไม่มี field ของชนิดอื่นปนมา
	// allowed คือข้อความเดียวกันที่เหลือเฉพาะ field ของชนิดนั้น ถ้าไม่เท่ากับ m แปลว่ามี field เกิน
	allowed := inbound{Type: m.Type}
	switch m.Type {
	case msgAuth:
		allowed.Token = m.Token
	case msgJoin:
		allowed.Room, allowed.Device = m.Room, m.Device
	case msgMove:
		allowed.Ply, allowed.From, allowed.To, allowed.Promo = m.Ply, m.From, m.To, m.Promo
	case msgChat:
		allowed.Text = m.Text
	case msgReport:
		allowed.ID = m.ID
	case msgReady:
		allowed.Ready = m.Ready
	case msgSet:
		allowed.Set = m.Set
	case msgScore:
		allowed.Action, allowed.At = m.Action, m.At
	}
	if m != allowed {
		return inbound{}, errBadMessage
	}

	switch m.Type {
	case msgAuth:
		if m.Token == "" {
			return inbound{}, errBadMessage
		}
	case msgJoin:
		// device ไม่บังคับ: หน้าเว็บรุ่นเก่าที่ยังค้างอยู่ในเบราว์เซอร์ไม่ส่งมา
		if !roomIDRe.MatchString(m.Room) || (m.Device != "" && !deviceRe.MatchString(m.Device)) {
			return inbound{}, errBadMessage
		}
	case msgMove:
		if m.Ply == nil || *m.Ply < 0 ||
			!squareRe.MatchString(m.From) || !squareRe.MatchString(m.To) || !promoRe.MatchString(m.Promo) {
			return inbound{}, errBadMessage
		}
	case msgScore:
		switch m.Action {
		case scoreMark:
			if !squareRe.MatchString(m.At) || m.At == game.GoPass {
				return inbound{}, errBadMessage
			}
		case scoreAccept, scoreResume:
			if m.At != "" {
				return inbound{}, errBadMessage
			}
		default:
			return inbound{}, errBadMessage
		}
	case msgPing:
		// ไม่มี field เพิ่ม: หน้าเว็บถามว่าการเชื่อมต่อยังใช้ได้อยู่ไหม เซิร์ฟเวอร์ตอบ pong
	case msgRematch:
		// ไม่มี field เพิ่ม: ผู้ขอเล่นต่อคือเจ้าของ connection
	case msgTakeover:
		// ไม่มี field เพิ่ม: ย้ายมาเล่นที่เครื่องของ connection นี้ เครื่องอื่นของผู้ใช้คนเดียวกันออกจากห้อง
	case msgKick:
		// ไม่มี field เพิ่ม: คนที่ถูกให้ออกคือผู้เล่นอีกคนในห้องรอเสมอ เซิร์ฟเวอร์ไม่รับว่าจะให้ใครออกจาก client
	case msgResign:
		// ไม่มี field เพิ่ม: ผู้แพ้คือเจ้าของ connection เซิร์ฟเวอร์ไม่รับ winner/color จาก client
	case msgChat:
		text, ok := cleanChatText(m.Text)
		if !ok {
			return inbound{}, errBadMessage
		}
		m.Text = text
	case msgReport:
		if m.ID == nil || *m.ID < 1 {
			return inbound{}, errBadMessage
		}
	case msgReady:
		if m.Ready == nil {
			return inbound{}, errBadMessage
		}
	case msgSet:
		if !setIDRe.MatchString(m.Set) {
			return inbound{}, errBadMessage
		}
	default:
		return inbound{}, errBadMessage
	}
	return m, nil
}

// ---------- Server → Client ----------

// รหัส error ที่ส่งให้ client
const (
	errCodeBadMessage    = "bad_message"
	errCodeUnauthorized  = "unauthorized"
	errCodeRoomNotFound  = "room_not_found"
	errCodeAlreadyJoined = "already_joined"
	errCodeNotJoined     = "not_joined"
	errCodeNotAPlayer    = "not_a_player"
	errCodeGameNotActive = "game_not_active"
	errCodeNotYourTurn   = "not_your_turn"
	errCodeStaleMove     = "stale_move"
	errCodeIllegalMove   = "illegal_move"

	errCodeChatRateLimited = "chat_rate_limited"
	// errCodeRateLimited คือส่งข้อความถี่เกินโควตาของ connection ข้อความนั้นถูกทิ้ง
	errCodeRateLimited = "rate_limited"
	// errCodeTooManyConnections คือผู้ใช้คนนี้เปิด connection พร้อมกันครบจำนวนแล้ว
	errCodeTooManyConnections = "too_many_connections"
)

// Status คือสถานะของห้อง
type Status string

const (
	StatusWaiting  Status = "waiting"
	StatusPlaying  Status = "playing"
	StatusFinished Status = "finished"
)

// บทบาทของผู้ใช้ในห้อง
const (
	rolePlayer    = "player"
	roleSpectator = "spectator"
)

type authOKMsg struct {
	Type   string `json:"type"` // "auth_ok"
	UserID string `json:"userId"`
}

type errorMsg struct {
	Type string `json:"type"` // "error"
	Code string `json:"code"`
}

type gameOverMsg struct {
	Type   string `json:"type"` // "game_over"
	Result string `json:"result"`
	Reason string `json:"reason"`
}

type moveInfo struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type playerInfo struct {
	Connected bool `json:"connected"`
	// GraceLeft คือจำนวนวินาทีที่ผู้เล่นซึ่งหลุดอยู่ยังกลับเข้ามาได้ก่อนถูกปรับแพ้ (มีเฉพาะตอนหลุด)
	GraceLeft int `json:"graceLeft,omitempty"`
	// Name และ Avatar มาจากโปรไฟล์ของผู้ใช้ที่ login (ว่างถ้าไม่ได้ตั้ง) ไม่มีการส่ง user ID ของคู่แข่ง
	Name   string `json:"name,omitempty"`
	Avatar string `json:"avatar,omitempty"`
	// Guest คือผู้เล่นที่ไม่ได้ login
	Guest bool `json:"guest,omitempty"`
	// Sender คือเลขประจำตัวในแชทของผู้เล่นคนนี้ ให้ฝั่งเว็บใส่ชื่อให้ข้อความที่ส่งตั้งแต่อยู่ในห้องรอ
	Sender string `json:"sender,omitempty"`
	// Set คือรหัสชุดหมากรุกที่ผู้เล่นคนนี้เลือกไว้ในห้องรอ (ว่างถ้าไม่ได้เลือก) ครึ่งกระดานและตัวหมากของฝั่งนี้วาดด้วยชุดนี้
	Set string `json:"set,omitempty"`
}

// spectatorInfo คือผู้ชมหนึ่งคนที่กำลังเปิดห้องอยู่ (ไม่มีการส่ง user ID)
type spectatorInfo struct {
	Name   string `json:"name,omitempty"`
	Avatar string `json:"avatar,omitempty"`
	Guest  bool   `json:"guest,omitempty"`
}

// maxSpectatorsListed คือจำนวนผู้ชมสูงสุดที่ส่งรายชื่อไปกับ state (ที่เหลือบอกเป็นจำนวนใน Watching)
const maxSpectatorsListed = 12

// lobbySeat คือที่นั่งหนึ่งที่ในห้องรอ (ยังไม่มีสี สีถูกสุ่มตอนเริ่มเกม)
type lobbySeat struct {
	Name      string `json:"name,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
	Guest     bool   `json:"guest,omitempty"`
	Connected bool   `json:"connected"`
	Ready     bool   `json:"ready"`
	// You คือที่นั่งของผู้รับข้อความนี้
	You    bool   `json:"you,omitempty"`
	Sender string `json:"sender,omitempty"`
	// Host คือที่นั่งของเจ้าของห้อง
	Host bool `json:"host,omitempty"`
	// Set คือรหัสชุดหมากรุกที่คนนี้เลือกไว้ ("" = ยังไม่ได้เลือก) หน้าเว็บใช้แสดงตัวละครของชุดบนที่นั่ง
	Set string `json:"set,omitempty"`
}

// lobbyInfo คือสถานะของห้องรอ มีเฉพาะตอน status เป็น waiting และเปิดใช้ห้องรอ
type lobbyInfo struct {
	Seats []lobbySeat `json:"seats"`
	// Countdown คือมิลลิวินาทีที่เหลือก่อนเกมเริ่ม (มีเฉพาะตอนทุกคนพร้อมแล้ว)
	Countdown int64 `json:"countdown,omitempty"`
	// CanKick คือผู้รับข้อความนี้เป็นเจ้าของห้อง และมีผู้เล่นอีกคนที่ให้ออกจากที่นั่งได้
	CanKick bool `json:"canKick,omitempty"`
	// Removed คือผู้รับข้อความนี้ถูกเจ้าของห้องให้ออกจากที่นั่งแล้ว (ยังดูเกมได้ แต่กลับมานั่งไม่ได้)
	Removed bool `json:"removed,omitempty"`
}

// clockInfo คือเวลาที่เหลือของแต่ละฝั่งเป็นมิลลิวินาที ณ ตอนที่ส่งข้อความ
// Running คือฝั่งที่นาฬิกากำลังเดิน ("" = หยุด) ฝั่งเว็บนับต่อเองเพื่อแสดงผลเท่านั้น
type clockInfo struct {
	White   int64      `json:"w"`
	Black   int64      `json:"b"`
	Running game.Color `json:"running"`
	// Delay คือมิลลิวินาทีที่เหลือก่อนนาฬิกาของฝั่ง Running จะเริ่มนับ (มีเฉพาะช่วงโยนเหรียญตอนเริ่มเกม)
	Delay int64 `json:"delay,omitempty"`
	// Byo มีเฉพาะเวลาแบบ byo-yomi: White/Black คือเวลาที่เหลือของช่วงที่กำลังใช้ (เวลาหลัก หรือเวลาในช่วง)
	Byo *byoInfo `json:"byo,omitempty"`
}

// byoInfo คือสถานะ byo-yomi ของสองฝั่ง Period คือความยาวของแต่ละช่วงเป็นมิลลิวินาที
type byoInfo struct {
	Period int64   `json:"period"`
	White  byoSide `json:"w"`
	Black  byoSide `json:"b"`
}

type byoSide struct {
	// Periods คือจำนวนช่วงที่เหลือ In คือใช้เวลาหลักหมดแล้ว กำลังอยู่ในช่วง
	Periods int  `json:"periods"`
	In      bool `json:"in,omitempty"`
}

type youInfo struct {
	Role  string     `json:"role"`
	Color game.Color `json:"color"` // "" ถ้าเป็นคนดู หรือยังไม่ได้สุ่มสี
	// Elsewhere = connection นี้เข้าห้องมาตอนที่ผู้ใช้คนเดียวกันเปิดห้องนี้อยู่ในอีกเครื่อง และเครื่องนั้นยังอยู่
	// หน้าเว็บถามว่าจะย้ายมาเล่นที่เครื่องนี้ไหม (ส่ง takeover) เครื่องที่อยู่มาก่อนไม่ได้ค่านี้
	Elsewhere bool `json:"elsewhere,omitempty"`
}

// stateMsg คือภาพรวมทั้งหมดของห้อง ส่งทุกครั้งที่มีอะไรเปลี่ยน
// client ที่เพิ่งเข้าหรือ reconnect ใช้ข้อความนี้ข้อความเดียวก็วาดหน้าจอได้ครบ
type stateMsg struct {
	Type   string `json:"type"` // "state"
	Room   string `json:"room"`
	Status Status `json:"status"`
	// Game คือชนิดของเกม ("chess", "makruk", "checkers", "neeb", "go")
	Game     game.Variant               `json:"game"`
	FEN      string                     `json:"fen"`
	Turn     game.Color                 `json:"turn"`
	Ply      int                        `json:"ply"`
	LastMove *moveInfo                  `json:"lastMove,omitempty"`
	Players  map[game.Color]*playerInfo `json:"players,omitempty"`
	You      youInfo                    `json:"you"`
	// TimeControl เช่น "10+0" (นาที+วินาทีที่บวกต่อตา) หรือ "none" = ไม่จับเวลา (เวลาใน Clock เป็น 0 และไม่มีความหมาย)
	TimeControl string    `json:"tc"`
	Clock       clockInfo `json:"clock"`
	Result      string    `json:"result,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	// Legal, Check, Count มีเฉพาะเกมที่หน้าเว็บไม่ได้คำนวณกติกาเอง และเฉพาะระหว่างเล่น
	// Legal: ช่องต้นทาง → ช่องปลายทางของฝ่ายที่ถึงตา, Check: ช่องของขุนที่ถูกรุก
	Legal map[string][]string `json:"legal,omitempty"`
	Check string              `json:"check,omitempty"`
	// Reach: ช่องที่หมากของฝ่ายที่ยังไม่ถึงตาเดินไปได้ตามวิธีเดินของมัน ใช้แสดงเส้นทางเดินเมื่อชี้ที่หมากเท่านั้น
	Reach map[string][]string `json:"reach,omitempty"`
	Count *game.Count         `json:"count,omitempty"`
	// Forced คือฝ่ายที่ถึงตาต้องกิน (หมากฮอสบังคับกิน)
	Forced bool `json:"forced,omitempty"`
	// Scoring คือช่วงนับของโกะ (ผ่านติดกันสองตาแล้ว): หมากที่ถูกเลือกว่าตาย และฝ่ายที่ยืนยันผลแล้ว
	Scoring *game.ScoringInfo `json:"scoring,omitempty"`
	// ScoringLeft คือมิลลิวินาทีที่เหลือก่อนช่วงนับหมดเวลาแล้วนับตามหมากที่เลือกไว้ (มีเฉพาะช่วงนับ)
	ScoringLeft int64 `json:"scoringLeft,omitempty"`
	// Spectators คือผู้ชมที่กำลังเปิดห้องอยู่ (สูงสุด maxSpectatorsListed คน) และ Watching คือจำนวนผู้ชมทั้งหมด
	Spectators []spectatorInfo `json:"spectators,omitempty"`
	Watching   int             `json:"watching,omitempty"`
	// Rematch คือสีของผู้เล่นที่กด "เล่นต่อ" แล้วหลังเกมจบ (เกมใหม่เริ่มเมื่อกดครบสองคน)
	Rematch []game.Color `json:"rematch,omitempty"`
	// Round คือลำดับของเกมในห้องนี้ เริ่มที่ 0 และเพิ่มทุกครั้งที่เล่นต่อ ให้หน้าเว็บรู้ว่าเป็นเกมใหม่แม้ ply กลับเป็น 0
	Round int `json:"round,omitempty"`
	// CloseIn คือมิลลิวินาทีที่เหลือก่อนห้องปิดเอง (มีเฉพาะหลังเกมจบ)
	CloseIn int64 `json:"closeIn,omitempty"`
	// Lobby มีเฉพาะตอนรอเริ่มเกม
	Lobby *lobbyInfo `json:"lobby,omitempty"`
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // ชนิดข้อความเป็นของเราเองทั้งหมด marshal ต้องไม่พลาด
	}
	return b
}

// pongMsg คือคำตอบของ ping หน้าเว็บใช้ตรวจว่าการเชื่อมต่อยังส่งข้อมูลถึงกันได้จริง
// (ping ของ WebSocket เองหน้าเว็บมองไม่เห็น จึงรู้ไม่ได้ว่าเส้นทางขาด เช่น มือถือสลับเครือข่ายหรือถูกพักหน้าไว้)
var pongMsg = mustJSON(struct {
	Type string `json:"type"`
}{Type: "pong"})

// movedMsg บอก connection ว่าผู้ใช้ย้ายไปเล่นห้องนี้ที่อีกเครื่องแล้ว connection นี้ออกจากห้องและหน้าเว็บต้องไม่ต่อกลับเข้ามาเอง
var movedMsg = mustJSON(struct {
	Type string `json:"type"`
}{Type: "moved"})

func encodeError(code string) []byte {
	return mustJSON(errorMsg{Type: "error", Code: code})
}

// การกระทำในช่วงนับของโกะ (ข้อความ score)
const (
	scoreMark   = "mark"
	scoreAccept = "accept"
	scoreResume = "resume"
)
