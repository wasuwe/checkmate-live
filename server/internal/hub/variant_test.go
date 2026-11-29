package hub

import (
	"slices"
	"strings"
	"testing"

	"github.com/wasuwe/checkmate-live/server/internal/game"
)

func newMakrukRoom(t *testing.T, h *Hub, createdBy string) *Room {
	t.Helper()
	id, err := h.CreateGameRoom(game.VariantMakruk, TimeControl{}, createdBy)
	if err != nil {
		t.Fatal(err)
	}
	return h.room(id)
}

func TestMakrukRoomSendsLegalMoves(t *testing.T) {
	h := newTestHub(t, Config{})
	r := newMakrukRoom(t, h, "")
	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	waiting := alice.untilState("waiting", isStatus(StatusWaiting))
	if waiting.Game != game.VariantMakruk || waiting.Legal != nil {
		t.Fatalf("waiting state: game=%q legal=%v", waiting.Game, waiting.Legal)
	}
	if !strings.HasPrefix(waiting.FEN, "rnsmksnr/8/pppppppp/") {
		t.Fatalf("FEN = %q, want the makruk start position", waiting.FEN)
	}
	bob.join(r)
	start := alice.untilState("playing", isStatus(StatusPlaying))
	if !slices.Equal(start.Legal["e3"], []string{"e4"}) || len(start.Legal) != 16 {
		t.Fatalf("legal moves at the start = %v", start.Legal)
	}

	// ตาเดินแบบหมากรุกสากลที่หมากรุกไทยไม่มี ต้องถูกปฏิเสธ
	alice.move(r, 0, "e3e5")
	alice.expectError(errCodeIllegalMove)

	alice.move(r, 0, "e3e4")
	after := bob.untilState("ply 1", atPly(1))
	if after.Turn != game.Black || !slices.Equal(after.Legal["e6"], []string{"e5"}) {
		t.Fatalf("state after e3e4: turn=%q legal[e6]=%v", after.Turn, after.Legal["e6"])
	}
}

func TestChessRoomHasNoLegalList(t *testing.T) {
	h := newTestHub(t, Config{})
	r := newTestRoom(t, h)
	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	bob.join(r)
	st := alice.untilState("playing", isStatus(StatusPlaying))
	if st.Game != game.VariantChess || st.Legal != nil || st.Check != "" || st.Count != nil {
		t.Fatalf("chess state: game=%q legal=%v check=%q count=%v", st.Game, st.Legal, st.Check, st.Count)
	}
}

func TestMakrukRoomSurvivesRestart(t *testing.T) {
	st := &fakeStore{}
	h := newTestHub(t, Config{Store: st})
	r := newMakrukRoom(t, h, "alice")
	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	bob.join(r)
	alice.untilState("playing", isStatus(StatusPlaying))
	alice.move(r, 0, "e3e4")
	bob.untilState("ply 1", atPly(1))
	bob.move(r, 1, "e6e5")
	alice.untilState("ply 2", atPly(2))

	snap := st.lastRoom(t)
	if snap.Variant != "makruk" || strings.Join(snap.Moves, " ") != "e3e4 e6e5" {
		t.Fatalf("snapshot = %+v", snap)
	}

	restored, err := newTestHub(t, Config{}).roomFromSnapshot(snap)
	if err != nil {
		t.Fatal(err)
	}
	if restored.game.Variant() != game.VariantMakruk || restored.game.FEN() != r.game.FEN() {
		t.Fatalf("restored game = %s %q", restored.game.Variant(), restored.game.FEN())
	}

	// ตาเดินของหมากรุกไทยใช้กับกติกาหมากรุกสากลไม่ได้ ชนิดของเกมจึงต้องถูกเก็บไว้เสมอ
	snap.Variant = "checkers"
	if _, err := h.roomFromSnapshot(snap); err == nil {
		t.Fatal("snapshot with an unknown game was accepted")
	}

	bob.resign(r)
	alice.untilState("finished", isStatus(StatusFinished))
	if g := st.games[0]; g.Variant != "makruk" || !strings.Contains(g.PGN, "e3e4 e6e5") {
		t.Fatalf("game record = %+v", g)
	}
}

