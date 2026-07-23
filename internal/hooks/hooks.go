package hooks

import (
	"log"

	"github.com/pocketbase/pocketbase"
	"pocketbase-rss-go/internal/rss"
)

// Register cron jobs and model hooks.
func Register(app *pocketbase.PocketBase) {
	// Poll every 15 minutes
	app.Cron().MustAdd("rss-fetch-all", "*/15 * * * *", func() {
		log.Println("rss: cron refresh started")
		results := rss.RefreshAll(app, "")
		var created, fails int
		for _, r := range results {
			created += r.Created
			if !r.OK {
				fails++
			}
		}
		log.Printf("rss: cron done feeds=%d new_items=%d errors=%d", len(results), created, fails)
	})
}
