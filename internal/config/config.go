// Package config handles configuration loading and management for ChirpCat.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config represents the complete ChirpCat configuration.
type Config struct {
	Core       CoreConfig       `yaml:"core"`
	Gateway    GatewayConfig    `yaml:"gateway"`
	Detector   DetectorConfig   `yaml:"detector"`
	API        APIConfig        `yaml:"api"`
	Dispatcher DispatcherConfig `yaml:"dispatcher"`
	Logging    LoggingConfig    `yaml:"logging"`
	UI         UIConfig         `yaml:"ui"`
}

// UIConfig contains web dashboard settings.
type UIConfig struct {
	ListenAddress string `yaml:"listen_address"`
	Enabled       bool   `yaml:"enabled"`
}

// CoreConfig contains core application settings.
type CoreConfig struct {
	DataDir         string `yaml:"data_dir"`
	DatabasePath    string `yaml:"database_path"`
	EventBufferSize int    `yaml:"event_buffer_size"`
}

// GatewayConfig contains gateway adapter settings.
type GatewayConfig struct {
	// Backend selects a single gateway backend. Kept for backward
	// compatibility and used when Backends is empty.
	Backend string `yaml:"backend"`

	// Backends optionally runs several gateway backends concurrently, each
	// feeding the same packet pipeline. This lets a RAK5146 (SX1302/SX1303,
	// "semtech-hal") and a RAK2247 (SX1301, ingested through an SX1301 packet
	// forwarder on "semtech-udp") operate at the same time. When non-empty it
	// takes precedence over Backend. Names must be unique.
	Backends []string `yaml:"backends,omitempty"`

	SemtechUDP    SemtechUDPConfig    `yaml:"semtech_udp"`
	SemtechHAL    SemtechHALConfig    `yaml:"semtech_hal"`
	Concentratord ConcentratordConfig `yaml:"concentratord"`
	BasicsStation BasicsStationConfig `yaml:"basics_station"`
}

// SemtechUDPConfig contains settings for the Semtech UDP packet forwarder backend.
type SemtechUDPConfig struct {
	ListenAddress         string `yaml:"listen_address"`
	ListenPort            int    `yaml:"listen_port"`
	GatewayIDOverride     string `yaml:"gateway_id_override,omitempty"`
	AllowMultipleGateways bool   `yaml:"allow_multiple_gateways"`
}

// SemtechHALConfig contains settings for direct SX1302/SX1303 concentrator access.
type SemtechHALConfig struct {
	// ComType selects the host-to-concentrator link: "USB" or "SPI".
	// RAK5146 USB uses "USB" with ComPath "/dev/ttyACM0".
	// RAK5146 SPI uses "SPI" with ComPath "/dev/spidev0.0".
	ComType string `yaml:"com_type"`

	// ComPath is the device path for the concentrator.
	ComPath string `yaml:"com_path"`

	// ResetPin is the GPIO pin number for hardware reset (SPI mode only).
	// USB variants handle reset internally via the STM32 bridge MCU.
	ResetPin int `yaml:"reset_pin"`

	// GatewayID is the 16-hex-char EUI reported in packet events.
	GatewayID string `yaml:"gateway_id"`

	// Sweep controls whether ChirpCat cycles through sub-bands automatically.
	Sweep SweepConfig `yaml:"sweep"`

	// FixedSubBand pins reception to a single sub-band (1-8) when sweep is
	// disabled. 0 means sub-band 1.
	FixedSubBand int `yaml:"fixed_sub_band"`

	// RSSIOffset is a board-level RSSI correction in dB (e.g. -215.4 for
	// RAK5146). Applied to every received packet.
	RSSIOffset float64 `yaml:"rssi_offset"`

	// RSSITempCompEnabled turns on the SX1302 internal temperature-based
	// RSSI compensation.
	RSSITempCompEnabled bool `yaml:"rssi_temp_comp_enabled"`
}

// SweepConfig controls the frequency-hopping sweep across US915 sub-bands.
type SweepConfig struct {
	// Enabled turns the sweep engine on. When false, the concentrator stays
	// on FixedSubBand.
	Enabled bool `yaml:"enabled"`

	// DwellTimeMs is how long (in milliseconds) to listen on each sub-band
	// before hopping. Must be long enough to receive at least one full
	// LoRa frame at the slowest data rate. Minimum practical value ~2000ms.
	DwellTimeMs int `yaml:"dwell_time_ms"`

	// SubBands lists which sub-bands (1-8) to include in the sweep.
	// Empty list means all 8.
	SubBands []int `yaml:"sub_bands"`

	// PauseOnTargetMs is how long the sweep stays on a sub-band after the
	// last packet heard there. Every packet restarts the count. 0 means
	// three dwell periods.
	PauseOnTargetMs int `yaml:"pause_on_target_ms"`
}

// ConcentratordConfig contains settings for ChirpStack Concentratord integration.
type ConcentratordConfig struct {
	EventURL   string `yaml:"event_url"`
	CommandURL string `yaml:"command_url"`
	GatewayID  string `yaml:"gateway_id"`
}

