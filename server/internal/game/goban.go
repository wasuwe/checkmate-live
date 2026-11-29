package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// โกะ (หมากล้อม) กระดาน 9×9 (เจ้าของโปรเจกต์เลือก 2026-11-29)
//
//   - ฝ่ายดำวางก่อน แล้วผลัดกันวางหมากลงบนจุดตัดที่ว่าง ตาละ 1 เม็ด หรือผ่าน (ไม่วาง)
//   - หมากที่ติดกันในแนวตั้งแนวนอนเป็นกลุ่มเดียวกัน ช่องว่างที่อยู่ติดกลุ่มคือ "ลมหายใจ"
//     วางแล้วกลุ่มของอีกฝ่ายไม่เหลือลมหายใจ กลุ่มนั้นถูกกินออกจากกระดาน
//   - ห้ามวางจุดที่ทำให้กลุ่มของตัวเองไม่มีลมหายใจ ถ้าการวางนั้นไม่ได้กินหมากอีกฝ่าย (ห้ามฆ่าตัวตาย)
//   - ห้ามวางจนกระดานกลับไปเหมือนตำแหน่งที่เคยเกิดขึ้นแล้ว (กฎโค แบบ positional superko)
//   - ทั้งสองฝ่ายผ่านติดกัน เข้าช่วงนับ: ทั้งสองฝ่ายเลือกหมากที่ตาย (กดทีละกลุ่ม) แล้วกดยืนยันผล
//     เมื่อทั้งสองฝ่ายยืนยันการเลือกชุดเดียวกัน หมากที่ตายถูกเอาออก แล้วนับพื้นที่:
//     หมากของตัวเองบนกระดาน + จุดว่างที่ล้อมไว้ฝ่ายเดียว ฝ่ายขาวได้แต้มชดเชย (โคมิ) goKomi แต้ม ใครได้มากกว่าชนะ
//   - ระหว่างช่วงนับ ฝ่ายไหนไม่เห็นด้วยกดเล่นต่อได้ แล้วอีกฝ่ายได้วางก่อน (ตามกติกาญี่ปุ่นข้อ 9)
//
// ใช้กติกาสากลแบบจีน/AGA (เจ้าของโปรเจกต์สั่ง 2026-11-29 "ให้ใช้กฎสากล"): นับพื้นที่ โคมิ 7.5
// ห้ามฆ่าตัวตาย กฎโคแบบ positional superko และตกลงหมากตายร่วมกันก่อนนับ

const (
	goSize = 9
	// goKomi: แต้มชดเชยของฝ่ายขาว ครึ่งแต้มทำให้ไม่มีเสมอ
	goKomi = 7.5
	// goMaxPlies: วางหรือผ่านครบจำนวนนี้ (รวมสองฝ่าย) แล้วยังไม่จบ นับพื้นที่ทันที กันเกมที่ไม่มีวันจบ
	goMaxPlies = 300
	// GoPass คือค่าในช่องต้นทางและปลายทางของตาที่ผ่าน การวางหมากใช้จุดเดียวกันทั้งสองช่อง เช่น e5 → e5
	GoPass = "pass"
	// GoResume คือช่องต้นทางของตาที่ "เล่นต่อ" จากช่วงนับ ช่องปลายทางคือสีของฝ่ายที่ขอเล่นต่อ ("w" หรือ "b")
	// บันทึกไว้ในรายการตาเดินเพื่อให้เล่นซ้ำจากบันทึกได้ตำแหน่งเดิม
	GoResume = "resume"
	// ReasonScore คือจบเกมด้วยการนับพื้นที่ (โกะ)
	ReasonScore = "score"
)

const (
	goWhite = 'O'
	goBlack = 'o'
)

// GoGame คือเกมโกะหนึ่งเกม
type GoGame struct {
	board  [goSize * goSize]byte // ดัชนี = แถว*9 + คอลัมน์ (a1 = 0) ว่างคือ 0
	turn   Color
	moves  []Move
	caps   map[Color]int // จำนวนเม็ดที่แต่ละฝ่ายกินได้
	passes int           // จำนวนตาที่ผ่านติดกันล่าสุด
	seen   map[string]bool

	// ช่วงนับ: เริ่มเมื่อผ่านติดกันสองตา dead คือหมากที่ถูกเลือกว่าตาย accepted คือฝ่ายที่ยืนยันการเลือกชุดนี้แล้ว
	scoring  bool
	dead     map[int]bool
	accepted map[Color]bool

	result string
	reason string
}

