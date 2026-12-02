![LivePoll](frontend/public/logo-wordmark.png)

# LivePoll — Real-Time Polling Platform

A real-time polling web application built with **Go + Gin**, **MongoDB Atlas**, **Redis**, and **React (Vite)**. Supports multiple-choice, image, ranking (Borda count), and rating-scale polls with live WebSocket updates, vote editing permissions, scheduled closing, and live comments.

- **Live App**: [https://polling-system-six.vercel.app](https://polling-system-six.vercel.app/)
- **API**: [https://polling-system-8v7l.onrender.com](https://polling-system-8v7l.onrender.com/)

---

## Screenshots

### Multiple Choice (Results & Live Comments)
![Multiple Choice Results](docs/screenshots/multiple-results.png)

### Image Poll (Results)
![Image Poll Results](docs/screenshots/image-results.png)

### Rating Scale (Distribution Curve Results)
![Rating Scale Results](docs/screenshots/rating-results.png)

### Multiple Choice (Voting View)
![Multiple Choice Voting](docs/screenshots/multiple-voting.png)

---

## Features

- **4 Poll Types & Visualizations**:
  - **Multiple Choice**: Animated horizontal percentage bars (and a 2-option versus split bar for binary choices), with optional multi-select and `"Other"`.
  - **Image**: Clean 4:3 cropped image grid (no overlays) with hover/focus lightbox, count-up percentages, and thin share bars.
  - **Ranking**: Drag-and-drop and keyboard-accessible ranking (`@dnd-kit/sortable`) with an orange-ramp Borda-count leaderboard and tie handling.
  - **Rating**: `1–5` or `1–10` scale with a bottom-up animated monotone cubic distribution curve, average marker, and scale track.
- **Real-time Updates**: Single Redis `PSubscribe` per server with in-memory fan-out over WebSockets (`/ws/polls/:id`) and exponential-backoff auto-reconnect.
- **Permissions & Visibility**: Configurable edit permissions (`nobody`, `own`, `admin`, `admin_own`) and results visibility (`always`, `after_vote`, `owner_only`) enforced server-side on both REST and WebSockets.
- **Comments & Sharing**: Live paginated comments with owner moderation, QR code (`qrcode.react`), social share links, and native Web Share API.
- **Scheduled Closing**: Redis sorted set (`poll:closing`) + background loop that closes polls on time and broadcasts `"closed"` events.

---

## Architecture

```
+----------------+       HTTPS / WSS        +------------------+
|                | <----------------------> |                  |
|  React (Vite)  |                          |  Go + Gin API    |
|  Vercel SPA    |   REST + /ws/polls/:id   |  & WS Hub        |
+----------------+                          +--------+---------+
                                                     |
                              +----------------------+----------------------+
                              |                                             |
                              v                                             v
                    +--------------------+                        +-------------------+
                    |    Redis Cloud     |                        |   MongoDB Atlas   |
                    |  - poll:{id}:votes |                        |  - users          |
                    |  - poll:{id}:choices                        |  - polls          |
                    |  - poll:closing    |                        |  - votes          |
                    |  - ws:ticket:*     |                        |  - comments       |
                    |  - Pub/Sub fanout  |                        |  - images         |
                    +--------------------+                        +-------------------+
```

---

## Key Decisions

1. **Why a Lua script for atomic votes?**
   Checking whether a `voter_id` already voted and incrementing the option counter must happen as one indivisible operation. A Redis Lua script executes atomically on the Redis server, preventing race conditions under parallel votes without distributed locks on every vote.
2. **Why a Redis hash of choices (`poll:{id}:choices`) instead of a set of voter IDs?**
   Storing `voter_id -> encoded_deltas` in a hash lets another Lua script (`changeVoteScript` / `deleteVoteScript`) read the voter's previous contribution, subtract it, and apply the new contribution atomically in one round-trip, while `HLEN` gives the exact unique voter count in `O(1)`.
3. **Why one Redis `PSubscribe` with in-memory fan-out?**
   Opening one Redis subscription per connected browser tab would exhaust Redis connection/pubsub limits. Instead, each backend instance opens a single `PSubscribe("poll-updates:*")` and fans out messages in memory to connected WebSocket clients per poll.
4. **Why Borda count for ranking?**
   For `n` options, rank position `p` awards `n - p` points (`n` for 1st, `1` for last). Borda points are additive, easy to reverse atomically when a vote changes, and produce a clear total-points leaderboard.
5. **MongoDB vs Redis roles & recovery**
   MongoDB is the durable source of truth (`users`, `polls`, `votes`, `comments`, `images`), while Redis serves low-latency atomic counting, Pub/Sub, WS tickets, and closing schedules. If either Redis key is missing (`EXISTS < 2`) or a rate-limited `GET /api/polls/:id` consistency check detects a count mismatch against MongoDB, `EnsurePollLoaded` / `rebuildFromMongo` acquires a per-poll mutex + Redis `SET NX` lock and atomically rebuilds `poll:{id}:votes` and `poll:{id}:choices` from MongoDB `votes` (`DEL` + `HSET` in a transaction).
6. **Why a single-use WebSocket ticket?**
   Browser `WebSocket` constructors cannot attach custom `Authorization` headers, and putting a JWT in the URL query string leaks credentials into server/proxy logs. Authenticated owners request a 30-second single-use ticket via `POST /api/ws-ticket`, which the WebSocket handler atomically consumes via `GETDEL`.
7. **Why account names are decided by the server**
   Public vote and comment endpoints run optional JWT auth: if a valid Bearer token is present, the server loads the user from MongoDB, stores `user_id`, and uses their account name (ignoring any spoofed name in the request body). Guests without a token use their submitted name.
8. **Soft-delete comments with undo**
   Deleting a comment sets `deleted_at` (with a 1-hour MongoDB TTL index for automatic purge) and publishes `"comment_deleted"`. The poll owner has an 8-second Undo toast backed by `POST /api/polls/:id/comments/:cid/restore`, which clears `deleted_at` and publishes `"comment"` so all viewers see it restored in its original position.

### Edit-Permission Interpretation
- `nobody`: Votes are final (neither voters nor owner can modify/remove).
- `own`: Voters can change their own vote (`PUT /api/polls/:id/vote`).
- `admin`: Only the poll owner can remove a vote (`DELETE /api/polls/:id/votes/:voter_id`).
- `admin_own`: Voters can change their own vote, and the owner can remove votes.
- `everybody` *(backend-supported)*: Same as `admin_own`.

---

## Known Limitations

- **Browser-based `voter_id`**: `voter_id` is generated once in `localStorage` via `crypto.randomUUID()`. Clearing storage or switching browsers creates a new `voter_id`. Per-IP rate limiting (`120/min` on votes) and MongoDB unique `(poll_id, voter_id)` indexes mitigate abuse.
- **Free-tier cold starts**: On Render's free tier, the backend sleeps after 15 minutes of inactivity. The frontend detects slow first requests (>3s), displays `"Waking up the server, this can take up to a minute..."`, and retries automatically.
- **Image storage in MongoDB**: Images are stored in MongoDB (max 300 KB each, max 10 per poll, max 50 per user by default) so no persistent disk is required on the host.

---

## Environment Variables

### Backend (`backend/.env`)
| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `PORT` | No | `8080` | HTTP server port |
| `GIN_MODE` | No | `debug` | Set `release` in production |
| `MONGO_URI` | Yes | — | MongoDB Atlas connection string |
| `MONGO_DB` | No | `livepoll` | Database name (`livepoll_test` in tests) |
| `REDIS_URL` | Yes | — | Redis connection URL |
| `REDIS_PREFIX` | No | `""` | Key prefix (`test:` in tests) |
| `JWT_SECRET` | Yes | — | Signing secret (min 32 characters) |
| `FRONTEND_URL` | No | `http://localhost:5173` | Allowed origin(s), comma-separated |
| `TRUSTED_PROXIES` | No | `""` | Comma-separated proxy IPs/CIDRs for `X-Forwarded-For` |
| `MAX_IMAGES_PER_USER` | No | `50` | Per-user image upload cap |

### Frontend (`frontend/.env`)
| Variable | Required (Prod) | Default (Dev) | Description |
| --- | --- | --- | --- |
| `VITE_API_URL` | Yes | `http://localhost:8080` | Backend base URL (`https://...` in prod) |
| `VITE_WS_URL` | Yes | `ws://localhost:8080` | WebSocket base URL (`wss://...` in prod) |

---

## Running Locally

1. **Backend**:
   ```bash
   cd backend
   cp .env.example .env   # fill in MONGO_URI, REDIS_URL, JWT_SECRET
   go run .
   ```
2. **Frontend**:
   ```bash
   cd frontend
   cp .env.example .env
   npm install
   npm run dev
   ```
3. **Optional Demo Seed**:
   ```bash
   cd backend
   DEMO_EMAIL=demo@example.com DEMO_PASSWORD=yourpassword go run ./cmd/seed
   ```

---

## Running Tests

```bash
cd backend
go test -v ./...
```
Tests automatically use `MONGO_DB=livepoll_test` and `REDIS_PREFIX=test:` and clean up all test records afterwards.

---

## Deployment

### Backend (Render)
- Create a **Web Service** (or use `render.yaml`) with **Root Directory** `backend`, **Runtime** `Docker`, and **Health Check Path** `/health`.
- Set all required environment variables (`GIN_MODE=release`, `MONGO_URI`, `REDIS_URL`, `JWT_SECRET`, `FRONTEND_URL`, `TRUSTED_PROXIES`).
- **Keep-warm tip**: Free Render services sleep after 15 minutes of inactivity; an external uptime monitor pinging `GET /health` every 10–14 minutes keeps it warm if needed.

### Frontend (Vercel)
- Import the repository in Vercel with **Root Directory** `frontend`, **Build Command** `npm run build`, **Output Directory** `dist`.
- Set `VITE_API_URL` (`https://...`) and `VITE_WS_URL` (`wss://...`). `frontend/vercel.json` handles SPA routing.
