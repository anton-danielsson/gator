package main

import (
	"log"

	"example.com/gator/internal/config"
)

func main() {
	c, err := config.Read()
	if err != nil {
		log.Fatalf("Failed to read config file: %e", err)
	}

	if err = c.SetUser("anton"); err != nil {
		log.Fatalf("Failed to set user: %e", err)
	}
}
