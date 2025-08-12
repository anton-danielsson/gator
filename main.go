package main

import (
	"fmt"
	"log"
	"os"

	"example.com/gator/internal/config"
)

type state struct {
	c *config.Config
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

	if err := s.c.SetUser(newUserName); err != nil {
		return fmt.Errorf("Failed to set user: '%v'", err)
	}

	fmt.Printf("User update to '%v'\n", newUserName)

	return nil
}

func main() {
	s := state{}

	c, err := config.Read()
	if err != nil {
		log.Fatalf("Failed to read config file: '%v'", err)
	}

	s.c = &c

	cmds := commands{funcs: map[string]func(*state, command) error{}}
	cmds.register("login", handlerLogin)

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

	fmt.Printf("User name: %v\n", c.CurrentUserName)
	fmt.Printf("DB url: %v\n", c.DbUrl)
}