// NewGo สร้างเกมโกะบนกระดานว่าง ฝ่ายดำวางก่อน
func NewGo() *GoGame {
	g, err := NewGoFromFEN("9/9/9/9/9/9/9/9/9 b")
	if err != nil {
		panic(err) // ตำแหน่งเริ่มต้นเป็นค่าคงที่ของเราเอง
	}
	return g
}

// NewGoFromFEN สร้างเกมจากตำแหน่งที่กำหนด "<กระดาน> <ฝ่ายที่ถึงตา> [ขาวกินได้ ดำกินได้]" (ใช้ใน test)
// กระดานเรียงจากแถว 9 ลงมาแถว 1 คั่นด้วย / ตัวเลขคือจุดว่างติดกัน O = หมากขาว o = หมากดำ
func NewGoFromFEN(fen string) (*GoGame, error) {
	bad := fmt.Errorf("bad go position %q", fen)
	fields := strings.Fields(fen)
	if (len(fields) != 2 && len(fields) != 4) || (fields[1] != "w" && fields[1] != "b") {
		return nil, bad
	}
	rows := strings.Split(fields[0], "/")
	if len(rows) != goSize {
		return nil, bad
	}
	g := &GoGame{turn: Color(fields[1]), caps: map[Color]int{}, seen: map[string]bool{}, dead: map[int]bool{}, accepted: map[Color]bool{}}
	for i, row := range rows {
		rank, file := goSize-1-i, 0
		for _, ch := range []byte(row) {
			switch {
			case ch >= '1' && ch <= '9':
				file += int(ch - '0')
			case ch == goWhite || ch == goBlack:
				if file >= goSize {
					return nil, bad
				}
				g.board[rank*goSize+file] = ch
				file++
			default:
				return nil, bad
			}
		}
		if file != goSize {
			return nil, bad
		}
	}
	if len(fields) == 4 {
		w, errW := strconv.Atoi(fields[2])
		b, errB := strconv.Atoi(fields[3])
		if errW != nil || errB != nil || w < 0 || b < 0 {
			return nil, bad
		}
		g.caps[White], g.caps[Black] = w, b
	}
	g.seen[goBoardKey(&g.board)] = true
	return g, nil
}

func (g *GoGame) Variant() Variant { return VariantGo }

// goPoint แปลงชื่อจุด เช่น "e5" เป็นดัชนี คอลัมน์ a–i แถว 1–9
func goPoint(s string) (int, bool) {
	if len(s) != 2 || s[0] < 'a' || s[0] >= 'a'+goSize || s[1] < '1' || s[1] >= '1'+goSize {
		return 0, false
	}
	return int(s[1]-'1')*goSize + int(s[0]-'a'), true
}

func goPointName(i int) string {
	return string([]byte{byte('a' + i%goSize), byte('1' + i/goSize)})
}

func goStone(c Color) byte {
	if c == White {
		return goWhite
	}
	return goBlack
}

func goNeighbors(i int) []int {
	r, c := i/goSize, i%goSize
	out := make([]int, 0, 4)
	if r > 0 {
		out = append(out, i-goSize)
	}
	if r < goSize-1 {
		out = append(out, i+goSize)
	}
	if c > 0 {
		out = append(out, i-1)
	}
	if c < goSize-1 {
		out = append(out, i+1)
	}
	return out
}

// goGroup คืนหมากทุกเม็ดในกลุ่มที่มีเม็ดบน start และจำนวนลมหายใจ (จุดว่างที่ติดกลุ่ม ไม่นับซ้ำ)
func goGroup(board *[goSize * goSize]byte, start int) (stones []int, liberties int) {
	color := board[start]
	seen := map[int]bool{start: true}
	libs := map[int]bool{}
	stack := []int{start}
	for len(stack) > 0 {
		at := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		stones = append(stones, at)
		for _, n := range goNeighbors(at) {
			switch {
			case board[n] == 0:
				libs[n] = true
			case board[n] == color && !seen[n]:
				seen[n] = true
				stack = append(stack, n)
			}
		}
	}
	return stones, len(libs)
}

