# Online International Chess Game — System Design Summary

A 2D chess game played in the browser. Users can create many rooms; each room has 2 players and others can join to watch. It is designed to be a small system that is easy to maintain and can be extended later.

---

## 1. Tech Stack

| Part | Technology | Reason |
|---|---|---|
| Frontend | React + Vite | Fast, simple, lots of examples and users |
| Board | `react-chessboard` (MIT) | Drag-and-drop pieces out of the box, no license issues |
| Client-side rules | `chess.js` | Used only to highlight legal squares |
| Backend | Go + `net/http` | Single binary, low RAM use, easy to deploy |
| Realtime | `github.com/coder/websocket` | Context-aware, supports concurrent writes, still maintained |
| Server-side rules | `github.com/corentings/chess/v2` | Validates moves, checkmate, PGN/FEN |
| Database | Supabase (PostgreSQL) | Standard Postgres with built-in Auth |
| DB Driver | `pgx` + `sqlc` | Fast, type-safe, prevents SQL injection |
| Auth | Supabase Auth (JWT) | No need to build our own account system |
| Deploy | Docker + Fly.io (single machine, Singapore) | Automatic HTTPS, supports WebSocket, no server to manage ourselves |
| CI/CD | GitHub Actions + GHCR | Test → build image → deploy automatically |

### Frontend options considered

| Option | Pros | Cons |
|---|---|---|
| **React + Vite (chosen)** | Good board library, MIT, large community | Bundle slightly larger than Svelte |
| Next.js | Good SSR/SEO | More complex than needed since Go is already the backend |
| Vue 3 + Vite | Easy to learn | Few board libraries, and `vue3-chessboard` is GPL |
| Svelte 5 | Lightest and fastest | No good ready-made board |
| Vanilla + chessground | Lichess-grade board | GPL-3.0 license, and all other UI must be built by hand |
| HTMX + Go template | Write only Go | Not suited to realtime drag-and-drop |

---

## 2. Architecture

```
[React] ──login──▶ [Supabase Auth] ──JWT──┐
   │                                      │
   └──── WSS (JWT sent as first message) ────▶ [Go Server] ──▶ [Supabase Postgres]
                                          Hub → Room goroutines
```

- **Hub:** holds `map[roomID]*Room` and forwards messages to the right room
- **Room:** 1 room = 1 goroutine that receives messages through a channel one at a time, so no mutex is needed and there are no races
- **Connection:** 2 goroutines per connection, one reading (read pump) and one writing (write pump)
- **State:** games in progress are kept in memory and saved to the DB when the game ends (or periodically, in case the server crashes)
- **Scaling later:** if multiple servers are needed, add Redis for state and pub/sub

### Project structure

```
/server
  /cmd/server/main.go
  /internal/hub      → Hub, Room (game loop)
  /internal/game     → wrapper around the chess lib + clock
  /internal/store    → DB (users, games)
/web                 → React + Vite
/.github/workflows/ci.yml
Dockerfile
docker-compose.yml
```

### WebSocket message format (JSON)

```json
// Client → Server
{"type":"auth","token":"<jwt>"}
{"type":"join","room":"<roomId>"}
{"type":"move","ply":12,"from":"e2","to":"e4","promo":""}
{"type":"resign"}
{"type":"chat","text":"gg"}
{"type":"report","id":7}

// Server → Client
{"type":"auth_ok","userId":"..."}
{"type":"state","room":"<roomId>","status":"playing","fen":"...","turn":"b","ply":13,
 "lastMove":{"from":"e2","to":"e4"},
 "players":{"w":{"connected":true,"name":"น้ำผึ้ง","avatar":"<image id>"},"b":{"connected":true,"guest":true}},
 "you":{"role":"player","color":"w"},
 "tc":"5+3","clock":{"w":295000,"b":300000,"running":"b"},
 "game":"chess"}
{"type":"chat","id":7,"sender":"u1","from":"w","text":"gg","at":1795650000000,"mine":false}
{"type":"report_ok","id":7}
{"type":"chat_history","messages":[ ...latest chat messages, at most 50... ]}
{"type":"game_over","result":"0-1","reason":"resign"}
{"type":"error","code":"not_your_turn"}
```

- `state` is a snapshot of the whole room, sent every time anything changes. A client that just joined or reconnected can draw the full screen from this one message
- `status` is `waiting` / `playing` / `finished`. When the game ends, `state` also has `result` and `reason`
- `you.role` is `player` or `spectator` (each person gets their own value)
- `ply` in `move` must equal the latest `ply` in `state`, otherwise the reply is `stale_move`
- A player who disconnects mid-game has `"connected":false,"graceLeft":<seconds>` in `players`. If they do not return in time they lose by `abandon`. A player who still has another tab open counts as present
- `players` has `name` and `avatar` (an image id, viewable at `/api/avatars/<id>`) if the player has set up a profile, and `guest: true` if not logged in. The opponent's user ID or email is never sent. These values are read at the time the player connects
- `resign` has no other fields. The loser is always the owner of the connection
- The web page closes the socket itself when leaving the page (`pagehide`), because the browser may keep the page in the back/forward cache with the socket still open
- `clock` is the milliseconds remaining at send time, and `running` is the side whose clock is running (`""` = stopped). The web page keeps counting on its own for display only
- The clock starts when both players are present. Time is deducted when a legal move is made, then the increment is added. Running out of time loses by `timeout`
- Chat: messages are 1–200 characters, no control characters. Both players and spectators can send (`from` is `""` for a spectator). Limit is a burst of 5 messages per person, then 1 message per 2 seconds; exceeding it gives the error `chat_rate_limited`
- `sender` in chat is the sender's per-room number (not the user ID). The web page uses it to hide all messages from the same person. Hiding only affects the screen of the person who clicked
- `report` reports a chat message by `id`. The server looks up the sender and the text itself from the room's history. Reporting your own message or a message that does not exist does nothing. A burst of 3 per person, then 1 per 20 seconds
- Exceeding a connection's message quota gives the error `rate_limited` and that message is dropped. A user who opens too many connections gets `too_many_connections` and is disconnected
- Each incoming message type accepts only its own fields. Fields belonging to other types mixed in are rejected

### HTTP API

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/api/guest` | Issues a temporary identity, returns `{userId, token}` (used until Supabase Auth is in place) |
| `POST` | `/api/rooms` | Creates a room. Requires `Authorization: Bearer <token>`, body `{"timeControl":"5+3","game":"makruk"}` (both optional, defaults `10+0` and `chess`; time accepts 1–60 minutes + 0–60 seconds or `none` = untimed; game accepts `chess` / `makruk` / `checkers` / `neeb`). Returns `{roomId}` |
| `GET` | `/api/profile` | The caller's profile, returns `{name, avatar}`. Must be a logged-in account (guests get 403 `account_required`) |
| `PUT` | `/api/profile` | Sets the display name, body `{"name":"..."}`. Empty name = remove the name |
| `PUT` | `/api/profile/avatar` | Uploads an image. Body is a JPEG or PNG file, at most 256 KB and 512×512 pixels |
| `DELETE` | `/api/profile/avatar` | Removes the image |
| `GET` | `/api/avatars/{id}` | Image file, no login required |
| `GET` | `/api/admin/users` | List of all members with stats and current status, admin only (see "Members page") |
| `GET` | `/api/admin/users/{id}` | Per-game stats, opponents and recent games of one member, admin only |
| `GET` | `/ws` | WebSocket |
| `GET` | `/healthz` | health check |

Requests over quota get `429` with `{"error":"rate_limited"}`. Creating a room while already holding the maximum number of unfinished rooms gives `429 too_many_rooms`, and when the whole server is full of rooms it gives `503 server_full`

---

## 3. Database (Supabase)

| Table | Main fields |
|---|---|
| `users` | id (from Supabase Auth), display_name, rating, created_at |
| `rooms` | id, status (`waiting` / `playing` / `finished`), created_by, created_at |
| `games` | id, room_id, white_id, black_id, pgn, result (`1-0` / `0-1` / `1/2-1/2`), reason, started_at, ended_at |

Allowed `reason` values: `checkmate`, `resign`, `timeout`, `draw`, `stalemate`, `abandon`, `count` (Makruk: counting limit reached), `wipeout` and `blocked` (checkers, Mak Neeb: all pieces captured / no legal moves), `score` (Go: two consecutive passes followed by area scoring, migration 0009)

The `games` table has a `variant` column (`chess` / `makruk` / `checkers` / `neeb`) that records the game type. Rooms still open keep the game type in `rooms.snapshot`

### What was actually built (phase 5)
- Migration files live in `server/internal/store/migrations/`, embedded in the binary and run automatically when the server starts (recorded in the `schema_migrations` table)
- `rooms` has `time_control` and `snapshot` columns (jsonb: seats, moves, clock times), saved every time the seats or moves change
- On startup the server loads unfinished rooms back. Moves are replayed and re-validated. Time while the server was down is not deducted from the clock. Players have `ABANDON_GRACE` to come back
- `games.white_id` / `black_id` reference `auth.users` and are `NULL` when the player is a guest
- All writes happen in the background. A slow or down database does not stall the game. Failed writes are retried
- Every table has RLS enabled with no policies, and privileges are revoked from the `anon` / `authenticated` roles
- `GUEST_SECRET` must be set to a fixed value, otherwise after a restart guests cannot return to their seats
- Chat is not saved and is lost on restart
- Check the connection and view data: `go run ./cmd/dbcheck` and `go run ./cmd/dbcheck -summary` (in the `server` folder)

### Profile (name and image)
- Table `profiles`: `user_id` (uuid of the Supabase account), `display_name`, `avatar_id`, `avatar` (bytea), `avatar_type`. Used instead of the `users` table above; there is no rating yet
- Only logged-in users can set one. The profile owner comes from the token only
- Name: 3–20 characters, only letters, digits, spaces and `_ - .`. Names are not required to be unique
- Image: the web page crops a centered square and scales it to a 256-pixel JPEG before sending. The server checks the type from the file contents, checks the dimensions from the header, then decodes and re-encodes it, so no EXIF or hidden data remains
- Images are stored in the database (not Supabase Storage) and served through Go with `nosniff` and a sandbox CSP. The image id is a random number that changes on every upload, so it can be cached forever and does not reveal the user ID
- `profiles.user_id` has no foreign key to `auth.users`. If an account is deleted in Supabase, the profile row stays behind
- If `DATABASE_URL` is not set, profiles are kept in memory and lost on restart

### Caveats
- **Connection:** the Go server runs continuously, so use the **Session pooler (port 5432)**. If using the Transaction pooler (6543), prepared statements must be turned off by setting `default_query_exec_mode=simple_protocol` in pgx
- **Free plan:** gets paused after 7 days of low use. For real players, use Pro
- **Do not use Supabase Realtime to send moves:** Go must be the single authority

---

## 4. Features

- Create and join rooms by code or link, 2 players per room, white/black assigned at random
- Spectators can join a room but cannot move pieces
- Moves with full rule checking (castling, en passant, promotion, checkmate, draws)
- Choose the game when creating a room: international chess, Makruk (with counting), checkers (mandatory capture, multi-jumps), Mak Neeb (custodian and intervention captures) or Go 9×9 (area scoring)
- Game clock, counted by the server
- In-room chat
- Rejoin the same game after disconnecting. Not returning within 60 seconds counts as a loss (`abandon`)
- **Resign button**
- Display name and profile picture for logged-in users (players who are not logged in are shown as "ผู้เล่นรับเชิญ" ("Guest player"))
- 12 chess sets (board colors and piece colors). Players can save 5 favorite sets, stored in each person's browser. The set to use can only be chosen in the waiting room (see "In-room play: additional requirements")
- Board effects for captures, check and checkmate, selectable on the profile page
- Game result popup, and a waiting-for-opponent card showing the room code in large type with copy and share buttons
- (Later) draw offer button, game history and rating

### Look and feel ("sticker" design system)
Source: the prototype file `CheckMate Live.dc.html` and the project owner's Design Improve document. All values are in `web/src/index.css`

- **Colors:** Ink `#3B2F4A` (text, borders, shadows), Cream `#FFF7EC` (background), Pink `#FF8FB1` (primary button), Pink strong `#FF5C8D` (focus, move path), Mint `#9FE3C9`, Lavender `#C9BDFF`, Butter `#FFDC85` (current move, selected option), Sky `#A9D6F7`, Error `#C2185B`
- **Fonts:** Mitr (headings, buttons, clock) and Mali (body), served from our own server via the `@fontsource` packages; Google Fonts is not called
- **Shapes:** 2.5–3px Ink borders, 14–24px rounded corners, a hard shadow `0 4–6px 0 Ink` that sinks when pressed. The selected option has a pink ring
- **Motion:** bouncy easing `cubic-bezier(.34,1.56,.64,1)`, page sections float up one at a time, pieces bounce into their squares, and all of it is turned off when the user sets `prefers-reduced-motion`
- **No text selection:** the whole app sets `user-select: none` as the project owner requires, except input fields (input, textarea, select) where text must be selectable for editing. Anything the user needs to copy (the room link) must therefore always have a copy button
- **Arrows:** use `ArrowIcon` (thick, round-capped Ink stroke) instead of arrow characters, whose look depends on the device font. The back button is a Butter sticker button
- **Rules to keep:** at most 1 pink primary button per screen, text no smaller than 12px, buttons no shorter than 44px on mobile, labels in the corner of pieces must be readable in every color set

