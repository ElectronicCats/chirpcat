// Package config handles configuration loading and management for ChirpCat.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config represents the complete ChirpCat configuration.
type Config struct {
	Core      CoreConfig      `yaml:"core"`
	Gateway   GatewayConfig   `yaml:"gateway"`
	Detector  DetectorConfig  `yaml:"detector"`
	API       APIConfig       `yaml:"api"`
	Dispatcher DispatcherConfig `yaml:"dispatcher"`
	Logging   LoggingConfig   `yaml:"logging"`
}

// CoreConfig contains core application settings.
type CoreConfig struct {
	DataDir         string `yaml:"data_dir"`
	DatabasePath    string `yaml:"database_path"`
	EventBufferSize int    `yaml:"event_buffer_size"`
}

// GatewayConfig contains gateway adapter settings.
type GatewayConfig struct {
	Backend        string                `yaml:"backend"`
	SemtechUDP     SemtechUDPConfig      `yaml:"semtech_udp"`
	SemtechHAL     SemtechHALConfig      `yaml:"semtech_hal"`
	Concentratord  ConcentratordConfig   `yaml:"concentratord"`
	BasicsStation  BasicsStationConfig   `yaml:"basics_station"`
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
	SPIDevice     string          `yaml:"spi_device"`
	ResetPin      int             `yaml:"reset_pin"`
	ConfigPath    string          `yaml:"config_path"`
	GatewayID     string          `yaml:"gateway_id"`
	Channels      []ChannelConfig `yaml:"channels"`
}

// ChannelConfig contains per-channel configuration.
type ChannelConfig struct {
	Enabled        bool   `yaml:"enabled"`
	FrequencyHz    uint64 `yaml:"frequency_hz"`
	SpreadingFactor int   `yaml:"spreading_factor"`
	BandwidthKHz   int    `yaml:"bandwidth_khz"`
	RSSIOffset     float64 `yaml:"rssi_offset"`
	FrequencyOffset float64 `yaml:"frequency_offset"`
	TxEnable       bool   `yaml:"tx_enable"`
	TxFreqMinHz    uint64 `yaml:"tx_freq_min_hz"`
	TxFreqMaxHz    uint64 `yaml:"tx_freq_max_hz"`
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
	Enabled                bool `yaml:"enabled"`
	HeartbeatTimeoutSeconds int  `yaml:"heartbeat_timeout_seconds"`
	MaxRetries             int  `yaml:"max_retries"`
	TransmitEnabled        bool `yaml:"transmit_enabled"`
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
				SPIDevice:  "/dev/spidev0.0",
				ResetPin:   17,
				ConfigPath: "/etc/chirpcat/global_conf.json",
				GatewayID:  "",
				Channels:   defaultChannels(),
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
			ClusterWindowMinutes:   5,
			MinPacketsForTarget:    3,
			ScoreThreshold:         50,
			JoinDetectionEnabled:   true,
			BurstDetectionEnabled:  true,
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
	}
}

func defaultChannels() []ChannelConfig {
	return []ChannelConfig{
		{Enabled: true, FrequencyHz: 902300000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
		{Enabled: true, FrequencyHz: 902500000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
		{Enabled: true, FrequencyHz: 902700000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
		{Enabled: true, FrequencyHz: 902900000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
		{Enabled: true, FrequencyHz: 903100000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
		{Enabled: true, FrequencyHz: 903300000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
		{Enabled: true, FrequencyHz: 903500000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
		{Enabled: true, FrequencyHz: 903700000, SpreadingFactor: 7, BandwidthKHz: 125, RSSIOffset: -166.0},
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
