package configs

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// jwtSecretFallback es un valor únicamente de desarrollo. Validate() rechaza
// el arranque si APP_ENV=production y JWT_SECRET sigue siendo este valor (o
// está vacío), evitando firmar tokens con un secreto público y conocido.
const jwtSecretFallback = "cambiar_en_produccion_secreto_jwt_256bits"

type Config struct {
	AppPort      string
	AppEnv       string
	AuthDisabled bool   // AUTH_DISABLED: deshabilita JWT/roles en desarrollo (NUNCA true en producción)
	JWTSecret    string // JWT_SECRET: clave para firmar tokens JWT (HS256)
	DB           DBConfig
	HTTP         HTTPConfig
}

type DBConfig struct {
	Host            string
	Port            string
	Name            string
	User            string
	Pass            string
	Params          string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type HTTPConfig struct {
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

func Load() (Config, error) {
	_ = godotenv.Load(".env")
	_ = godotenv.Load(".env.local")

	cfg := Config{
		AppPort:      getEnv("APP_PORT", "8080"),
		AppEnv:       getEnv("APP_ENV", "development"),
		AuthDisabled: getEnv("AUTH_DISABLED", "false") == "true",
		JWTSecret:    getEnv("JWT_SECRET", jwtSecretFallback),
		DB: DBConfig{
			Host:            getEnv("DB_HOST", "127.0.0.1"),
			Port:            getEnv("DB_PORT", "3306"),
			Name:            strings.TrimSpace(os.Getenv("DB_NAME")),
			User:            strings.TrimSpace(os.Getenv("DB_USER")),
			Pass:            os.Getenv("DB_PASS"),
			Params:          getEnv("DB_PARAMS", "parseTime=true&loc=Local&charset=utf8mb4"),
			MaxOpenConns:    getEnvAsInt("DB_MAX_OPEN_CONNS", 10),
			MaxIdleConns:    getEnvAsInt("DB_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: time.Duration(getEnvAsInt("DB_CONN_MAX_LIFETIME_MIN", 30)) * time.Minute,
		},
		HTTP: HTTPConfig{
			ReadTimeout:  time.Duration(getEnvAsInt("HTTP_READ_TIMEOUT", 10)) * time.Second,
			WriteTimeout: time.Duration(getEnvAsInt("HTTP_WRITE_TIMEOUT", 10)) * time.Second,
		},
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	var missing []string

	if strings.TrimSpace(c.DB.Name) == "" {
		missing = append(missing, "DB_NAME")
	}
	if strings.TrimSpace(c.DB.User) == "" {
		missing = append(missing, "DB_USER")
	}
	if strings.TrimSpace(c.DB.Host) == "" {
		missing = append(missing, "DB_HOST")
	}
	if strings.TrimSpace(c.DB.Port) == "" {
		missing = append(missing, "DB_PORT")
	}

	if len(missing) > 0 {
		return fmt.Errorf("faltan variables de entorno requeridas: %s", strings.Join(missing, ", "))
	}

	if c.AppEnv == "production" {
		if strings.TrimSpace(c.JWTSecret) == "" || c.JWTSecret == jwtSecretFallback {
			return fmt.Errorf("JWT_SECRET no configurado o usando el valor de desarrollo por defecto: " +
				"defina una variable de entorno JWT_SECRET segura (>=32 caracteres aleatorios) antes de ejecutar en producción")
		}
		if c.AuthDisabled {
			return fmt.Errorf("AUTH_DISABLED=true no está permitido cuando APP_ENV=production")
		}
	}

	return nil
}

func getEnv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func getEnvAsInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return parsed
}
