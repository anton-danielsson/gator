package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"example.com/gator/internal/config"
	"example.com/gator/internal/database"
	"example.com/gator/internal/rss"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

type state struct {
	c  *config.Config
	db *database.Queries
}

type command struct {
	name string
	args []string
}

type commands struct {
	funcs map[string]func(*state, command) error
}

func (c *commands) run(s *state, cmd command) error {
	fn, exists := c.funcs[cmd.name]
	if !exists {
		return fmt.Errorf("Command %v doesn't exist", cmd.name)
	}

	return fn(s, cmd)
}

func (c *commands) register(name string, f func(*state, command) error) {
	c.funcs[name] = f
}

func handlerLogin(s *state, cmd command) error {
	if len(cmd.args) != 1 {
		return fmt.Errorf("Name not provided")
	}

	newUserName := cmd.args[0]

	_, err := s.db.GetUser(context.Background(), newUserName)
	if err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("User '%v' doesn't exist!", newUserName)
		} else {
			return fmt.Errorf("Database query failed with: %v", err)
		}
	}

	if err := s.c.SetUser(newUserName); err != nil {
		return fmt.Errorf("Failed to set user: '%v'", err)
	}

	fmt.Printf("User update to '%v'\n", newUserName)

	return nil
}

func handlerRegister(s *state, cmd command) error {
	if len(cmd.args) != 1 {
		return fmt.Errorf("Name not provided")
	}

	newUserName := cmd.args[0]

	_, err := s.db.GetUser(context.Background(), newUserName)
	if err == nil {
		return fmt.Errorf("User '%v' already exists!", newUserName)
	}

	u, err := s.db.CreateUser(
		context.Background(),
		database.CreateUserParams{
			ID:        uuid.New(),
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
			Name:      newUserName,
		},
	)
	if err != nil {
		return fmt.Errorf("Failed to create user in database with: '%v'", err)
	}

	fmt.Printf("User '%v' created\n", newUserName)
	fmt.Printf(" -      uuid: %v\n", u.ID)
	fmt.Printf(" - CreatedAt: %v\n", u.CreatedAt)
	fmt.Printf(" - UpdatedAt: %v\n", u.UpdatedAt)

	if err := s.c.SetUser(newUserName); err != nil {
		return fmt.Errorf("Failed to set user: '%v'", err)
	}

	return nil
}

func handlerAddfeed(s *state, cmd command, user database.User) error {
	if len(cmd.args) != 2 {
		return fmt.Errorf("Need to provide both name and url")
	}

	name := cmd.args[0]
	url := cmd.args[1]

	u, err := s.db.CreateFeed(
		context.Background(),
		database.CreateFeedParams{
			ID:        uuid.New(),
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
			Name:      name,
			Url:       url,
			UserID:    user.ID,
		},
	)
	if err != nil {
		return fmt.Errorf("Failed to create feed in database with: '%v'", err)
	}

	_, err = s.db.CreateFeedFollow(context.Background(), database.CreateFeedFollowParams{
		ID:        uuid.New(),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		UserID:    user.ID,
		FeedID:    u.ID,
	})
	if err != nil {
		return fmt.Errorf("Failed to create feed follow with: %w", err)
	}

	fmt.Printf("New feed: %+v\n", u)

	return nil
}

func handlerReset(s *state, cmd command) error {
	err := s.db.ResetUsers(context.Background())
	if err != nil {
		return fmt.Errorf("Failed to reset users with: %v", err)
	}
	fmt.Printf("All users removed!\n")

	return nil
}

func handlerUsers(s *state, cmd command) error {
	users, err := s.db.GetUsers(context.Background())
	if err != nil {
		return fmt.Errorf("Failed to get users with: %w", err)
	}

	fmt.Printf("Users:\n")
	for _, user := range users {
		fmt.Printf(" - %v", user.Name)
		if user.Name == s.c.CurrentUserName {
			fmt.Printf(" (current)")
		}
		fmt.Printf("\n")
	}

	return nil
}

func handlerAgg(s *state, cmd command) error {
	if len(cmd.args) != 1 {
		return fmt.Errorf("Need to provide a duration")
	}

	dur, err := time.ParseDuration(cmd.args[0])
	if err != nil {
		return fmt.Errorf("Failed to parse duration with: %w", err)
	}

	if dur < (100 * time.Millisecond) {
		return fmt.Errorf("Interval too short")
	}

	ticker := time.NewTicker(dur)
	for ; ; <-ticker.C {
		nextfeed, err := s.db.GetNextFeedToFetch(context.Background())
		if err == sql.ErrNoRows {
			fmt.Printf("Noting to fetch...\n")
			continue
		}
		if err != nil {
			return fmt.Errorf("Failed to get next feed: %w", err)
		}
		fmt.Printf("Fetching %v...\n", nextfeed.Url)
		feed, err := rss.FetchFeed(context.Background(), nextfeed.Url)
		if err != nil {
			fmt.Printf("Failed to fetch feed: %v", err)
		}
		_, err = s.db.MarkFeedFetched(context.Background(), nextfeed.ID)
		if err != nil {
			return fmt.Errorf("Failed to mark fetched: %w", err)
		}

		for _, post := range feed.Channel.Item {
			pubDate, err := time.Parse(time.RFC822, post.PubDate)
			pubDateValid := true
			if err != nil {
				pubDate, err = time.Parse(time.RFC1123Z, post.PubDate)
				if err != nil {
					fmt.Printf("Failed to parse pubdate with: %v\n", err)
					pubDateValid = false
				}
			}

			postEntry, err := s.db.CreatePost(context.Background(), database.CreatePostParams{
				ID:          uuid.New(),
				Title:       post.Title,
				Url:         post.Link,
				Description: post.Description,
				PublishedAt: sql.NullTime{Time: pubDate, Valid: pubDateValid},
				FeedID:      nextfeed.ID,
			})
			if err != nil {
				if err.Error() == "pq: duplicate key value violates unique constraint \"posts_url_key\"" {
				} else {
					fmt.Printf("Failed to create post with %v\n", err)
				}
			} else {
				fmt.Printf("Added post %+v\n", postEntry)
			}
		}
	}
}

