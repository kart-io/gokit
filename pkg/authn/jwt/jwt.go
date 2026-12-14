package jwt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"time"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"

	"github.com/kart-io/gokit/pkg/authn"
	"github.com/kart-io/gokit/pkg/i18n"
)

const (
	// reason holds the error reason.
	reason string = "Unauthorized"
)

var (
	ErrTokenInvalid           = errors.Unauthorized(reason, "Token is invalid")
	ErrTokenExpired           = errors.Unauthorized(reason, "Token has expired")
	ErrTokenParseFail         = errors.Unauthorized(reason, "Fail to parse token")
	ErrUnSupportSigningMethod = errors.Unauthorized(reason, "Wrong signing method")
	ErrSignTokenFailed        = errors.Unauthorized(reason, "Failed to sign token")
	ErrMissingSigningKey      = errors.Unauthorized(reason, "Signing key is not configured")
)

// Define i18n messages.
var (
	MessageTokenInvalid           = &goi18n.Message{ID: "jwt.token.invalid", Other: ErrTokenInvalid.Error()}
	MessageTokenExpired           = &goi18n.Message{ID: "jwt.token.expired", Other: ErrTokenExpired.Error()}
	MessageTokenParseFail         = &goi18n.Message{ID: "jwt.token.parse.failed", Other: ErrTokenParseFail.Error()}
	MessageUnSupportSigningMethod = &goi18n.Message{ID: "jwt.wrong.signing.method", Other: ErrUnSupportSigningMethod.Error()}
	MessageSignTokenFailed        = &goi18n.Message{ID: "jwt.token.sign.failed", Other: ErrSignTokenFailed.Error()}
)

var defaultOptions = options{
	tokenType:     "Bearer",
	expired:       2 * time.Hour,
	signingMethod: jwt.SigningMethodHS256,
}

type options struct {
	signingMethod jwt.SigningMethod
	signingKey    any
	keyfunc       jwt.Keyfunc
	issuer        string
	expired       time.Duration
	tokenType     string
	tokenHeader   map[string]any
}

// Option is jwt option.
type Option func(*options)

// WithSigningMethod sets the signature method.
func WithSigningMethod(method jwt.SigningMethod) Option {
	return func(o *options) {
		if method != nil {
			o.signingMethod = method
		}
	}
}

// WithIssuer sets the token issuer which identifies the principal that issued the JWT.
func WithIssuer(issuer string) Option {
	return func(o *options) {
		o.issuer = issuer
	}
}

// WithSigningKey sets the signature key.
func WithSigningKey(key any) Option {
	return func(o *options) {
		o.signingKey = key
	}
}

// WithKeyfunc sets the callback function for verifying the key.
func WithKeyfunc(keyFunc jwt.Keyfunc) Option {
	return func(o *options) {
		o.keyfunc = keyFunc
	}
}

// WithExpired sets the token expiration duration (default 2h).
func WithExpired(expired time.Duration) Option {
	return func(o *options) {
		if expired > 0 {
			o.expired = expired
		}
	}
}

// WithTokenHeader sets custom token headers.
func WithTokenHeader(header map[string]any) Option {
	return func(o *options) {
		o.tokenHeader = header
	}
}

// New creates a JWTAuth instance.
// Callers must supply a signing key via WithSigningKey (and/or WithKeyfunc for asymmetric algorithms);
// no hard-coded default key is used.
func New(store Storer, opts ...Option) *JWTAuth {
	o := defaultOptions
	for _, opt := range opts {
		opt(&o)
	}

	if o.keyfunc == nil {
		key := o.signingKey
		expectedAlg := o.signingMethod.Alg()
		o.keyfunc = func(t *jwt.Token) (any, error) {
			if t.Method == nil || t.Method.Alg() != expectedAlg {
				return nil, ErrUnSupportSigningMethod
			}
			if isEmptyKey(key) {
				return nil, ErrMissingSigningKey
			}
			return key, nil
		}
	}

	return &JWTAuth{opts: &o, store: store}
}

