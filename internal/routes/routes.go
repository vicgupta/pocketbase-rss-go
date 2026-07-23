package routes

import (
	"net/http"
	"strings"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"pocketbase-rss-go/internal/rss"
)

// Register custom HTTP endpoints.
func Register(app *pocketbase.PocketBase) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/rss")
		g.Bind(apis.RequireAuth())

		// POST /api/rss/subscribe  { "url": "..." }
		g.POST("/subscribe", func(e *core.RequestEvent) error {
			var body struct {
				URL string `json:"url" form:"url"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("Invalid body", err)
			}
			url := strings.TrimSpace(body.URL)
			if url == "" {
				return e.BadRequestError("url is required", nil)
			}
			if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
				return e.BadRequestError("url must start with http:// or https://", nil)
			}

			feed, result, err := rss.Subscribe(e.App, e.Auth.Id, url)
			if err != nil {
				return e.BadRequestError("Could not subscribe: "+err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{
				"feed":   feed,
				"result": result,
			})
		})

		// POST /api/rss/refresh  { "feedId": "optional" }
		g.POST("/refresh", func(e *core.RequestEvent) error {
			var body struct {
				FeedID string `json:"feedId" form:"feedId"`
			}
			_ = e.BindBody(&body)

			if body.FeedID != "" {
				feed, err := e.App.FindRecordById("feeds", body.FeedID)
				if err != nil {
					return e.NotFoundError("Feed not found", err)
				}
				if feed.GetString("user") != e.Auth.Id {
					return e.ForbiddenError("Not your feed", nil)
				}
				r := rss.RefreshFeed(e.App, feed)
				return e.JSON(http.StatusOK, map[string]any{"results": []rss.Result{r}})
			}

			results := rss.RefreshAll(e.App, e.Auth.Id)
			return e.JSON(http.StatusOK, map[string]any{"results": results})
		})

		// DELETE /api/rss/feeds/{id}
		g.DELETE("/feeds/{id}", func(e *core.RequestEvent) error {
			id := e.Request.PathValue("id")
			feed, err := e.App.FindRecordById("feeds", id)
			if err != nil {
				return e.NotFoundError("Feed not found", err)
			}
			if feed.GetString("user") != e.Auth.Id {
				return e.ForbiddenError("Not your feed", nil)
			}
			if err := e.App.Delete(feed); err != nil {
				return e.InternalServerError("Delete failed", err)
			}
			return e.NoContent(http.StatusNoContent)
		})

		return se.Next()
	})
}