All pages: `/` home, `/play` choose game and time, `/room/<code>` board, `/profile` profile, chess sets, effects, `/login`, `/register`, `/terms`, `/rules`, `/credits` credits

Parts in the prototype not yet built:
- Piece tooltips on hover, forgot password, draw offer, takeback request, captured pieces, move history, sounds and night theme
- Pieces are still drawn from symbols in the device font, so they look slightly different across devices

### Multiple games
Each room plays one game type, chosen when the room is created. There are currently five games: international chess (`chess`), Makruk (`makruk`), checkers (`checkers`), Mak Neeb (`neeb`) and Go (`go`, added at the project owner's choice 2026-11-29)

- **Server side:** each game's rules sit behind the `game.Engine` interface (`server/internal/game/engine.go`). Rooms, clocks, chat, disconnect handling and persistence are shared by all games. Adding a new game = write a new Engine, then add its name to `game.ParseVariant`
- **Web side:** international chess computes moves itself with chess.js. For other games the web page has no rules; the server sends `legal` (source square → destination squares for the side to move), `check` (square of the king in check) and `count` along with `state` for highlighting. Actual moves are always validated on the server
- **Adding a game on the web side:** `web/src/lib/games.ts` (game list), `web/src/lib/rules.ts` (rules page), helpers in `web/src/lib/moves.ts`

#### Makruk
- Starting position `rnsmksnr/8/pppppppp/8/8/PPPPPPPP/8/RNSKMSNR w`. Letters: K Khun (king), M Met, S Khon, N Ma (knight), R Ruea (rook), P Bia (pawn), F promoted Bia
- Pawns move one square at a time and promote automatically on reaching their own 6th rank. No castling, no en passant
- Draw by stalemate, threefold repetition, bare kings only, or reaching the counting limit
- While unpromoted pawns remain (counting cannot start yet), if each side makes 50 moves with no capture and no pawn move, the game is a draw (**a rule we made ourselves**, because unpromoted pawns blocking each other so they cannot move means counting never starts and the game never ends; found by having the computer play random games)
- Something players may find surprising (it follows the piece-counting rule): counting starts from the number of pieces on the board + 1. If that number already reaches or exceeds the count limit at the start, the attacking side has only one move left. This matches the example on Wikipedia (Makruk, Counting rules): 2 rooks and 1 knight against a lone king is 5 pieces, counting to 8, so the attacker has 3 moves, which `TestMakrukCountMatchesThePublishedExample` checks
- The words shown on check are in English, "Check!" and "Checkmate!", for both international chess and Makruk (set by the project owner 2026-11-26)
- **Counting is automatic** (on a real board the player has to ask for the count). This decision lets online play work without a "request count" button:
  - Unpromoted pawns still on the board: no counting
  - No unpromoted pawns, both sides still have other pieces: board's honor counting; after 64 moves by both sides combined with no checkmate, it is a draw
  - No unpromoted pawns, one side has a lone king: pieces' honor counting. The fleeing side counts its own moves, starting from the total number of pieces on the board + 1 up to a limit set by the attacker's pieces at the moment counting starts (2 rooks 8, 1 rook 16, 2 Khon 22, 2 knights 32, 1 Khon 44, otherwise 64). Once the count is reached the attacker gets 1 more move; if still no checkmate, it is a draw
- The move generator is checked against the standard Makruk position counts (perft: 23, 529, 12012, 273026) in `makruk_test.go`
- Pieces use international chess symbols from the device font (Met uses the queen, Khon uses the bishop, a promoted Bia is an upside-down pawn). Thai-style pieces have not been drawn yet

#### Checkers
Uses Thai checkers rules
- 8×8 board, played on the dark squares (a1 is dark). 8 pieces per side on the first two rows. Starting position `1c1c1c1c/c1c1c1c1/8/8/8/8/1C1C1C1C/C1C1C1C1 w`. Letters: C man, H king
- Men move and capture forward only (confirmed by the project owner 2026-11-26). Reaching the last row makes a king and ends the turn there
- Kings move diagonally any number of squares, and capture by jumping the first piece encountered and landing on the square immediately after it (unlike international checkers, where they can land on any square)
- Capturing is mandatory. If several captures are possible, any may be chosen. A multi-jump must be completed to the end
- **Multi-jumps are sent one step at a time** with the same `move` message: after a capture, if the same piece can keep capturing, `turn` stays with the same side, `legal` contains only that piece, and the clock does not switch. `ply` therefore counts steps, not turns
- `state` has `forced: true` when the side to move must capture; the web page uses it to show a warning
- Win by capturing all pieces (`wipeout`) or when the opponent has no legal moves (`blocked`)
- Draw by threefold repetition, or after 40 moves per side with no capture and no man move (**the latter is a rule we made ourselves** so that games with only kings left can end)

#### Mak Neeb
- 8×8 board, 8 pieces per side lined up on each side's first row. Starting position `oooooooo/8/8/8/8/8/8/OOOOOOOO w`. All pieces are identical (letter O)
- Pieces move orthogonally any number of squares like a rook, cannot jump over pieces, captures are not mandatory
- **Custodian capture ("neeb"):** moving so that a contiguous line of enemy pieces (1 or more) is sandwiched between the moved piece and another of our pieces on the same line captures the whole line
- **Intervention capture ("sot"):** moving into a square between 2 enemy pieces directly on either side captures both
- Captures happen only from the capturing side's move. A piece that moves itself into a square between enemy pieces is not captured. The board edge cannot stand in for a piece
- Win when the opponent has 2 pieces or fewer (using the reason `wipeout`; set by the project owner 2026-11-26) or the opponent has no legal moves (`blocked`)
- Draw by threefold repetition, or after 50 moves per side with no capture (**the latter is a rule we made ourselves**)
- Mak Neeb has many local rule variants. The one chosen has both custodian and intervention captures, and a custodian capture can take several pieces in one line. For a different variant, change `capturedBy` in `server/internal/game/neeb.go` and `neebCaptures` in `web/src/lib/neeb.ts` (used to preview results; they must agree, and both sides have tests over the same set of positions)

#### Go (Mak Lom)
- 9×9 board, points a1–i9 (columns a–i, the letter i is not skipped). Black places first, so the clock starts on Black (`Room.start` uses `game.Turn()` instead of always starting on White)
- Position `<board> <side to move> <White captures> <Black captures>`, e.g. `9/9/9/9/4o4/9/9/9/9 w 0 0`. Letters: O white stone, o black stone
- **Moves in the protocol:** placing a stone sends `from` = `to` = the point; passing sends `from` = `to` = `"pass"` (`squareRe` accepts a1–i9 and `pass`; each game's rules check again). The snapshot stores `"e5"` and `"pass"`. `legal` is `{"place": [playable points]}`; passing is always allowed
- Groups with no liberties left are captured. Suicide is forbidden (unless the placement captures). Placing a stone that repeats a previous board position is forbidden (positional superko)
- **International area-scoring rules (Chinese/AGA rules; ordered by the project owner 2026-11-29 "use the international rules"):** stones on the board + empty points touching only one color. Komi 7.5 for White, so there are no draws. The first version scored Tromp-Taylor style (every stone on the board counted as alive); it was changed to agreeing on dead stones as in the international rules
- **Scoring phase:** after two consecutive passes the game does not end yet but enters the scoring phase (`GoGame.Scoring()`). The clock stops; placing and passing are not allowed. Both players send `{"type":"score","action":"mark","at":"<point>"}` to toggle the whole group at that point between dead and alive (this can be done without waiting for one's turn). Every time the selection changes, both sides' acceptances are cleared. Once both sides have sent `"accept"` for the same selection, the dead stones are removed as prisoners of the other side (so the FEN after the game ends is the board actually used for scoring), then scoring happens with reason `score`. `state.scoring` sends `dead` (points of the selected stones) and `accepted` (the sides that have accepted)
- **Disagreement:** either side can send `"resume"`. The dead-stone selection is cleared and the requester's opponent places first (per Japanese rules, article 9). The clock resumes on that side. Resuming is recorded in the move list as `Move{From: "resume", To: "<requester's color>"}` (the snapshot stores `resumew` / `resumeb`) so the room can be restored. The stones selected as dead are not saved; after restoring a room during the scoring phase they must be selected again
- **Scoring phase time limit (ordered by the project owner 2026-11-29):** 2 minutes (`Config.ScoringLimit`), restarted every time the dead-stone selection changes, so the other side always has time to see and correct it. When time runs out, scoring uses the stones selected at that moment (both sides are treated as having accepted). `state.scoringLeft` gives the remaining time; the web page shows "นับอัตโนมัติใน m:ss" ("Auto-scoring in m:ss") after the score label. Restoring a room during the scoring phase gives a fresh full time
- When placements and passes together reach 300 moves, area is scored immediately with no scoring phase (to prevent games that never end). The game is recorded as SGF
- **Web side:** `GoBoard` (wooden board, lines and star points, click an intersection to place, hover shows a ghost stone). Stone colors come from the set each side chose (Black uses the dark color of Black's set, White uses the light color of White's set). The "ผ่าน" ("Pass") button sits next to the resign button (passing right after the opponent's pass asks for confirmation before entering the scoring phase). During play there is a label "ถ้านับตอนนี้ ดำ … ขาว …" ("If scored now, Black … White …"). In the scoring phase, click stones to mark them dead (they fade and get a red cross). There are "เล่นต่อ" ("Resume") and "ยืนยันผล" ("Confirm result") buttons and a label "นับได้ ดำ … ขาว …" ("Score: Black … White …") based on the selection. Empty points that will count as territory get a small square in the owner's color, both during the scoring phase and after the game ends. `web/src/lib/go.ts` scores the same way as the server, with tests over the same positions on both sides

### In-room play: additional requirements (set by the project owner 2026-11-27)

- **Untimed:** time control `none` (`hub.NoTimeControl`, `NO_TIME` on the web) can be chosen when creating a room. The clock does not count, no one loses on time, and the player bar shows ∞. Disconnecting from the game for too long still loses as before
- **Time controls per standard rules (ordered by the project owner 2026-11-29 "adjust all of them"):**
  - **Each game has its own time options** (`timeControlsFor` / `defaultTimeControl` in `web/src/lib/clock.ts`): international chess, Makruk and checkers 5+3, 10+0 (default), 15+10, untimed. Mak Neeb games are shorter: 3+2, 5+0 (default), 10+5, untimed. Go uses byo-yomi 5b20x3, 10b30x3 (default), 20b30x5, untimed. The server accepts every valid format for every game; the options are restricted on the web only
  - **byo-yomi** is written as `"<minutes>b<seconds>x<periods>"` (main time 1–60 minutes, 5–120 seconds per period, 1–10 periods). When main time runs out, periods begin. Moving within a period gives a fresh full period for the next move; exceeding a period uses one up. Running out of the last period is a timeout. `state.clock.w/b` is the remaining time of the current period, and `state.clock.byo = {period, w: {periods, in}, b: {...}}`. The web page keeps counting the same way as the server (`clockSides`), shows the remaining periods as ×3 next to the time, and shows time within a period in orange. The snapshot stores `periodsWhite` / `periodsBlack`
  - **International chess: if time runs out but the other side cannot possibly checkmate, the result is a draw** (FIDE article 6.9): the side with time left has only a king, or a king with a single knight or bishop, while the side out of time has a lone king (very rare positions where mate is possible only with the other side's cooperation count as mate being possible, as on typical chess sites). The result is recorded as `1/2-1/2` with reason `timeout`. Resigning and disconnecting still always lose
- **Chess sets can only be chosen in the waiting room:** the web page sends `{"type":"set","set":"<set id>"}`. The server accepts it only from seated players and before the game starts, stores it in the snapshot and sends it back in `players.<color>.set`. There is no set picker during the game
- **Board split in half by each side's set:** ranks 1–4 use the colors and pattern of the set White chose, ranks 5–8 those of Black. Each side's pieces use that side's set (`sideSets`, `halfOf` in `lib/pieceSets.tsx`), so everyone in the room sees the same board. A side that has not chosen uses the viewer's set. The piece style (`pieceStyles`) is still each viewer's own
- **Coin at game start:** international chess and Makruk do a "random White/Black draw"; the coin has a white face and a black face and lands on the viewer's color. Checkers and Mak Neeb still do "who goes first" (`lib/toss.ts`)
- **Square highlights (gold frame, no filled squares, no dots, no arrows):** every highlight is a frame laid over the square with a transparent center, so the board set's colors and pattern stay fully visible (set by the project owner 2026-11-28: filling the whole square spoils the board's gimmick, and highlights must be pretty, playful, prominent and on-theme). Reachable squares get a gold frame with sparkles at the corners and a gentle pulsing glow. The selected piece gets a thick gold frame with a glow under the piece. The last move gets a dashed gold frame like stitching. The red tone is used for a king or Khun in Check and for everything that is a capture (the square moved to for a capture, and a piece that will be captured even when it is not on the destination square, e.g. en passant, jump captures, custodian captures). The glow inside the frame is pale gold on light squares and soft white on dark squares, because translucent gold on a blue or green square turns gray. Users who set reduced motion do not see the pulsing glow. The project owner had dots and arrows removed because they did not fit the theme (2026-11-27)
- **Switching devices (set by the project owner 2026-11-28):** seats are already tied to the user ID, so a logged-in user can leave on one device and join the same room from another device and get the same seat immediately. If they join while the other device is still in the room, the device that joined later is asked whether to move play to this device. Move = the previous device leaves the room; don't move = this device goes back to the home page
  - The web page generates a random device id stored in localStorage (`lib/device.ts`, not an identity) and sends it with `join` as the `device` field (optional, `^[A-Za-z0-9_-]{8,40}$`). Other tabs of the same browser get the same id and are therefore not asked, and older web page versions that do not send an id are not asked either
  - The server sends `you.elsewhere = true` to a connection that joins while the same user has a connection from another device in the room (only to the device that joined later, and only while that other device is still there)
  - The web page sends `{"type":"takeover"}`; the server removes the user's connection from the other device from the room, sends it `{"type":"moved"}`, then disconnects it within 2 seconds. A web page that receives `moved` stops connecting permanently (it does not reconnect on its own, otherwise the two devices would fight over the room) and shows a "ย้ายไปเล่นที่อีกเครื่องแล้ว" ("Moved to play on another device") page, from which the user can move back
  - Seat, color, clock and the disconnect countdown do not change. The opponent does not see a disconnect, because the user is still connected through the new device
  - Guest players have a per-browser identity, so they cannot switch devices; they must log in to the same account on both devices
- **Thai line breaking (set by the project owner 2026-11-28):** browsers break Thai lines using their own dictionaries, which split compound words into sub-words ("เจ้า|ป่า" "หมาก|รุก" "ผู้|เล่น") and do not know phrases ("ที|ละ" "ไม่|ได้"). So we do two things
  - **Short, prominent text** (lines in the character cut-in scene): line break points are set by hand, word by word, and the browser is not allowed to break
  - **Long text** (rules page, terms, piece descriptions): `keepThaiWords` (`lib/thaiBreak.ts`) inserts the word joiner U+2060 at the joints inside compound words, so the browser cannot break in the middle of those words (tested in real browsers). The word list is in `lib/thaiCompounds.ts`, generated by `web/scripts/thai-compounds.mjs` from iApp Technology's OpenThai2.0-LATTE-WordSeg-Lite word segmenter (a CC BY-SA 4.0 model run offline on CPU with Python). It is a development-time tool, not part of the build: **when you change long text on the site, rerun the script and check the list by eye**. The segmenter only knows word boundaries and does not help with phrases (tested: it splits "ที|ละ" and "ไม่|ได้" just like the browser)
- **Text on the site (set by the project owner 2026-11-28):** write naturally, the way a Thai person writes for players to read. Do not use em dashes (—), en dashes (–) or middle dots (·) to separate text; write a sentence or use a space instead. Game results say who did what, e.g. "คุณชนะ คู่แข่งหมดเวลา" ("You win, your opponent ran out of time"), not "คุณชนะ — หมดเวลา" ("You win — timeout")
- **Hovering a piece:** highlights the squares that piece can move to, fainter than when selected (`reachOf` in `lib/moves.ts`), and shows the piece's name, side and a short description of how it moves (text from `lib/rules.ts`) in a gold-framed paper tag next to the hovered piece, with a pointer to the piece (set by the project owner 2026-11-28: show it right next to the piece; it used to be at the bottom edge of the board and in the side panel). The tag can sit on any of the four sides of the square; the side chosen is inside the board and covers the fewest highlighted squares (`placeTag` in `lib/pieceTag.ts`). It works for both sides' pieces. The side to move gets its actual legal moves. For the side not to move: international chess computes it on the web page by switching sides; other games use `reach` sent by the server with `state` (`Engine.Reach`: squares by the piece's movement pattern, without checking whether its own king would be in check; for display only)
- **Chat button:** the opponent's bar has a "แชท" ("Chat") button with a label and a new-message count (the opponent's picture can still be clicked to open it as before)
- **Spectator seating:** `state.spectators` (name, picture, at most 12 people, no user ID) and `state.watching` (total count) are the people who have the room open and are not players. One person with several tabs counts once. The web page draws them as a grandstand (`Stands.tsx`) with seats, popcorn and soda, both in the waiting room and beside the board
- **Rematch in the same room:** after the game ends, players send `{"type":"rematch"}`. Once both have clicked (and both are still connected), a new game starts in the same room: board and clock reset, sides are drawn again, then the coin is tossed again. Chess sets and chat stay. `state.rematch` is the colors of those who have clicked; `state.round` increments every game. Leaving the room counts as withdrawing the request, and the other side sees the message "คู่แข่งออกจากห้องไปแล้ว" ("Your opponent has left the room") (from `players.<color>.connected`); the rematch button is disabled until they come back. After clicking, the room stays open waiting for the other person for at least 20 seconds. Each game is saved separately in the `games` table
- **Malformed room codes:** once all 6 characters are entered, the join button can always be clicked. A code that does not fit the room-code format (contains 0 O 1 I L, or is all letters) shows "ไม่พบห้องรหัสนี้" ("No room with this code") on the home page immediately without asking the server (previously the button was disabled with no explanation)
- **Collectible cards (`FableCard`, `GameCard`, set by the project owner 2026-11-28):** set images in the collection and game images on the game selection page are collectible cards, following the target image the owner sent (a lion card hugging the king piece, with a small mouse standing on its head): the set's dark color across the whole card with a faint diamond pattern, glowing four-point stars scattered around, a gold-line frame, and a large cream name ribbon at the bottom (the name is real text). The set card frame is drawn in code as SVG and CSS, sized relative to the card width. **Set cards (ordered by the project owner 2026-11-28 to be based on the newly drawn set characters):** the drawn king pieces of both sides (`/pieces/<set>-<side>-K.webp`) stand together, Black larger at the back right, White in front on the left, so the characters on the card are the same as the pieces on the board. **Game cards (ordered by the project owner 2026-11-28):** only the pieces of that game, no fable characters, because characters belong to piece sets, not games. Each game has its own color (international = blue, Thai = brown, checkers = green, Neeb = purple). **Game selection tiles (ordered by the project owner 2026-11-29: "ลดความเป็นการ์ดลง bg น้อยลง ให้เน้นตัวหมากและ text" — "make it less card-like, less bg, focus on the pieces and text"):** the game selection page no longer uses collectible cards. Each game is a tile with a plain paper background and a thin border, with a group of drawn pieces on a transparent background (`web/public/cards/pieces-<game>.webp`, shown with `GameArt`) placed on a single light-colored circle in the game's color. Below the image are the game name in large type and a short description. No gold frame, stars or ribbon. The piece images were redrawn by AI from the old card images, keeping only the pieces on a plain background, then the background was cut out with `web/scripts/pieces/cut_group.py` and scaled with `install_game.py`. Collectible cards are still used for piece sets in the collection as before. The full game card files (`game-*.webp`) are still in the project but unused. All four games have images. A newly added game without an image file uses two-colored pieces drawn in code, placed side by side on the same colored circle
- **AI-drawn artwork as real image files (set by the project owner 2026-11-28):** the owner felt the characters drawn in code were "ออกแบบเป็นก้อน ๆ" ("designed as blobs") and did not look like the target image, so AI-drawn images (Canva) are used as files in the project, gradually replacing the images drawn in code
  - **Cards:** `web/public/cards/*.webp` (533 × 800); the whole card is an image with an empty ribbon in it, and the name is real text laid on top (`GAME_ART` in `FableCard.tsx` stores the ribbon position of each image). Game card images contain only pieces, and all four games have one (international: king, queen, knight; Thai: three gold pieces; checkers: a stack of pieces with a king on top; Neeb: a dark piece sandwiched between two white pieces). A newly added game without a file uses a card drawn in code that places the game's two-colored pieces in the center of the card
  - **Pieces:** `web/public/pieces/<set>-<side>-<type>.webp` (512 × 512, transparent background). The set's characters are dressed as each piece type (wearing a crown, inside a tower, riding a hobby horse). Used when the player chooses the "ตัวละครนิทาน" ("Fable character") style for that piece type. **Round piece-type badge (ordered by the project owner 2026-11-29: during play, have a round icon in the top-right corner of the square showing which piece it is):** every drawn piece type, pawns included, has a round ivory badge with a gold rim showing the piece symbol (♔ ♕ ♖ ♗ ♘ ♙) in the top-right corner of the square. Classic pieces have no badge because their shape already shows the type. The top-left corner of a square holds the rank number and the bottom-right corner the file letter, so the badge goes in the top-right to avoid overlap. The list of sets and sides that have files is `ART_PIECES` in `pieceSets.tsx`; sets without files still use the pieces drawn in code
  - **How piece files are made:** have AI draw one sheet with six pieces on a single-color background, then cut it into individual pieces with a two-step script in `web/scripts/pieces/`. Since the images are image files they cannot change color per set; each set must be drawn separately
    - `cut2.py` splits the six pieces into full-size PNGs: removes the background by flood-filling from the image edges, cleans up background bits clinging to the edges, drops decorative stars and small stray fragments, and punches out background trapped in closed gaps (jug handles, between legs). The punch mode has three levels: `0` no punching (background color matches the character's color or the pupils, e.g. the lion and crow sheets, where punching would eat the mane or pupils), `1` punch only thick blobs, `2` punch every background-colored pixel (the character has no colors close to the background at all, e.g. the cream mouse on a blue background)
    - `finish.py` redoes the sticker border: shrinks the old edge by 2 pixels, then backs it with a cream sheet expanded equally on all sides, so the border is smooth and evenly thick all around. Narrow gaps that were punched out are filled with the border color like a real sticker. Then all six pieces are scaled by the same ratio (so the pawn is smaller than the king, as on the sheet)
    - `cut_alpha.py` is used instead of `cut2.py` when the sheet the AI delivered already has a transparent background (this happened with sheets drawn later): it separates the pieces directly from the sheet's alpha channel, so the edges have no background bits at all. First check that the file has alpha 0 at the image corners
    - **Stickers have no holes:** `finish.py` fills the border color into every fully enclosed transparent gap (between tail and body, inside jug handles, between legs), because on the board the square's color would show through the hole and reviewers see it as leftover background
    - Spot-fix scripts for PNGs in the working folder (run before `finish.py`): `inpaint.py` removes lines or spots and fills with surrounding colors, `paint.py` paints over a polygon, `tint.py` changes the fill color of parts paler than the body, `stroke.py` draws extra outline, `polyclear.py` clears an area to transparent, `creamspecks.py` cleans floating specks in the cream border, `coolhalo.py` and `coolfill.py` clean gray smudges along the edges of blue-background sheets, `newstick.py` replaces a bent hobby-horse stick with a straight one. Painting by brightness range alone easily goes wrong (it once painted over a crown and the cream border); always add a color condition and check the result before installing
  - **Acceptance criteria for AI artwork (set by the project owner 2026-11-28 after zooming in and finding defects):** check every piece at full size before accepting, and have another AI that has not seen the work review it again. Things that fail: wrong number of ears, arms, legs or tails, or left/right pairs that don't match; impossible objects (a hobby horse in two pieces, a three-legged horse); white light streaks on dark fur; parts whose color does not match the body (a white tail tip on a body with a blue mane, legs paler than the torso); bits of the sheet's background inside a piece; broken or stair-stepped edges. Drawing prompts must state anatomy explicitly (two ears, two arms, two legs, one tail; a hobby horse is a horse head on a single stick). Asking the AI to fix things on the existing sheet works when fixing one piece at a time; fixing several pieces in one prompt usually falls short
- **Character cut-in scene (`CutIn`, set by the project owner 2026-11-28, inspired by card games where a character fills the screen when a big combo is played):** on a capture, the capturing piece pops up large on a colored band across the middle of the board (the band and text are not slanted; the project owner felt slanting looked bad) with large words the character says to the opponent, based on the fable of that set, e.g. the lion "คราวนี้ไม่ปล่อยนะ" ("This time I won't let you go"), the mouse "แทะบ่วงขาดแล้ว!" ("I've gnawed through the snare!") (the project owner does not want animal sounds; see `FABLE_LINES` in `fables.tsx`). Each character has five lines by moment: capturing a pawn, capturing a piece above a pawn, capturing the queen, Check and Checkmate. The story escalates from the start of the fable to its moral. A line takes at most two lines of text, and **line break points are defined with the line itself** (the `|` marker in `FABLE_LINES`) so breaks fall at phrase boundaries, because the browser's automatic line breaking splits Thai words in the middle (e.g. "แทะที / ละเส้น"). A small tag names the captured piece ("กินเบี้ย" "กินม้า" "กินควีน" — "captures pawn", "captures knight", "captures queen") or "Check!" / "Checkmate!", with the text centered in the tag both horizontally and vertically. The scene also appears on Check, and when it appears, the old effect's center-of-board tag does not appear as well, and the small tag above the line says what happened ("กินหมาก" ("Capture") or "Checkmate!"). The text sits in the middle of the half of the band opposite the character, with size fitted to that half, with light slashes and shooting stars passing through, and disappears on its own after 1.15 seconds. Winning on the board (Checkmate) uses the same scene, larger, for 2.5 seconds. The character is the piece that just moved (sets with artwork use the image of that piece type, each type having its own pose). The band is that side's color. The viewer's character comes from the right, the opponent's from the left. It is purely decorative and does not accept clicks. It can be turned off by setting the effect for that event to "ไม่มี" ("None"), and users who turn off motion do not see this scene
- **Poses and expressions of drawn pieces (set by the project owner 2026-11-28):** each piece type must have its own pose and expression, and the two sides must not look the same (lion and mouse set: the lion is dignified and serious, the mouse mischievous and playful)
- **Chibi fable characters (`lib/heroes.tsx`, `heroSvg`, ordered by the project owner "ออกแบบให้หมดเลย" ("design all of them") 2026-11-28):** the characters of all 12 sets, one per side, 24 in total, redrawn in code as SVG in the same style as the cards (big eyes, red cheeks, thick outlines, flat colors). Animals use that side's piece color; objects (sun, golden egg, cheese, grapes) use their own colors. They are used as illustrations everywhere a set or player appears: collectible cards in the collection, set picker buttons, waiting-room seats (two characters of the chosen set, because which side the player will get is not yet known, so the server sends `set` with the seat in `lobby.seats` and sends a new state when someone picks a set), the game intro scene, the player bar beside the board when there is no profile picture, and the game-over popup. **Since 2026-11-29 every place in this list uses the set's drawn king image instead** (`characterSvg(set, color, 'K')`; the project owner ordered the whole system to be based on the newly drawn set characters): the intro scene and game-over popup show the full king, while small circles (profile placeholder, set picker button, waiting-room seat) zoom in to show only the head and crown. **Choosing a set in the waiting room (`PiecePicker`, ordered by the project owner 2026-11-29: no scrolling; show the set currently chosen, then pick another from a popup list):** the set panel has a single button showing the set in use (the two sides' king faces in circles, the set name and "กดเพื่อเปลี่ยนชุด" ("Tap to change set")). Clicking it opens a popup listing all 12 sets, split into "ชุดของฉัน" ("My sets", the saved slots) and "ชุดอื่น ๆ" ("Other sets"). The set in use has a check mark. Choosing a saved set just switches slots; choosing a new set adds a new slot if there are fewer than five, otherwise it replaces the set in the slot in use (`withChosenSet`). There is no longer a row of buttons to swipe left and right on any screen size. Characters drawn in code remain as a fallback for sets without image files. **Pawns on the board still use the old image** (`fables.tsx`), because on the board they must be recognizable as pawns and readable at small sizes
- **Silently dead connections:** a WebSocket that seems open may already be dead without the browser reporting it (phone screen off, app switch, switching between Wi-Fi and mobile data), and the screen would freeze until reloaded. So the web page (1) sends `{"type":"ping"}` every 5 seconds and the server replies `{"type":"pong"}`; if nothing is heard for 12 seconds the connection is considered dead and reconnects on its own, (2) when the page comes back or the network returns (`visibilitychange`, `focus`, `online`, `pageshow`) it sends a ping immediately, and if there is no reply within 3 seconds it reconnects (`GameSocket.wake` in `lib/gameSocket.ts`). After reconnecting it always receives the latest `state`
- **Room arrival sound:** when the opponent takes a seat or a spectator comes to watch, the web page plays a door-opening sound followed by a door chime (`renderDoorSound` in `lib/sound.ts`, synthesized with Web Audio, decided by `doorShouldRing` in `lib/presence.ts`). It uses the same "เสียงในเกม" ("In-game sound") on/off toggle as the piece-placing sound
  - Avoiding repeated sounds: someone who arrives within 20 seconds after someone left is treated as the same person who disconnected and reconnected (or reloaded the page), so the chime does not ring, and chimes ring at least 3 seconds apart
  - Avoiding piled-up sounds: if the browser does not yet allow audio (the user has not clicked anything on the page), that sound is dropped rather than saved to play later; otherwise all the sounds would play on top of each other when the user first clicks (`play` in `lib/sound.ts`)
- **Rooms close on their own after the game ends:** after `Config.FinishedTTL` (env `FINISHED_TTL`, default `1m`) the room closes even if people are still in it. `state.closeIn` is the ms remaining; the web page counts down on the board, then plays a curtain-closing animation (`CurtainScreen.tsx`)
- **Nonexistent room codes:** the home page asks `GET /api/rooms/<code>` (200 or 404, no token required, uses the same per-IP quota as join requests) and reports it right on the home page. Opening the link of a room that no longer exists shows the closed-curtain page with a button to create a new room

### Coin toss to decide who goes first
- Who goes first is randomized on the server when the opponent joins the room (random seats; White moves first). The web page plays no part in the randomization
- When the game starts, the web page plays an animation of a coin being flipped up, spinning, falling and wobbling, then stopping on the side that came up (`CoinToss.tsx`, motion in CSS). Players see the faces "คุณ" ("You") / "คู่แข่ง" ("Opponent"); spectators see "ขาว" ("White") / "ดำ" ("Black"). Tap to skip. The background is opaque so the board behind it does not reveal the result before the coin stops
- The server does not start the clock during this period: `Config.StartDelay` (env `START_DELAY`, default `5s`, `0s` = off), and it sends `clock.delay` (ms remaining before counting starts) with `state`, so the coin toss does not eat anyone's time. If someone moves before the time is up, the clock starts as normal
- **Storybook scene (set by the project owner 2026-11-28: the old side-draw screen was too plain; they wanted a feeling of entering a fairy-tale world):** the background is a night sky with twinkling stars, showing the words "กาลครั้งหนึ่ง" ("Once upon a time") and a sentence from the two sides' characters, e.g. "ลมเหนือได้พบกับหนู" ("The North Wind met the Mouse") (`FABLE_CAST` of the set each side chose). A book opens; the left and right pages are the two players with their own fable characters (players see themselves on the left page; spectators see White on the left page). The coin is tossed above the book's spine. When the coin stops, a ribbon announcing the side appears on each person's page, then the view zooms into the book before revealing the board, 4.8 seconds in total (`TOSS_TOTAL_MS`), so `START_DELAY` was raised from 3.5 to 5 seconds. Tap to skip as before
- The animation plays only when a `state` arrives with `ply = 0` and enough `clock.delay` left, so reloading the page mid-game does not replay it

### Rule checking by random play
- `server/internal/game/playout_test.go` has the computer play 400 random games per game type (fixed seed) and checks things that must always hold: every move in the `legal` list is accepted, moves outside the list are rejected without changing the board, no pieces are added, the moving side does not lose its own pieces, the king is not left in check, checkers pieces stay on dark squares and capture one at a time, games always end, and replaying from the record gives the same position
- `web/src/lib/fixtures/preview.json` holds positions from random games generated by the server-side rules, used to check that the web page's preview produces the same board as the server on every move. If the rules change, the Go test will say to regenerate it with `go test ./internal/game -run TestPreviewFixtures -update`

### Credits page (`/credits`) and gallery page (`/gallery`)
The project owner had this split into two pages (2026-11-26): **Credits** shows the team grouped by role, and the **Gallery** shows the OC characters (character select grid, stage, owner filter). Both pages use the same data from `/api/credits`, have buttons linking to each other, and are linked from the bottom of the home page. Details below that mention characters refer to the gallery page
- **The credits page is a 3D chessboard** (set by the project owner 2026-11-26): the board is tilted with CSS 3D and viewed from the side, with team members standing across the squares, two sides facing each other. Each person shows a picture, name, role and account name. Groups 1, 3, ... are on the left side, groups 2, 4, ... on the right. A person in several groups stands on one square and shows all roles. One side holds 16 people; the rest are listed below the board (`boardLayout` in `lib/credits.ts`). On screens narrower than 720px the board is vertical, with the two sides far and near instead of left and right, so the squares are big enough for name tags
- **People's pictures:** people in the credits can have pictures added from the admin page ("คน" ("People") tab), using the same mechanism as character pictures: `PUT`/`DELETE /api/admin/credits/{ocs|people}/{id}/image?rev=N`. Pictures that are replaced or removed are deleted from storage. With no picture, initials are shown on a colored circle

Following the second version of the prototype file (2026-11-26): team cards grouped by role, an owner filter, a fighting-game-style OC character select grid, a character stage with a diagonal band in the character's color, a number, and a slanted name tag.

- **Real data is stored in the database and edited from the admin page (`/backstage`).** If no one has saved anything yet, this page shows sample data from the prototype (`SAMPLE_CREDITS` in `web/src/lib/credits.ts`)
- People with an empty `link` are shown as a plain box, not a link (the prototype's sample links pointing to example.com were not carried over). Links accept only http(s) and open in a new tab
- Character pictures: uploaded from the admin page; the server stores and serves them itself at `/api/content-images/<id>` (security headers do not allow loading images from other domains). With no picture, the first letter of the name is shown (skipping leading vowels). The prototype used a drag-and-drop image slot (`image-slot`), which is a design-tool feature and cannot be used on the real site
- Also built from the improvement list: face pictures in the character select cards (when `image` exists), animation when switching characters (the image enters from the right, the name tag from the left), and selecting characters with arrow keys
- The diagonal band is used only on this page, not on other pages

### Admin page (`/backstage`)
Admins can edit credits page data from the web: people, team groups, OC characters, order, and character pictures.

**Page path:** `/backstage` (set by `ADMIN_PATH` in `web/src/lib/router.ts`). `/admin` is not used so the path is not easy to guess, which only reduces casual attempts and is not protection. The real protection is the permission check on the server. The API remains under `/api/admin/` as before

**Who is an admin:** set `ADMIN_EMAILS` in `server/.env` (or a Fly secret) to comma-separated emails, e.g. `ADMIN_EMAILS=a@example.com, b@example.com`. Case-insensitive. The server must be restarted after changes. If not set, no one can edit

**Warning about email:** permissions are tied to the email in the Supabase account. If "Confirm email" is turned off, anyone can sign up with any email without confirming it. Therefore
- Put only emails that **already have an account** in `ADMIN_EMAILS` (an email that already has an account cannot sign up again), or
- Turn on "Confirm email" in Supabase before going live, which is safer

**Protection**
- The server checks permissions on every request under `/api/admin/` using the email in the Supabase-signed JWT, and accepts the email from nowhere else. Guest players cannot be admins. Hiding the menu on the web page is only a convenience
- Every field is validated on the server (`server/internal/content`): length, control characters, colors must be `#rrggbb`, links must be http(s), images must be images uploaded through this server, and references to people must exist. The web page filters colors, links and image paths again before display
- Images accept only PNG/JPEG up to 3MB and 1600px, and are decoded and re-encoded before storage (dropping EXIF and hidden data). The web page scales them to at most 1000px before sending
- The user ID of the admin who last edited is saved in the database, and every save is logged (emails are not logged)

**Admin page layout**
- 3 category tabs (People / Team groups / OC characters) that stick to the top when scrolling. Each tab shows its item count and has a pink dot if the category has unsaved items. All categories stay on the page the whole time, so unsaved typing is not lost when switching tabs
- Each item is a one-line summary row (thumbnail, name, short info, move up/down buttons). Click "แก้ไข" ("Edit") or the name to expand the form. A newly added item is expanded and waiting, and an item with unsaved typing cannot be collapsed until it is saved or "ยกเลิกที่พิมพ์" ("Discard changes") is clicked
- The delete button is inside the expanded form and requires a second confirmation, to avoid mis-clicks from the list
- The bottom bar shows the number of unsaved items and the result of the latest action

**Edit one item at a time, and no overwriting each other** (set by the project owner 2026-11-26)
- The unit of editing is one item: one person, one group or one character. Each item has its own save button. Adding, deleting, reordering and pictures take effect immediately
- Every item has a version number `rev` that increments on every edit. The admin page sends back the version it saw when saving. If it does not match the actual one (someone else edited or deleted it first), the server responds `409 conflict` with the latest data and saves nothing. The admin must click "ใช้ค่าล่าสุด" ("Use latest") before continuing to edit that item
- Multiple admins can edit **different items** at the same time without affecting each other, because each request edits only its own item
- The store performs "read, modify, write" as a single step no one can interleave (`UpdateCredits`: a transaction with `select ... for update` in Postgres), so concurrent requests are processed one at a time. Tested with 20 editors saving the same item at the same time: exactly one succeeds
- Reordering sends the full list of ids; if someone has added or deleted items in the meantime it is rejected as well
- A person who is still the owner or artist of a character cannot be deleted (`409 in_use`). Deleting a person also removes them from all team groups

**Pictures no longer in use are deleted** (set by the project owner 2026-11-26)
- The only way to change a picture is to upload it directly for that character, which takes effect immediately, so there are no uploaded pictures that nothing uses
- When a picture is replaced or removed, or a character is deleted, the old picture is deleted from `content_images` in the same transaction as the data edit. If the edit is rejected, the old picture stays and the newly sent picture is deleted
- While a character's form has unsaved changes, that character's picture button is disabled, because changing the picture gives the item a new version

**API**
| Method | Path | Who can call | What it does |
|---|---|---|---|
| `GET` | `/api/credits` | Everyone | Credits page data (`{"credits": null}` if never initialized) |
| `GET` | `/api/content-images/{id}` | Everyone | Character picture |
| `GET` | `/api/admin/me` | Anyone with a token | `{"admin": true/false}` |
| `PUT` | `/api/admin/credits` | Admin | Initializes the full data set; can be done only once while there is no data (`409 exists` if it already exists) |
| `POST` | `/api/admin/credits/ops` | Admin | Edits one item: `{"op":"create"|"save"|"delete"|"order","kind":"people"|"team"|"ocs",...}` |
| `PUT` | `/api/admin/credits/ocs/{id}/image?rev=N` | Admin | Uploads a picture and sets it as the character's picture |
| `DELETE` | `/api/admin/credits/ocs/{id}/image?rev=N` | Admin | Removes the picture and deletes it |

Every edit request responds with `{"credits": ...}` (the full data set after the edit). Invalid data responds `400 bad_credits` with the field name

**Storage:** tables `site_content` (the full JSON set, key `credits`) and `content_images` (migration `0006`). Without a database, data is kept in memory and lost on restart

**Known limitations:** the admin page does not update by itself when someone else edits; you must click "โหลดข้อมูลล่าสุด" ("Load latest data") or find out when a save is rejected. There is no edit history to roll back (only who edited last is stored)

### Members page (`/backstage/members`)
Set by the project owner (2026-11-27): there must be a page showing who has signed up, whether they are playing right now, what they have played and how many times, wins/losses/draws, how much time they spent, and who they played against.

- **Who can access:** admins only, via the "ดูสมาชิก" ("View members") button on the admin page. This page is read-only
- **API:** `GET /api/admin/users` (all accounts with overall stats and current status) and `GET /api/admin/users/{id}` (per-game stats, opponents and the 100 most recent games)
  - The server checks admin permission on every request. Responses contain members' emails, so they are `no-store`, and these routes do not exist at all without a database
  - Guest players' user IDs are not sent out
- **Where the data comes from:**
  - Account list, emails, sign-up date and last login time are read from Supabase's `auth.users` (read-only; the server never writes this table)
  - Names and pictures from the `profiles` table
  - All stats are computed from the `games` table, which has one row per finished game (recorded since phase 5), so no new table is needed and historical data is available immediately
  - "Are they playing right now" comes from `Hub.Activity()`: each room stores the latest snapshot of its players whenever status changes, so requests do not have to wait for the room's goroutine
- **What is counted:**
  - Finished games only (including resignations, timeouts and abandons). Games still in progress are shown as status, not in the numbers
  - Play time = the sum of time from game start to end, not time spent with the site open
  - Guest players have no account, so they are not in the list. As opponents they are combined into a single row named "ผู้เล่นรับเชิญ" ("Guest player")
- **Web page:** summary numbers, a search box (name or email), a group filter, sorting, and a list that expands for details
  - Reloads itself every 20 seconds while the page is open. If a reload fails, the previous list is kept with a note that the data may not be current
  - People currently playing have a link to open the room (joining as a spectator)
  - On screens narrower than 900px rows become cards, with each number labeled
- **Limitation:** the list returns at most 5,000 accounts at once (the web page searches and sorts itself). If there are more members, pagination must be added
- **Tests:** `store` is tested against a real database in a temporary schema with a mock accounts table, plus one more test that checks the server's account can read `auth.users` (without printing anyone's data)

### Room codes: 6 mixed letters and digits
Originally (2026-11-26) these were 6 digits, then the project owner worried people could guess codes to get into rooms, so they had it changed to mixed letters and digits (2026-11-27)

- **Format:** 6 characters from `ABCDEFGHJKMNPQRSTUVWXYZ23456789` (dropping the easily confused 0 O 1 I L), with at least one letter and at least one digit. Shown as two groups, e.g. `K7Q 2XM`. Randomized with `crypto/rand` (`newRoomID` in `internal/hub/hub.go`)
- **Number of combinations:** 31^6 − 23^6 − 8^6 ≈ 739 million (previously 900,000, so about 800 times harder to guess), combined with a limit on how many times one IP can try to join rooms (`Config.JoinRate`)
- **Typing:** the input on the home page opens a letter keyboard. Lowercase can be typed (converted to uppercase). Codes with spaces or dashes, or a whole link, can be pasted. Lowercase links open the same room. Codes containing unused characters (e.g. 0) cannot be used to join
- **Old-style codes:** the server, web page and database (migration 0008) still accept the old 6-digit codes, so rooms left open before the change can be restored and joined until they close on their own. New rooms always get mixed codes
- **What still holds:** someone who guesses their way in can only be a spectator, unless the room is still waiting for an opponent in the waiting room. Codes can be reused after a room closes

### Three effect levels
Set by the project owner (2026-11-26): effects must get more spectacular in order, capture < Check < Checkmate (`FX_LEVEL` in `lib/fx.ts`), must happen on the opponent's piece, and the first round was still "not spectacular", so every level was scaled up

| Level | Event | Where | What plays | Duration |
|---|---|---|---|---|
| 1 | Capture | Every captured piece | Shockwave ring, two waves of debris, soft flash, light board shake | 1.9 seconds |
| 2 | Check | The king in check | Shockwave ring, three waves, flash, board shake, "Check!" tag | 2.6 seconds |
| 3 | Checkmate (and winning on the board in other games) | The loser's king (games without a king: the last piece captured) | Four waves, eight chasing fireworks, rotating light, flash, strong board shake, large glowing tag | 5 seconds |

- **Position:** `capturedSquares` compares the board before and after the move to find pieces of the side that did not move that have disappeared, so it is correct for jump captures (checkers), en passant, and multi-piece custodian captures (Mak Neeb), rather than using the square the piece landed on
- The effect type (stars, hearts, confetti, bubbles, waves) can still be chosen per event; the level sets the amount and extras
- Text tags scale with the board width (`cqw` units). Users who set reduced motion see only the text tag
- In-game notice tags (must capture, counting, player disconnected) float over the top edge of the board, and the room bar is always one row tall, so the page does not grow taller than the screen when the text changes

### Chess piece styles (chosen per piece)
Set by the project owner (2026-11-26): chess piece styles can be chosen per piece, and new styles will be added later

- **Separate from color sets:** the "chess set" (`lib/pieceSets.tsx`) sets the board and piece colors, while the "style" (`lib/pieceStyles.tsx`) sets the shape of each piece. King, queen, rook, bishop, knight and pawn can be chosen separately
- **Adding a new style:** add one entry to `PIECE_STYLES` only. There are two ways: draw with SVG in code (`draw`, recolors with the color set) or point to a folder of image files (`images: '/pieces/<id>'`, files named `wK.svg`, `bQ.svg`, ...). A style that does not cover every piece can specify `kinds`. The profile page and the board read from this list directly
- **Styles available now:** `glyph` (symbols from the font, the original look, the default) and two examples, `shape` (geometric) and `letter` (letters), included to show how it works while waiting for real styles from the project owner
- **Scope:** applies to international chess and Makruk (Met uses the queen's style, Khon uses the bishop's, a promoted Bia uses the pawn's). Checkers and Mak Neeb pieces are discs with no styles to choose
- **Storage:** stored in each device's `localStorage` (`checkmate.pieceStyles`), not sent to the server. The opponent sees their own styles. A value pointing to a style that has been removed falls back to the default for that piece only

### Piece style admin page (`/piece-studio`)
Set by the project owner (2026-11-26): piece styles beyond the defaults need an admin page, using the same permission as `ADMIN_EMAILS` (it was once a separate `PIECE_EDITOR_EMAILS`, then the project owner had them merged)

- **Permission:** admins in `ADMIN_EMAILS` can access both `/backstage` and `/piece-studio`; there is no separate setting. The home page and the admin page link to this page for admins
- **Data:** stored in `site_content` key `piece_styles` (no new migration needed); images are stored in `content_images`. A style has a name and up to 12 images (6 piece types × 2 colors), up to 24 styles. Edited one item at a time with a version number (`rev`), like the credits page. Images that are replaced, removed, or belong to a deleted style are deleted from storage in the same transaction
- **API:** `GET /api/piece-styles` (everyone), `POST /api/pieces/styles`, `PUT`/`DELETE /api/pieces/styles/{id}?rev=N`, `PUT`/`DELETE /api/pieces/styles/{id}/images/{wK..bP}?rev=N`. Only PNG/JPEG accepted (the server re-encodes; SVG not accepted). The web page scales images to at most 320px per side before sending
- **Player side:** styles from the server are appended after the system styles on the profile page. A piece type becomes selectable when it has images in both colors. System styles (`glyph`, `shape`, `letter`) live in code and cannot be edited from this page. If a style a player chose is deleted, that piece goes back to the default drawing. Image-based styles do not recolor with the color set

### Pre-game waiting room (lobby) and full-size board
Set by the project owner (2026-11-26): after choosing a game, enter a waiting room first, where people can wait and chat. Once everyone presses ready, count down to start the game, and the board page should be as large as possible

- **Sequence:** create room → waiting room (`status: waiting` with `lobby` in `state`) → both players press "พร้อม" ("Ready") → 3-second countdown → game starts (colors randomized, then the coin toss as before)
- **Seats:** the first two people to join get seats; later people are spectators. Seats are tied to the user, not the connection (reloading the page keeps the same seat). If a seat's owner is disconnected when a new person joins, that seat is given to the new person
- **Ready:** the message `{"type":"ready","ready":true|false}` only has effect for seated players. Leaving the room counts as not ready. If someone becomes not ready during the countdown, the countdown stops immediately. Ready status is not kept across server restarts
- **Kick:** the room host (the room creator if seated, otherwise whoever sat first) sends `{"type":"kick"}` to remove the other player from their seat. Only available in the waiting room
  - The message has no field identifying a person: the server checks that the sender is the host and decides who is removed
  - A kicked person can stay in the room as a spectator but cannot sit in this room again, so the seat is free for the next person
  - `lobby.seats[].host` marks the host's seat, `lobby.canKick` says the recipient can kick, `lobby.removed` says the recipient has been kicked
  - The list of kicked people is kept in memory only. If the server restarts while waiting, that person can sit again
  - During the countdown the web page hides the kick button (the server still accepts the command until the game starts)
- **Countdown:** the server counts and starts the game itself. `lobby.countdown` is the ms remaining; the web page keeps counting for display only. Configurable with `LOBBY_COUNTDOWN` (default `3s`, `0s` = start immediately)
- **Chat:** available from the waiting room on. Seats and players have a `sender` (per-chat id number), so the web page can put names on messages both before and during the game
- **In code:** `Config.Lobby` enables the waiting room (always on in the real server in `cmd/server/main.go`). If off, the game starts as soon as the second person joins, which many older tests still use
- **Board page:** single column, top to bottom (set by the project owner 2026-11-26: invite box collapsed at the top, chat at the bottom, giving space to the board) (1) a one-row room bar: a room code tag that opens options (copy link, rules, piece sounds) as an overlay that does not push the board, followed by the game status and resign button (2) the board with the two players' bars, as wide as possible while the room bar through the bottom player bar still fit on one screen (about 600px at 1440×900 and 800px in a 900×1100 window, up from 480px) (3) chat

### Game page fits the screen
Set by the project owner (2026-11-26): the board must fit the page while playing; keep the layout minimal and give space to the board

- During play, the site's top bar (back button, logo, account) is hidden and page margins are reduced to 10px. The way out of the room is in the room code tag ("ออกไปหน้าแรก" ("Go to home page")). The waiting room and other pages still have the top bar as before
- Only three things remain outside the board: the one-row room bar (44px) and two slim player bars (52px), which together with spacing make `--game-chrome: 186px`
- The board width is `min(100%, 100dvh - 186px)`, so everything is visible on one screen without scrolling: 714px at 1440×900 (previously 598px), 894px at 1920×1080, 582px at 1366×768. On mobile the board is full screen width
- On screens narrower than 560px the room bar hides the "คุณเล่นฝ่าย…" ("You are playing…") text so it stays on one row (the side being played can be seen from the player bar)

- The game page sets `overflow: clip` on `.app` and `scrollbar-gutter: stable` so that effects, board shake, or chat bubbles spilling outside the frame do not temporarily make the page taller (previously a scroll bar appeared and disappeared with every effect, making the screen jitter)

### Fits every screen size (no scrolling)
Set by the project owner (2026-11-27): pages must display within the screen size, with no scrolling

- **Screens that are too short need not fit (additional requirement from the project owner 2026-11-27):** screens shorter than about 620px in portrait, and phones in landscape, may scroll a little
  - Do not hide features to make things fit; only decorations and text that duplicates what is already visible may be hidden
  - The game page must still fit every screen size, because scrolling while dragging pieces makes play difficult
- **Pages that must fit the screen:** home, game selection, login, sign-up, waiting room, game, terms, 404 page, and all dialogs
- **Pages that may still scroll (reading content or long lists):** rules, profile, gallery, credits on mobile, and admin pages
- **Principle:** screen height is what decides (all rules are at the end of `index.css` under the "พอดีจอ" ("fit screen") heading)
  - As the screen gets shorter, spacing and decorations (stage scene, emblems, coins, taglines) shrink or disappear first. Buttons and inputs stay at least 44px tall
  - Flexible sizes are computed from `100dvh`, e.g. the image in the arch on the game selection page, the stage scene on the home page, and the waiting-room chat list
  - Things that can scroll internally (chat list, terms list, row of set buttons on mobile) scroll inside; the page as a whole does not grow
- **Height tiers:** at most 760px reduces page padding and the sky band; at most 520px (phone landscape) uses a two-column layout
- **Per page:**
  - Home: the stage scene is as tall as the remaining screen allows; if less than 80px remains, a thin sky band is used instead. In landscape the site name is on the left and the buttons on the right
  - Game selection: wide but short screens put the four tiles in one row; in landscape only the image and game name remain
  - Sign-up: when the form is at least 720px wide and the screen is shorter than 880px, inputs are laid out in two columns (each about 300px or more, so passwords are still fully visible). Narrower screens put them one per line as previously specified
  - Waiting room: four parts (room code, seats, piece set, chat) are direct children of the grid. On wide screens the piece set is under the chat, and the room code and share button are on one row. On mobile the piece set is a swipeable row of buttons (not hidden even on short screens)
  - Game: the side panel next to the board is also used on clearly landscape screens 900–1099px wide (the board at 1024×600 is 576px wide, up from 414px) and, in a compact form, on phones in landscape (326px wide at 844×340 with no scrolling, where it used to overflow the screen)
- **Watch out when using the side panel on narrow screens:** the "ยอมแพ้" ("Resign") confirmation box used to be inside the side panel. When this panel was used on phones in landscape, the box overlapped the panel and the player bar covered the confirm button so it could not be clicked. So the box was moved to `body` and the room bar was raised above the rest of the panel (on desktop screens the box does not overlap the panel, so earlier versions had no problem; verified at 1100–1920px)
- **Remaining limitations:**
  - Sign-up (four inputs) still needs scrolling on screens shorter than about 640px that are narrower than 720px, and on phones in landscape
  - Waiting room on short screens: 360×600 overflows by about 35–55px, 375×553 (iPhone SE) by about 85–105px, landscape 667×331 by about 60px
  - When the phone keyboard is open, only half the screen remains, so pages with inputs can always scroll
- **How it is measured:** open every page in a real browser at 18 screen sizes (viewport size after subtracting browser bars, e.g. 1366×650, 390×664, 844×340) and compare `scrollHeight` with the screen height
  - In mobile mode, compare the width with the configured screen size, not `innerWidth`, because if content is wider than the screen the browser expands the layout area to match, so it looks like nothing overflows

### Crop images before upload
Requested by the project owner (2026-11-26): uploaded images must be croppable

- Every place that uploads an image opens a crop dialog (`components/CropDialog.tsx`) before sending: profile pictures (circular 1:1 frame), pictures of people in the credits (circle 1:1), character pictures (3:4) and piece images (1:1)
- Usage: drag the image under the frame to move it, zoom with the slider or mouse wheel (1–5×), arrow keys nudge it, and the frame cannot leave the image. Close with the cancel button or Escape (clicking the backdrop does not close it, because drags often end outside the frame)
- Character and piece images have a "ใช้ทั้งรูป ไม่ครอป" ("Use whole image, don't crop") button. Profile pictures and people's pictures must always be cropped because they are shown as circles
- Cropping is done in the browser (canvas), producing a PNG that then goes through the existing scaling and upload steps. The server does not change. The math is in `lib/crop.ts`
- The dialog renders into `body` (portal) because the calling card has a transform, which would trap a fixed-position dialog inside the card

### Turn alert
Requested by the project owner (2026-11-26): there must be something to signal when it is your turn

- When the turn passes to the player (`becameMyTurn` in `lib/turnAlert.ts`): a "ถึงตาคุณแล้ว!" ("Your turn!") tag pops up in the middle of the board for 1.8 seconds (clicks pass through it), the player's own bar flashes three times, and the phone vibrates
- If the player is in another window or tab, the tab title changes to "● ถึงตาคุณแล้ว! · CheckMate Live" until they come back or move
- No alert: when the player just moved themselves, for checkers multi-jumps (the turn stays with the same player), for the first state after joining or reconnecting, and for spectators
- **Piece placement sound** (the project owner asked 2026-11-27 for it to sound like a piece knocking on a board, instead of the old chime: a single, solid "ปัก" ("pak")): plays on every move, for both the side that moved and the opponent. Checkers multi-jumps play on every step. A capture is a single beat that is slightly heavier and lower. Synthesized in `lib/sound.ts` with Web Audio, no sound files: a short impact (noise through a bandpass) + wood body (mid frequencies that die out in 15–50ms) + the board's low thump (a falling low frequency), with highs cut by a lowpass and then squeezed by a compressor into a single hit. There are 4 variants in `KNOCK_STYLES` (dense wood, hardwood, heavy bass, short knock). The project owner chose "ปักสั้น" ("short knock") (`DEFAULT_KNOCK = 'pak'`); the others are kept in case players get to choose later
- Sound can be turned off from the room code tag ("เสียงหมาก" ("Piece sounds")). The setting is stored in the browser (`checkmate.turnSound`, the old name so that players' existing settings still apply). The tag and the flashing always show

### Moves sent when the connection drops
Found on the live site (2026-11-26): a move sent while the server was going down never reached the server, but the mover's web page kept showing the preview forever (not rejected, and ply did not change), so both sides waited for each other

- `Snapshot.session` in `lib/gameSocket.ts` increments every time the connection drops. A previewed move is tied to this value; if it changes before a reply arrives, the web page discards that move and shows the new state from the server, and the player can move again
- If the server accepted the move but the reply was lost, the new state will have a ply that has already moved on. The result is the same: display follows the server

### In-game chat
Set by the project owner (2026-11-26): once the game starts, chat must be opened by clicking the opponent's picture, and new messages should pop up as a popup

- Chat is no longer under the board. The opponent's picture (the top player bar) is a 44px button with a speech-bubble badge. Clicking it makes the chat panel float over the board. Close with the close button, clicking the picture again, or Escape
- New messages from others while chat is closed pop up as a speech bubble under the picture for 6 seconds (click the bubble to open chat), and the badge on the picture changes to the unread message count
- No popup: your own messages, chat history on joining, and messages from the waiting room
- In the waiting room, chat stays open the whole time as before (`hooks/useChatPopup.ts`)

### Resign button

Flow:
1. The player clicks "ยอมแพ้" ("Resign") and a confirmation box appears
2. The client sends `{"type":"resign"}`
3. The server checks that the sender is a player in this room and the game has not ended
4. Sets the result to a win for the other side, stops the clock, then broadcasts `game_over` to the whole room
5. Saves to the DB with `reason = "resign"`

```go
case "resign":
    color, ok := r.colorOf(msg.UserID) // must be a player, not a spectator
    if !ok || r.status != StatusPlaying {
        return
    }
    r.game.Resign(color)
    r.status = StatusFinished
    r.clock.Stop()
    r.broadcast(GameOver{Type: "game_over", Result: r.game.Outcome().String(), Reason: "resign"})
    go r.store.SaveGame(r.snapshot())
```

```jsx
<button
  disabled={status !== "playing" || isSpectator}
  onClick={() => {
    if (confirm("ยืนยันยอมแพ้?")) ws.send(JSON.stringify({ type: "resign" }));
  }}
>
  ยอมแพ้
</button>
```

Rule: never accept a `winner` or `color` field from the client, and if it is clicked again or sent after the game has ended, do nothing

### "Storybook stage" style (branch `style-storybook`)

Changes the look of the whole site from the sticker style (thick lines, hard shadows, pastels) to a storybook style, following design K on the style sample page. Done step by step:

1. **Foundation (done)**
   - Fonts: headings use Noto Serif Thai, body uses IBM Plex Sans Thai, served from our own server via `@fontsource` because the CSP does not allow loading fonts from other domains
   - Colors: ivory paper background `--cream`, cards `--paper`, thin borders `--frame`, gold `--gold`, primary button `--pill`, and night sky `--night-1..3`
     - The old variables (`--pink`, `--mint`, `--butter` ...) are still used throughout the file, so the names are kept but their values changed to matching soft tones
   - Thick 2–3px Ink borders were changed to 1px `--frame` lines throughout the file. Hard shadows were changed to soft, faint blue shadows
   - A night-sky scene with stars sits at the top of the page (`body::before`) with a wavy bottom edge. The top bar sits on this scene with ivory text
     - During a game there is no top bar, so this scene is hidden too
   - The primary button (`.btn.pink`) is a dark capsule with ivory text. All other buttons, of every color, are outlined capsules on paper
   - The main heading (`h1.title`) is flanked by gold ✦ stars on both sides
2. **Main play pages (done)**
   - Two new components, reusable on every page:
     - `StageScene`: a night stage scene with an arch, twinkling stars, golden light on the floor, and room for a large piece inside
     - `Emblem`: a line-art emblem of a crown with scrollwork
   - Home: wide screens are split in half, stage scene on the left and content on the right. On narrow screens the scene is a band at the top. Footer links are text separated by ✦
   - The home page has character pieces from several fable sets slowly floating up and down, scattered across the page (`HomeFloaters`):
     - Wide screens: 14 pieces, on the stage scene and at the screen edges, not covering buttons
     - Narrow screens: 6 pieces, only in the scene band at the top
     - All are decorative, hidden from screen readers, and clicks pass through them
   - Game selection:
     - Game cards are arches; each game's color changed to a faded tone
     - Every popup has a double gold frame, the close button is a dark circle, and the selected time option is dark
   - Waiting room: seats are arches on a night stage; people who are ready are surrounded by golden light. The room code is large with gold lines above and below
   - Game: the whole page is a night scene, the board frame is a double gold line, the player bar of the side to move has a gold gradient, and the "ถึงตาคุณแล้ว!" ("Your turn!") tag is a dark capsule with gold text
   - Game over: a gold crown emblem, medals are gold-framed arches, and the heading has ✦ on both sides
3. **Other pages (done)**
   - Login and sign-up: wide screens have a stage scene on the left like the home page (`.auth-scene`); narrow screens don't
   - Credits:
     - The board stands on a night stage, squares alternate ivory and azure, and the frame is a double gold line
     - Team member pictures are gold-framed arches
     - The viewing distance (`perspective`) varies with the board width, so the tilt is the same on every screen size and the stage height always matches the board
   - Terms: item numbers are circles with a double gold frame; dividers are thin lines
   - Profile and other pages: headings in rows that can wrap are at least 9 characters wide; the text beside them moves to a new row instead of squeezing the heading
   - Gallery:
     - Character select cards are arches; the selected one has a gold frame
     - The character stage is a night-scene arch with a gold frame in the lower part, with a glow in the character's color behind it
     - The character image is taller than the frame, standing on the arch's floor and spilling out over the top of the frame, suited to images with the background removed (transparent PNG)
   - Chess sets:
     - All 12 sets changed to storybook tones: light squares are ivory, dark squares are muted colors, Black's pieces are deep dark, and the piece-type badges are ivory circles with a gold rim
     - All 12 sets are named after well-known Aesop's fables. Each set's colors come from a scene in the fable, and each set has a short moral (`tale`) shown under its name:
       - Azure: The North Wind and the Sun, The Crow and the Pitcher
       - Emerald: The Tortoise and the Hare, The Boy Who Cried Wolf
       - Purple: The Fox and the Grapes, Belling the Cat
       - Gold: The Goose That Laid the Golden Eggs, The Ant and the Grasshopper
       - Brown: The Lion and the Mouse, The Town Mouse and the Country Mouse
       - Brick red: The Fox and the Crow, The Wolf in Sheep's Clothing
     - Each set's id is unchanged (`sky`, `mint`, ...), so sets players saved in their browser still work; only the colors, names and morals changed
     - The default sets for new players are The North Wind and the Sun (active), The Tortoise and the Hare, and The Lion and the Mouse
     - Each set's gimmicks are in `web/src/lib/fables.tsx`:
       - Patterns on the board squares (`FABLE_PATTERNS`) are faint SVG images laid over the square colors, used on both the real board and the preview board, e.g. sun and whirlwind, water ripples and pebbles, grass tufts and clover, meadow fence, grapevines, cat paw prints and bells, straw and eggs, leaves and ears of grain, rope net, cobblestone road and ears of grain, feathers, and sheep's wool
       - Pawns are the story's characters (`FABLE_PAWNS`); White and Black are different characters (`FABLE_CAST`), e.g. tortoise vs. hare and ant vs. grasshopper, standing on a pawn-style base so they are still recognizable as pawns
       - Every piece of one side is the same character, dressed according to its role (`fablePiece`):
         - Pawn: standing on a base
         - King: robe and gold crown
         - Queen: gown and small jeweled crown
         - Rook: standing on a tower
         - Bishop: long coat and tall hat
         - Knight: shield and lance
       - The small corner badge still shows the piece type, and the character is drawn once per side and reused for every role
       - If a player chooses another style for any piece type on the profile page, that type uses the chosen style instead of the character
   - Board effects:
     - All are gold, ivory, azure and rose light, with no thick outlines; glows are used instead
     - Renamed to star sparkle (four-point stars), rose petals, gold confetti, fireflies (golden light orbs floating up) and golden ring, with the old ids kept
     - The Check!/Checkmate! tags are ivory text with a dark blue outline and golden glow. The impact point is golden light surrounded by a gold ring
     - Board highlights: gilded frames laid over the square, not filling it (see the "Square highlights" item above). The last move, the selected piece and reachable squares have gold frames; captures and a king in check have red frames
4. **Admin pages (done)**
   - Most of it already changed with step 1. This step covers the rest:
     - Category tabs (People, Team groups, Characters) are a capsule bar; the selected category is a dark capsule
     - Dashed dividers changed to thin lines, except empty placeholder slots such as "เพิ่มชุด" ("Add set") and empty seats
     - The white-piece preview slot on the piece style admin page uses the azure of the starry night set instead of pink
   - Checked locally with a separately built web page that always treats the user as an admin (the script is outside the project and does not touch the real code)
5. **Mobile (done)**
   - Went through every page at 390px width; most already worked thanks to earlier steps
   - The basic rules cards on the rules page changed from pastels to faded gold, azure and emerald tones
   - Re-ran the full set of browser tests and they passed: turn alert, chat popups, board fits screen, moves lost on disconnect, and no page jitter

6. **Polish pass (done)** Fixed spots that looked rough or childish:
   - Pieces:
     - The default is the "คลาสสิก" ("Classic") set, drawn as our own vectors (two-tier base, turned body, gold ring at the neck), looking the same on every device
     - The device-font symbol style (`glyph`) is retired; values players had saved fall back to the default
     - The default pawn is the set's fable character (`DEFAULT_STYLES.P = 'fable'`), redrawn with uniform line weight, using a single secondary color alongside gold, and without a smiley face
     - Characters dressed by role for the whole set can still be chosen per piece on the profile (the "ตัวละครนิทาน" ("Fable character") style)
     - The corner type badge appears only on pieces whose shape does not show the type itself (non-pawn characters and images uploaded by the team)
     - Board square patterns were made half as strong
   - Piece icons everywhere (top bar logo, game cards, medals, empty profile picture, rules page, checkers king crown) use vector pieces via `PieceIcon` instead of font symbols
   - Stage scene (`StageScene`): added a crescent moon, a double gold-line arch, and a stage floor with a dimensional checkerboard pattern (sized relative to the floor height with `cqh` units)
   - Scene edges that used to be zigzag lines changed to smooth shapes: the sky band at the top is curved with a gold line, and the home and login scenes are arch-shaped panels with gold frames
   - Home: 9 pieces float in the scene (5 on narrow screens), with a featured piece in the center, slightly tilted, not scattered across the page
   - Game cards are ivory pieces on a night sky, with the game's color as a glow behind them
   - Secondary buttons use a dark paper-colored border instead of a black line, and outlined text (text-stroke) is no longer used in gallery cards and elsewhere
   - Coin toss screen: night-sky background, a box with a double gold frame, and the coins are a gold coin and a bluish silver coin

7. **UI motion (done)** Changed from strong sticker-style bouncing to soft and calm, like a stage curtain:
   - Shared variables in `:root`: `--ease-out` (soft deceleration, no bounce) used for page and popup appearance, while `--bounce` is reduced to a very slight bounce used for small items
   - Page open: content slides up and fades in one section at a time, 0.07 seconds apart, with no scaling
   - Popups (`dialogIn`): float up 14px while fading in, instead of growing from half size and bouncing, so the buttons inside barely move and can be clicked immediately
   - Emblem (`Emblem`): the crown fades in, the scrollwork draws itself out, then a diamond finishes it off, using `pathLength=1` with `stroke-dashoffset`
   - Home: pieces in the scene appear one at a time, the moon's glow slowly brightens and dims, and the heading's decorative stars twinkle slowly
   - Buttons: on hover they lift 1px, the border turns gold and the shadow deepens; the primary button has a gold shine sweeping across. Game cards lift 4px with a gold border
   - Waiting room: the seats of people who are ready have a slowly breathing golden glow
   - Board: pieces land on their squares with a slight lift and then settle softly (0.38 seconds). The "ถึงตาคุณแล้ว!" ("Your turn!") tag slides up while fading in, without rotating
   - Users who set their device to reduce motion (`prefers-reduced-motion`) see everything complete immediately with no motion

8. **Brand details, and the game page on wide screens (done)**
   - The tab icon (`web/public/favicon.svg`) is an ivory chess knight on a night sky, replacing Vite's default icon
   - Link-share card: `index.html` has a description and Open Graph tags pointing to `web/public/og.png` (1200×630), captured from the real home page
     - The image URL is written as `https://checkmate-live.fly.dev/og.png`; if the domain changes it must be updated to match
   - Preset profile pictures: ivory classic pieces on a dark background. The uploaded image is drawn from the same SVG shown on the button (`presetAvatarBlob`)
   - Sample data for the credits and gallery use storybook tones
   - Game page on wide screens from 1100px:
     - The board is on the left and nearly full screen height (on a 1280×800 screen the board is 776px wide, up from 614px)
     - A gold-framed paper panel on the right, top to bottom: room code and resign button → opponent → emblem and large status → yourself
     - Uses grid to rearrange all the existing pieces; the page structure is the same as on narrow screens. The chat box and message popups open in the right panel under the opponent bar
     - The large status (`.game-side`) is a display-only copy hidden from screen readers; the original status bar remains for screen readers
   - The "ถึงตาคุณแล้ว!" ("Your turn!") tag moved up above the center of the board so it does not cover the Check! tag, and the player bar's flashing ring is gold

---

## 5. Security

> Key principle: **never trust anything that comes from the client**; the server decides everything

### Auth
- Verify the Supabase JWT (signature via JWKS, `exp`, `aud`) every time a WebSocket is opened
- Do not send the token in the URL; send it as the first message. If it does not pass within 5 seconds, disconnect
- Tie players to `user_id`, not to the connection

**What was actually built (phase 4):**
- The Supabase project must use an asymmetric signing key (ES256/RS256). The server accepts only these two algorithms and also checks `iss`
- There are two kinds of players: logged-in users (user ID = `sub` in the JWT) and guests (a token issued by the Go server itself, prefixed with `guest_`). They can play together
- If `SUPABASE_JWKS_URL` (server) or `VITE_SUPABASE_URL` (web) is not set, the system runs in guest-only mode
- The web page logs in with email and password through `supabase-js`; passwords never pass through the Go server

### Game logic
- Check on every move that the sender is in this room, is the color to move, and that the move is legal
- The clock is counted only on the server
- Use the `ply` number to prevent duplicate sends or replaying old moves
- Room codes are 6 mixed letters and digits (previously 6 digits), randomized with `crypto/rand` (see the "Room codes" section for the accepted risk)

### WebSocket and spam protection
- Check Origin (`OriginPatterns`)
- Limit message size `SetReadLimit(4096)`
- Add a per-connection rate limit, e.g. 10 messages per second (`golang.org/x/time/rate`)
- Limit the number of connections per IP or per user, and the number of rooms each person can create
- Use ping/pong to drop stale connections, and remove rooms that have been empty for a long time
- Decode JSON strictly (`DisallowUnknownFields`) and check the square format `^[a-h][1-8]$`

**What was actually built (phase 7):** all quotas live in the server's memory (the system has a single instance). Values are in `hub.Config` and `httpapi.DefaultLimits`

| Item | Quota | Counted per |
|---|---|---|
| Concurrent WebSockets | 40 | IP (counted from before auth) |
| Concurrent WebSockets | 8 | User |
| WebSocket messages | Burst of 20, then 10 per second; exceeding it 30 times disconnects | Connection |
| Unfinished rooms | 5 | Creator |
| Total rooms | 1000 | Server |
| Create room | Burst of 5, then 1 per 10 seconds | User |
| Request guest identity | Burst of 10, then 1 per 6 seconds | IP |
| Write requests under `/api` (counted before token check) | Burst of 30, then 1 per second | IP |
| Read requests under `/api` | Burst of 120, then 4 per second | IP |
| Change name or delete image | Burst of 5, then 1 per 10 seconds | User |
| Upload image | Burst of 3, then 1 per minute | User |

- The user's IP comes from the connection address unless `CLIENT_IP_HEADER` is set (on Fly.io it must be set to `Fly-Client-IP`, otherwise everyone is counted as the proxy's single IP). Do not set it if the server receives requests directly from the internet, because users can forge the header
- IPv6 is counted per /64 range
- Per-IP quotas leave room for several people sharing one internet connection. If a group larger than 40 people is behind one IP, `MaxConnsPerIP` must be increased

### Chat
- Never use `dangerouslySetInnerHTML`
- Limit message length and frequency, and have a report or mute system

**What was actually built (phase 7):**
- **Removed from the web page (set by the project owner 2026-11-27):** chat no longer has "ซ่อน" ("Hide") and "รายงาน" ("Report") buttons. The server-side `report` message and the `chat_reports` table still exist but nothing uses them. The two items below describe what used to exist
- The "ซ่อน" ("Hide") button hid all messages from that sender on the screen of the person who clicked, until they left the room or clicked "แสดงทั้งหมด" ("Show all")
- The "รายงาน" ("Report") button saved to the `chat_reports` table (room, message, sender, reporter, time) and to the server log without the message text. View the latest entries with `go run ./cmd/dbcheck -reports`
- There is no automatic punishment and no ban system yet; admins must read reports themselves

### Database
- The DB password and service role key live only in Go's env
- RLS enabled on every table; the client side can use only the anon key
- Use parameterized queries through `sqlc` or `pgx`

### Server and Infra
- HTTPS/WSS only (Fly.io enforces HTTPS with `force_https`)
- Restrict CORS to our own domains and add security headers (CSP, HSTS)
- Set timeouts on `http.Server` (`ReadHeaderTimeout`, `IdleTimeout`)

**What was actually built (phase 7):** every response has `Content-Security-Policy` (`default-src 'self'`, `script-src 'self'`, `frame-ancestors 'none'`, `connect-src` only the server itself and the Supabase origin), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Strict-Transport-Security`, `Cross-Origin-Opener-Policy` and `Permissions-Policy`. `style-src` must allow `'unsafe-inline'` because the chessboard sets inline styles on elements
- Run `govulncheck` and `npm audit` in CI
- Never write tokens or passwords to logs

### Anti-cheat
- Initially use a report and ban system; if the system grows, add statistical checks against an engine

---

## 6. CI/CD and deployment (GitHub Actions + Fly.io)

Production runs on a single **Fly.io** machine in Singapore (the project owner chose this instead of the VPS + Caddy originally designed). Fly.io issues HTTPS certificates itself and supports WebSocket

| Event | Steps |
|---|---|
| Pull Request | Go: gofmt, vet, test `-race`, govulncheck, build · React: lint, test, build, npm audit · Docker image: build (no push) |
| Push to `main` | Run all tests → `flyctl deploy` (Fly.io builds the image from `Dockerfile`) → check that `/healthz` responds |

- **Image:** multi-stage build (Node → Go → distroless), runs as non-root
- **Machine configuration:** `fly.toml` at the repo root
- **Always a single machine:** rooms and WebSockets live in one machine's memory, so scale-to-zero is turned off (`auto_stop_machines = "off"`) and deploys use `--ha=false`. With two machines, two players in the same room could land on different machines and never see each other
- **During a deploy:** the old machine is shut down and the new one started. Players disconnect briefly, the web page reconnects on its own, rooms in progress are restored from the database, and players have `ABANDON_GRACE` to come back

### First-time setup (done by the project owner)
Do these in order; every command runs at the repo root

1. Install flyctl, then `fly auth login` (sign up for a Fly.io account if you don't have one)
2. Create the app: `fly apps create checkmate-live`. If the name is taken, choose another name, then update `app` and `ALLOWED_ORIGINS` in `fly.toml` to match
3. Set the server secrets (the same values as in `server/.env`; never send these values in chat or commit them):
   ```
   fly secrets set --stage DATABASE_URL="..." SUPABASE_JWKS_URL="..." GUEST_SECRET="..."
   ```
   `GUEST_SECRET` must be set, otherwise guest players lose their seats on every deploy
4. In Supabase (Authentication → URL Configuration) set the Site URL to `https://<app name>.fly.dev`
5. In GitHub (Settings → Secrets and variables → Actions):
   - Secret `FLY_API_TOKEN` from `fly tokens create deploy`
   - Variables `VITE_SUPABASE_URL`, `VITE_SUPABASE_ANON_KEY` (the same values as in `web/.env.local`; these are public values)
   - Variable `DEPLOY_ENABLED` = `true`
6. Merge into `main` and GitHub Actions will deploy, or deploy manually the first time with
   `fly deploy --ha=false --build-arg VITE_SUPABASE_URL=... --build-arg VITE_SUPABASE_ANON_KEY=...`

### Server variables
| Variable | Set in | Notes |
|---|---|---|
| `DATABASE_URL` | Fly secret | Supabase session pooler (IPv4) |
| `SUPABASE_JWKS_URL` | Fly secret | `https://[ref].supabase.co/auth/v1/.well-known/jwks.json` |
| `GUEST_SECRET` | Fly secret | A long random value. If not set, guest tokens stop working after a restart |
| `ALLOWED_ORIGINS` | `fly.toml` | The site's address, e.g. `https://checkmate-live.fly.dev` (you can add your own domains, comma-separated) |
| `STATIC_DIR` | `fly.toml` | `/app/web` |
| `CLIENT_IP_HEADER` | `fly.toml` | `Fly-Client-IP`. If not set, all users share the same rate limit (see the Security section) |
| `ADMIN_EMAILS` | Fly secret | Admin emails (admin page and piece style admin page), comma-separated (see "Admin page"). Set as a secret because it is personal data and the repo is publicly readable |
| `GUEST_ENABLED` | Optional | `false` to require login before playing |
| `ABANDON_GRACE` | Optional | Default `60s` |
| `FINISHED_TTL` | Optional | How long a room stays open after the game ends before closing on its own. Default `1m` |
| `START_DELAY` | Optional | Coin toss time before the clock starts. Default `5s` |

### Operations
- View logs: `fly logs` · status: `fly status`
- **Rollback:** list with `fly releases`, then `fly deploy --ha=false --image <image of the desired release>`
- **Cost:** a `shared-cpu-1x` 256MB machine running all the time. Check spending on Fly.io's Billing page
- `docker-compose.yml` belongs to the old VPS plan and is not used with Fly.io

---

## 7. Development order (recommended)

1. Go server: Hub/Room + WebSocket + move validation (no auth yet)
2. React page: create or join a room + board + send moves
3. Resign button + game end + reconnect
4. Supabase Auth + JWT verification in Go
5. Save games to the DB + RLS
6. Clock + chat + spectators
7. Security hardening (rate limit, origin, limits)
8. CI/CD + deploy to Fly.io