func TestCheckersMultiJumpKeepsTheClock(t *testing.T) {
	h := newTestHub(t, Config{})
	id, err := h.CreateGameRoom(game.VariantCheckers, TimeControl{}, "")
	if err != nil {
		t.Fatal(err)
	}
	r := h.room(id)
	// ตั้งตำแหน่งก่อนมีใครเข้าห้อง: เบี้ยขาวที่ c3 กินได้สองต่อ
	g, err := game.NewCheckersFromFEN("8/c7/5c2/8/3c4/2C5/8/8 w")
	if err != nil {
		t.Fatal(err)
	}
	r.game = g

	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	bob.join(r)
	start := alice.untilState("playing", isStatus(StatusPlaying))
	if start.Game != game.VariantCheckers || !start.Forced || len(start.Legal) != 1 {
		t.Fatalf("start state: game=%q forced=%v legal=%v", start.Game, start.Forced, start.Legal)
	}

	alice.move(r, 0, "c3e5")
	mid := bob.untilState("ply 1", atPly(1))
	if mid.Turn != game.White || mid.Clock.Running != game.White || !mid.Forced {
		t.Fatalf("mid-chain: turn=%q clock=%q forced=%v, want white to keep the move and the clock", mid.Turn, mid.Clock.Running, mid.Forced)
	}
	// อีกฝ่ายยังเดินไม่ได้ระหว่างที่กินไม่จบ
	bob.move(r, 1, "a7b6")
	bob.expectError(errCodeNotYourTurn)

	alice.move(r, 1, "e5g7")
	end := bob.untilState("ply 2", atPly(2))
	if end.Turn != game.Black || end.Clock.Running != game.Black || end.Forced {
		t.Fatalf("after the chain: turn=%q clock=%q forced=%v", end.Turn, end.Clock.Running, end.Forced)
	}
}

func TestNeebRoomCapturesByCustodian(t *testing.T) {
	st := &fakeStore{}
	h := newTestHub(t, Config{Store: st})
	id, err := h.CreateGameRoom(game.VariantNeeb, TimeControl{}, "")
	if err != nil {
		t.Fatal(err)
	}
	r := h.room(id)
	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	bob.join(r)
	start := alice.untilState("playing", isStatus(StatusPlaying))
	if start.Game != game.VariantNeeb || start.FEN != "oooooooo/8/8/8/8/8/8/OOOOOOOO w" || len(start.Legal) != 8 || start.Forced {
		t.Fatalf("start state: game=%q fen=%q legal=%d forced=%v", start.Game, start.FEN, len(start.Legal), start.Forced)
	}

	// หมากหนีบเดินแนวตรงเท่านั้น
	alice.move(r, 0, "a1b2")
	alice.expectError(errCodeIllegalMove)
	alice.move(r, 0, "a1a7")
	after := bob.untilState("ply 1", atPly(1))
	if after.Turn != game.Black || after.Clock.Running != game.Black || after.FEN != "oooooooo/O7/8/8/8/8/8/1OOOOOOO b" {
		t.Fatalf("state after a1a7: %+v", after)
	}
	// ดำเดิน b8-b7 มาอยู่ข้างหมากขาวที่ a7 (การเดินเข้าไปเองไม่กินใคร)
	bob.move(r, 1, "b8b7")
	alice.untilState("ply 2", atPly(2))
	// ขาว c1-c7: หนีบ b7 ระหว่าง a7 กับ c7
	alice.move(r, 2, "c1c7")
	captured := bob.untilState("ply 3", atPly(3))
	if captured.FEN != "o1oooooo/O1O5/8/8/8/8/8/1O1OOOOO b" {
		t.Fatalf("after the custodian capture: %q", captured.FEN)
	}
	if snap := st.lastRoom(t); snap.Variant != "neeb" || len(snap.Moves) != 3 {
		t.Fatalf("snapshot = %+v", snap)
	}
}

