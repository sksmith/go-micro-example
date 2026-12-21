package config

import (
	"errors"
	"flag"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

const (
	AppName  = "Go Micro Example"
	Revision = "1"
)

var (
	// Build time arguments
	AppVersion  string
	Sha1Version string
	BuildTime   string

	// Runtime flags
	profile      *string
	port         *string
	configSource *string
	configUrl    *string
	configBranch *string
	configUser   *string
	configPass   *string
)

type StringConfig struct {
	Value       string `json:"value"   yaml:"value"`
	Default     string `json:"default" yaml:"default"`
	Description string `json:"description" yaml:"description"`
}

type BoolConfig struct {
	Value       bool   `json:"value"   yaml:"value"`
	Default     bool   `json:"default" yaml:"default"`
	Description string `json:"description" yaml:"description"`
}

type IntConfig struct {
	Value       int64  `json:"value"   yaml:"value"`
	Default     int64  `json:"default" yaml:"default"`
	Description string `json:"description" yaml:"description"`
}

type FloatConfig struct {
	Value       float64 `json:"value"   yaml:"value"`
	Default     float64 `json:"default" yaml:"default"`
	Description string  `json:"description" yaml:"description"`
}

type Config struct {
	AppName     StringConfig      `json:"appName"     yaml:"appName"`
	AppVersion  StringConfig      `json:"appVersion"  yaml:"appVersion"`
	Sha1Version StringConfig      `json:"sha1Version" yaml:"sha1Version"`
	BuildTime   StringConfig      `json:"buildTime"   yaml:"buildTime"`
	Profile     StringConfig      `json:"profile"     yaml:"profile"`
	Revision    StringConfig      `json:"revision"    yaml:"revision"`
	Port        StringConfig      `json:"port"        yaml:"port"`
	Config      ConfigSource      `json:"config"      yaml:"config"`
	Log         LogConfig         `json:"log"         yaml:"log"`
	Db          DbConfig          `json:"db"          yaml:"db"`
	RabbitMQ    QueueConfig       `json:"rabbitmq"    yaml:"rabbitmq"`
	Kafka       KafkaConfig       `json:"kafka"       yaml:"kafka"`
	Catalog     CatalogConfig     `json:"catalog"    yaml:"catalog"`
	Idempotency IdempotencyConfig `json:"idempotency" yaml:"idempotency"`
	Redis       RedisConfig       `json:"redis"       yaml:"redis"`
	RateLimit   RateLimitConfig   `json:"rateLimit"   yaml:"rateLimit"`
	Docs        DocsConfig        `json:"docs"        yaml:"docs"`
	TLS         TLSConfig         `json:"tls"         yaml:"tls"`
	CORS        CORSConfig        `json:"cors"        yaml:"cors"`
	UI          UIConfig          `json:"ui"          yaml:"ui"`
}

// UIConfig drives DSN-027: the server-rendered HTMX UI mounted at /ui.
// Enabled defaults to true for local/dev profiles and false for prod —
// the production posture treats the demo UI as an internal-only tool
// and refuses to serve it without an explicit opt-in. JaegerQueryURL
// is the base URL of an in-cluster Jaeger Query API (K8S-010); empty
// disables the live trace-tree pane and the scope view renders the
// JSON pieces without the ASCII span hierarchy.
type UIConfig struct {
	Enabled        BoolConfig   `json:"enabled"        yaml:"enabled"`
	JaegerQueryURL StringConfig `json:"jaegerQueryUrl" yaml:"jaegerQueryUrl"`
	Description    string       `json:"description"    yaml:"description"`
}

// CORSConfig drives SEC-006. The previous implementation hard-coded
// wildcarded origins (http://localhost:*, https://*.seanksmith.me)
// together with AllowCredentials=true — a footgun because a credentialed
// request from any matching subdomain (including one that doesn't exist
// yet) would be reflected. The list is now an explicit, comma-separated
// set of exact origins driven by config/env. An empty list disables
// CORS entirely (no Access-Control-Allow-Origin header on any request)
// which is the right posture for a service that fronts a same-origin
// UI or only serves first-party clients.
type CORSConfig struct {
	AllowedOrigins   StringConfig `json:"allowedOrigins"   yaml:"allowedOrigins"`
	AllowCredentials BoolConfig   `json:"allowCredentials" yaml:"allowCredentials"`
	Description      string       `json:"description"      yaml:"description"`
}

// TLSConfig drives SEC-005. In production TLS is terminated by an
// ingress controller or sidecar and the service binds plaintext on a
// private port. The optional fields below let single-host deployments
// (or local dev without a terminator) serve HTTPS directly by pointing
// at a PEM cert/key pair. An empty CertFile/KeyFile with Enabled=true
// is a configuration error and fails fast at startup.
type TLSConfig struct {
	Enabled     BoolConfig   `json:"enabled"     yaml:"enabled"`
	CertFile    StringConfig `json:"certFile"    yaml:"certFile"`
	KeyFile     StringConfig `json:"keyFile"     yaml:"keyFile"    sensitive:"true"`
	Description string       `json:"description" yaml:"description"`
}

// RedisConfig holds the DSN-020 Redis connection knobs. An empty URL
// disables the cache; the inventory API then serves every read from
// the database. The same client backs the DSN-021 family (rate
// limiter, idempotency store, user cache).
type RedisConfig struct {
	URL                 StringConfig `json:"url"                 yaml:"url"                 sensitive:"true"`
	CacheTTLMinutes     IntConfig    `json:"cacheTtlMinutes"     yaml:"cacheTtlMinutes"`
	UserCacheTTLSeconds IntConfig    `json:"userCacheTtlSeconds" yaml:"userCacheTtlSeconds"`
	Description         string       `json:"description"         yaml:"description"`
}

// RateLimitConfig configures the DSN-021b auth-token rate limiter and
// the SEC-007 global throttle + body cap. Empty or zero values fall
// through to package defaults. Both rate limiters require Redis;
// when redis.url is empty they are disabled regardless of these
// knobs. MaxRequestBodyBytes is enforced unconditionally and falls
// back to httpx.DefaultMaxRequestBodyBytes when unset.
type RateLimitConfig struct {
	AuthRatePerSecond   FloatConfig `json:"authRatePerSecond"   yaml:"authRatePerSecond"`
	AuthBurst           IntConfig   `json:"authBurst"           yaml:"authBurst"`
	GlobalRatePerSecond FloatConfig `json:"globalRatePerSecond" yaml:"globalRatePerSecond"`
	GlobalBurst         IntConfig   `json:"globalBurst"         yaml:"globalBurst"`
	MaxRequestBodyBytes IntConfig   `json:"maxRequestBodyBytes" yaml:"maxRequestBodyBytes"`
	Description         string      `json:"description"         yaml:"description"`
}

// IdempotencyConfig holds the DSN-019 REST idempotency knobs. The
// store choice is wired in cmd/main.go (in-memory today; DSN-021
// will plug Redis in); TTL is configurable here.
type IdempotencyConfig struct {
	TTLMinutes  IntConfig `json:"ttlMinutes"  yaml:"ttlMinutes"`
	Description string    `json:"description" yaml:"description"`
}

// CatalogConfig holds the outbound-REST client knobs introduced in
// DSN-018. An empty BaseURL disables the client; the inventory API
// then serves unenriched responses.
type CatalogConfig struct {
	BaseURL           StringConfig `json:"baseUrl"           yaml:"baseUrl"`
	Timeout           IntConfig    `json:"timeoutMs"         yaml:"timeoutMs"`
	PerAttemptTimeout IntConfig    `json:"perAttemptMs"      yaml:"perAttemptMs"`
	MaxAttempts       IntConfig    `json:"maxAttempts"       yaml:"maxAttempts"`
	Description       string       `json:"description"       yaml:"description"`
}

type KafkaConfig struct {
	Brokers       StringConfig `json:"brokers"        yaml:"brokers"`
	EventsTopic   StringConfig `json:"eventsTopic"    yaml:"eventsTopic"`
	CommandsTopic StringConfig `json:"commandsTopic"  yaml:"commandsTopic"`
	DltTopic      StringConfig `json:"dltTopic"       yaml:"dltTopic"`
	ConsumerGroup StringConfig `json:"consumerGroup"  yaml:"consumerGroup"`
	Description   string       `json:"description"    yaml:"description"`
}

type DocsConfig struct {
	Enabled     BoolConfig `json:"enabled"     yaml:"enabled"`
	Description string     `json:"description" yaml:"description"`
}

type ConfigSource struct {
	Print       BoolConfig   `json:"print"  yaml:"print"`
	Source      StringConfig `json:"source" yaml:"source"`
	Spring      SpringConfig `json:"spring" yaml:"spring"`
	Description string       `json:"description" yaml:"description"`
}

type SpringConfig struct {
	Url         StringConfig `json:"url"    yaml:"url"    sensitive:"true"`
	Branch      StringConfig `json:"branch" yaml:"branch"`
	User        StringConfig `json:"user"   yaml:"user"   sensitive:"true"`
	Pass        StringConfig `json:"pass"   yaml:"pass"   sensitive:"true"`
	Description string       `json:"description" yaml:"description"`
}

type LogConfig struct {
	Level       StringConfig `json:"level"      yaml:"level"`
	Structured  BoolConfig   `json:"structured" yaml:"structured"`
	Description string       `json:"description" yaml:"description"`
}

type DbConfig struct {
	Name            StringConfig `json:"name"            yaml:"name"`
	Host            StringConfig `json:"host"            yaml:"host"            sensitive:"true"`
	Port            StringConfig `json:"port"            yaml:"port"`
	Migrate         BoolConfig   `json:"migrate"         yaml:"migrate"`
	MigrationFolder StringConfig `json:"migrationFolder" yaml:"migrationFolder"`
	Clean           BoolConfig   `json:"clean"           yaml:"clean"`
	User            StringConfig `json:"user"            yaml:"user"            sensitive:"true"`
	Pass            StringConfig `json:"pass"            yaml:"pass"            sensitive:"true"`
	Pool            DbPoolConfig `json:"pool"            yaml:"pool"`
	LogLevel        StringConfig `json:"logLevel"        yaml:"logLevel"`
	Description     string       `json:"description"     yaml:"description"`
}

type DbPoolConfig struct {
	MinSize           IntConfig `json:"minPoolSize"       yaml:"minPoolSize"`
	MaxSize           IntConfig `json:"maxPoolSize"       yaml:"maxPoolSize"`
	MaxConnLife       IntConfig `json:"maxConnLife"       yaml:"maxConnLife"`
	MaxConnIdle       IntConfig `json:"maxConnIdle"       yaml:"maxConnIdle"`
	HealthCheckPeriod IntConfig `json:"healthCheckPeriod" yaml:"healthCheckPeriod"`
	Description       string    `json:"description" yaml:"description"`
}

type QueueConfig struct {
	Host        StringConfig           `json:"host"        yaml:"host"        sensitive:"true"`
	Port        StringConfig           `json:"port"        yaml:"port"`
	User        StringConfig           `json:"user"        yaml:"user"        sensitive:"true"`
	Pass        StringConfig           `json:"pass"        yaml:"pass"        sensitive:"true"`
	Inventory   InventoryQueueConfig   `json:"inventory"   yaml:"inventory"`
	Reservation ReservationQueueConfig `json:"reservation" yaml:"reservation"`
	Product     ProductQueueConfig     `json:"product"     yaml:"product"`
	Description string                 `json:"description" yaml:"description"`
}

type InventoryQueueConfig struct {
	Exchange    StringConfig `json:"exchange" yaml:"exchange"`
	Description string       `json:"description" yaml:"description"`
}

type ReservationQueueConfig struct {
	Exchange    StringConfig `json:"exchange" yaml:"exchange"`
	Description string       `json:"description" yaml:"description"`
}

type ProductQueueConfig struct {
	Queue       StringConfig          `json:"queue" yaml:"queue"`
	Dlt         ProductQueueDltConfig `json:"dlt"   yaml:"dlt"`
	Description string                `json:"description" yaml:"description"`
}

type ProductQueueDltConfig struct {
	Exchange    StringConfig `json:"exchange" yaml:"exchange"`
	Description string       `json:"description" yaml:"description"`
}

func (c *Config) Print() {
	if c.Config.Print.Value {
		log.Info().Interface("config", c).Msg("the following configurations have successfully loaded")
	}
}

func init() {
	def := &Config{}
	setupDefaults(def)

	profile = flag.String("p", def.Profile.Default, def.Profile.Description)
	port = flag.String("port", def.Port.Default, def.Port.Description)
	configSource = flag.String("s", def.Config.Source.Default, def.Config.Source.Description)
	configUrl = flag.String("cfgUrl", def.Config.Spring.Url.Default, def.Config.Spring.Url.Description)
	configBranch = flag.String("cfgBranch", def.Config.Spring.Branch.Default, def.Config.Spring.Branch.Description)
	configUser = flag.String("cfgUser", def.Config.Spring.User.Default, def.Config.Spring.User.Description)
	configPass = flag.String("cfgPass", def.Config.Spring.Pass.Default, def.Config.Spring.Pass.Description)

	viper.SetDefault("port", def.Port.Default)
	viper.SetDefault("profile", def.Profile.Default)

	viper.SetDefault("docs.enabled", def.Docs.Enabled.Default)

	viper.SetDefault("tls.enabled", def.TLS.Enabled.Default)
	viper.SetDefault("tls.certFile", def.TLS.CertFile.Default)
	viper.SetDefault("tls.keyFile", def.TLS.KeyFile.Default)

	viper.SetDefault("ui.enabled", def.UI.Enabled.Default)
	viper.SetDefault("ui.jaegerQueryUrl", def.UI.JaegerQueryURL.Default)

	viper.SetDefault("config.print", def.Config.Print.Default)
	viper.SetDefault("config.source", def.Config.Source.Default)

	viper.SetDefault("log.level", def.Log.Level.Default)
	viper.SetDefault("log.structured", def.Log.Structured.Default)

	viper.SetDefault("db.name", def.Db.Name.Default)
	viper.SetDefault("db.host", def.Db.Host.Default)
	viper.SetDefault("db.port", def.Db.Port.Default)
	viper.SetDefault("db.user", def.Db.User.Default)
	viper.SetDefault("db.pass", def.Db.Pass.Default)
	viper.SetDefault("db.clean", def.Db.Clean.Default)
	viper.SetDefault("db.migrate", def.Db.Migrate.Default)
	viper.SetDefault("db.migrationFile", def.Db.MigrationFolder.Default)
	viper.SetDefault("db.pool.minSize", def.Db.Pool.MinSize.Default)
	viper.SetDefault("db.pool.maxSize", def.Db.Pool.MaxSize.Default)

	viper.SetDefault("rabbitmq.host", def.RabbitMQ.Host.Default)
	viper.SetDefault("rabbitmq.port", def.RabbitMQ.Port.Default)
	viper.SetDefault("rabbitmq.user", def.RabbitMQ.User.Default)
	viper.SetDefault("rabbitmq.pass", def.RabbitMQ.Pass.Default)
	viper.SetDefault("rabbitmq.inventory.exchange", def.RabbitMQ.Inventory.Exchange.Default)
	viper.SetDefault("rabbitmq.reservation.exchange", def.RabbitMQ.Reservation.Exchange.Default)
	viper.SetDefault("rabbitmq.product.queue", def.RabbitMQ.Product.Queue.Default)
	viper.SetDefault("rabbitmq.product.dlt.exchange", def.RabbitMQ.Product.Dlt.Exchange.Default)

	bindSensitiveEnv()
}

// bindSensitiveEnv wires credential and deployment-target config keys
// to env-var fallbacks so secrets stay out of tracked files (SEC-004)
// and the same image runs in different environments (DSN-015: compose
// overrides db.host/rabbitmq.host to service names). Env vars use the
// GME_ prefix and replace dotted keys with underscores — `db.pass`
// becomes `GME_DB_PASS`, etc.
func bindSensitiveEnv() {
	viper.SetEnvPrefix("GME")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	for _, key := range []string{
		"db.user",
		"db.pass",
		"db.host",
		"db.port",
		"rabbitmq.user",
		"rabbitmq.pass",
		"rabbitmq.host",
		"rabbitmq.port",
		"docs.enabled",
		"config.source",
		"kafka.brokers",
		"kafka.eventsTopic",
		"kafka.commandsTopic",
		"kafka.dltTopic",
		"kafka.consumerGroup",
		"catalog.baseUrl",
		"catalog.timeoutMs",
		"catalog.perAttemptMs",
		"catalog.maxAttempts",
		"idempotency.ttlMinutes",
		"redis.url",
		"redis.cacheTtlMinutes",
		"redis.userCacheTtlSeconds",
		"rateLimit.authRatePerSecond",
		"rateLimit.authBurst",
		"rateLimit.globalRatePerSecond",
		"rateLimit.globalBurst",
		"rateLimit.maxRequestBodyBytes",
		"tls.enabled",
		"tls.certFile",
		"tls.keyFile",
		"cors.allowedOrigins",
		"cors.allowCredentials",
		"ui.enabled",
		"ui.jaegerQueryUrl",
	} {
		// Errors here would mean a programming error in the key list —
		// viper.BindEnv only fails on empty input.
		_ = viper.BindEnv(key)
	}
}

func LoadDefaults() *Config {
	config := &Config{}
	setupDefaults(config)
	return config
}

func Load(filename string) *Config {
	config := &Config{}
	setupDefaults(config)

	var err error
	switch config.Config.Source.Value {
	case "local":
		err = loadLocalConfigs(filename, config)
	case "etcd":
		err = loadRemoteConfigs(config)
	default:
		log.Warn().
			Str("configSource", config.Config.Source.Value).
			Msg("unrecognized configuration source, using local")

		err = loadLocalConfigs(filename, config)
	}
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load configurations")
	}

	err = loadCommandLineOverrides(config)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load configurations")
	}

	return config
}

