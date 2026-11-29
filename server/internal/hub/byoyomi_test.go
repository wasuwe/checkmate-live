package hub

import (
	"testing"
	"time"

	"github.com/wasuwe/checkmate-live/server/internal/game"
)

func TestParseByoyomi(t *testing.T) {
	tc, err := ParseTimeControl("10b30x3")
	if err != nil || tc.Initial != 10*time.Minute || tc.Byoyomi != 30*time.Second || tc.Periods != 3 || tc.String() != "10b30x3" {
		t.Fatalf("10b30x3 = %+v %v", tc, err)
	}
	for _, bad := range []string{"0b30x3", "10b4x3", "10b121x3", "10b30x0", "10b30x11", "10b30", "b30x3", "10x30b3"} {
		if _, err := ParseTimeControl(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestByoyomiClock(t *testing.T) {
	tc, _ := ParseTimeControl("1b10x3") // เวลาหลัก 1 นาที ช่วงละ 10 วินาที 3 ช่วง
	k := newClock(tc)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	k.start(game.White, t0)

	// หมดเวลาได้ที่ เวลาหลัก + 3 ช่วง
	if flag, ok := k.flagAt(); !ok || !flag.Equal(t0.Add(time.Minute+30*time.Second)) {
		t.Fatalf("flag at %v", flag)
	}
	// ใช้ 40 วินาที: ยังอยู่ในเวลาหลัก
	if left, periods, in := k.phase(game.White, t0.Add(40*time.Second)); left != 20*time.Second || periods != 3 || in {
		t.Fatalf("phase at 40s = %v %d %v", left, periods, in)
	}
	// ใช้ 75 วินาที: เวลาหลักหมด ใช้ช่วงแรกหมดไป (60–70) อยู่ในช่วงที่สอง เหลือ 5 วินาที 2 ช่วง
	if left, periods, in := k.phase(game.White, t0.Add(75*time.Second)); left != 5*time.Second || periods != 2 || !in {
		t.Fatalf("phase at 75s = %v %d %v", left, periods, in)
	}
	// เดินตอน 75 วินาที: เหลือ 2 ช่วง เวลาหลัก 0
	k.press(t0.Add(75 * time.Second))
	if k.remaining[game.White] != 0 || k.periods[game.White] != 2 || k.running != game.Black {
		t.Fatalf("after press: %v %d %s", k.remaining[game.White], k.periods[game.White], k.running)
	}
	// ตาถัดไปของขาว ช่วงเริ่มใหม่เต็ม 10 วินาที เดินภายใน 9 วินาทีไม่เสียช่วง
	t1 := t0.Add(90 * time.Second)
	k.press(t1) // ดำเดิน
	if left, periods, in := k.phase(game.White, t1.Add(9*time.Second)); left != time.Second || periods != 2 || !in {
		t.Fatalf("white next turn = %v %d %v", left, periods, in)
	}
	k.press(t1.Add(9 * time.Second))
	if k.periods[game.White] != 2 {
		t.Fatalf("a move inside the period used it up: %d", k.periods[game.White])
	}
	// ขาวเหลือ 2 ช่วง ไม่มีเวลาหลัก: หมดเวลาหลังผ่านไป 20 วินาทีในตาของขาว
	t2 := t1.Add(20 * time.Second)
	k.press(t2) // ดำเดิน
	if flag, _ := k.flagAt(); !flag.Equal(t2.Add(20 * time.Second)) {
		t.Fatalf("white flags at %v, want %v", flag, t2.Add(20*time.Second))
	}
	if left, periods, _ := k.phase(game.White, t2.Add(25*time.Second)); left != 0 || periods != 0 {
		t.Fatalf("after flag time = %v %d", left, periods)
	}
}

func TestFischerClockUnchanged(t *testing.T) {
	tc, _ := ParseTimeControl("5+3")
	k := newClock(tc)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	k.start(game.White, t0)
	k.press(t0.Add(10 * time.Second))
	if k.remaining[game.White] != 5*time.Minute-7*time.Second || k.periods[game.White] != 0 {
		t.Fatalf("fischer after press = %v %d", k.remaining[game.White], k.periods[game.White])
	}
	if flag, _ := k.flagAt(); !flag.Equal(t0.Add(10*time.Second + 5*time.Minute)) {
		t.Fatalf("black flag = %v", flag)
	}
}

// ช่วงนับของโกะหมดเวลา: นับตามหมากที่เลือกไว้ตอนนั้น
func TestGoScoringTimesOut(t *testing.T) {
	h := newTestHub(t, Config{ScoringLimit: 150 * time.Millisecond})
	id, err := h.CreateGameRoom(game.VariantGo, TimeControl{Initial: 10 * time.Minute, Byoyomi: 30 * time.Second, Periods: 3}, "")
	if err != nil {
		t.Fatal(err)
	}
	r := h.room(id)
	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	bob.join(r)
	start := alice.untilState("playing", isStatus(StatusPlaying))
	if start.TC != "10b30x3" {
		t.Fatalf("time control = %q", start.TC)
	}
	play := func(f *fakeClient, ply int, at string) {
		r.post(event{kind: evMove, client: f.Client, ply: ply, move: game.Move{From: at, To: at}})
	}
	play(bob, 0, "e5")
	alice.untilState("ply 1", atPly(1))
	play(alice, 1, "a1")
	bob.untilState("ply 2", atPly(2))
	play(bob, 2, game.GoPass)
	alice.untilState("ply 3", atPly(3))
	play(alice, 3, game.GoPass)
	scoring := bob.untilState("scoring", func(s serverMsg) bool { return s.Scoring != nil })
	if scoring.ScoringLeft <= 0 {
		t.Fatalf("scoringLeft = %d", scoring.ScoringLeft)
	}
	// ดำเลือกหมากขาวที่ a1 ว่าตาย แล้วไม่มีใครยืนยัน: หมดเวลาแล้วนับตามนั้น ดำครองทั้งกระดาน
	r.post(event{kind: evScore, client: bob.Client, text: scoreMark, move: game.Move{From: "a1", To: "a1"}})
	end := alice.untilState("finished", isStatus(StatusFinished))
	if end.Result != "0-1" || end.Reason != game.ReasonScore {
		t.Fatalf("end = %s %s", end.Result, end.Reason)
	}
}

// กู้ห้องคืน: byo-yomi ที่เวลาหลักหมดแล้วแต่ยังมีช่วงเหลือ ยังเล่นต่อได้ ส่วน Fischer ที่เวลาเป็น 0 กู้ไม่ได้
func TestByoyomiSnapshotRestore(t *testing.T) {
	st := &fakeStore{}
	h := newTestHub(t, Config{Store: st})
	id, err := h.CreateGameRoom(game.VariantGo, TimeControl{Initial: time.Minute, Byoyomi: 30 * time.Second, Periods: 3}, "")
	if err != nil {
		t.Fatal(err)
	}
	r := h.room(id)
	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	bob.join(r)
	alice.untilState("playing", isStatus(StatusPlaying))
	r.post(event{kind: evMove, client: bob.Client, ply: 0, move: game.Move{From: "e5", To: "e5"}})
	alice.untilState("ply 1", atPly(1))

	snap := st.lastRoom(t)
	if snap.PeriodsWhite != 3 || snap.PeriodsBlack != 3 {
		t.Fatalf("snapshot periods = %d %d", snap.PeriodsWhite, snap.PeriodsBlack)
	}
	snap.ClockBlack, snap.PeriodsBlack = 0, 2
	restored, err := newTestHub(t, Config{}).roomFromSnapshot(snap)
	if err != nil {
		t.Fatal(err)
	}
	if restored.clock.periods[game.Black] != 2 || restored.clock.remaining[game.Black] != 0 {
		t.Fatalf("restored black = %v %d", restored.clock.remaining[game.Black], restored.clock.periods[game.Black])
	}
	snap.PeriodsBlack = 0
	if _, err := newTestHub(t, Config{}).roomFromSnapshot(snap); err == nil {
		t.Fatal("a snapshot with no time and no periods left was restored")
	}
}
