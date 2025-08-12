package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const configFileName = ".gatorconfig.json"

type Config struct {
	DbUrl           string `json:"db_url"`
	CurrentUserName string `json:"current_user_name"`
}

func getConfigFile() (c string, e error) {
	homedir, err := os.UserHomeDir()
	if err != nil {
		return c, fmt.Errorf("Failed to get home directory: %e", err)
	}

	return filepath.Join(homedir, configFileName), nil
}

func (c *Config) SetUser(user string) error {
	c.CurrentUserName = user

	cfile, err := getConfigFile()
	if err != nil {
		return fmt.Errorf("Failed config file: %e", err)
	}

	data, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("Failed to marshal json: %e", err)
	}

	err = os.WriteFile(cfile, data, 0644)
	if err != nil {
		return fmt.Errorf("Failed to write file: %e", err)
	}

	return nil
}

func Read() (c Config, err error) {
	cfile, err := getConfigFile()
	if err != nil {
		return c, fmt.Errorf("Failed config file: %e", err)
	}

	data, err := os.ReadFile(cfile)
	if err != nil {
		return c, fmt.Errorf("Failed to open config file with: %e", err)
	}

	if err = json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("Parse config json with: %e", err)
	}

	return c, nil
}
