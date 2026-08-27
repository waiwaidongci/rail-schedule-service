package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address         string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	RequestTimeout  time.Duration
	MaxBodyBytes    int64
	RatePerSecond   int
	QueueCapacity   int
	WorkerCount     int
}

func Load(path string) (Config, error) {
	config := Config{Address: ":8216", ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, ShutdownTimeout: 10 * time.Second, RequestTimeout: 10 * time.Second, MaxBodyBytes: 1 << 20, RatePerSecond: 100, QueueCapacity: 200, WorkerCount: 2}
	if path != "" {
		values, err := readSimpleYAML(path)
		if err != nil && !os.IsNotExist(err) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
		if err == nil {
			applyValues(&config, values)
		}
	}
	applyEnvironment(&config)
	if config.Address == "" {
		return Config{}, fmt.Errorf("server address cannot be empty")
	}
	return config, nil
}

func readSimpleYAML(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	section := ""
	for scanner.Scan() {
		line := strings.TrimSpace(strings.SplitN(scanner.Text(), "#", 2)[0])
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.TrimSpace(parts[0]), strings.Trim(strings.TrimSpace(parts[1]), "\"'")
		if value == "" {
			section = key
			continue
		}
		if section != "" {
			key = section + "." + key
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan config: %w", err)
	}
	return values, nil
}

func applyValues(config *Config, values map[string]string) {
	if value := values["server.address"]; value != "" {
		config.Address = value
	}
	config.ReadTimeout = durationValue(values["server.read_timeout"], config.ReadTimeout)
	config.WriteTimeout = durationValue(values["server.write_timeout"], config.WriteTimeout)
	config.IdleTimeout = durationValue(values["server.idle_timeout"], config.IdleTimeout)
	config.ShutdownTimeout = durationValue(values["server.shutdown_timeout"], config.ShutdownTimeout)
	config.RequestTimeout = durationValue(values["server.request_timeout"], config.RequestTimeout)
	config.MaxBodyBytes = int64Value(values["server.max_body_bytes"], config.MaxBodyBytes)
	config.RatePerSecond = intValue(values["server.rate_per_second"], config.RatePerSecond)
	config.QueueCapacity = intValue(values["worker.queue_capacity"], config.QueueCapacity)
	config.WorkerCount = intValue(values["worker.count"], config.WorkerCount)
}

func applyEnvironment(config *Config) {
	if value := os.Getenv("RAIL_SCHEDULE_SERVER_ADDRESS"); value != "" {
		config.Address = value
	}
	config.ReadTimeout = durationValue(os.Getenv("RAIL_SCHEDULE_READ_TIMEOUT"), config.ReadTimeout)
	config.WriteTimeout = durationValue(os.Getenv("RAIL_SCHEDULE_WRITE_TIMEOUT"), config.WriteTimeout)
	config.IdleTimeout = durationValue(os.Getenv("RAIL_SCHEDULE_IDLE_TIMEOUT"), config.IdleTimeout)
	config.ShutdownTimeout = durationValue(os.Getenv("RAIL_SCHEDULE_SHUTDOWN_TIMEOUT"), config.ShutdownTimeout)
	config.RequestTimeout = durationValue(os.Getenv("RAIL_SCHEDULE_REQUEST_TIMEOUT"), config.RequestTimeout)
	config.MaxBodyBytes = int64Value(os.Getenv("RAIL_SCHEDULE_MAX_BODY_BYTES"), config.MaxBodyBytes)
	config.RatePerSecond = intValue(os.Getenv("RAIL_SCHEDULE_RATE_PER_SECOND"), config.RatePerSecond)
	config.QueueCapacity = intValue(os.Getenv("RAIL_SCHEDULE_QUEUE_CAPACITY"), config.QueueCapacity)
	config.WorkerCount = intValue(os.Getenv("RAIL_SCHEDULE_WORKER_COUNT"), config.WorkerCount)
}

func durationValue(value string, fallback time.Duration) time.Duration {
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func intValue(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}

func int64Value(value string, fallback int64) int64 {
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}
