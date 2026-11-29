package game

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func mustGo(t *testing.T, fen string) *GoGame {
	t.Helper()
	g, err := NewGoFromFEN(fen)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func place(t *testing.T, g *GoGame, points ...string) {
	t.Helper()
	for _, p := range points {
		if err := g.Move(Move{From: p, To: p}); err != nil {
			t.Fatalf("place %s: %v (%s)", p, err, g.FEN())
		}
	}
}

func goLegal(g *GoGame) []string { return g.Legal()["place"] }

func TestGoStart(t *testing.T) {
	g := NewGo()
	if got, want := g.FEN(), "9/9/9/9/9/9/9/9/9 b 0 0"; got != want {
		t.Fatalf("FEN = %q, want %q", got, want)
	}
	if g.Turn() != Black {
		t.Fatal("black must play first")
	}
	if n := len(goLegal(g)); n != 81 {
		t.Fatalf("%d legal points on an empty board, want 81", n)
	}
	if v, ok := ParseVariant("go"); !ok || v != VariantGo || NewVariant(v).Variant() != VariantGo {
		t.Fatal("go is not a known variant")
	}
}

func TestGoPlaceAndAlternate(t *testing.T) {
	g := NewGo()
	place(t, g, "e5", "c3")
	if got := g.FEN(); got != "9/9/9/9/4o4/9/2O6/9/9 b 0 0" {
		t.Fatalf("FEN = %q", got)
	}
	if lm := g.LastMove(); lm == nil || lm.From != "c3" || lm.To != "c3" {
		t.Fatalf("last move = %+v", lm)
	}
	for _, m := range []Move{
		{From: "e5", To: "e5"},             // มีหมากอยู่แล้ว
		{From: "j1", To: "j1"},             // นอกกระดาน
		{From: "a1", To: "a2"},             // ต้องเป็นจุดเดียวกัน
		{From: "a1", To: "a1", Promo: "q"}, // ไม่มีเลื่อนขั้น
		{From: "", To: ""},
	} {
		if err := g.Move(m); !errors.Is(err, ErrIllegalMove) {
			t.Fatalf("%+v: err = %v, want illegal", m, err)
		}
	}
}

func TestGoCapture(t *testing.T) {
	// หมากขาวที่ e5 ถูกล้อมสามด้าน ดำวาง e4 แล้วกินได้
	g := mustGo(t, "9/9/9/4o4/3oOo3/9/9/9/9 b")
	place(t, g, "e4")
	if got := strings.Fields(g.FEN()); got[0] != "9/9/9/4o4/3o1o3/4o4/9/9/9" || got[3] != "1" {
		t.Fatalf("after capture FEN = %q", g.FEN())
	}
	// กินทั้งกลุ่ม: ขาวสองเม็ดที่มุม เหลือลมหายใจเดียวที่ b2
	g = mustGo(t, "9/9/9/9/9/9/9/o8/OOo6 b")
	place(t, g, "b2")
	if f := strings.Fields(g.FEN()); f[0] != "9/9/9/9/9/9/9/oo7/2o6" || f[3] != "2" {
		t.Fatalf("group capture FEN = %q", g.FEN())
	}
}

func TestGoNoSuicide(t *testing.T) {
	// a1 ถูกล้อมด้วยหมากดำ ขาววางที่ a1 ไม่ได้
	g := mustGo(t, "9/9/9/9/9/9/9/o8/1o7 w")
	if slices.Contains(goLegal(g), "a1") {
		t.Fatal("suicide was listed as legal")
	}
	if err := g.Move(Move{From: "a1", To: "a1"}); !errors.Is(err, ErrIllegalMove) {
		t.Fatalf("suicide err = %v", err)
	}
	// แต่ถ้าการวางนั้นกินหมากอีกฝ่ายได้ ไม่ใช่การฆ่าตัวตาย
	// ดำที่ a2 เหลือลมหายใจเดียวคือ a1 ขาววาง a1 จึงกิน a2 ได้
	g = mustGo(t, "9/9/9/9/9/9/O8/oO7/1oO6 w")
	if !slices.Contains(goLegal(g), "a1") {
		t.Fatal("a capturing move into a surrounded point must be legal")
	}
}

func TestGoKo(t *testing.T) {
	// โคที่ d5/e5: ขาวกินดำที่ e5 ด้วยการวาง d5 แล้วดำกินคืนทันทีไม่ได้
	g := mustGo(t, "9/9/9/3oO4/2o1oO3/3oO4/9/9/9 w")
	place(t, g, "d5")
	if f := strings.Fields(g.FEN())[0]; f != "9/9/9/3oO4/2oO1O3/3oO4/9/9/9" {
		t.Fatalf("after taking the ko: %s", f)
	}
	if slices.Contains(goLegal(g), "e5") {
		t.Fatal("immediate ko recapture was listed as legal")
	}
	if err := g.Move(Move{From: "e5", To: "e5"}); !errors.Is(err, ErrIllegalMove) {
		t.Fatalf("ko recapture err = %v", err)
	}
	// เล่นที่อื่นหนึ่งคู่แล้ว ดำกินคืนได้
	place(t, g, "a9", "a8", "e5")
}

func TestGoTwoPassesScore(t *testing.T) {
	// ดำครองสามแถวล่าง (27 จุด) ขาวครองหกแถวบน (54 จุด) + โคมิ
	g := mustGo(t, "9/9/9/9/9/OOOOOOOOO/ooooooooo/9/9 b")
	b, w := g.Score()
	if b != 27 || w != 54+7.5 {
		t.Fatalf("score = %v / %v", b, w)
	}
	pass := Move{From: GoPass, To: GoPass}
	if err := g.Move(pass); err != nil || g.Scoring() {
		t.Fatalf("one pass started scoring: %v", err)
	}
	if err := g.Move(pass); err != nil || !g.Scoring() || g.Over() {
		t.Fatalf("two passes did not start scoring: %v over=%v", err, g.Over())
	}
	// ยืนยันฝ่ายเดียวยังไม่จบ
	if err := g.Accept(White); err != nil || g.Over() {
		t.Fatalf("one acceptance ended the game: %v", err)
	}
	if err := g.Accept(Black); err != nil || !g.Over() {
		t.Fatalf("both acceptances did not end the game: %v", err)
	}
	if res, reason := g.Result(); res != "1-0" || reason != ReasonScore {
		t.Fatalf("result = %s %s", res, reason)
	}
	if pgn := g.PGN(); !strings.Contains(pgn, "RE[W+34.5]") || !strings.HasSuffix(pgn, ";B[];W[])") {
		t.Fatalf("PGN = %s", pgn)
	}
}

func TestGoDeadStonesAreRemovedBeforeCounting(t *testing.T) {
	// ดำครองครึ่งล่าง ขาวมีหมากเม็ดเดียวที่ตายอยู่ในเขตดำ (b2) ขาวครองครึ่งบน
	g := mustGo(t, "9/9/9/9/OOOOOOOOO/ooooooooo/9/1O7/9 b")
	pass := Move{From: GoPass, To: GoPass}
	_ = g.Move(pass)
	_ = g.Move(pass)
	if !g.Scoring() || g.Legal() != nil {
		t.Fatal("scoring did not start, or placing is still listed")
	}
	// ระหว่างช่วงนับวางและผ่านไม่ได้
	for _, m := range []Move{{From: "a1", To: "a1"}, pass} {
		if err := g.Move(m); !errors.Is(err, ErrIllegalMove) {
			t.Fatalf("%+v during scoring: %v", m, err)
		}
	}
	if err := g.ToggleDead("e1"); !errors.Is(err, ErrIllegalMove) {
		t.Fatalf("marking an empty point: %v", err)
	}
	_ = g.Accept(White)
	if err := g.ToggleDead("b2"); err != nil {
		t.Fatal(err)
	}
	// เปลี่ยนการเลือกแล้ว การยืนยันเดิมถูกล้าง
	if info := g.ScoringState(); len(info.Accepted) != 0 || strings.Join(info.Dead, " ") != "b2" {
		t.Fatalf("scoring state = %+v", info)
	}
	_ = g.Accept(Black)
	_ = g.Accept(White)
	if !g.Over() {
		t.Fatal("game did not end")
	}
	// หมากที่ตายถูกยกออกเป็นเชลยของดำ ดำได้ 4 แถวล่าง 36 แต้ม ขาว 5 แถวบน 45 + 7.5
	if f := strings.Fields(g.FEN()); f[0] != "9/9/9/9/OOOOOOOOO/ooooooooo/9/9/9" || f[3] != "1" {
		t.Fatalf("FEN after counting = %s", g.FEN())
	}
	if b, w := g.Score(); b != 36 || w != 45+7.5 {
		t.Fatalf("score = %v / %v", b, w)
	}
	// สลับกลุ่มเดิมอีกครั้งคือเอาการเลือกออก (ทดสอบในเกมใหม่)
	g2 := mustGo(t, "9/9/9/9/9/9/9/1O7/oo7 b")
	_ = g2.Move(pass)
	_ = g2.Move(pass)
	_ = g2.ToggleDead("a1") // กลุ่มดำ a1 b1 ทั้งกลุ่ม
	if got := strings.Join(g2.ScoringState().Dead, " "); got != "a1 b1" {
		t.Fatalf("dead after toggling a1 = %q", got)
	}
	_ = g2.ToggleDead("b1")
	if got := len(g2.ScoringState().Dead); got != 0 {
		t.Fatalf("toggling again left %d dead", got)
	}
}

func TestGoResumeFromScoring(t *testing.T) {
	g := NewGo()
	place(t, g, "e5", "c3")
	pass := Move{From: GoPass, To: GoPass}
	_ = g.Move(pass) // ดำผ่าน
	_ = g.Move(pass) // ขาวผ่าน
	_ = g.ToggleDead("c3")
	// ดำขอเล่นต่อ: ขาวได้วางก่อน การเลือกหมากตายหายไป
	if err := g.Move(Move{From: GoResume, To: "b"}); err != nil {
		t.Fatal(err)
	}
	if g.Scoring() || g.Turn() != White || len(goLegal(g)) == 0 {
		t.Fatalf("after resume: scoring=%v turn=%s", g.Scoring(), g.Turn())
	}
	if err := g.Move(Move{From: GoResume, To: "b"}); !errors.Is(err, ErrIllegalMove) {
		t.Fatalf("resume outside scoring: %v", err)
	}
	place(t, g, "g7")
	again, err := ReplayVariant(VariantGo, g.Moves())
	if err != nil || again.FEN() != g.FEN() {
		t.Fatalf("replay with a resume differs: %v", err)
	}
	if pgn := g.PGN(); !strings.HasSuffix(pgn, ";B[ee];W[cg];B[];W[];W[gc])") {
		t.Fatalf("PGN = %s", pgn)
	}
}

func TestGoPassResetsAfterPlacing(t *testing.T) {
	g := NewGo()
	pass := Move{From: GoPass, To: GoPass}
	_ = g.Move(pass)
	place(t, g, "e5")
	_ = g.Move(pass)
	if g.Over() {
		t.Fatal("passes that are not in a row ended the game")
	}
}

func TestGoNeutralPointsCountForNobody(t *testing.T) {
	// จุดว่างที่แตะทั้งสองสีไม่เป็นของใคร
	g := mustGo(t, "9/9/9/9/4o4/9/4O4/9/9 b")
	b, w := g.Score()
	if b != 1 || w != 1+7.5 {
		t.Fatalf("score = %v / %v", b, w)
	}
}

func TestGoResignAndReplay(t *testing.T) {
	g := NewGo()
	place(t, g, "e5", "d4", "c3")
	_ = g.Move(Move{From: GoPass, To: GoPass})
	again, err := ReplayVariant(VariantGo, g.Moves())
	if err != nil || again.FEN() != g.FEN() {
		t.Fatalf("replay differs: %v %s", err, again.FEN())
	}
	g.Resign(Black)
	if res, reason := g.Result(); res != "1-0" || reason != ReasonResign {
		t.Fatalf("result = %s %s", res, reason)
	}
	if !strings.Contains(g.PGN(), "RE[W+R]") {
		t.Fatalf("PGN = %s", g.PGN())
	}
	if err := g.Move(Move{From: "a1", To: "a1"}); !errors.Is(err, ErrGameOver) {
		t.Fatalf("move after the end: %v", err)
	}
}

func TestGoBadFEN(t *testing.T) {
	for _, fen := range []string{"", "9/9/9 b", "9/9/9/9/9/9/9/9/9 x", "9/9/9/9/9/9/9/9/8x b", "9/9/9/9/9/9/9/9/9o b", "9/9/9/9/9/9/9/9/9 b 1"} {
		if _, err := NewGoFromFEN(fen); err == nil {
			t.Fatalf("%q was accepted", fen)
		}
	}
}

// เล่นสุ่มหลายเกม ตรวจว่าจุดที่ Legal บอกว่าวางได้วางได้จริง จุดที่ไม่อยู่ในรายการวางไม่ได้
// ไม่มีกลุ่มไหนบนกระดานที่ไม่มีลมหายใจ เกมจบภายใน goMaxPlies และเล่นซ้ำจากบันทึกได้ตำแหน่งเดิม
func TestGoRandomPlayouts(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	captures, passEnds, resumes := 0, 0, 0
	for range 60 {
		g := NewGo()
		beforeCount := ""
		for !g.Over() {
			if g.Scoring() {
				// ช่วงนับ: บางครั้งเล่นต่อ ไม่งั้นเลือกหมากตายสุ่มแล้วยืนยันทั้งสองฝ่าย
				if rng.IntN(3) == 0 {
					by := []Color{White, Black}[rng.IntN(2)]
					if err := g.Move(Move{From: GoResume, To: string(by)}); err != nil || g.Turn() != by.Other() {
						t.Fatalf("resume: %v", err)
					}
					resumes++
					continue
				}
				beforeCount = g.FEN()
				for i, p := range g.board {
					if p != 0 && rng.IntN(25) == 0 {
						_ = g.ToggleDead(goPointName(i))
					}
				}
				_ = g.Accept(Black)
				_ = g.Accept(White)
				passEnds++
				break
			}
			legal := goLegal(g)
			// สุ่มทดสอบจุดที่ไม่อยู่ในรายการด้วย ต้องวางไม่ได้
			probe := rng.IntN(goSize * goSize)
			if name := goPointName(probe); !slices.Contains(legal, name) {
				before := g.FEN()
				if err := g.Move(Move{From: name, To: name}); !errors.Is(err, ErrIllegalMove) {
					t.Fatalf("%s is not listed but was accepted in %s", name, before)
				}
			}
			m := Move{From: GoPass, To: GoPass}
			// ผ่านบ้างนาน ๆ ครั้ง (และเมื่อไม่มีจุดให้วาง) เพื่อให้เกมจบด้วยการนับได้
			if len(legal) > 0 && rng.IntN(40) != 0 {
				p := legal[rng.IntN(len(legal))]
				m = Move{From: p, To: p}
			}
			stonesBefore := strings.Count(strings.ToLower(strings.Fields(g.FEN())[0]), "o")
			if err := g.Move(m); err != nil {
				t.Fatalf("listed move %s rejected: %v (%s)", m.From, err, g.FEN())
			}
			if strings.Count(strings.ToLower(strings.Fields(g.FEN())[0]), "o") < stonesBefore {
				captures++
			}
			for i, p := range g.board {
				if p != 0 {
					if _, libs := goGroup(&g.board, i); libs == 0 {
						t.Fatalf("a group without liberties is on the board: %s", g.FEN())
					}
				}
			}
		}
		if g.Ply() > goMaxPlies {
			t.Fatalf("game ran %d plies", g.Ply())
		}
		if _, reason := g.Result(); reason != ReasonScore {
			t.Fatalf("random game ended by %s", reason)
		}
		// หมากที่เลือกว่าตายไม่ใช่ตาเดิน การเล่นซ้ำจึงจบที่ช่วงนับ ตำแหน่งต้องตรงกับก่อนนับ
		// (เกมที่ถูกตัดที่ goMaxPlies นับทันทีโดยไม่มีช่วงนับ ต้องได้ตำแหน่งเดียวกันทั้งหมด)
		again, err := ReplayVariant(VariantGo, g.Moves())
		want := g.FEN()
		if beforeCount != "" {
			want = beforeCount
		}
		if err != nil || again.FEN() != want {
			t.Fatalf("replay differs: %v", err)
		}
	}
	t.Logf("go: captures %d, counted after two passes %d of 60, resumes %d", captures, passEnds, resumes)
	if captures == 0 || passEnds == 0 || resumes == 0 {
		t.Error("random games did not cover captures, counting and resuming")
	}
}