func loadLocalConfigs(filename string, config *Config) error {
	log.Info().Msg("loading local configurations...")

	viper.SetConfigName(filename)
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AddConfigPath("../.")

	err := viper.ReadInConfig()
	if err != nil {
		return err
	}

	// Merge an optional gitignored config.local.yml on top of the base
	// file so a developer can keep their own GME_* credentials out of
	// the env if they prefer (SEC-004).
	viper.SetConfigName(filename + ".local")
	if mergeErr := viper.MergeInConfig(); mergeErr != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(mergeErr, &notFound) {
			return mergeErr
		}
	} else {
		log.Info().Str("file", filename+".local").Msg("merged local override file")
	}

	err = viper.Unmarshal(config, viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		ValueToConfigValue(),
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	)))
	if err != nil {
		return err
	}

	return nil
}

func ValueToConfigValue() mapstructure.DecodeHookFunc {
	return func(f reflect.Value, t reflect.Value) (interface{}, error) {
		if t.Kind() != reflect.Struct {
			return f.Interface(), nil
		}

		to := t.Interface()
		switch t := to.(type) {
		case IntConfig:
			v, err := getInt(f)
			if err != nil {
				return nil, err
			}
			t.Value = v
			return t, nil
		case StringConfig:
			v, err := getString(f)
			if err != nil {
				return nil, err
			}
			t.Value = v
			return t, nil
		case BoolConfig:
			v, err := getBool(f)
			if err != nil {
				return nil, err
			}
			t.Value = v
			return t, nil
		case FloatConfig:
			v, err := getFloat(f)
			if err != nil {
				return nil, err
			}
			t.Value = v
			return t, nil
		}

		return f.Interface(), nil
	}
}

