// Package grpc integrates grpc-go with application-owned processes.
package grpc

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"
)

type TLSMode string

const (
	TLSRequired TLSMode = "tls"
	MutualTLS   TLSMode = "mtls"
	LoopbackDev TLSMode = "loopback-dev"
)

const defaultMessageBytes = 4 << 20

type TLSConfig struct {
	Mode       TLSMode
	CertFile   string
	KeyFile    string
	CAFile     string
	ServerName string
}

type ServerConfig struct {
	Address           string
	GracePeriod       time.Duration
	MaxRecvBytes      int
	MaxSendBytes      int
	MaxConcurrentRPCs int
	MaxStreamDuration time.Duration
	UnaryTimeout      time.Duration
	TLS               TLSConfig
	Reflection        bool
	IdentityLimits    IdentityLimits
}

type ClientConfig struct {
	TLS            TLSConfig
	MaxRecvBytes   int
	MaxSendBytes   int
	DefaultTimeout time.Duration
}

func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		Address:           "127.0.0.1:50051",
		GracePeriod:       20 * time.Second,
		MaxRecvBytes:      defaultMessageBytes,
		MaxSendBytes:      defaultMessageBytes,
		MaxConcurrentRPCs: 256,
		MaxStreamDuration: 5 * time.Minute,
		UnaryTimeout:      30 * time.Second,
		TLS:               TLSConfig{Mode: TLSRequired},
		IdentityLimits:    DefaultIdentityLimits(),
	}
}

func DefaultClientConfig() ClientConfig {
	return ClientConfig{
		TLS:            TLSConfig{Mode: TLSRequired},
		MaxRecvBytes:   defaultMessageBytes,
		MaxSendBytes:   defaultMessageBytes,
		DefaultTimeout: 30 * time.Second,
	}
}

func (c ServerConfig) Validate() error {
	host, port, err := net.SplitHostPort(c.Address)
	if err != nil {
		return errors.New("invalid gRPC address; use host:port")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 0 || p > 65535 {
		return errors.New("invalid gRPC port")
	}
	if c.TLS.Mode == LoopbackDev && !loopback(host) {
		return errors.New("plaintext requires a literal loopback address")
	}
	if c.GracePeriod <= 0 || c.UnaryTimeout <= 0 || c.MaxStreamDuration <= 0 || c.MaxConcurrentRPCs <= 0 || c.MaxConcurrentRPCs > 65535 {
		return errors.New("invalid gRPC server limits")
	}
	if err := validateSizes(c.MaxRecvBytes, c.MaxSendBytes); err != nil {
		return err
	}
	if err := c.IdentityLimits.validate(); err != nil {
		return err
	}
	return c.TLS.validate(true)
}

func (c ClientConfig) Validate() error {
	if c.DefaultTimeout <= 0 {
		return errors.New("default RPC timeout must be positive")
	}
	if err := validateSizes(c.MaxRecvBytes, c.MaxSendBytes); err != nil {
		return err
	}
	return c.TLS.validate(false)
}

func validateSizes(recv, send int) error {
	const ceiling = 64 << 20
	if recv <= 0 || send <= 0 || recv > ceiling || send > ceiling {
		return errors.New("message limits must be between 1 byte and 64 MiB")
	}
	return nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (c TLSConfig) validate(server bool) error {
	if (c.CertFile == "") != (c.KeyFile == "") {
		return errors.New("certificate and private key must be supplied together")
	}
	switch c.Mode {
	case LoopbackDev:
		if c.CertFile != "" || c.CAFile != "" || c.ServerName != "" {
			return errors.New("plaintext profile cannot contain TLS settings")
		}
	case TLSRequired, MutualTLS:
		if (server || c.Mode == MutualTLS) && c.CertFile == "" {
			return errors.New("TLS profile requires a certificate and private key")
		}
		if server && c.Mode == MutualTLS && c.CAFile == "" {
			return errors.New("mTLS server requires a client CA")
		}
		if server && c.ServerName != "" {
			return errors.New("server name is a client-only option")
		}
	default:
		return errors.New("unknown TLS mode")
	}
	return nil
}

// LoadServerConfig reads environment variables without logging their values.
func LoadServerConfig() (ServerConfig, error) {
	c := DefaultServerConfig()
	if v, ok := os.LookupEnv("GRPC_ADDRESS"); ok {
		c.Address = v
	}
	if v, ok := os.LookupEnv("GRPC_TLS_MODE"); ok {
		c.TLS.Mode = TLSMode(v)
	}
	c.TLS.CertFile = os.Getenv("GRPC_CERT_FILE")
	c.TLS.KeyFile = os.Getenv("GRPC_KEY_FILE")
	c.TLS.CAFile = os.Getenv("GRPC_CA_FILE")
	for _, field := range []struct {
		name string
		dest *int
	}{
		{"GRPC_MAX_RECV_BYTES", &c.MaxRecvBytes},
		{"GRPC_MAX_SEND_BYTES", &c.MaxSendBytes},
		{"GRPC_MAX_CONCURRENT_RPCS", &c.MaxConcurrentRPCs},
	} {
		if v, ok := os.LookupEnv(field.name); ok {
			n, err := strconv.Atoi(v)
			if err != nil {
				return c, fmt.Errorf("invalid %s", field.name)
			}
			*field.dest = n
		}
	}
	for _, field := range []struct {
		name string
		dest *time.Duration
	}{
		{"GRPC_SHUTDOWN_TIMEOUT", &c.GracePeriod},
		{"GRPC_MAX_STREAM_DURATION", &c.MaxStreamDuration},
		{"GRPC_DEFAULT_TIMEOUT", &c.UnaryTimeout},
	} {
		if v, ok := os.LookupEnv(field.name); ok {
			n, err := time.ParseDuration(v)
			if err != nil {
				return c, fmt.Errorf("invalid %s", field.name)
			}
			*field.dest = n
		}
	}
	if v, ok := os.LookupEnv("GRPC_REFLECTION"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return c, errors.New("invalid GRPC_REFLECTION")
		}
		c.Reflection = b
	}
	return c, c.Validate()
}