func goBoardKey(board *[goSize * goSize]byte) string {
	var b strings.Builder
	for rank := goSize - 1; rank >= 0; rank-- {
		empty := 0
		for file := range goSize {
			p := board[rank*goSize+file]
			if p == 0 {
				empty++
				continue
			}
			if empty > 0 {
				b.WriteByte(byte('0' + empty))
				empty = 0
			}
			b.WriteByte(p)
		}
		if empty > 0 {
			b.WriteByte(byte('0' + empty))
		}
		if rank > 0 {
			b.WriteByte('/')
		}
	}
	return b.String()
}

// place ลองวางหมากของฝ่าย c ที่จุด i คืนกระดานหลังวาง จำนวนเม็ดที่กินได้ และวางได้ตามกติกาหรือไม่
func (g *GoGame) place(i int, c Color) (next [goSize * goSize]byte, captured int, ok bool) {
	if g.board[i] != 0 {
		return next, 0, false
	}
	next = g.board
	next[i] = goStone(c)
	enemy := goStone(c.Other())
	for _, n := range goNeighbors(i) {
		if next[n] != enemy {
			continue
		}
		if stones, libs := goGroup(&next, n); libs == 0 {
			for _, s := range stones {
				next[s] = 0
			}
			captured += len(stones)
		}
	}
	if _, libs := goGroup(&next, i); libs == 0 {
		return next, 0, false // ฆ่าตัวตาย
	}
	if g.seen[goBoardKey(&next)] {
		return next, 0, false // กระดานซ้ำตำแหน่งเดิม (โค)
	}
	return next, captured, true
}

// Legal คืนจุดที่ฝ่ายที่ถึงตาวางได้ทั้งหมดในรูป {"place": [...]} (ผ่านได้เสมอจึงไม่อยู่ในรายการ)
// ระหว่างช่วงนับวางไม่ได้ (ต้องกดเล่นต่อก่อน) จึงคืน nil
func (g *GoGame) Legal() map[string][]string {
	if g.Over() || g.scoring {
		return nil
	}
	points := []string{}
	for i := range g.board {
		if _, _, ok := g.place(i, g.turn); ok {
			points = append(points, goPointName(i))
		}
	}
	return map[string][]string{"place": points}
}

func (g *GoGame) Reach() map[string][]string { return nil }
func (g *GoGame) Check() string              { return "" }
func (g *GoGame) Count() *Count              { return nil }
func (g *GoGame) Forced() bool               { return false }

// Move วางหมาก (From = To = จุด) ผ่าน (From = To = "pass") หรือเล่นต่อจากช่วงนับ (From = "resume", To = สีของผู้ขอ)
func (g *GoGame) Move(m Move) error {
	if g.Over() {
		return ErrGameOver
	}
	if m.From == GoResume && m.Promo == "" {
		return g.resume(Color(m.To))
	}
	if m.Promo != "" || m.From != m.To || g.scoring {
		return ErrIllegalMove
	}
	mover := g.turn
	if m.From == GoPass {
		g.passes++
	} else {
		i, ok := goPoint(m.From)
		if !ok {
			return ErrIllegalMove
		}
		next, captured, legal := g.place(i, mover)
		if !legal {
			return ErrIllegalMove
		}
		g.board = next
		g.caps[mover] += captured
		g.passes = 0
		g.seen[goBoardKey(&g.board)] = true
	}
	g.moves = append(g.moves, Move{From: m.From, To: m.To})
	g.turn = mover.Other()
	switch {
	case len(g.moves) >= goMaxPlies:
		g.finishByScore() // เกมยาวเกินไป: นับเลยโดยไม่มีช่วงเลือกหมากตาย
	case g.passes >= 2:
		g.scoring = true
		clear(g.dead)
		clear(g.accepted)
	}
	return nil
}

