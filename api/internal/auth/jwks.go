package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Verifier struct {
	jwksURL string
	client  *http.Client
	mu      sync.Mutex
	keys    map[string]any
	fetched time.Time
}

func NewVerifier(jwksURL string) *Verifier {
	return &Verifier{
		jwksURL: jwksURL,
		client:  &http.Client{Timeout: 10 * time.Second},
		keys:    map[string]any{},
	}
}

func (v *Verifier) Verify(ctx context.Context, bearer string) (string, error) {
	tokenStr := strings.TrimSpace(strings.TrimPrefix(bearer, "Bearer "))
	if tokenStr == "" {
		return "", errors.New("missing token")
	}
	claims := jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return v.keyFor(ctx, kid, t.Method.Alg())
	}, jwt.WithValidMethods([]string{"RS256", "ES256"}), jwt.WithExpirationRequired())
	if err != nil {
		return "", err
	}
	if claims.Subject == "" {
		return "", errors.New("missing subject")
	}
	return claims.Subject, nil
}

func (v *Verifier) keyFor(ctx context.Context, kid string, alg string) (any, error) {
	v.mu.Lock()
	if key, ok := v.keys[kid]; ok && time.Since(v.fetched) < 10*time.Minute {
		v.mu.Unlock()
		return key, nil
	}
	v.mu.Unlock()
	if err := v.refresh(ctx); err != nil {
		v.mu.Lock()
		key, ok := v.keys[kid]
		v.mu.Unlock()
		if ok {
			return key, nil
		}
		return nil, err
	}
	v.mu.Lock()
	key, ok := v.keys[kid]
	v.mu.Unlock()
	if !ok {
		return nil, errors.New("unknown signing key")
	}
	_ = alg
	return key, nil
}

func (v *Verifier) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return err
	}
	res, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("jwks fetch failed")
	}
	var doc struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return err
	}
	keys := map[string]any{}
	for _, k := range doc.Keys {
		kid, _ := k["kid"].(string)
		key, err := parseJWK(k)
		if err != nil || kid == "" {
			continue
		}
		keys[kid] = key
	}
	if len(keys) == 0 {
		return errors.New("no jwks keys")
	}
	v.mu.Lock()
	v.keys = keys
	v.fetched = time.Now()
	v.mu.Unlock()
	return nil
}

func parseJWK(k map[string]any) (any, error) {
	kty, _ := k["kty"].(string)
	switch kty {
	case "RSA":
		n, err := b64url(k["n"])
		if err != nil {
			return nil, err
		}
		e, err := b64url(k["e"])
		if err != nil {
			return nil, err
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
	case "EC":
		crv, _ := k["crv"].(string)
		var curve elliptic.Curve
		switch crv {
		case "P-256":
			curve = elliptic.P256()
		default:
			return nil, errors.New("unsupported curve")
		}
		x, err := b64url(k["x"])
		if err != nil {
			return nil, err
		}
		y, err := b64url(k["y"])
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{Curve: curve, X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}, nil
	default:
		return nil, errors.New("unsupported key type")
	}
}

func b64url(v any) ([]byte, error) {
	s, _ := v.(string)
	if s == "" {
		return nil, errors.New("missing jwk value")
	}
	return base64.RawURLEncoding.DecodeString(s)
}