func getString(f reflect.Value) (string, error) {
	data := f.Interface()

	switch f.Kind() {
	case reflect.Int64:
		raw := data.(int64)
		return strconv.FormatInt(raw, 10), nil
	case reflect.Int:
		raw := data.(int)
		return strconv.Itoa(raw), nil
	case reflect.String:
		raw := data.(string)
		return raw, nil
	case reflect.Bool:
		raw := data.(bool)
		return strconv.FormatBool(raw), nil
	case reflect.Float64:
		raw := data.(float64)
		return strconv.FormatFloat(raw, 'f', 3, 64), nil
	}

	return "", errors.New("unrecognized type")
}

func getBool(f reflect.Value) (bool, error) {
	data := f.Interface()

	switch f.Kind() {
	case reflect.Int64:
		raw := data.(int64)
		return raw > 0, nil
	case reflect.Int:
		raw := data.(int)
		return raw > 0, nil
	case reflect.String:
		raw := data.(string)
		return raw == "true", nil
	case reflect.Bool:
		return data.(bool), nil
	case reflect.Float64:
		raw := data.(float64)
		return raw > 0, nil
	}

	return false, errors.New("unrecognized type")
}

func getFloat(f reflect.Value) (float64, error) {
	data := f.Interface()

	switch f.Kind() {
	case reflect.Int64:
		raw := data.(int64)
		return float64(raw), nil
	case reflect.Int:
		raw := data.(int)
		return float64(raw), nil
	case reflect.String:
		raw := data.(string)
		return strconv.ParseFloat(raw, 64)
	case reflect.Bool:
		raw := data.(bool)
		if raw {
			return 1, nil
		} else {
			return 0, nil
		}
	case reflect.Float64:
		raw := data.(float64)
		return raw, nil
	}

	return -1, errors.New("unrecognized type")
}

