package app

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	AppEnv        string        `mapstructure:"APP_ENV"`
	AppPort       string        `mapstructure:"APP_PORT"`
	LogLevel      string        `mapstructure:"LOG_LEVEL"`
	DatabaseURL   string        `mapstructure:"DATABASE_URL"`
	AutoMigrate   bool          `mapstructure:"AUTO_MIGRATE"`
	MigrationsDir string        `mapstructure:"MIGRATIONS_DIR"`
	ShutdownWait  time.Duration `mapstructure:"SHUTDOWN_WAIT"`

	// JWT
	JWTSecret     string        `mapstructure:"JWT_SECRET"`
	JWTIssuer     string        `mapstructure:"JWT_ISSUER"`
	JWTAudience   string        `mapstructure:"JWT_AUDIENCE"`
	JWTAccessTTL  time.Duration `mapstructure:"JWT_ACCESS_TTL"` // 15m
	RefreshTTL    time.Duration `mapstructure:"REFRESH_TTL"`    // 720h (30d)
	RefreshPepper string        `mapstructure:"REFRESH_PEPPER"` // server-side secret for hashing

	// Comma-separated proxy addresses whose X-Forwarded-For header may be trusted
	TrustedProxies string `mapstructure:"TRUSTED_PROXIES"`

	// Rate limiting (requests per IP in each window)
	RegisterRate int           `mapstructure:"REGISTER_RATE"`
	LoginRate    int           `mapstructure:"LOGIN_RATE"`   // 5
	RefreshRate  int           `mapstructure:"REFRESH_RATE"` // 5
	RateWindow   time.Duration `mapstructure:"RATE_WINDOW"`  // 1m

	// Redis
	RedisAddr string `mapstructure:"REDIS_ADDR"` // "localhost:6379"
	RedisPass string `mapstructure:"REDIS_PASS"`
	RedisDB   int    `mapstructure:"REDIS_DB"`

	// S3 / MinIO
	StorageEnabled   bool   `mapstructure:"STORAGE_ENABLED"`
	S3Endpoint       string `mapstructure:"S3_ENDPOINT"`        // http://minio:9000
	S3PublicEndpoint string `mapstructure:"S3_PUBLIC_ENDPOINT"` // address clients use for uploads
	S3Region         string `mapstructure:"S3_REGION"`          // us-east-1
	S3AccessKey      string `mapstructure:"S3_ACCESS_KEY"`
	S3SecretKey      string `mapstructure:"S3_SECRET_KEY"`
	S3Bucket         string `mapstructure:"S3_BUCKET"`
	S3UsePathStyle   bool   `mapstructure:"S3_USE_PATH_STYLE"`  // true
	S3PublicBaseURL  string `mapstructure:"S3_PUBLIC_BASE_URL"` // http://localhost:9000/avatars

}

func LoadConfig() (*Config, error) {
	v := viper.New()
	v.SetConfigFile(".env")
	v.AddConfigPath(".")
	v.AddConfigPath("./cmd/api")
	v.SetConfigType("env")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// General defaults
	v.SetDefault("APP_ENV", "development")
	v.SetDefault("APP_PORT", "8080")
	v.SetDefault("LOG_LEVEL", "info")
	v.SetDefault("DATABASE_URL", "")
	v.SetDefault("AUTO_MIGRATE", true)
	v.SetDefault("MIGRATIONS_DIR", "db/migrations")
	v.SetDefault("SHUTDOWN_WAIT", "5s")

	// JWT and auth defaults
	v.SetDefault("JWT_SECRET", "")
	v.SetDefault("JWT_ISSUER", "go-auth-api")
	v.SetDefault("JWT_AUDIENCE", "go-auth-client")
	v.SetDefault("JWT_ACCESS_TTL", "15m")
	v.SetDefault("REFRESH_TTL", "720h")
	v.SetDefault("REFRESH_PEPPER", "")
	v.SetDefault("TRUSTED_PROXIES", "")
	v.SetDefault("REGISTER_RATE", 10)
	v.SetDefault("LOGIN_RATE", 5)
	v.SetDefault("REFRESH_RATE", 30)
	v.SetDefault("RATE_WINDOW", "1m")

	// Redis defaults
	v.SetDefault("REDIS_ADDR", "localhost:6379")
	v.SetDefault("REDIS_PASS", "")
	v.SetDefault("REDIS_DB", 0)

	// S3 / MinIO defaults
	v.SetDefault("STORAGE_ENABLED", false)
	v.SetDefault("S3_ENDPOINT", "http://localhost:9000")
	v.SetDefault("S3_PUBLIC_ENDPOINT", "")
	v.SetDefault("S3_REGION", "us-east-1")
	v.SetDefault("S3_ACCESS_KEY", "")
	v.SetDefault("S3_SECRET_KEY", "")
	v.SetDefault("S3_BUCKET", "avatars")
	v.SetDefault("S3_USE_PATH_STYLE", true)
	v.SetDefault("S3_PUBLIC_BASE_URL", "http://localhost:9000/avatars")

	_ = v.ReadInConfig()

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// validate stops the server from starting with missing or weak secrets.
func (c *Config) validate() error {
	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(c.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 32 characters"))
	}
	if len(c.RefreshPepper) < 32 {
		errs = append(errs, errors.New("REFRESH_PEPPER must be at least 32 characters"))
	}
	if c.StorageEnabled && (c.S3AccessKey == "" || c.S3SecretKey == "") {
		errs = append(errs, errors.New("S3_ACCESS_KEY and S3_SECRET_KEY are required when STORAGE_ENABLED=true"))
	}
	return errors.Join(errs...)
}
