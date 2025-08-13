package rss

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
)

type RSSFeed struct {
	Channel struct {
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Item        []RSSItem `xml:"item"`
	} `xml:"channel"`
}

type RSSItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
}

func PrintFeed(feed *RSSFeed) {
	fmt.Printf("Title      : %v\n", feed.Channel.Title)
	fmt.Printf("Description: %v\n", feed.Channel.Description)
	fmt.Printf("Link       : %v\n", feed.Channel.Link)
	for i, item := range feed.Channel.Item {
		fmt.Printf(" Item %v\n", i)
		fmt.Printf("  Title      : %v:\n", item.Title)
		fmt.Printf("  PubDate    : %v:\n", item.PubDate)
		fmt.Printf("  Description: %v:\n", item.Description)
		fmt.Printf("  Link       : %v:\n", item.Link)
	}
}

func FetchFeed(ctx context.Context, feedURL string) (*RSSFeed, error) {
	feed := RSSFeed{}

	req, err := http.NewRequestWithContext(ctx, "GET", feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("Fetch feed failed with %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Fetch feed failed with %w", err)
	}
	defer resp.Body.Close()

	err = xml.NewDecoder(resp.Body).Decode(&feed)
	if err != nil {
		return nil, fmt.Errorf("Failed to decode xml with %w", err)
	}

	feed.Channel.Description = html.UnescapeString(feed.Channel.Description)
	feed.Channel.Title = html.UnescapeString(feed.Channel.Title)
	for i, item := range feed.Channel.Item {
		feed.Channel.Item[i].Description = html.UnescapeString(item.Description)
		feed.Channel.Item[i].Title = html.UnescapeString(item.Title)
	}

	return &feed, nil
}
