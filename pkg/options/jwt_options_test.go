package options

import (
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func TestJWTOptions_ValidateSecurity(t *testing.T) {
	// Default empty key must fail validation.
	opts := NewJWTOptions()
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	opts.AddFlags(fs, "jwt")
	if errs := opts.Validate(); len(errs) == 0 {
		t.Fatal("expected empty default JWT key to fail validation")
	}

	// Short key (<32 bytes for HS256) must fail validation.
	opts.Key = "onex(#)666"
	errs := opts.Validate()
	if len(errs) == 0 || !strings.Contains(errs[0].Error(), "--jwt.key") {
		t.Fatalf("expected weak key validation error with --jwt.key prefix, got: %v", errs)
	}

	// alg=none must be rejected.
	opts.SigningMethod = "none"
	opts.Key = strings.Repeat("a", 64)
	if errs := opts.Validate(); len(errs) == 0 {
		t.Fatal("expected signing-method=none to be rejected")
	}

	// Strong 64-byte key with HS512 must pass (previously rejected by <=32 limit).
	opts.SigningMethod = "HS512"
	opts.Key = strings.Repeat("k", 64)
	if errs := opts.Validate(); len(errs) != 0 {
		t.Fatalf("expected strong 64-byte HS512 key to pass validation, got: %v", errs)
	}
}
