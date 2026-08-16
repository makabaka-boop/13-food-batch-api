package config
import (
	"fmt"
	"os"
	"strconv"
	"strings"
)
type Config struct {
	ListenAddr string
	DBDriver string
	DBDSN string
	MaxOpenConns int
	MaxIdleConns int
	LogLevel string
}
func Load() (*Config, error) {
	c := &Config{
		ListenAddr:   env("LISTEN_ADDR", ":8118"),
		DBDriver:     env("DB_DRIVER", "mysql"),
		DBDSN:        env("DB_DSN", ""),
		MaxOpenConns: envInt("DB_MAX_OPEN_CONNS", 20),
		MaxIdleConns: envInt("DB_MAX_IDLE_CONNS", 5),
		LogLevel:     strings.ToLower(env("LOG_LEVEL", "info")),
	}
	if c.DBDriver == "mysql" && c.DBDSN == "" {
		c.DBDSN = mysqlDSNFromEnv()
	}
	if c.DBDriver != "mysql" && c.DBDriver != "sqlite" {
		return nil, fmt.Errorf("unsupported DB_DRIVER %q (want mysql or sqlite)", c.DBDriver)
	}
	return c, nil
}
func mysqlDSNFromEnv() string {
	user := env("DB_USER", "root")
	pass := env("DB_PASS", "")
	host := env("DB_HOST", "127.0.0.1")
	port := env("DB_PORT", "3306")
	name := env("DB_NAME", "foodbatch")
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&loc=Local&charset=utf8mb4",
		user, pass, host, port, name)
}
func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
