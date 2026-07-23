# PB RSS Viewer (Go + PocketBase)

A simple multi-user RSS reader built as a **Go application** that embeds PocketBase.

## Features

- Email/password auth (PocketBase `users`)
- Subscribe to RSS / Atom feeds
- Server-side fetch (no browser CORS issues)
- Cron refresh every 15 minutes
- Mark read / unread
- Realtime UI updates when new items arrive
- Delete feeds
- Static UI served from `pb_public/`

## Requirements

- Go **1.23+**

## Run

```bash
cd pocketbase-rss-go
go mod tidy
go run . serve
```

Then open:

| URL | Purpose |
|-----|---------|
| http://127.0.0.1:8090 | App UI |
| http://127.0.0.1:8090/_/ | Admin dashboard |

First launch creates a superuser via the installer link (or):

```bash
go run . superuser create you@example.com yourpassword
```

## Build a single binary

```bash
go build -o pb-rss
./pb-rss serve
# production HTTPS:
./pb-rss serve yourdomain.com
```

Ship the binary **and** the `pb_public/` folder next to it (or bake static files into the binary later).

## Project layout

```
pocketbase-rss-go/
├── main.go                 # pocketbase.New(), plugins, static files
├── migrations/             # creates feeds + items collections
├── internal/
│   ├── rss/                # fetch, parse RSS/Atom, upsert items
│   ├── hooks/              # cron job
│   └── routes/             # /api/rss/* endpoints
└── pb_public/              # HTML/CSS/JS frontend
```

## API (auth required)

| Method | Path | Body |
|--------|------|------|
| `POST` | `/api/rss/subscribe` | `{ "url": "https://..." }` |
| `POST` | `/api/rss/refresh` | `{ "feedId": "optional" }` |
| `DELETE` | `/api/rss/feeds/{id}` | — |

Collections (also usable via standard PocketBase REST / JS SDK):

- `feeds` — per-user subscriptions
- `items` — articles (`is_read`, `title`, `link`, …)

## Try a feed

After sign-up, paste e.g.:

```
https://hnrss.org/frontpage
https://www.reddit.com/r/golang/.rss
https://blog.golang.org/feed.atom?format=atom
```

## Notes

- Item **create/delete** API rules are locked; only the Go service inserts items.
- Users can **update** items (mark read) and manage their own feeds.
- Migrations run automatically on `serve`.