func isEmptyKey(key any) bool {
	switch k := key.(type) {
	case nil:
		return true
	case []byte:
		return len(k) == 0
	case string:
		return len(k) == 0
	default:
		return false
	}
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// JWTAuth implements the authn.Authenticator interface.
type JWTAuth struct {
	opts  *options
	store Storer
}

// Sign generates a signed JWT token for the given userID.
func (a *JWTAuth) Sign(ctx context.Context, userID string) (authn.IToken, error) {
	if isEmptyKey(a.opts.signingKey) {
		return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageSignTokenFailed))
	}

	now := time.Now()
	expiresAt := now.Add(a.opts.expired)

	token := jwt.NewWithClaims(a.opts.signingMethod, &jwt.RegisteredClaims{
		ID:        uuid.NewString(),
		Issuer:    a.opts.issuer,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		NotBefore: jwt.NewNumericDate(now),
		Subject:   userID,
	})
	for k, v := range a.opts.tokenHeader {
		token.Header[k] = v
	}

	signed, err := token.SignedString(a.opts.signingKey)
	if err != nil {
		return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageSignTokenFailed))
	}

	return &tokenInfo{
		ExpiresAt: expiresAt.Unix(),
		Type:      a.opts.tokenType,
		Token:     signed,
	}, nil
}

// parseToken parses and validates the given JWT string.
func (a *JWTAuth) parseToken(ctx context.Context, tokenString string) (*jwt.RegisteredClaims, error) {
	parserOpts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{a.opts.signingMethod.Alg()}),
		jwt.WithExpirationRequired(),
	}
	if a.opts.issuer != "" {
		parserOpts = append(parserOpts, jwt.WithIssuer(a.opts.issuer))
	}

	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, a.opts.keyfunc, parserOpts...)
	if err != nil {
		switch {
		case stderrors.Is(err, jwt.ErrTokenMalformed):
			return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageTokenInvalid))
		case stderrors.Is(err, jwt.ErrTokenExpired), stderrors.Is(err, jwt.ErrTokenNotValidYet):
			return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageTokenExpired))
		case stderrors.Is(err, jwt.ErrTokenSignatureInvalid), stderrors.Is(err, ErrUnSupportSigningMethod):
			return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageUnSupportSigningMethod))
		default:
			return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageTokenParseFail))
		}
	}

	if !token.Valid {
		return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageTokenInvalid))
	}

	claims, ok := token.Claims.(*jwt.RegisteredClaims)
	if !ok {
		return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageTokenInvalid))
	}

	return claims, nil
}

func (a *JWTAuth) callStore(fn func(Storer) error) error {
	if store := a.store; store != nil {
		return fn(store)
	}
	return nil
}

// Destroy revokes a token by storing its SHA-256 digest in the blacklist until expiration.
func (a *JWTAuth) Destroy(ctx context.Context, accessToken string) error {
	claims, err := a.parseToken(ctx, accessToken)
	if err != nil {
		return err
	}

	if claims.ExpiresAt == nil {
		return nil
	}
	expired := time.Until(claims.ExpiresAt.Time)
	if expired <= 0 {
		return nil
	}

	tokenDigest := hashToken(accessToken)
	return a.callStore(func(store Storer) error {
		return store.Set(ctx, tokenDigest, expired)
	})
}

// ParseClaims parses, validates, and checks revocation status of the token.
func (a *JWTAuth) ParseClaims(ctx context.Context, accessToken string) (*jwt.RegisteredClaims, error) {
	if accessToken == "" {
		return nil, errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageTokenInvalid))
	}

	claims, err := a.parseToken(ctx, accessToken)
	if err != nil {
		return nil, err
	}

	tokenDigest := hashToken(accessToken)
	err = a.callStore(func(store Storer) error {
		exists, err := store.Check(ctx, tokenDigest)
		if err != nil {
			return err
		}
		if exists {
			return errors.Unauthorized(reason, i18n.FromContext(ctx).LocalizeT(MessageTokenInvalid))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return claims, nil
}

// Release closes the underlying store if configured.
func (a *JWTAuth) Release() error {
	return a.callStore(func(store Storer) error {
		return store.Close()
	})
}
