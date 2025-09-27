package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

type Config struct {
	Server []Server `json:"server"`
	Web    Web      `json:"web"`
}

type Web struct {
	Enable  bool   `json:"enable"`
	Address string `json:"address"`
}

type Server struct {
	Entrance string   `json:"entrance"`
	Export   []Export `json:"export"`
}

type Export struct {
	Name        string `json:"name"`
	Endpoint    string `json:"endpoint"`
	Health      string `json:"health"`
	Healthy     int32  `json:"-"`
	Connections int64  `json:"-"`
	BytesSent   int64  `json:"-"`
	BytesRecv   int64  `json:"-"`
	LastCheck   int64  `json:"-"`
}

func (e *Export) IsHealthy() bool {
	return atomic.LoadInt32(&e.Healthy) == 1
}

func (e *Export) SetHealthy(healthy bool) {
	if healthy {
		atomic.StoreInt32(&e.Healthy, 1)
	} else {
		atomic.StoreInt32(&e.Healthy, 0)
	}
}

func (e *Export) IncrConnections() {
	atomic.AddInt64(&e.Connections, 1)
}

func (e *Export) DecrConnections() {
	atomic.AddInt64(&e.Connections, -1)
}

func (e *Export) AddBytesSent(n int64) {
	atomic.AddInt64(&e.BytesSent, n)
}

func (e *Export) AddBytesRecv(n int64) {
	atomic.AddInt64(&e.BytesRecv, n)
}

func (e *Export) GetStats() (connections, bytesSent, bytesRecv int64) {
	return atomic.LoadInt64(&e.Connections),
		atomic.LoadInt64(&e.BytesSent),
		atomic.LoadInt64(&e.BytesRecv)
}

func (e *Export) GetProtocol() string {
	if strings.HasPrefix(e.Endpoint, "http://") {
		return "http"
	} else if strings.HasPrefix(e.Endpoint, "https://") {
		return "https"
	} else if strings.HasPrefix(e.Endpoint, "tcp://") {
		return "tcp"
	}
	// Default to tcp for backward compatibility
	return "tcp"
}

func (e *Export) GetAddress() string {
	if strings.HasPrefix(e.Endpoint, "http://") {
		return strings.TrimPrefix(e.Endpoint, "http://")
	} else if strings.HasPrefix(e.Endpoint, "https://") {
		return strings.TrimPrefix(e.Endpoint, "https://")
	} else if strings.HasPrefix(e.Endpoint, "tcp://") {
		return strings.TrimPrefix(e.Endpoint, "tcp://")
	}
	// If no prefix, assume it's a plain TCP address
	return e.Endpoint
}

func Load(configFile string) (*Config, error) {
	data, err := os.ReadFile(configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	if config.Web.Address == "" {
		config.Web.Address = ":8080"
		config.Web.Enable = true
	}

	for i := range config.Server {
		for j := range config.Server[i].Export {
			config.Server[i].Export[j].SetHealthy(true)
		}
	}

	return &config, nil
}