package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port   int
	DBPath string
	Token  string
}

// Load reads configuration from environment variables.
//
//	HUISTAAK_PORT  - HTTP port (default 3552)
//	HUISTAAK_DB    - path to the SQLite file
//	HUISTAAK_TOKEN - shared household API token; empty disables auth (home LAN use)
func Load() (*Config, error) {
	cfg := &Config{Port: 3552, DBPath: defaultDBPath(), Token: os.Getenv("HUISTAAK_TOKEN")}

	if p := os.Getenv("HUISTAAK_PORT"); p != "" {
		v, err := strconv.Atoi(p)
		if err != nil {
			return nil, fmt.Errorf("invalid HUISTAAK_PORT %q: %w", p, err)
		}
		if v < 1 || v > 65535 {
			return nil, fmt.Errorf("HUISTAAK_PORT %d out of range", v)
		}
		cfg.Port = v
	}
	return cfg, nil
}

func defaultDBPath() string {
	if p := os.Getenv("HUISTAAK_DB"); p != "" {
		return p
	}
	if st, err := os.Stat("/data"); err == nil && st.IsDir() {
		return "/data/huistaak.db"
	}
	return "data/huistaak.db"
}
