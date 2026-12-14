package options

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

var _ IOptions = (*JWTOptions)(nil)

// JWTOptions contains configuration items related to JWT authentication.
type JWTOptions struct {
	Key           string        `json:"key" mapstructure:"key"`
	Expired       time.Duration `json:"expired" mapstructure:"expired"`
	MaxRefresh    time.Duration `json:"max-refresh" mapstructure:"max-refresh"`
	SigningMethod string        `json:"signing-method" mapstructure:"signing-method"`

	fullPrefix string
}

// NewJWTOptions creates a JWTOptions object with safe default parameters.
// Key is intentionally left empty and must be supplied explicitly via config or flags.
func NewJWTOptions() *JWTOptions {
	return &JWTOptions{
		Key:           "",
		Expired:       2 * time.Hour,
		MaxRefresh:    2 * time.Hour,
		SigningMethod: "HS256",
	}
}

// minHMACKeyLength returns the minimum recommended secret length in bytes
// per RFC 7518 for HMAC-SHA signing algorithms.
func minHMACKeyLength(method string) (int, bool) {
	switch method {
	case "HS256":
		return 32, true
	case "HS384":
		return 48, true
	case "HS512":
		return 64, true
	default:
		return 0, false
	}
}

func isAllowedSigningMethod(method string) bool {
	switch method {
	case "HS256", "HS384", "HS512",
		"RS256", "RS384", "RS512",
		"ES256", "ES384", "ES512",
		"EdDSA":
		return true
	default:
		return false
	}
}

func (s *JWTOptions) flagName(name string) string {
	if s.fullPrefix == "" {
		return "--" + name
	}
	return fmt.Sprintf("--%s.%s", s.fullPrefix, name)
}

// Validate verifies the parameters configured for JWTOptions.
func (s *JWTOptions) Validate() []error {
	var errs []error

	method := strings.TrimSpace(s.SigningMethod)
	if !isAllowedSigningMethod(method) {
		errs = append(errs, fmt.Errorf("%s must be a supported signing method (HS256/HS384/HS512/RS*/ES*/EdDSA), got %q", s.flagName("signing-method"), s.SigningMethod))
	}

	if s.Key == "" {
		errs = append(errs, fmt.Errorf("%s must not be empty", s.flagName("key")))
	} else if minLen, isHMAC := minHMACKeyLength(method); isHMAC && len(s.Key) < minLen {
		errs = append(errs, fmt.Errorf("%s must be at least %d bytes for %s, got %d", s.flagName("key"), minLen, method, len(s.Key)))
	}

	if s.Expired <= 0 {
		errs = append(errs, fmt.Errorf("%s must be greater than 0", s.flagName("expired")))
	}
	if s.MaxRefresh < 0 {
		errs = append(errs, fmt.Errorf("%s must be >= 0", s.flagName("max-refresh")))
	}

	return errs
}

// AddFlags adds flags related to JWT options to the specified FlagSet.
func (s *JWTOptions) AddFlags(fs *pflag.FlagSet, fullPrefix string) {
	if fs == nil {
		return
	}
	s.fullPrefix = fullPrefix

	fs.StringVar(&s.Key, fullPrefix+".key", s.Key, "Signing key used to sign JWT tokens (HMAC requires >=32/48/64 bytes for HS256/HS384/HS512).")
	fs.DurationVar(&s.Expired, fullPrefix+".expired", s.Expired, "JWT token expiration time.")
	fs.DurationVar(&s.MaxRefresh, fullPrefix+".max-refresh", s.MaxRefresh, "This field allows clients to refresh their token until MaxRefresh has passed.")
	fs.StringVar(&s.SigningMethod, fullPrefix+".signing-method", s.SigningMethod, "JWT token signature method (HS256, HS384, HS512, RS256, ES256, EdDSA).")
}