// resume ออกจากช่วงนับกลับไปเล่นต่อ ฝ่ายตรงข้ามของผู้ขอได้วางก่อน
func (g *GoGame) resume(by Color) error {
	if !g.scoring || (by != White && by != Black) {
		return ErrIllegalMove
	}
	g.scoring = false
	g.passes = 0
	clear(g.dead)
	clear(g.accepted)
	g.turn = by.Other()
	g.moves = append(g.moves, Move{From: GoResume, To: string(by)})
	return nil
}

// Scoring บอกว่าเกมอยู่ในช่วงนับ (ผ่านติดกันสองตาแล้ว รอเลือกหมากตายและยืนยันผล)
func (g *GoGame) Scoring() bool { return g.scoring && !g.Over() }

// ScoringInfo คือสถานะของช่วงนับที่ส่งให้หน้าเว็บ
type ScoringInfo struct {
	Dead     []string `json:"dead"`
	Accepted []Color  `json:"accepted"`
}

// ScoringState คืนหมากที่ถูกเลือกว่าตายและฝ่ายที่ยืนยันแล้ว หรือ nil ถ้าไม่ได้อยู่ในช่วงนับ
func (g *GoGame) ScoringState() *ScoringInfo {
	if !g.Scoring() {
		return nil
	}
	info := &ScoringInfo{Dead: []string{}, Accepted: []Color{}}
	for i := range g.board {
		if g.dead[i] {
			info.Dead = append(info.Dead, goPointName(i))
		}
	}
	for _, c := range []Color{White, Black} {
		if g.accepted[c] {
			info.Accepted = append(info.Accepted, c)
		}
	}
	return info
}

// ToggleDead สลับหมากทั้งกลุ่มที่จุด point ระหว่าง "ตาย" กับ "เป็น" การยืนยันของทั้งสองฝ่ายถูกล้างเพราะผลเปลี่ยน
func (g *GoGame) ToggleDead(point string) error {
	i, ok := goPoint(point)
	if !g.Scoring() || !ok || g.board[i] == 0 {
		return ErrIllegalMove
	}
	stones, _ := goGroup(&g.board, i)
	mark := !g.dead[i]
	for _, s := range stones {
		if mark {
			g.dead[s] = true
		} else {
			delete(g.dead, s)
		}
	}
	clear(g.accepted)
	return nil
}

// Accept ให้ฝ่าย c ยืนยันการเลือกหมากตายตอนนี้ ทั้งสองฝ่ายยืนยันแล้ว เอาหมากที่ตายออกแล้วนับ เกมจบ
func (g *GoGame) Accept(c Color) error {
	if !g.Scoring() || (c != White && c != Black) {
		return ErrIllegalMove
	}
	g.accepted[c] = true
	if !g.accepted[White] || !g.accepted[Black] {
		return nil
	}
	// หมากที่ตายถูกยกออกเป็นเชลยของอีกฝ่าย กระดานใน FEN จึงเป็นกระดานที่ใช้นับจริง
	for i := range g.dead {
		if p := g.board[i]; p != 0 {
			g.caps[colorOfGoStone(p).Other()]++
			g.board[i] = 0
		}
	}
	g.scoring = false
	g.finishByScore()
	return nil
}

func colorOfGoStone(p byte) Color {
	if p == goWhite {
		return White
	}
	return Black
}

// Score นับพื้นที่ของแต่ละฝ่าย: หมากบนกระดาน + จุดว่างที่กลุ่มของมันแตะแต่หมากฝ่ายนั้นฝ่ายเดียว
// ฝ่ายขาวรวมโคมิแล้ว
func (g *GoGame) Score() (black, white float64) {
	b, w := goArea(&g.board)
	return float64(b), float64(w) + goKomi
}

func goArea(board *[goSize * goSize]byte) (black, white int) {
	seen := map[int]bool{}
	for i, p := range board {
		switch {
		case p == goBlack:
			black++
		case p == goWhite:
			white++
		case !seen[i]:
			// เขตว่าง: กระจายไปตามจุดว่างที่ติดกัน แล้วดูว่าขอบแตะหมากสีไหนบ้าง
			region, touches := 0, map[byte]bool{}
			stack := []int{i}
			seen[i] = true
			for len(stack) > 0 {
				at := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				region++
				for _, n := range goNeighbors(at) {
					if board[n] != 0 {
						touches[board[n]] = true
					} else if !seen[n] {
						seen[n] = true
						stack = append(stack, n)
					}
				}
			}
			if touches[goBlack] && !touches[goWhite] {
				black += region
			} else if touches[goWhite] && !touches[goBlack] {
				white += region
			}
		}
	}
	return black, white
}

