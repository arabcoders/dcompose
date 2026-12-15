package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/crypto/bcrypt"
)

func (s *Server) authenticated(r *http.Request) bool {
	config, _ := s.snapshot()
	if config.Auth.setupRequired() {
		return false
	}
	if headers := r.Header.Values("Authorization"); 0 < len(headers) {
		parts := strings.Fields(headers[0])
		if 1 != len(headers) || 2 != len(parts) || !strings.EqualFold(parts[0], "Bearer") || "" == config.Auth.apiKey {
			return false
		}
		return 1 == subtle.ConstantTimeCompare([]byte(parts[1]), []byte(config.Auth.apiKey))
	}
	_, ok := readSession(r, config.Auth)
	return ok
}

func readSession(r *http.Request, auth AuthConfig) (sessionClaims, bool) {
	cookie, err := r.Cookie("session")
	if nil != err || 32 != len(auth.sessionKey) {
		return sessionClaims{}, false
	}
	token, err := jwt.ParseSigned(cookie.Value, []jose.SignatureAlgorithm{jose.HS256})
	if nil != err {
		return sessionClaims{}, false
	}
	var claims sessionClaims
	if err := token.Claims([]byte(auth.sessionKey), &claims); nil != err {
		return sessionClaims{}, false
	}
	now := time.Now()
	// RFC 7519 requires the current time to be before exp. ValidateWithLeeway also accepts equality.
	if nil == claims.Expiry || !now.Before(claims.Expiry.Time()) || nil != claims.ValidateWithLeeway(jwt.Expected{Time: now}, 0) {
		return sessionClaims{}, false
	}
	return claims, hmac.Equal([]byte(claims.CredentialRevision), []byte(credentialRevision(auth)))
}

type signInInput struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	RememberMe bool   `json:"remember_me"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input signInInput
	if !decodeBody(w, r, &input, 16<<10) {
		return
	}
	// Pace bcrypt checks globally across login attempts.
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if time.Now().Before(s.loginNext) {
		w.Header().Set("Retry-After", "1")
		apiError(w, 429, "Wait one second before trying again.")
		return
	}
	s.loginNext = time.Now().Add(time.Second)
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	validPassword := nil == bcrypt.CompareHashAndPassword([]byte(s.config.Auth.passwordHash), []byte(input.Password))
	validUsername := 1 == subtle.ConstantTimeCompare([]byte(input.Username), []byte(s.config.Auth.Username))
	if !validPassword || !validUsername {
		apiError(w, 401, "Invalid username or password.")
		return
	}
	if !createSession(w, r, s.config.Auth, s.config.Global.SecureCookie, input.RememberMe) {
		return
	}
	jsonResponse(w, 200, map[string]bool{"authenticated": true})
}

type sessionClaims struct {
	jwt.Claims
	CredentialRevision string `json:"credential_revision"`
	BrowserOnly        bool   `json:"browser_only,omitempty"` // Older signed sessions used persistent cookies.
}

func credentialRevision(auth AuthConfig) string {
	revision := hmac.New(sha256.New, []byte(auth.sessionKey))
	_, _ = revision.Write([]byte("credentials\x00" + auth.Username + "\x00" + auth.passwordHash))
	return base64.RawURLEncoding.EncodeToString(revision.Sum(nil))
}

func sessionToken(auth AuthConfig, expires time.Time, browserOnly bool) (string, error) {
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.HS256, Key: []byte(auth.sessionKey)},
		(&jose.SignerOptions{}).WithType("JWT"),
	)
	if nil != err {
		return "", err
	}
	return jwt.Signed(signer).Claims(sessionClaims{
		Expiry:             jwt.NewNumericDate(expires),
		CredentialRevision: credentialRevision(auth),
		BrowserOnly:        browserOnly,
	}).Serialize()
}

func createSession(w http.ResponseWriter, r *http.Request, auth AuthConfig, secure, remember bool) bool {
	ttl := browserSessionTTL
	if remember {
		days := auth.RememberMeDays
		if 0 == days {
			days = defaultRememberMeDays
		}
		ttl = time.Duration(days) * browserSessionTTL
	}
	now := time.Now().Truncate(time.Second)
	return issueSession(w, r, auth, secure, !remember, now, now.Add(ttl))
}

func issueSession(w http.ResponseWriter, r *http.Request, auth AuthConfig, secure, browserOnly bool, now, expires time.Time) bool {
	if 32 != len(auth.sessionKey) {
		apiError(w, 500, "Could not sign you in. Try again.")
		return false
	}
	token, err := sessionToken(auth, expires, browserOnly)
	if nil != err {
		apiError(w, 500, "Could not sign you in. Try again.")
		return false
	}
	cookie := &http.Cookie{
		Name:     "session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure || nil != r.TLS,
		SameSite: http.SameSiteStrictMode,
	}
	if !browserOnly {
		cookie.Expires = expires
		cookie.MaxAge = -1
		if remaining := expires.Unix() - now.Unix(); 0 < remaining {
			cookie.MaxAge = int(remaining)
		}
	}
	http.SetCookie(w, cookie)
	return true
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	config, _ := s.snapshot()
	http.SetCookie(
		w,
		&http.Cookie{
			Name:     "session",
			Path:     "/",
			HttpOnly: true,
			Secure:   config.Global.SecureCookie || nil != r.TLS,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   -1,
		},
	)
	jsonResponse(w, 200, map[string]bool{"authenticated": false})
}
