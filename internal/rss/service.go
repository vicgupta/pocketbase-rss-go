package rss

import (
	"log"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Result is the outcome of refreshing one feed.
type Result struct {
	FeedID  string `json:"feedId"`
	Title   string `json:"title,omitempty"`
	OK      bool   `json:"ok"`
	Created int    `json:"created"`
	Error   string `json:"error,omitempty"`
}

// RefreshFeed downloads the feed and upserts new items.
func RefreshFeed(app core.App, feed *core.Record) Result {
	res := Result{FeedID: feed.Id, Title: feed.GetString("title")}
	url := feed.GetString("url")

	parsed, err := FetchURL(url)
	if err != nil {
		res.Error = err.Error()
		saveFeedMeta(app, feed, err.Error())
		return res
	}

	if feed.GetString("title") == "" || feed.GetString("title") == "New feed" {
		if parsed.Title != "" {
			feed.Set("title", parsed.Title)
			res.Title = parsed.Title
		}
	}
	if feed.GetString("site_url") == "" && parsed.SiteURL != "" {
		feed.Set("site_url", parsed.SiteURL)
	}

	n, err := upsertItems(app, feed, parsed)
	if err != nil {
		res.Error = err.Error()
		saveFeedMeta(app, feed, err.Error())
		return res
	}

	res.OK = true
	res.Created = n
	saveFeedMeta(app, feed, "")
	return res
}

func saveFeedMeta(app core.App, feed *core.Record, lastErr string) {
	feed.Set("last_error", lastErr)
	feed.Set("last_fetched", types.NowDateTime())
	if err := app.Save(feed); err != nil {
		log.Printf("rss: save feed meta: %v", err)
	}
}

func recordExists(app core.App, feedID, guid string) bool {
	_, err := app.FindFirstRecordByFilter(
		"items",
		"feed = {:feed} && guid = {:guid}",
		dbx.Params{"feed": feedID, "guid": guid},
	)
	return err == nil
}

func upsertItems(app core.App, feed *core.Record, parsed *Feed) (int, error) {
	itemsCol, err := app.FindCollectionByNameOrId("items")
	if err != nil {
		return 0, err
	}

	created := 0
	for _, it := range parsed.Items {
		if it.GUID == "" && it.Link == "" {
			continue
		}
		guid := it.GUID
		if guid == "" {
			guid = it.Link
		}
		if recordExists(app, feed.Id, guid) {
			continue
		}

		rec := core.NewRecord(itemsCol)
		rec.Set("feed", feed.Id)
		rec.Set("guid", guid)

		title := it.Title
		if title == "" {
			title = "(no title)"
		}
		rec.Set("title", title)

		link := it.Link
		if link == "" {
			link = guid
		}
		rec.Set("link", link)
		rec.Set("summary", it.Summary)
		rec.Set("is_read", false)

		if !it.Published.IsZero() {
			if dt, err := types.ParseDateTime(it.Published); err == nil {
				rec.Set("published", dt)
			}
		}

		if err := app.Save(rec); err != nil {
			// unique index conflict or validation — skip
			if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "UNIQUE") {
				continue
			}
			log.Printf("rss: save item %q: %v", guid, err)
			continue
		}
		created++
	}
	return created, nil
}

// RefreshAll refreshes feeds. If userID is empty, refreshes every feed.
func RefreshAll(app core.App, userID string) []Result {
	var (
		feeds []*core.Record
		err   error
	)
	if userID != "" {
		feeds, err = app.FindRecordsByFilter(
			"feeds",
			"user = {:uid}",
			"-created",
			500,
			0,
			dbx.Params{"uid": userID},
		)
	} else {
		feeds, err = app.FindAllRecords("feeds")
	}
	if err != nil {
		log.Printf("rss: list feeds: %v", err)
		return nil
	}

	out := make([]Result, 0, len(feeds))
	for _, f := range feeds {
		out = append(out, RefreshFeed(app, f))
	}
	return out
}

// Subscribe creates a feed for the user (or returns existing) and imports items.
func Subscribe(app core.App, userID, feedURL string) (*core.Record, Result, error) {
	existing, err := app.FindFirstRecordByFilter(
		"feeds",
		"user = {:uid} && url = {:url}",
		dbx.Params{"uid": userID, "url": feedURL},
	)
	if err == nil && existing != nil {
		return existing, RefreshFeed(app, existing), nil
	}

	parsed, err := FetchURL(feedURL)
	if err != nil {
		return nil, Result{}, err
	}

	col, err := app.FindCollectionByNameOrId("feeds")
	if err != nil {
		return nil, Result{}, err
	}

	feed := core.NewRecord(col)
	feed.Set("url", feedURL)
	title := parsed.Title
	if title == "" {
		title = feedURL
	}
	feed.Set("title", title)
	feed.Set("site_url", parsed.SiteURL)
	feed.Set("user", userID)

	if err := app.Save(feed); err != nil {
		return nil, Result{}, err
	}

	n, _ := upsertItems(app, feed, parsed)
	saveFeedMeta(app, feed, "")
	return feed, Result{FeedID: feed.Id, Title: title, OK: true, Created: n}, nil
}