func (g *GoGame) finishByScore() {
	black, white := g.Score()
	g.reason = ReasonScore
	switch {
	case white > black:
		g.result = winResult(White)
	case black > white:
		g.result = winResult(Black)
	default:
		g.result = "1/2-1/2"
	}
}

func (g *GoGame) Resign(c Color) { g.Forfeit(c, ReasonResign) }

func (g *GoGame) Forfeit(c Color, reason string) {
	if g.Over() {
		return
	}
	g.result, g.reason = winResult(c.Other()), reason
}

func (g *GoGame) Over() bool { return g.result != "" }

func (g *GoGame) Result() (result, reason string) { return g.result, g.reason }

// FEN คืน "<กระดาน> <ฝ่ายที่ถึงตา> <ขาวกินได้> <ดำกินได้>"
func (g *GoGame) FEN() string {
	return fmt.Sprintf("%s %s %d %d", goBoardKey(&g.board), g.turn, g.caps[White], g.caps[Black])
}

func (g *GoGame) Turn() Color { return g.turn }

func (g *GoGame) Ply() int { return len(g.moves) }

func (g *GoGame) LastMove() *Move {
	if len(g.moves) == 0 {
		return nil
	}
	m := g.moves[len(g.moves)-1]
	return &m
}

func (g *GoGame) Moves() []Move { return slices.Clone(g.moves) }

// PGN คืนบันทึกเกมเป็น SGF (รูปแบบมาตรฐานของโกะ) ฝ่ายดำวางก่อนเสมอ ตาที่ผ่านคือ B[] / W[]
func (g *GoGame) PGN() string {
	var b strings.Builder
	fmt.Fprintf(&b, "(;GM[1]FF[4]SZ[%d]KM[%.1f]RU[Chinese]", goSize, goKomi)
	if re := g.sgfResult(); re != "" {
		fmt.Fprintf(&b, "RE[%s]", re)
	}
	color := Black
	for _, m := range g.moves {
		if m.From == GoResume {
			// การเล่นต่อจากช่วงนับไม่ใช่ตาเดิน SGF ไม่มีสัญลักษณ์ของมัน แต่ฝ่ายตรงข้ามของผู้ขอได้วางก่อน
			color = Color(m.To).Other()
			continue
		}
		who := "B"
		if color == White {
			who = "W"
		}
		coord := ""
		if i, ok := goPoint(m.From); ok {
			// SGF: คอลัมน์ a = ซ้าย, แถว a = บนสุด
			coord = string([]byte{byte('a' + i%goSize), byte('a' + goSize - 1 - i/goSize)})
		}
		fmt.Fprintf(&b, ";%s[%s]", who, coord)
		color = color.Other()
	}
	b.WriteString(")")
	return b.String()
}

func (g *GoGame) sgfResult() string {
	if g.result == "" {
		return ""
	}
	if g.result == "1/2-1/2" {
		return "0"
	}
	winner := "B"
	if g.result == winResult(White) {
		winner = "W"
	}
	switch g.reason {
	case ReasonScore:
		black, white := g.Score()
		margin := white - black
		if margin < 0 {
			margin = -margin
		}
		return fmt.Sprintf("%s+%.1f", winner, margin)
	case ReasonResign:
		return winner + "+R"
	case ReasonTimeout:
		return winner + "+T"
	}
	return winner + "+F"
}

// Scorer คือเกมที่มีช่วงนับให้ผู้เล่นตกลงกันก่อนจบ (โกะ) ห้องใช้ผ่าน interface นี้
type Scorer interface {
	Scoring() bool
	ScoringState() *ScoringInfo
	ToggleDead(point string) error
	Accept(c Color) error
}

var _ Scorer = (*GoGame)(nil)
