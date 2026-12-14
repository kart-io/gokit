package token

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/auth"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Config 包括 token 包的配置选项.
type Config struct {
	// key 用于签发和解析 token 的密钥.
	key string
	// identityKey 是 token 中用户身份的键.
	identityKey string
	// expiration 是签发的 token 过期时间
	expiration time.Duration
	// skipPaths 需要跳过认证的路径列表
	skipPaths []string
}

// Option 用于配置 token 包的选项
type Option func(*Config)

var (
	mu     sync.RWMutex
	config = Config{
		key:         "",
		identityKey: "",
		expiration:  2 * time.Hour,
		skipPaths:   []string{},
	}
	once sync.Once
)

// 预定义错误
var (
	ErrMissingIdentityKey  = errors.New("missing identity key in token")
	ErrInvalidIdentityKey  = errors.New("invalid identity key in token")
	ErrEmptyToken          = errors.New("token is empty")
	ErrInvalidAuthHeader   = errors.New("invalid authorization header")
	ErrEmptyAuthHeader     = errors.New("authorization header is empty")
	ErrMalformedAuthHeader = errors.New("malformed authorization header")
	ErrInvalidTokenClaims  = errors.New("invalid token claims")
	ErrPathSkipped         = errors.New("path is skipped for authentication")
)

func snapshotConfig() Config {
	mu.RLock()
	defer mu.RUnlock()
	c := config
	c.skipPaths = append([]string(nil), config.skipPaths...)
	return c
}

// WithKey 设置签名密钥
func WithKey(key string) Option {
	return func(c *Config) {
		if key != "" {
			c.key = key
		}
	}
}

// WithIdentityKey 设置身份键名称
func WithIdentityKey(identityKey string) Option {
	return func(c *Config) {
		c.identityKey = identityKey
	}
}

// WithExpiration 设置过期时间
func WithExpiration(expiration time.Duration) Option {
	return func(c *Config) {
		if expiration > 0 {
			c.expiration = expiration
		}
	}
}

// WithSkipPaths 设置需要跳过认证的路径列表
// 支持精确匹配和通配符匹配
func WithSkipPaths(paths ...string) Option {
	return func(c *Config) {
		c.skipPaths = append(c.skipPaths, paths...)
	}
}

// WithCommonSkipPaths 添加常见的跳过路径（健康检查、监控等）
func WithCommonSkipPaths() Option {
	commonPaths := []string{
		"/health",
		"/healthz",
		"/health/*",
		"/ready",
		"/readiness",
		"/live",
		"/liveness",
		"/metrics",
		"/prometheus",
		"/status",
		"/ping",
		"/version",
		"/info",
		"/favicon.ico",
		"/robots.txt",
	}
	return func(c *Config) {
		c.skipPaths = append(c.skipPaths, commonPaths...)
	}
}

// WithSkipPathsPattern 使用模式匹配添加跳过路径
func WithSkipPathsPattern(patterns ...string) Option {
	return func(c *Config) {
		c.skipPaths = append(c.skipPaths, patterns...)
	}
}

// Init 设置包级别的配置 config, config 会用于本包后面的 token 签发和解析.
func Init(key string, opts ...Option) {
	mu.Lock()
	defer mu.Unlock()
	once.Do(func() {
		if key != "" {
			config.key = key
		}
		for _, opt := range opts {
			opt(&config)
		}
	})
}

// Reset 重置配置（主要用于测试）；不预置任何硬编码密钥。
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	once = sync.Once{}
	config = Config{
		key:         "",
		identityKey: "identityKey",
		expiration:  2 * time.Hour,
		skipPaths:   []string{},
	}
}

// shouldSkipPath 检查路径是否应该跳过认证
func shouldSkipPath(requestPath string) bool {
	cfg := snapshotConfig()
	for _, skipPath := range cfg.skipPaths {
		if matchPath(requestPath, skipPath) {
			return true
		}
	}
	return false
}

