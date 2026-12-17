package pulse

import (
	"fmt"
	"strings"
	"time"

	"github.com/kelseyhightower/envconfig"

	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

// Config is Pulse's environment configuration. Shared DB, auth and Control settings come from util.Config.
type Config struct {
	Port               int           `envconfig:"PULSE_PORT" default:"50053"`
	Timezone           string        `envconfig:"PULSE_TIMEZONE" default:"Asia/Kolkata"`
	SpicesinfoBaseURL  string        `envconfig:"SPICESINFO_BASE_URL" default:"https://api.spicesinfo.in"`
	SpicesinfoHeaders  string        `envconfig:"SPICESINFO_HEADERS"` // optional "Key: value;Key2: value2"
	SpicesBoardURL     string        `envconfig:"SPICESBOARD_URL" default:"https://www.indianspices.com/marketing/price/domestic/daily-price-small.html"`
	SpicesBoardEnabled bool          `envconfig:"PULSE_SPICESBOARD_ENABLED" default:"true"`
	GradeCSVDir        string        `envconfig:"PULSE_GRADE_CSV_DIR"`
	BackfillDays       int           `envconfig:"PULSE_BACKFILL_DAYS" default:"7"`
	MorningSync        string        `envconfig:"PULSE_MORNING_SYNC" default:"40 13 * * *"`
	AfternoonSync      string        `envconfig:"PULSE_AFTERNOON_SYNC" default:"25 18 * * *"`
	RetrySync          string        `envconfig:"PULSE_RETRY_SYNC" default:"*/20 19-22 * * *"`
	ReconciliationSync string        `envconfig:"PULSE_RECONCILIATION_SYNC" default:"0 7 * * *"`
	ReconcileDays      int           `envconfig:"PULSE_RECONCILE_DAYS" default:"2"`
	AutoPublish        bool          `envconfig:"PULSE_AUTO_PUBLISH" default:"true"`
	ControlProductName string        `envconfig:"PULSE_CONTROL_PRODUCT_NAME" default:"Cardamom"`
	HTTPTimeout        time.Duration `envconfig:"PULSE_HTTP_TIMEOUT" default:"20s"`
	HTTPRetries        int           `envconfig:"PULSE_HTTP_RETRIES" default:"3"`
	HTTPUserAgent      string        `envconfig:"PULSE_HTTP_USER_AGENT" default:"Mozilla/5.0 (compatible; SpiceLedger-Pulse/1.0)"`
	SpicesBoardTimeout time.Duration `envconfig:"PULSE_SPICESBOARD_TIMEOUT" default:"60s"`
	EventRetention     time.Duration `envconfig:"PULSE_EVENT_RETENTION" default:"336h"`
	SSEHeartbeat       time.Duration `envconfig:"PULSE_SSE_HEARTBEAT" default:"15s"`

	Base *util.Config   `ignored:"true"`
	Loc  *time.Location `ignored:"true"`
}

// LoadConfig reads Pulse and shared configuration.
func LoadConfig() (*Config, error) {
	base := util.LoadConfig()
	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		return nil, err
	}
	cfg.Base = base
	return &cfg, cfg.Validate()
}

// Validate resolves the timezone and enforces production rules.
func (c *Config) Validate() error {
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return fmt.Errorf("PULSE_TIMEZONE: %w", err)
	}
	c.Loc = loc
	if c.BackfillDays < 0 || c.BackfillDays > 31 {
		return fmt.Errorf("PULSE_BACKFILL_DAYS must be 0..31")
	}
	if c.Base != nil && c.Base.IsProduction() {
		if c.Base.PulseInternalToken == "" {
			return fmt.Errorf("PULSE_INTERNAL_TOKEN is required in production")
		}
		if c.AutoPublish && c.Base.PulseServiceToken == "" {
			return fmt.Errorf("PULSE_SERVICE_TOKEN is required in production when PULSE_AUTO_PUBLISH=true")
		}
	}
	return nil
}

// ParseHeaders parses "Key: value;Key2: value2".
func ParseHeaders(s string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(s, ";") {
		k, v, ok := strings.Cut(part, ":")
		if ok && strings.TrimSpace(k) != "" {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}
