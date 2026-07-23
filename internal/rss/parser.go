package rss

import (
	"encoding/xml"
	"html"
	"io"
	"regexp"
	"strings"
	"time"
)

// Item is a normalized feed entry.
type Item struct {
	GUID      string
	Title     string
	Link      string
	Summary   string
	Published time.Time
}

// Feed is a parsed RSS or Atom document.
type Feed struct {
	Title   string
	SiteURL string
	Items   []Item
}

var tagRe = regexp.MustCompile(`(?s)<[^>]*>`)

// Parse reads RSS 2.0 or Atom XML from r.
func Parse(r io.Reader) (*Feed, error) {
	data, err := io.ReadAll(io.LimitReader(r, 8<<20)) // 8MB cap
	if err != nil {
		return nil, err
	}
	// strip default namespaces noise for simpler decoding
	raw := string(data)
	if strings.Contains(raw, "<feed") && strings.Contains(raw, "http://www.w3.org/2005/Atom") {
		return parseAtom(data)
	}
	if f, err := parseRSS(data); err == nil && (len(f.Items) > 0 || f.Title != "") {
		return f, nil
	}
	// fallback try atom
	return parseAtom(data)
}

type rssRoot struct {
	XMLName xml.Name   `xml:"rss"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	Content     string `xml:"encoded"` // content:encoded often lost; keep description
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Date        string `xml:"date"` // dc:date
}

func parseRSS(data []byte) (*Feed, error) {
	// content:encoded lives in content namespace — grab via regex fallback after decode
	var root rssRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	out := &Feed{
		Title:   cleanText(root.Channel.Title),
		SiteURL: strings.TrimSpace(root.Channel.Link),
	}
	for _, it := range root.Channel.Items {
		link := strings.TrimSpace(it.Link)
		guid := strings.TrimSpace(it.GUID)
		if guid == "" {
			guid = link
		}
		if link == "" {
			link = guid
		}
		if link == "" && it.Title == "" {
			continue
		}
		summary := it.Description
		if summary == "" {
			summary = it.Content
		}
		pub := parseTime(it.PubDate, it.Date)
		out.Items = append(out.Items, Item{
			GUID:      guid,
			Title:     cleanText(it.Title),
			Link:      link,
			Summary:   truncate(cleanText(summary), 2000),
			Published: pub,
		})
	}
	return out, nil
}

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Title   string      `xml:"title"`
	Links   []atomLink  `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type atomEntry struct {
	ID        string     `xml:"id"`
	Title     string     `xml:"title"`
	Links     []atomLink `xml:"link"`
	Summary   string     `xml:"summary"`
	Content   string     `xml:"content"`
	Published string     `xml:"published"`
	Updated   string     `xml:"updated"`
}

func parseAtom(data []byte) (*Feed, error) {
	var root atomFeed
	if err := xml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	out := &Feed{
		Title:   cleanText(root.Title),
		SiteURL: pickLink(root.Links),
	}
	for _, e := range root.Entries {
		link := pickLink(e.Links)
		guid := strings.TrimSpace(e.ID)
		if guid == "" {
			guid = link
		}
		if link == "" {
			link = guid
		}
		if link == "" && e.Title == "" {
			continue
		}
		summary := e.Summary
		if summary == "" {
			summary = e.Content
		}
		pub := parseTime(e.Published, e.Updated)
		out.Items = append(out.Items, Item{
			GUID:      guid,
			Title:     cleanText(e.Title),
			Link:      link,
			Summary:   truncate(cleanText(summary), 2000),
			Published: pub,
		})
	}
	return out, nil
}

func pickLink(links []atomLink) string {
	var alt, self, any string
	for _, l := range links {
		href := strings.TrimSpace(l.Href)
		if href == "" {
			continue
		}
		any = href
		switch strings.ToLower(l.Rel) {
		case "", "alternate":
			if alt == "" {
				alt = href
			}
		case "self":
			self = href
		}
	}
	if alt != "" {
		return alt
	}
	if any != "" {
		return any
	}
	return self
}

func parseTime(vals ...string) time.Time {
	layouts := []string{
		time.RFC1123Z,
		time.RFC1123,
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"Mon, 02 Jan 2006 15:04:05 MST",
	}
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		for _, layout := range layouts {
			if t, err := time.Parse(layout, v); err == nil {
				return t.UTC()
			}
		}
		// last resort
		if t, err := time.Parse(time.RFC822Z, v); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func cleanText(s string) string {
	s = html.UnescapeString(s)
	s = tagRe.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// avoid cutting mid-rune
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
