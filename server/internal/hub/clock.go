package hub

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/wasuwe/checkmate-live/server/internal/game"
)

// TimeControl คือเวลาเล่นของเกม มีสามแบบ
//   - Fischer: เวลาเริ่มต้นต่อฝั่ง และเวลาที่บวกเพิ่มหลังเดินแต่ละตา เขียนเป็น "5+3"
//   - byo-yomi (นิยมในโกะ): เวลาหลักต่อฝั่ง เมื่อหมดแล้วมีช่วงละ Byoyomi วินาทีอีก Periods ช่วง
//     เดินทันในช่วงนั้น ช่วงเริ่มนับใหม่เต็ม เดินไม่ทันเสียไปหนึ่งช่วง ช่วงหมดถือว่าหมดเวลา เขียนเป็น "10b30x3"
//   - ไม่จับเวลา: "none"
type TimeControl struct {
	Initial   time.Duration
	Increment time.Duration
	// Byoyomi คือความยาวของแต่ละช่วง และ Periods คือจำนวนช่วง (0 = ไม่ใช่แบบ byo-yomi)
	Byoyomi time.Duration
	Periods int
	// Unlimited คือเล่นแบบไม่จับเวลา: นาฬิกาไม่นับและไม่มีใครแพ้เพราะหมดเวลา (Initial และ Increment เป็น 0)
	Unlimited bool
}

// NoTimeControl คือค่าที่ใช้เขียนเวลาเล่นแบบไม่จับเวลา (ใน API ใน state และในฐานข้อมูล)
const NoTimeControl = "none"

// DefaultTimeControl คือ 10 นาที ไม่บวกเวลา
var DefaultTimeControl = TimeControl{Initial: 10 * time.Minute}

// ErrBadTimeControl คือรูปแบบเวลาเล่นที่ไม่รองรับ
var ErrBadTimeControl = errors.New("bad time control")

var (
	timeControlRe = regexp.MustCompile(`^(\d{1,2})\+(\d{1,2})$`)
	byoyomiRe     = regexp.MustCompile(`^(\d{1,2})b(\d{1,3})x(\d{1,2})$`)
)

// ParseTimeControl อ่านรูปแบบ "นาที+วินาทีที่บวก" เช่น "5+3" หรือ "10+0" (1–60 นาที บวกได้ 0–60 วินาที)
// "นาทีbวินาทีxช่วง" เช่น "10b30x3" (เวลาหลัก 1–60 นาที ช่วงละ 5–120 วินาที 1–10 ช่วง) หรือ "none" สำหรับไม่จับเวลา
func ParseTimeControl(s string) (TimeControl, error) {
	if s == NoTimeControl {
		return TimeControl{Unlimited: true}, nil
	}
	if m := byoyomiRe.FindStringSubmatch(s); m != nil {
		minutes, _ := strconv.Atoi(m[1])
		seconds, _ := strconv.Atoi(m[2])
		periods, _ := strconv.Atoi(m[3])
		if minutes < 1 || minutes > 60 || seconds < 5 || seconds > 120 || periods < 1 || periods > 10 {
			return TimeControl{}, ErrBadTimeControl
		}
		return TimeControl{
			Initial: time.Duration(minutes) * time.Minute,
			Byoyomi: time.Duration(seconds) * time.Second,
			Periods: periods,
		}, nil
	}
	m := timeControlRe.FindStringSubmatch(s)
	if m == nil {
		return TimeControl{}, ErrBadTimeControl
	}
	minutes, _ := strconv.Atoi(m[1])
	increment, _ := strconv.Atoi(m[2])
	if minutes < 1 || minutes > 60 || increment > 60 {
		return TimeControl{}, ErrBadTimeControl
	}
	return TimeControl{
		Initial:   time.Duration(minutes) * time.Minute,
		Increment: time.Duration(increment) * time.Second,
	}, nil
}

func (tc TimeControl) String() string {
	if tc.Unlimited {
		return NoTimeControl
	}
	if tc.Periods > 0 {
		return fmt.Sprintf("%db%dx%d", int(tc.Initial/time.Minute), int(tc.Byoyomi/time.Second), tc.Periods)
	}
	return fmt.Sprintf("%d+%d", int(tc.Initial/time.Minute), int(tc.Increment/time.Second))
}

// clock คือนาฬิกาหมากรุก เซิร์ฟเวอร์เป็นผู้นับเพียงผู้เดียว
// เวลาปัจจุบันถูกส่งเข้ามาทุกครั้ง นาฬิกาไม่อ่านเวลาเอง
type clock struct {
	tc        TimeControl
	remaining map[game.Color]time.Duration // เวลาหลักที่เหลือ (byo-yomi: 0 เมื่อเข้าช่วงแล้ว)
	periods   map[game.Color]int           // byo-yomi: จำนวนช่วงที่เหลือ
	running   game.Color                   // "" = หยุด
	since     time.Time                    // เวลาที่ฝั่ง running เริ่มเดิน (อยู่ในอนาคตได้ ถ้ายังอยู่ในช่วงรอเริ่ม)
}