// normalizeRequestPath 规范化请求路径，防止 /health/../admin 等路径穿越绕过认证。
func normalizeRequestPath(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

// matchPath 路径匹配函数，支持精确匹配与通配符匹配（严格校验路径分隔符边界）。
func matchPath(requestPath, pattern string) bool {
	cleanPath := normalizeRequestPath(requestPath)

	// 精确匹配
	if cleanPath == normalizeRequestPath(pattern) {
		return true
	}

	// 目录前缀通配符匹配：/health/* 仅匹配 /health 或 /health/...，不匹配 /health-admin
	if strings.HasSuffix(pattern, "/*") {
		prefix := normalizeRequestPath(strings.TrimSuffix(pattern, "/*"))
		if prefix == "/" {
			return true
		}
		return cleanPath == prefix || strings.HasPrefix(cleanPath, prefix+"/")
	}

	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(cleanPath, prefix)
	}

	if strings.Contains(pattern, "*") {
		return matchWildcard(cleanPath, pattern)
	}

	return false
}

// matchWildcard 通配符匹配
func matchWildcard(str, pattern string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return str == pattern
	}

	if !strings.HasPrefix(str, parts[0]) {
		return false
	}

	if len(parts[len(parts)-1]) > 0 && !strings.HasSuffix(str, parts[len(parts)-1]) {
		return false
	}

	currentPos := len(parts[0])
	for i := 1; i < len(parts)-1; i++ {
		part := parts[i]
		if part == "" {
			continue
		}

		index := strings.Index(str[currentPos:], part)
		if index == -1 {
			return false
		}
		currentPos += index + len(part)
	}

	return true
}

func parseTokenClaims(tokenString, key string) (jwt.MapClaims, error) {
	if tokenString == "" {
		return nil, ErrEmptyToken
	}
	if key == "" {
		return nil, jwt.ErrInvalidKey
	}

	parsed, err := jwt.Parse(
		tokenString,
		func(token *jwt.Token) (any, error) {
			if token.Method == nil || token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}
			return []byte(key), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}

	if !parsed.Valid {
		return nil, jwt.ErrSignatureInvalid
	}

	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrInvalidTokenClaims
	}

	return claims, nil
}

// ParseIdentity 使用指定的密钥 key 解析 token，解析成功返回身份标识，否则报错.
func ParseIdentity(tokenString string, key string) (string, error) {
	claims, err := parseTokenClaims(tokenString, key)
	if err != nil {
		return "", err
	}

	return extractIdentity(claims)
}

// extractIdentity 从 claims 中提取身份信息
func extractIdentity(claims jwt.MapClaims) (string, error) {
	cfg := snapshotConfig()
	if cfg.identityKey == "" {
		return "", nil
	}

	value, exists := claims[cfg.identityKey]
	if !exists {
		return "", ErrMissingIdentityKey
	}

	identity, ok := value.(string)
	if !ok || identity == "" {
		return "", ErrInvalidIdentityKey
	}

	return identity, nil
}

// ParseRequest 从请求头中获取令牌并解析身份.
func ParseRequest(ctx context.Context) (string, error) {
	if shouldSkipRequestPath(ctx) {
		return "", nil
	}

	tokenStr, err := extractTokenFromRequest(ctx)
	if err != nil {
		return "", err
	}

	return ParseIdentity(tokenStr, snapshotConfig().key)
}

// shouldSkipRequestPath 检查请求路径是否应该跳过认证
func shouldSkipRequestPath(ctx context.Context) bool {
	switch typed := ctx.(type) {
	case *gin.Context:
		if typed == nil || typed.Request == nil || typed.Request.URL == nil {
			return false
		}
		return shouldSkipPath(typed.Request.URL.Path)
	default:
		return false
	}
}

// ParseRequestIgnoreSkip 强制解析请求，忽略跳过路径设置
func ParseRequestIgnoreSkip(ctx context.Context) (string, error) {
	tokenStr, err := extractTokenFromRequest(ctx)
	if err != nil {
		return "", err
	}

	return ParseIdentity(tokenStr, snapshotConfig().key)
}

// extractTokenFromRequest 从不同类型的请求上下文中提取 token
func extractTokenFromRequest(ctx context.Context) (string, error) {
	switch typed := ctx.(type) {
	case *gin.Context:
		return extractTokenFromGin(typed)
	default:
		return extractTokenFromGRPC(ctx)
	}
}