// รหัสห้อง 6 หลักเดาได้ถ้าลองมากพอ จึงจำกัดจำนวนครั้งที่ IP หนึ่งขอเข้าห้อง และห้องใหม่ต้องไม่ชนกับห้องที่เปิดอยู่
func TestRoomCodesAreUniqueAmongOpenRooms(t *testing.T) {
	h := newTestHub(t, Config{MaxRooms: 600, MaxOpenRoomsPerUser: 600})
	seen := map[string]bool{}
	for range 500 {
		id, err := h.CreateRoom(TimeControl{})
		if err != nil {
			t.Fatal(err)
		}
		if seen[id] || !roomIDRe.MatchString(id) {
			t.Fatalf("room id %q is duplicated or malformed", id)
		}
		seen[id] = true
	}
}

func TestGoRoomBlackPlaysFirstAndScores(t *testing.T) {
	st := &fakeStore{}
	h := newTestHub(t, Config{Store: st})
	id, err := h.CreateGameRoom(game.VariantGo, TimeControl{}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	r := h.room(id)
	alice, bob := newFakeClient(t, "alice"), newFakeClient(t, "bob")
	alice.join(r)
	bob.join(r)
	// CoinFlip ของ test ให้ alice เป็นฝ่ายขาว โกะให้ฝ่ายดำ (bob) วางก่อน และนาฬิกาเดินที่ฝ่ายดำ
	start := alice.untilState("playing", isStatus(StatusPlaying))
	if start.Game != game.VariantGo || start.Turn != game.Black || start.Clock.Running != game.Black {
		t.Fatalf("start: game=%q turn=%q clock=%q", start.Game, start.Turn, start.Clock.Running)
	}
	if len(start.Legal["place"]) != 81 || start.FEN != "9/9/9/9/9/9/9/9/9 b 0 0" {
		t.Fatalf("start legal=%d fen=%q", len(start.Legal["place"]), start.FEN)
	}

	play := func(f *fakeClient, ply int, at string) {
		r.post(event{kind: evMove, client: f.Client, ply: ply, move: game.Move{From: at, To: at}})
	}
	play(alice, 0, "e5")
	alice.expectError(errCodeNotYourTurn)
	play(bob, 0, "e5")
	after := alice.untilState("ply 1", atPly(1))
	if after.LastMove == nil || after.LastMove.From != "e5" || after.LastMove.To != "e5" || after.Clock.Running != game.White {
		t.Fatalf("after e5: last=%+v clock=%q", after.LastMove, after.Clock.Running)
	}
	play(alice, 1, "e5")
	alice.expectError(errCodeIllegalMove) // มีหมากอยู่แล้ว

	// บันทึกห้องเก็บจุดเดียวต่อตา และการผ่านเป็น "pass" กู้ห้องคืนได้
	play(alice, 1, game.GoPass)
	bob.untilState("ply 2", atPly(2))
	snap := st.lastRoom(t)
	if snap.Variant != "go" || strings.Join(snap.Moves, " ") != "e5 pass" {
		t.Fatalf("snapshot = %+v", snap)
	}
	restored, err := newTestHub(t, Config{}).roomFromSnapshot(snap)
	if err != nil || restored.game.FEN() != r.game.FEN() {
		t.Fatalf("restored: %v", err)
	}

	// ผ่านติดกันสองตา: เข้าช่วงนับ นาฬิกาหยุด วางไม่ได้แล้ว
	play(bob, 2, game.GoPass)
	scoring := alice.untilState("scoring", func(s serverMsg) bool { return s.Scoring != nil })
	if scoring.Clock.Running != "" || scoring.Legal != nil || len(scoring.Scoring.Dead) != 0 {
		t.Fatalf("scoring state: clock=%q legal=%v scoring=%+v", scoring.Clock.Running, scoring.Legal, scoring.Scoring)
	}
	score := func(f *fakeClient, action, at string) {
		r.post(event{kind: evScore, client: f.Client, text: action, move: game.Move{From: at, To: at}})
	}
	// ขอเล่นต่อได้ทั้งสองฝ่าย: alice (ขาว) ขอ ดำได้วางก่อน นาฬิกาเดินที่ดำ
	score(alice, scoreResume, "")
	resumed := bob.untilState("resumed", func(s serverMsg) bool { return s.Scoring == nil && s.Ply == 4 })
	if resumed.Turn != game.Black || resumed.Clock.Running != game.Black {
		t.Fatalf("after resume: turn=%q clock=%q", resumed.Turn, resumed.Clock.Running)
	}
	play(bob, 4, "c3")
	alice.untilState("ply 5", atPly(5))
	play(alice, 5, game.GoPass)
	bob.untilState("ply 6", atPly(6))
	play(bob, 6, game.GoPass)
	alice.untilState("scoring again", func(s serverMsg) bool { return s.Scoring != nil && s.Ply == 7 })

	// จุดว่างเลือกว่าตายไม่ได้
	score(alice, scoreMark, "a1")
	alice.expectError(errCodeIllegalMove)
	// ขาวยืนยันก่อน แล้วดำเลือก c3 ว่าตาย การยืนยันเดิมจึงถูกล้าง
	score(alice, scoreAccept, "")
	alice.untilState("white accepted", func(s serverMsg) bool { return s.Scoring != nil && len(s.Scoring.Accepted) == 1 })
	score(bob, scoreMark, "c3")
	marked := alice.untilState("marked", func(s serverMsg) bool { return s.Scoring != nil && len(s.Scoring.Dead) == 1 })
	if len(marked.Scoring.Accepted) != 0 {
		t.Fatalf("marking did not clear acceptances: %+v", marked.Scoring)
	}
	// เอาออกอีกครั้ง ทั้งสองฝ่ายยืนยัน เกมจบ ดำมีหมากสองเม็ดครองทั้งกระดาน 81 แต้ม ชนะขาวที่มีแต่โคมิ
	score(bob, scoreMark, "c3")
	alice.untilState("unmarked", func(s serverMsg) bool { return s.Scoring != nil && len(s.Scoring.Dead) == 0 })
	score(alice, scoreAccept, "")
	score(bob, scoreAccept, "")
	end := alice.untilState("finished", isStatus(StatusFinished))
	if end.Result != "0-1" || end.Reason != game.ReasonScore {
		t.Fatalf("end = %s %s", end.Result, end.Reason)
	}
	if g := st.games[0]; g.Variant != "go" || g.Reason != "score" || !strings.Contains(g.PGN, ";B[ee];W[];B[];B[cg];W[];B[])") {
		t.Fatalf("game record = %+v", g)
	}
}

func TestGoMovesPassTheProtocol(t *testing.T) {
	for _, raw := range []string{
		`{"type":"move","ply":0,"from":"i9","to":"i9"}`,
		`{"type":"move","ply":3,"from":"pass","to":"pass"}`,
		`{"type":"score","action":"mark","at":"e5"}`,
		`{"type":"score","action":"accept"}`,
		`{"type":"score","action":"resume"}`,
	} {
		if _, err := decodeInbound([]byte(raw)); err != nil {
			t.Fatalf("%s rejected: %v", raw, err)
		}
	}
	for _, raw := range []string{
		`{"type":"move","ply":0,"from":"j1","to":"j1"}`,
		`{"type":"move","ply":0,"from":"a10","to":"a10"}`,
		`{"type":"move","ply":0,"from":"PASS","to":"PASS"}`,
		`{"type":"score","action":"mark"}`,
		`{"type":"score","action":"mark","at":"pass"}`,
		`{"type":"score","action":"accept","at":"e5"}`,
		`{"type":"score","action":"finish"}`,
		`{"type":"score","action":"resume","from":"e5"}`,
	} {
		if _, err := decodeInbound([]byte(raw)); err == nil {
			t.Fatalf("%s accepted", raw)
		}
	}
	for _, s := range []string{"e5", "pass", "resumew", "resumeb", "e2e4", "e7e8q"} {
		m, err := decodeMove(s)
		if err != nil || encodeMove(m) != s {
			t.Fatalf("%s round trip = %+v %v", s, m, err)
		}
	}
	for _, s := range []string{"", "j5", "pas", "passs", "e2e"} {
		if _, err := decodeMove(s); err == nil {
			t.Fatalf("%q decoded", s)
		}
	}
}
