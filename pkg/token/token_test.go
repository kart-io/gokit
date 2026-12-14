package token

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/metadata"
)

const testSigningKey = "0123456789abcdef0123456789abcdef"

// setup 在每个测试前通过 Reset 建立干净状态，并在测试结束后恢复，避免包级状态泄漏。
func setup(t *testing.T) {
	t.Helper()
	Reset()
	t.Cleanup(Reset)
}

func setupWithKey(t *testing.T) {
	t.Helper()
	setup(t)
	Init(testSigningKey)
}

func TestInit(t *testing.T) {
	setup(t)

	// Reset 后不应存在硬编码密钥
	cfg := GetConfig()
	assert.Empty(t, cfg.key)
	assert.Equal(t, "identityKey", cfg.identityKey)
	assert.Equal(t, 2*time.Hour, cfg.expiration)

	Init(testSigningKey, WithIdentityKey("newIdentityKey"), WithExpiration(3*time.Hour))

	cfg = GetConfig()
	assert.Equal(t, testSigningKey, cfg.key)
	assert.Equal(t, "newIdentityKey", cfg.identityKey)
	assert.Equal(t, 3*time.Hour, cfg.expiration)

	// 再次调用 Init 不应覆盖（sync.Once 语义）
	Init("another-key-0123456789abcdef0123", WithIdentityKey("anotherIdentityKey"), WithExpiration(1*time.Hour))

	cfg = GetConfig()
	assert.Equal(t, testSigningKey, cfg.key)
	assert.Equal(t, "newIdentityKey", cfg.identityKey)
	assert.Equal(t, 3*time.Hour, cfg.expiration)
}

func TestSign(t *testing.T) {
	setupWithKey(t)

	identityKey := "testUser"
	tokenString, _, err := Sign(identityKey)

	assert.NoError(t, err)
	assert.NotEmpty(t, tokenString)

	parsedIdentityKey, err := ParseIdentity(tokenString, testSigningKey)
	assert.NoError(t, err)
	assert.Equal(t, identityKey, parsedIdentityKey)
}

func TestParseInvalidToken(t *testing.T) {
	setupWithKey(t)

	identityKey, err := ParseIdentity("invalid.token.string", testSigningKey)
	assert.Error(t, err)
	assert.Empty(t, identityKey)
}

func TestParseRequestWithGin(t *testing.T) {
	setupWithKey(t)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer ")

	c, _ := gin.CreateTestContext(w)
	c.Request = req

	identityKey, err := ParseRequest(c)
	assert.Error(t, err)
	assert.Empty(t, identityKey)

	// 带多余字段的 Authorization 头必须被拒绝
	validToken, _, err := Sign("testUser")
	assert.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+validToken+" trailing")
	c.Request = req
	_, err = ParseRequest(c)
	assert.ErrorIs(t, err, ErrMalformedAuthHeader)

	// 合法 token 通过
	req.Header.Set("Authorization", "Bearer "+validToken)
	c.Request = req

	identityKey, err = ParseRequest(c)
	assert.NoError(t, err)
	assert.Equal(t, "testUser", identityKey)
}

func TestParseRequestWithGRPC(t *testing.T) {
	setupWithKey(t)

	md := metadata.New(map[string]string{"Authorization": "Bearer "})
	ctx := metadata.NewIncomingContext(context.Background(), md)

	identityKey, err := ParseRequest(ctx)
	assert.Error(t, err)
	assert.Empty(t, identityKey)

	validToken, _, err := Sign("testUser")
	assert.NoError(t, err)
	md = metadata.New(map[string]string{"Authorization": "Bearer " + validToken})
	ctx = metadata.NewIncomingContext(context.Background(), md)

	identityKey, err = ParseRequest(ctx)
	assert.NoError(t, err)
	assert.Equal(t, "testUser", identityKey)
}

func TestPathSkipBypassPrevented(t *testing.T) {
	setup(t)
	Init(testSigningKey, WithSkipPaths("/health/*"))

	assert.True(t, IsPathSkipped("/health"))
	assert.True(t, IsPathSkipped("/health/live"))
	assert.False(t, IsPathSkipped("/health-admin"))
	assert.False(t, IsPathSkipped("/healthz-secret"))
	assert.False(t, IsPathSkipped("/health/../api/admin"))
}

func TestParseRejectsAlgNoneWrongAlgAndNoExp(t *testing.T) {
	setupWithKey(t)

	noneTok, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"identityKey": "admin",
		"exp":         time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	assert.NoError(t, err)
	assert.Error(t, Parse(noneTok))

	hs512Tok, err := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{
		"identityKey": "admin",
		"exp":         time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testSigningKey))
	assert.NoError(t, err)
	assert.Error(t, Parse(hs512Tok))

	noExpTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"identityKey": "admin",
	}).SignedString([]byte(testSigningKey))
	assert.NoError(t, err)
	assert.Error(t, Parse(noExpTok))
}