// extractTokenFromGin 从 Gin Context 中提取 token
func extractTokenFromGin(c *gin.Context) (string, error) {
	if c == nil || c.Request == nil {
		return "", ErrEmptyAuthHeader
	}
	header := c.Request.Header.Get("Authorization")
	if header == "" {
		return "", ErrEmptyAuthHeader
	}

	return parseAuthorizationHeader(header)
}

// extractTokenFromGRPC 从 gRPC Context 中提取 token
func extractTokenFromGRPC(ctx context.Context) (string, error) {
	tok, err := auth.AuthFromMD(ctx, "Bearer")
	if err != nil {
		return "", status.Errorf(codes.Unauthenticated, "invalid auth token: %v", err)
	}
	if strings.TrimSpace(tok) == "" {
		return "", ErrEmptyToken
	}
	return tok, nil
}

// parseAuthorizationHeader 严格解析 Authorization: Bearer <token> 头部.
func parseAuthorizationHeader(header string) (string, error) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", ErrMalformedAuthHeader
	}
	if parts[1] == "" {
		return "", ErrEmptyToken
	}
	return parts[1], nil
}

// Sign 使用配置的密钥签发 token，token 的 claims 中会存放传入的身份值.
func Sign(identityValue string) (string, time.Time, error) {
	cfg := snapshotConfig()
	if cfg.key == "" {
		return "", time.Time{}, jwt.ErrInvalidKey
	}

	now := time.Now()
	expireAt := now.Add(cfg.expiration)

	claims := jwt.MapClaims{
		"nbf": now.Unix(),
		"iat": now.Unix(),
		"exp": expireAt.Unix(),
	}

	if cfg.identityKey != "" && identityValue != "" {
		claims[cfg.identityKey] = identityValue
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := tok.SignedString([]byte(cfg.key))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, expireAt, nil
}

// SignWithClaims 使用自定义 claims 签发 token
func SignWithClaims(customClaims jwt.MapClaims) (string, time.Time, error) {
	cfg := snapshotConfig()
	if cfg.key == "" {
		return "", time.Time{}, jwt.ErrInvalidKey
	}

	now := time.Now()
	expireAt := now.Add(cfg.expiration)

	claims := make(jwt.MapClaims, len(customClaims)+3)
	for k, v := range customClaims {
		claims[k] = v
	}

	if _, exists := claims["nbf"]; !exists {
		claims["nbf"] = now.Unix()
	}
	if _, exists := claims["iat"]; !exists {
		claims["iat"] = now.Unix()
	}
	if _, exists := claims["exp"]; !exists {
		claims["exp"] = expireAt.Unix()
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := tok.SignedString([]byte(cfg.key))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, expireAt, nil
}

// Parse 验证 token 字符串的有效性（不解析身份信息）
func Parse(tokenString string) error {
	_, err := parseTokenClaims(tokenString, snapshotConfig().key)
	return err
}

// GetClaims 获取 token 中的所有 claims
func GetClaims(tokenString string) (jwt.MapClaims, error) {
	return parseTokenClaims(tokenString, snapshotConfig().key)
}

// GetConfig 获取当前配置（用于调试和测试）
func GetConfig() Config {
	return snapshotConfig()
}

// IsIdentityRequired 检查是否需要身份验证
func IsIdentityRequired() bool {
	return snapshotConfig().identityKey != ""
}

// GetExpiration 获取当前配置的过期时间
func GetExpiration() time.Duration {
	return snapshotConfig().expiration
}

// GetSkipPaths 获取跳过认证的路径列表
func GetSkipPaths() []string {
	return snapshotConfig().skipPaths
}

// IsPathSkipped 检查指定路径是否被跳过认证
func IsPathSkipped(path string) bool {
	return shouldSkipPath(path)
}

// ParseWithKey 使用自定义密钥解析 token
func ParseWithKey(tokenString, key string) (jwt.MapClaims, error) {
	return parseTokenClaims(tokenString, key)
}