func handlerFeeds(s *state, cmd command) error {
	feeds, err := s.db.GetFeeds(context.Background())
	if err != nil {
		return fmt.Errorf("Failed to get feeds with: %w", err)
	}

	fmt.Printf("Feeds: %+v\n", feeds)

	return nil
}

func middlewareLoggedIn(handler func(s *state, cmd command, user database.User) error) func(*state, command) error {
	return func(s *state, cmd command) error {
		user, err := s.db.GetUser(context.Background(), s.c.CurrentUserName)
		if err != nil {
			return fmt.Errorf("User '%v' invalid", user.Name)
		}
		return handler(s, cmd, user)
	}
}

func handlerFollow(s *state, cmd command, user database.User) error {
	if len(cmd.args) != 1 {
		return fmt.Errorf("URL not provided")
	}

	url := cmd.args[0]

	feedid, err := s.db.GetFeedID(context.Background(), url)
	if err != nil {
		return fmt.Errorf("Can't follow %v", url)
	}

	feedfollow, err := s.db.CreateFeedFollow(context.Background(), database.CreateFeedFollowParams{
		ID:        uuid.New(),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		UserID:    user.ID,
		FeedID:    feedid,
	})
	if err != nil {
		return fmt.Errorf("Failed to create feed follow with: %w", err)
	}

	fmt.Printf("User name: %v \n", feedfollow.UserName)
	fmt.Printf("Feed name: %v \n", feedfollow.FeedName)

	return nil
}

func handlerUnfollow(s *state, cmd command, user database.User) error {
	if len(cmd.args) != 1 {
		return fmt.Errorf("URL not provided")
	}

	url := cmd.args[0]

	err := s.db.DeleteFeedFollow(context.Background(), database.DeleteFeedFollowParams{
		UserID: user.ID,
		Url:    url,
	})
	if err != nil {
		return fmt.Errorf("Failed to unfollow follow with: %w", err)
	}

	return nil
}

func handlerFollowing(s *state, cmd command, user database.User) error {
	feedfollow, err := s.db.GetFeedFollowsForUser(context.Background(), user.ID)
	if err != nil {
		return fmt.Errorf("Failed to get feed follow with: %w", err)
	}

	for _, f := range feedfollow {
		fmt.Printf(" - %v\n", f.FeedName)
	}

	return nil
}

func handlerBrowse(s *state, cmd command, user database.User) (err error) {
	limit := 2
	if len(cmd.args) > 0 {
		limit, err = strconv.Atoi(cmd.args[0])
		if err != nil {
			return fmt.Errorf("Failed to parse limit: %w", err)
		}
	}

	posts, err := s.db.GetPostsForUser(context.Background(), database.GetPostsForUserParams{
		UserID: user.ID,
		Limit:  int32(limit),
	})
	if err != nil {
		return fmt.Errorf("Failed to get posts for user with: %w", err)
	}

	for _, f := range posts {
		fmt.Printf("Title      : %v\n", f.Title)
		fmt.Printf("URL        : %v\n", f.Url)
		fmt.Printf("Description: %v\n", f.Description)
		fmt.Printf("\n")
	}

	return nil
}

func main() {
	s := state{}

	c, err := config.Read()
	if err != nil {
		log.Fatalf("Failed to read config file: '%w'", err)
	}

	s.c = &c

	db, err := sql.Open("postgres", c.DbUrl)
	if err != nil {
		log.Fatalf("Failed to open database: '%w'", err)
	}
	dbQueries := database.New(db)
	s.db = dbQueries

	cmds := commands{funcs: map[string]func(*state, command) error{}}
	cmds.register("login", handlerLogin)
	cmds.register("register", handlerRegister)
	cmds.register("reset", handlerReset)
	cmds.register("users", handlerUsers)
	cmds.register("agg", handlerAgg)
	cmds.register("addfeed", middlewareLoggedIn(handlerAddfeed))
	cmds.register("feeds", handlerFeeds)
	cmds.register("follow", middlewareLoggedIn(handlerFollow))
	cmds.register("unfollow", middlewareLoggedIn(handlerUnfollow))
	cmds.register("following", middlewareLoggedIn(handlerFollowing))
	cmds.register("browse", middlewareLoggedIn(handlerBrowse))

	if len(os.Args) < 2 {
		log.Fatalf("Need to provide a command")
	}

	cmd := command{name: os.Args[1], args: os.Args[2:]}

	if err = cmds.run(&s, cmd); err != nil {
		log.Fatalf("Command %v failed with '%v'", cmd.name, err)
	}

	c, err = config.Read()
	if err != nil {
		log.Fatalf("Failed to read config file: '%v'", err)
	}
}