func getInt(f reflect.Value) (int64, error) {
	data := f.Interface()

	switch f.Kind() {
	case reflect.Int64:
		raw := data.(int64)
		return raw, nil
	case reflect.Int:
		raw := data.(int)
		return int64(raw), nil
	case reflect.String:
		raw := data.(string)
		return strconv.ParseInt(raw, 10, 64)
	case reflect.Bool:
		raw := data.(bool)
		if raw {
			return 1, nil
		} else {
			return 0, nil
		}
	case reflect.Float64:
		raw := data.(float64)
		return int64(raw), nil
	}

	return -1, errors.New("unrecognized type")
}

func loadRemoteConfigs(config *Config) error {
	return nil
}

func loadCommandLineOverrides(config *Config) error {
	flag.Parse()
	if *profile != config.Profile.Default {
		log.Debug().Str("profile", *profile).Str("config.Profile", config.Profile.Value).Str("config.Profile.Default", config.Profile.Default).Msg("overriding profile")
		config.Profile.Value = *profile
	}
	if *port != config.Port.Default {
		log.Debug().Str("port", *port).Str("config.port", config.Port.Value).Msg("overriding port")
		config.Port.Value = *port
	}
	if *configSource != config.Config.Source.Default {
		log.Debug().Str("configSource", *configSource).Str("config.Config.Source", config.Config.Source.Value).Msg("overriding config source")
		config.Config.Source.Value = *configSource
	}
	if *configUrl != config.Config.Spring.Url.Default {
		log.Debug().Str("configUrl", *profile).Str("config.Config.Spring.Url", config.Config.Spring.Url.Value).Msg("overriding config url")
		config.Config.Spring.Url.Value = *configUrl
	}
	if *configBranch != config.Config.Spring.Branch.Default {
		log.Debug().Str("configUrl", *configBranch).Str("config.Config.Spring.Branch", config.Config.Spring.Branch.Value).Msg("overriding config branch")
		config.Config.Spring.Branch.Value = *configBranch
	}
	if *configUser != config.Config.Spring.User.Default {
		log.Debug().Str("configUser", *configBranch).Str("config.Config.Spring.User", config.Config.Spring.User.Value).Msg("overriding config user")
		config.Config.Spring.User.Value = *configUser
	}
	if *configPass != config.Config.Spring.Pass.Default {
		log.Debug().Msg("overriding password")
		config.Config.Spring.Pass.Value = *configPass
	}
	return nil
}

