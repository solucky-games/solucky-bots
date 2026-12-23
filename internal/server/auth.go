package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gagliardetto/solana-go"
	"github.com/gin-gonic/gin"
)

const (
	cookie = "cats_session"
	// A session lasts 30 days, and a text to sign 10 minutes.
	sessionDays = 30
	signWithin  = 10 * 60
	// maxLogins keeps the texts waiting to be signed in memory within bounds.
	maxLogins = 10_000
)

// logins are the texts waiting for a wallet's signature, one per address.
type logins struct {
	mu      sync.Mutex
	pending map[string]login
}

type login struct {
	message string
	expires int64
}

// who notes whose session a request carries, if any.
func (s *Server) who(c *gin.Context) {
	token, err := c.Cookie(cookie)
	if err != nil || len(token) > 64 {
		return
	}
	sum := sha256.Sum256([]byte(token))
	address, err := s.store.Session(c.Request.Context(), sum[:], time.Now().Unix())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Set("address", address)
}

// visitor is the wallet signed in, or nothing.
func visitor(c *gin.Context) string { return c.GetString("address") }

// signedIn is the wallet signed in. Without one, the request is refused.
func (s *Server) signedIn(c *gin.Context) string {
	address := visitor(c)
	if address == "" {
		refuse(c, http.StatusUnauthorized, "Sign in with your wallet first.")
	}
	return address
}

// site is the address the visitor sees, which the wallet shows them.
func (s *Server) site(c *gin.Context) *url.URL {
	if u, err := url.Parse(s.opts.PublicURL); err == nil && s.opts.PublicURL != "" {
		return u
	}
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return &url.URL{Scheme: scheme, Host: c.Request.Host}
}

// postNonce writes the text a wallet signs to sign in, in the Sign In With
// Solana format, which wallets show as a sign-in. The same address gets the
// same text while it is fresh.
func (s *Server) postNonce(c *gin.Context) {
	if !s.limits.allow("sign-in "+c.ClientIP(), 6*time.Second, 20) {
		refuse(c, http.StatusTooManyRequests, "Too many sign-ins from your network. Try again in a minute.")
		return
	}
	var body struct {
		Address string `json:"address"`
	}
	if !read(c, &body) {
		return
	}
	if _, err := solana.PublicKeyFromBase58(body.Address); err != nil {
		refuse(c, http.StatusBadRequest, "That is not a Solana address.")
		return
	}
	now := time.Now()
	l := &s.logins
	l.mu.Lock()
	defer l.mu.Unlock()
	if old, ok := l.pending[body.Address]; ok && old.expires > now.Unix()+60 {
		c.JSON(http.StatusOK, gin.H{"message": old.message})
		return
	}
	if len(l.pending) >= maxLogins {
		for address, old := range l.pending {
			if old.expires <= now.Unix() {
				delete(l.pending, address)
			}
		}
		if len(l.pending) >= maxLogins {
			refuse(c, http.StatusServiceUnavailable, "Too many people are signing in. Try again in a minute.")
			return
		}
	}
	site := s.site(c)
	message := fmt.Sprintf(`%s wants you to sign in with your Solana account:
%s

Sign in to Solucky Cats. I am 18 or older, and I know the cats play with test SOL on Solana devnet.

URI: %s
Version: 1
Chain ID: devnet
Nonce: %s
Issued At: %s
Expiration Time: %s`, site.Host, body.Address, site.Scheme+"://"+site.Host, rand.Text(),
		now.UTC().Format(time.RFC3339), now.Add(signWithin*time.Second).UTC().Format(time.RFC3339))
	l.pending[body.Address] = login{message, now.Unix() + signWithin}
	c.JSON(http.StatusOK, gin.H{"message": message})
}

// postSession checks a wallet's signature of its text, and starts a session.
func (s *Server) postSession(c *gin.Context) {
	if !s.limits.allow("sign-in "+c.ClientIP(), 6*time.Second, 20) {
		refuse(c, http.StatusTooManyRequests, "Too many sign-ins from your network. Try again in a minute.")
		return
	}
	var body struct {
		Address   string `json:"address"`
		Signature string `json:"signature"`
	}
	if !read(c, &body) {
		return
	}
	key, err := solana.PublicKeyFromBase58(body.Address)
	signature, bad := base64.StdEncoding.DecodeString(body.Signature)
	if err != nil || bad != nil || len(signature) != ed25519.SignatureSize {
		refuse(c, http.StatusBadRequest, "That is not a signature from a Solana wallet.")
		return
	}
	now := time.Now().Unix()
	s.logins.mu.Lock()
	l, ok := s.logins.pending[body.Address]
	valid := ok && l.expires > now && ed25519.Verify(key[:], []byte(l.message), signature)
	if valid { // Each text signs in once.
		delete(s.logins.pending, body.Address)
	}
	s.logins.mu.Unlock()
	if !valid {
		refuse(c, http.StatusUnauthorized, "That signature does not match. Try signing in again.")
		return
	}
	token := rand.Text() + rand.Text() // 260 random bits.
	sum := sha256.Sum256([]byte(token))
	if err := s.store.SaveSession(c.Request.Context(), sum[:], body.Address, now, now+sessionDays*day); err != nil {
		s.fail(c, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: cookie, Value: token, Path: "/", MaxAge: sessionDays * day, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: s.site(c).Scheme == "https",
	})
	c.Set("address", body.Address)
	s.getSession(c)
}

// getSession says who is signed in, and what they may still do today.
func (s *Server) getSession(c *gin.Context) {
	address := visitor(c)
	if address == "" {
		c.JSON(http.StatusOK, nil)
		return
	}
	ctx, now := c.Request.Context(), s.farm.Now()
	cats, _, err := s.store.CountCats(ctx, address, now)
	if err != nil {
		s.fail(c, err)
		return
	}
	own, all, err := s.store.Starters(ctx, address, now)
	if err != nil {
		s.fail(c, err)
		return
	}
	read, allRead, err := s.store.Texts(ctx, address, now-now%day)
	if err != nil {
		s.fail(c, err)
		return
	}
	texts := 0
	if s.writer != nil {
		texts = max(0, min(ownTexts-read, allTexts-allRead))
	}
	c.JSON(http.StatusOK, gin.H{
		"address": address, "cats": cats, "starter": own < ownStarters && all < allStarters && s.farm.CanGive(), "texts": texts,
	})
}

func (s *Server) deleteSession(c *gin.Context) {
	if token, err := c.Cookie(cookie); err == nil {
		sum := sha256.Sum256([]byte(token))
		if err := s.store.EndSession(c.Request.Context(), sum[:]); err != nil {
			s.fail(c, err)
			return
		}
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: cookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	c.Status(http.StatusNoContent)
}
