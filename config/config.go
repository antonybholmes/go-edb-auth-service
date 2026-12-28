package config

import (
	"context"
	"os"

	"github.com/antonybholmes/go-sys"
	"github.com/antonybholmes/go-sys/env"

	"github.com/antonybholmes/go-web/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"go.yaml.in/yaml/v4"
)

type AppConfig struct {
	App struct {
		Version *sys.VersionInfo `yaml:"-"`
		URL     string           `yaml:"url"`
		Domain  string           `yaml:"domain"`
		LogFile string           `yaml:"logFile"`
		Email   struct {
			From string `yaml:"from"`
		} `yaml:"email"`
	} `yaml:"app"`
	Databases struct {
		User struct {
			DatabaseURL string `yaml:"-"`
		} `yaml:"-"`
	} `yaml:"-"`
	CSRF struct {
		Key            string   `yaml:"-"`
		TrustedDomains []string `yaml:"domains"`
	} `yaml:"csrf"`
	Cors struct {
		AllowOrigins     []string `yaml:"allowOrigins"`
		AllowMethods     []string `yaml:"allowMethods"`
		AllowHeaders     []string `yaml:"allowHeaders"`
		AllowCredentials bool     `yaml:"allowCredentials"`
		MaxAge           int      `yaml:"maxAge"`
	} `yaml:"cors"`
	Server struct {
		Port                string   `yaml:"port"`
		TrustedProxies      []string `yaml:"trustedProxies"`
		MaxHeaderBytes      int      `yaml:"maxHeaderBytes"`
		ReadTimeoutSeconds  int      `yaml:"readTimeoutSeconds"`
		WriteTimeoutSeconds int      `yaml:"writeTimeoutSeconds"`
		IdleTimeoutSeconds  int      `yaml:"idleTimeoutSeconds"`
	} `yaml:"server"`
	Cache struct {
		Users struct {
			TTLmins int    `yaml:"ttlMins"`
			MaxSize uint64 `yaml:"maxSize"`
		} `yaml:"users"`
		History struct {
			TTLmins int    `yaml:"ttlMins"`
			MaxSize uint64 `yaml:"maxSize"`
		} `yaml:"history"`
	} `yaml:"cache"`
}

const (
	Name       = "Experiments Auth Service"
	AppName    = "edb-auth-service"
	ConfigFile = "config.yaml"
)

var (
// Copyright contains the copyright string for the application.
// It will generate the copyright string using the current year and the specified holder.
// The year will be automatically determined based on the current date so that as app
// is built, the copyright year will always reflect the current year.

)

func loadYaml() AppConfig {
	data, err := os.ReadFile(ConfigFile)

	if err != nil {
		env.Fatal().Msgf("failed to read config file: %v", err)
	}

	var cfg AppConfig

	if err := yaml.Load(data, &cfg); err != nil {
		env.Fatal().Msgf("failed to parse config file: %v", err)
	}

	return cfg
}

func Load(ctx context.Context,
	ssmClient *ssm.Client) *AppConfig {

	// val, exists := os.LookupEnv("APP_ENV")

	// if !exists || val != "production" {
	// 	env.Load("consts.env")
	// }

	cfg := loadYaml()

	// AppUrl = cfg.App.URL
	// AppDomain = cfg.App.Domain
	// AppPort = cfg.App.Port
	// TrustedProxies = cfg.App.TrustedProxies
	// AllowOrigins = cfg.Cors.AllowOrigins
	// AllowMethods = cfg.Cors.AllowMethods
	// AllowHeaders = cfg.Cors.AllowHeaders
	// AllowCredentials = cfg.Cors.AllowCredentials
	// CorsMaxAge = time.Duration(cfg.Cors.MaxAge) * time.Second

	//SessionName = cfg.Session.Name

	// PasswordlessTokenTtlMins = time.Duration(cfg.Auth.PasswordlessTokenTtlMins) * time.Minute
	// AccessTokenTtlMins = time.Duration(cfg.Auth.AccessTokenTtlMins) * time.Minute
	// OtpTokenTtlMins = time.Duration(cfg.Auth.OtpTokenTtlMins) * time.Minute
	// ShortTtlMins = time.Duration(cfg.Auth.ShortTtlMins) * time.Minute

	cfg.CSRF.Key = os.Getenv("CSRF_SECRET_KEY")

	ssmDbStore := aws.NewSSMStore(ssmClient, "/edb-db-server")
	ssmDbSettingsStore := aws.NewSSMSettingsStore(ssmDbStore)

	cfg.Databases.User.DatabaseURL = ssmDbSettingsStore.GetSecureAutoSetting(ctx, "/databases/edb/url")

	cfg.App.Version = sys.NewVersionInfo(AppName, "Antony Holmes")

	sys.LoadVersionInfo("version.json", cfg.App.Version)

	return &cfg
}

// func Instance() *AppConfig {
// 	once.Do(func() {
// 		cfg = load()
// 	})

// 	return cfg
// }