// BasicsStationConfig contains settings for LoRa Basics Station LNS integration.
type BasicsStationConfig struct {
	LNSURL        string `yaml:"lns_url"`
	CUPSURL       string `yaml:"cups_url"`
	AuthToken     string `yaml:"auth_token"`
	GatewayID     string `yaml:"gateway_id"`
	Region        string `yaml:"region"`
	NetID         string `yaml:"net_id"`
	JoinEUI       string `yaml:"join_eui"`
	HWSpec        string `yaml:"hw_spec"`
	FreqMinHz     uint64 `yaml:"freq_min_hz"`
	FreqMaxHz     uint64 `yaml:"freq_max_hz"`
	TLSSkipVerify bool   `yaml:"tls_skip_verify"`
}

// DetectorConfig contains target detection settings.
type DetectorConfig struct {
	ClusterWindowMinutes  int  `yaml:"cluster_window_minutes"`
	MinPacketsForTarget   int  `yaml:"min_packets_for_target"`
	ScoreThreshold        int  `yaml:"score_threshold"`
	JoinDetectionEnabled  bool `yaml:"join_detection_enabled"`
	BurstDetectionEnabled bool `yaml:"burst_detection_enabled"`
}

// APIConfig contains REST API settings.
type APIConfig struct {
	ListenAddress string `yaml:"listen_address"`
	Enabled       bool   `yaml:"enabled"`
	EnableCORS    bool   `yaml:"enable_cors"`
}

// DispatcherConfig contains worker task dispatcher settings.
type DispatcherConfig struct {
	Enabled                 bool `yaml:"enabled"`
	HeartbeatTimeoutSeconds int  `yaml:"heartbeat_timeout_seconds"`
	MaxRetries              int  `yaml:"max_retries"`
	TransmitEnabled         bool `yaml:"transmit_enabled"`
	AutoDispatch            bool `yaml:"auto_dispatch"`
}

// LoggingConfig contains logging settings.
type LoggingConfig struct {
	Level    string `yaml:"level"`
	Format   string `yaml:"format"`
	Output   string `yaml:"output"`
	FilePath string `yaml:"file_path"`
}

// DefaultConfig returns a configuration with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Core: CoreConfig{
			DataDir:         "./data",
			DatabasePath:    "./data/chirpcat.db",
			EventBufferSize: 10000,
		},
		Gateway: GatewayConfig{
			Backend: "semtech-udp",
			SemtechUDP: SemtechUDPConfig{
				ListenAddress:         "0.0.0.0",
				ListenPort:            1700,
				AllowMultipleGateways: true,
			},
			SemtechHAL: SemtechHALConfig{
				ComType:             "USB",
				ComPath:             "/dev/ttyACM0",
				ResetPin:            -1,
				GatewayID:           "",
				RSSIOffset:          -215.4,
				RSSITempCompEnabled: true,
				FixedSubBand:        1,
				Sweep: SweepConfig{
					Enabled:         true,
					DwellTimeMs:     3000,
					SubBands:        nil, // all 8
					PauseOnTargetMs: 10000,
				},
			},
			Concentratord: ConcentratordConfig{
				EventURL:   "ipc:///tmp/concentratord_event",
				CommandURL: "ipc:///tmp/concentratord_command",
			},
			BasicsStation: BasicsStationConfig{
				LNSURL:    "wss://localhost:5001",
				Region:    "US915",
				NetID:     "000000",
				HWSpec:    "sx1302/1",
				FreqMinHz: 902300000,
				FreqMaxHz: 927500000,
			},
		},
		Detector: DetectorConfig{
			ClusterWindowMinutes:  5,
			MinPacketsForTarget:   3,
			ScoreThreshold:        50,
			JoinDetectionEnabled:  true,
			BurstDetectionEnabled: true,
		},
		API: APIConfig{
			ListenAddress: "0.0.0.0:8080",
			Enabled:       true,
			EnableCORS:    true,
		},
		Dispatcher: DispatcherConfig{
			Enabled:                 true,
			HeartbeatTimeoutSeconds: 60,
			MaxRetries:              3,
			TransmitEnabled:         false,
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "json",
			Output: "stdout",
		},
		UI: UIConfig{
			ListenAddress: "0.0.0.0:8081",
			Enabled:       true,
		},
	}
}

// Load reads configuration from a YAML file.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path == "" {
		return cfg, nil
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return cfg, fmt.Errorf("config file not found: %s", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("failed to read config file: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return cfg, fmt.Errorf("failed to parse config file: %w", err)
	}

	if cfg.Core.DataDir == "" {
		cfg.Core.DataDir = "./data"
	}
	if cfg.Core.DatabasePath == "" {
		cfg.Core.DatabasePath = "./data/chirpcat.db"
	}

	return cfg, nil
}

// LoadFromString parses configuration from a YAML string.
func LoadFromString(yamlStr string) (*Config, error) {
	cfg := DefaultConfig()

	if yamlStr == "" {
		return cfg, nil
	}

	if err := yaml.Unmarshal([]byte(yamlStr), cfg); err != nil {
		return cfg, fmt.Errorf("failed to parse config: %w", err)
	}

	return cfg, nil
}