func setupDefaults(config *Config) {
	config.AppName = StringConfig{Value: AppName, Default: AppName, Description: "Name of the application in a human readable format. Example: Go Micro Example"}

	config.AppVersion = StringConfig{Value: AppVersion, Default: "", Description: "Semantic version of the application. Example: v1.2.3"}
	config.Sha1Version = StringConfig{Value: Sha1Version, Default: "", Description: "Git sha1 hash of the application version."}
	config.BuildTime = StringConfig{Value: BuildTime, Default: "", Description: "When this version of the application was compiled."}
	config.Profile = StringConfig{Value: "local", Default: "local", Description: "Running profile of the application, can assist with sensible defaults or change behavior. Examples: local, dev, prod"}
	config.Revision = StringConfig{Value: Revision, Default: Revision, Description: "A hard coded revision handy for quickly determining if local changes are running. Examples: 1, Two, 9999"}
	config.Port = StringConfig{Value: "8080", Default: "8080", Description: "Port that the application will bind to on startup. Examples: 8080, 3000"}

	config.Docs.Description = "Settings for the OpenAPI spec + Swagger UI exposed at /openapi.yaml and /docs."
	config.Docs.Enabled = BoolConfig{Value: true, Default: true, Description: "Serve /openapi.yaml and /docs. Default true; flip to false in prod to keep the spec internal."}

	config.Kafka.Description = "DSN-016: Kafka broker + topic configuration. Empty brokers disables the Kafka producer/consumer entirely."
	config.Kafka.Brokers = StringConfig{Value: "", Default: "", Description: "Comma-separated Kafka bootstrap brokers. Empty disables Kafka."}
	config.Kafka.EventsTopic = StringConfig{Value: "inventory.product-quantity-changed.v1", Default: "inventory.product-quantity-changed.v1", Description: "Outbound topic for product-inventory-changed domain events."}
	config.Kafka.CommandsTopic = StringConfig{Value: "inventory.commands.v1", Default: "inventory.commands.v1", Description: "Inbound topic for inventory commands (e.g. RecordProduction)."}
	config.Kafka.DltTopic = StringConfig{Value: "inventory.commands.v1.dlt", Default: "inventory.commands.v1.dlt", Description: "Dead-letter topic for commands that exhaust their retry budget."}
	config.Kafka.ConsumerGroup = StringConfig{Value: "inventory-service", Default: "inventory-service", Description: "Kafka consumer group name."}

	config.Catalog.Description = "DSN-018: outbound REST client for the upstream catalog service. Empty BaseURL disables the client; inventory responses are served unenriched."
	config.Catalog.BaseURL = StringConfig{Value: "", Default: "", Description: "Base URL of the upstream catalog service. Empty disables the client."}
	config.Catalog.Timeout = IntConfig{Value: 3000, Default: 3000, Description: "Total deadline for one Lookup call including retries, in milliseconds."}
	config.Catalog.PerAttemptTimeout = IntConfig{Value: 1000, Default: 1000, Description: "Per-attempt HTTP timeout in milliseconds."}
	config.Catalog.MaxAttempts = IntConfig{Value: 3, Default: 3, Description: "Total catalog Lookup attempts including the first call (1 initial + N-1 retries)."}

	config.Idempotency.Description = "DSN-019: REST Idempotency-Key cache. Retains cached responses for ttlMinutes so retries replay byte-for-byte."
	config.Idempotency.TTLMinutes = IntConfig{Value: 24 * 60, Default: 24 * 60, Description: "Retention window for cached responses, in minutes. Stripe-style 24h default."}

	config.Redis.Description = "DSN-020: Redis URL for the inventory read-path cache. Empty disables the client entirely."
	config.Redis.URL = StringConfig{Value: "", Default: "", Description: "Redis connection URL (redis://host:port/db). Empty disables the cache."}
	config.Redis.CacheTTLMinutes = IntConfig{Value: 5, Default: 5, Description: "TTL for cached ProductInventory entries, in minutes. Short by default so missed invalidations self-heal."}
	config.Redis.UserCacheTTLSeconds = IntConfig{Value: 60, Default: 60, Description: "TTL for cached User rows, in seconds. Short so admin/role revocations propagate without explicit cache-bust."}

	config.CORS.Description = "SEC-006: browser CORS policy. AllowedOrigins is a comma-separated list of EXACT origins (scheme://host[:port]); wildcards are intentionally not supported. Empty disables CORS entirely. AllowCredentials reflects only matching origins."
	config.CORS.AllowedOrigins = StringConfig{Value: "http://localhost:8080,https://localhost", Default: "http://localhost:8080,https://localhost", Description: "Comma-separated exact origins permitted to make credentialed cross-origin requests. Empty disables CORS. Override in prod via GME_CORS_ALLOWEDORIGINS with your real front-end origins."}
	config.CORS.AllowCredentials = BoolConfig{Value: true, Default: true, Description: "Send Access-Control-Allow-Credentials: true for matching origins. Safe only because AllowedOrigins is an exact list — never set this true alongside a wildcard origin."}

	config.UI.Description = "DSN-027: server-rendered HTMX UI mounted at /ui. Enabled on local/dev; disable in prod by setting GME_UI_ENABLED=false or ui.enabled: false. JaegerQueryURL points at the in-cluster Jaeger query API (K8S-010); empty disables the live ASCII span tree."
	config.UI.Enabled = BoolConfig{Value: true, Default: true, Description: "Serve the /ui HTMX UI. Default true; turn off for prod-ish deployments where the UI shouldn't ship."}
	config.UI.JaegerQueryURL = StringConfig{Value: "", Default: "", Description: "Base URL for the Jaeger Query API (no trailing slash, e.g. http://jaeger-query.observability:16686). Empty disables the trace-tree feature."}

	config.TLS.Description = "SEC-005: optional in-process TLS termination. Production deployments terminate TLS at the ingress/sidecar and leave Enabled=false; set Enabled=true with cert/key paths for standalone hosts."
	config.TLS.Enabled = BoolConfig{Value: false, Default: false, Description: "Serve HTTPS directly via http.Server.ListenAndServeTLS. Default false; production should terminate TLS upstream."}
	config.TLS.CertFile = StringConfig{Value: "", Default: "", Description: "Path to a PEM-encoded TLS certificate (or chain). Required when tls.enabled is true."}
	config.TLS.KeyFile = StringConfig{Value: "", Default: "", Description: "Path to the PEM-encoded private key matching tls.certFile. Required when tls.enabled is true. Supply via GME_TLS_KEYFILE."}

	config.RateLimit.Description = "DSN-021b + SEC-007: per-IP rate limits and body-size cap. The two limiter buckets are independent (separate Redis key prefixes) so a noisy auth attacker doesn't consume the global budget. Both limiters require redis.url; the body cap is always on (defaults to 1 MiB when zero)."
	config.RateLimit.AuthRatePerSecond = FloatConfig{Value: 1.0, Default: 1.0, Description: "Token refill rate (tokens/sec) for the /auth/token bucket."}
	config.RateLimit.AuthBurst = IntConfig{Value: 5, Default: 5, Description: "Bucket size for the /auth/token rate limiter (burst capacity)."}
	config.RateLimit.GlobalRatePerSecond = FloatConfig{Value: 50.0, Default: 50.0, Description: "SEC-007: per-IP refill rate (tokens/sec) for the global API throttle applied to every authenticated route."}
	config.RateLimit.GlobalBurst = IntConfig{Value: 100, Default: 100, Description: "SEC-007: per-IP burst capacity for the global API throttle."}
	config.RateLimit.MaxRequestBodyBytes = IntConfig{Value: 1 << 20, Default: 1 << 20, Description: "SEC-007: maximum request body size in bytes. Requests with a larger Content-Length are rejected with 413; chunked bodies are truncated by http.MaxBytesReader. 0 or negative disables the cap."}

	config.Config.Description = "Settings for where and how the application should get its configurations."
	config.Config.Print = BoolConfig{Value: false, Default: false, Description: "Print configurations on startup."}
	config.Config.Source = StringConfig{Value: "local", Default: "local", Description: "Where the application should go for configurations. Examples: local, etcd"}

	config.Config.Spring.Description = "Configuration settings for Spring Cloud Config. These are only used if config.source is spring."
	config.Config.Spring.Url = StringConfig{Value: "", Default: "", Description: "The url of the Spring Cloud Config server."}
	config.Config.Spring.Branch = StringConfig{Value: "", Default: "", Description: "The git branch to use to pull configurations from. Examples: main, master, development"}
	config.Config.Spring.User = StringConfig{Value: "", Default: "", Description: "User to use when connecting to the Spring Cloud Config server."}
	config.Config.Spring.Pass = StringConfig{Value: "", Default: "", Description: "Password to use when connecting to the Spring Cloud Config server."}

	config.Log.Description = "Settings for applicaton logging."
	config.Log.Level = StringConfig{Value: "trace", Default: "trace", Description: "The lowest level that the application should log at. Examples: info, warn, error."}
	config.Log.Structured = BoolConfig{Value: false, Default: false, Description: "Whether the application should output structured (json) logging, or human friendly plain text."}

	config.Db.Description = "Database configurations."
	config.Db.Name = StringConfig{Value: "micro-ex-db", Default: "micro-ex-db", Description: "The name of the database to connect to."}
	config.Db.Host = StringConfig{Value: "5432", Default: "5432", Description: "Port of the database."}
	config.Db.Migrate = BoolConfig{Value: true, Default: true, Description: "Whether or not database migrations should be executed on startup."}
	config.Db.MigrationFolder = StringConfig{Value: "internal/platform/persistence/migrations", Default: "internal/platform/persistence/migrations", Description: "Location of migration files to be executed on startup."}
	config.Db.Clean = BoolConfig{Value: false, Default: false, Description: "WARNING: THIS WILL DELETE ALL DATA FROM THE DB. Used only during migration. If clean is true, all 'down' migrations are executed."}
	config.Db.User = StringConfig{Value: "", Default: "", Description: "User the application will use to connect to the database. Supply via GME_DB_USER."}
	config.Db.Pass = StringConfig{Value: "", Default: "", Description: "Password the application will use for connecting to the database. Supply via GME_DB_PASS."}
	config.Db.Pool.MinSize = IntConfig{Value: 1, Default: 1, Description: "The minimum size of the pool."}
	config.Db.Pool.MaxSize = IntConfig{Value: 3, Default: 3, Description: "The maximum size of the pool."}
	config.Db.Pool.MaxConnLife = IntConfig{Value: time.Hour.Milliseconds(), Default: time.Hour.Milliseconds(), Description: "The maximum time a connection can live in the pool in milliseconds."}
	config.Db.Pool.MaxConnIdle = IntConfig{Value: time.Minute.Milliseconds() * 30, Default: time.Minute.Milliseconds() * 30, Description: "The maximum time a connection can idle in the pool in milliseconds."}
	config.Db.LogLevel = StringConfig{Value: "trace", Default: "trace", Description: "The logging level for database interactions. See: log.level"}

	config.RabbitMQ.Description = "Rabbit MQ congfigurations."
	config.RabbitMQ.Host = StringConfig{Value: "localhost", Default: "localhost", Description: "RabbitMQ's broker host."}
	config.RabbitMQ.Port = StringConfig{Value: "5432", Default: "5432", Description: "RabbitMQ's broker host port."}
	config.RabbitMQ.User = StringConfig{Value: "", Default: "", Description: "User the application will use to connect to RabbitMQ. Supply via GME_RABBITMQ_USER."}
	config.RabbitMQ.Pass = StringConfig{Value: "", Default: "", Description: "Password the application will use to connect to RabbitMQ. Supply via GME_RABBITMQ_PASS."}

	config.RabbitMQ.Inventory.Description = "RabbitMQ settings for inventory related updates."
	config.RabbitMQ.Inventory.Exchange = StringConfig{Value: "inventory.exchange", Default: "inventory.exchange", Description: "RabbitMQ exchang}}e to use for posting inventory updates."}

	config.RabbitMQ.Reservation.Description = "RabbitMQ settings for reservation related updates."
	config.RabbitMQ.Reservation.Exchange = StringConfig{Value: "reservation.exchange", Default: "reservation.exchange", Description: "RabbitMQ exchange to use for posting reservation updates."}

	config.RabbitMQ.Product.Description = "RabbitMQ settings for product related updates."
	config.RabbitMQ.Product.Queue = StringConfig{Value: "product.queue", Default: "product.queue", Description: "Queue used for listening to product updates coming from a theoretical product management system."}

	config.RabbitMQ.Product.Dlt.Description = "Configurations for the product dead letter topic, where messages that fail to be read from the queue are written."
	config.RabbitMQ.Product.Dlt.Exchange = StringConfig{Value: "product.dlt.exchange", Default: "product.dlt.exchange", Description: "Exchange used for posting messages to the dead letter topic."}
}
