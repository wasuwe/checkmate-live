# CheckMate Live

Real-time board games to play with a friend in the browser. Create a room, send the link, and play. No sign-up or install needed.

**Play:** [checkmate-live.fly.dev](https://checkmate-live.fly.dev)

- **Games:** international chess, Thai chess (Makruk), checkers, and Mak Neeb
- Custom time controls, in-game chat, and spectators
- 12 piece sets based on Aesop's fables
- Works on desktop and mobile; optional accounts with a display name and avatar

**Stack**

- **Frontend:** React + TypeScript + Vite
- **Server:** Go. Talks to the browser over WebSocket and validates every move on the server
- **Database and auth:** Supabase (PostgreSQL)
- **Hosting:** Fly.io, deployed automatically by GitHub Actions

The full design is in [DESIGN.md](DESIGN.md). Found a bug or have an idea? [Open an issue](https://github.com/wasuwe/checkmate-live/issues).


## Author

Built by Wasu W. ([@wasuwe](https://github.com/wasuwe)).