func newClock(tc TimeControl) *clock {
	return &clock{
		tc:        tc,
		remaining: map[game.Color]time.Duration{game.White: tc.Initial, game.Black: tc.Initial},
		periods:   map[game.Color]int{game.White: tc.Periods, game.Black: tc.Periods},
	}
}

// spent คือเวลาของฝั่ง c หลังใช้ไป elapsed ในตาเดียว: เวลาหลักที่เหลือ จำนวนช่วงที่เหลือ และเวลาที่เหลือในช่วงปัจจุบัน
// แบบ Fischer ไม่มีช่วง (periods = 0, period = 0) เวลาหมดเมื่อ main และ periods เป็น 0 ทั้งคู่
func (k *clock) spent(c game.Color, elapsed time.Duration) (main time.Duration, periods int, period time.Duration) {
	main, periods = k.remaining[c], k.periods[c]
	elapsed = max(elapsed, 0)
	if elapsed <= main {
		if periods > 0 {
			period = k.tc.Byoyomi
		}
		return main - elapsed, periods, period
	}
	if periods == 0 || k.tc.Byoyomi <= 0 {
		return 0, 0, 0
	}
	over := elapsed - main
	used := int(over / k.tc.Byoyomi)
	if used >= periods {
		return 0, 0, 0
	}
	return 0, periods - used, k.tc.Byoyomi - (over - time.Duration(used)*k.tc.Byoyomi)
}

func (k *clock) elapsed(c game.Color, now time.Time) time.Duration {
	if k.running != c {
		return 0
	}
	return max(now.Sub(k.since), 0) // ก่อนถึงเวลาเริ่ม ยังไม่หักเวลา
}

// phase คือสิ่งที่แสดงบนนาฬิกาของฝั่ง c: เวลาที่เหลือของช่วงที่กำลังใช้ (เวลาหลัก หรือเวลาในช่วง byo-yomi)
// จำนวนช่วงที่เหลือ และกำลังอยู่ในช่วง byo-yomi หรือไม่
func (k *clock) phase(c game.Color, now time.Time) (left time.Duration, periods int, inPeriod bool) {
	main, periods, period := k.spent(c, k.elapsed(c, now))
	if main > 0 || periods == 0 {
		return main, periods, false
	}
	return period, periods, true
}

// start เริ่มเดินนาฬิกาของฝั่ง c
func (k *clock) start(c game.Color, now time.Time) {
	k.running = c
	k.since = now
}

// left คืนเวลาหลักที่เหลือของฝั่ง c ณ เวลา now (ไม่ต่ำกว่า 0) แบบ byo-yomi ที่เข้าช่วงแล้วคืน 0
func (k *clock) left(c game.Color, now time.Time) time.Duration {
	main, _, _ := k.spent(c, k.elapsed(c, now))
	return main
}

// periodsLeft คืนจำนวนช่วง byo-yomi ที่ฝั่ง c เหลือ ณ เวลา now
func (k *clock) periodsLeft(c game.Color, now time.Time) int {
	_, periods, _ := k.spent(c, k.elapsed(c, now))
	return periods
}

// delay คืนเวลาที่เหลือก่อนนาฬิกาของฝั่งที่กำลังเดินจะเริ่มนับ (0 ถ้าเริ่มนับแล้วหรือหยุดอยู่)
func (k *clock) delay(now time.Time) time.Duration {
	if k.running == "" {
		return 0
	}
	return max(k.since.Sub(now), 0)
}

// flagAt คืนเวลาที่ฝั่งซึ่งกำลังเดินจะหมดเวลา (เกมที่ไม่จับเวลาไม่มีวันหมดเวลา)
func (k *clock) flagAt() (time.Time, bool) {
	if k.running == "" || k.tc.Unlimited {
		return time.Time{}, false
	}
	return k.since.Add(k.remaining[k.running] + time.Duration(k.periods[k.running])*k.tc.Byoyomi), true
}

// press คือการกดนาฬิกาหลังเดินหมาก: หักเวลาที่ใช้ บวก increment แล้วสลับฝั่ง
func (k *clock) press(now time.Time) {
	if k.running == "" {
		return
	}
	mover := k.running
	main, periods, _ := k.spent(mover, k.elapsed(mover, now))
	// byo-yomi: เดินทันในช่วงไหน ช่วงถัดไปเริ่มนับใหม่เต็ม จึงเก็บแค่จำนวนช่วงที่เหลือ
	k.remaining[mover] = main + k.tc.Increment
	k.periods[mover] = periods
	k.running = mover.Other()
	k.since = now
}

// stop หยุดนาฬิกาและตรึงเวลาที่เหลือไว้
func (k *clock) stop(now time.Time) {
	if k.running == "" {
		return
	}
	k.remaining[k.running], k.periods[k.running], _ = k.spent(k.running, k.elapsed(k.running, now))
	k.running = ""
}
