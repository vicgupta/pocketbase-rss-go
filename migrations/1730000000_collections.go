package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

func init() {
	m.Register(func(app core.App) error {
		// Allow public sign-up on default users collection
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		users.CreateRule = types.Pointer("")
		users.ListRule = types.Pointer("id = @request.auth.id")
		users.ViewRule = types.Pointer("id = @request.auth.id")
		users.UpdateRule = types.Pointer("id = @request.auth.id")
		users.DeleteRule = types.Pointer("id = @request.auth.id")
		if err := app.Save(users); err != nil {
			return err
		}

		// --- feeds ---
		feeds := core.NewBaseCollection("feeds")
		feeds.ListRule = types.Pointer("user = @request.auth.id")
		feeds.ViewRule = types.Pointer("user = @request.auth.id")
		feeds.CreateRule = types.Pointer("@request.auth.id != '' && @request.body.user = @request.auth.id")
		feeds.UpdateRule = types.Pointer("user = @request.auth.id")
		feeds.DeleteRule = types.Pointer("user = @request.auth.id")
		feeds.Fields = core.NewFieldsList(
			&core.URLField{Name: "url", Required: true},
			&core.TextField{Name: "title", Required: true, Max: 300},
			&core.URLField{Name: "site_url"},
			&core.RelationField{
				Name:          "user",
				Required:      true,
				MaxSelect:     1,
				CollectionId:  users.Id,
				CascadeDelete: true,
			},
			&core.DateField{Name: "last_fetched"},
			&core.TextField{Name: "last_error", Max: 2000},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		feeds.AddIndex("idx_feeds_user_url", true, "user, url", "")
		if err := app.Save(feeds); err != nil {
			return err
		}

		// --- items ---
		// create/delete locked (nil) — only Go service writes items
		items := core.NewBaseCollection("items")
		items.ListRule = types.Pointer("feed.user = @request.auth.id")
		items.ViewRule = types.Pointer("feed.user = @request.auth.id")
		items.CreateRule = nil
		items.DeleteRule = nil
		items.UpdateRule = types.Pointer("feed.user = @request.auth.id")
		items.Fields = core.NewFieldsList(
			&core.RelationField{
				Name:          "feed",
				Required:      true,
				MaxSelect:     1,
				CollectionId:  feeds.Id,
				CascadeDelete: true,
			},
			&core.TextField{Name: "guid", Required: true, Max: 2000},
			&core.TextField{Name: "title", Required: true, Max: 1000},
			&core.URLField{Name: "link", Required: true},
			&core.TextField{Name: "summary", Max: 5000},
			&core.DateField{Name: "published"},
			&core.BoolField{Name: "is_read"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		items.AddIndex("idx_items_feed_guid", true, "feed, guid", "")
		items.AddIndex("idx_items_feed_read", false, "feed, is_read", "")
		if err := app.Save(items); err != nil {
			return err
		}

		settings := app.Settings()
		settings.Meta.AppName = "PB RSS Viewer"
		return app.Save(settings)
	}, func(app core.App) error {
		if items, err := app.FindCollectionByNameOrId("items"); err == nil {
			_ = app.Delete(items)
		}
		if feeds, err := app.FindCollectionByNameOrId("feeds"); err == nil {
			_ = app.Delete(feeds)
		}
		return nil
	})
}
