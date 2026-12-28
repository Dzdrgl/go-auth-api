package common

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestJWT(t *testing.T) {
	maker := &JWTMaker{Secret: []byte("test-secret-test-secret-test-secret"), Issuer: "iss", Audience: "aud"}
	valid, _, err := maker.GenerateAccess("user", "session", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := maker.Parse(valid)
	if err != nil || claims.UserID != "user" || claims.SessionID != "session" || claims.ID == "" {
		t.Fatalf("claims = %+v, err = %v", claims, err)
	}

	expired, _, _ := maker.GenerateAccess("user", "session", -time.Minute)
	other := &JWTMaker{Secret: []byte("another-secret-another-secret-12345"), Issuer: "iss", Audience: "aud"}
	forged, _, _ := other.GenerateAccess("user", "session", time.Minute)
	wrongAudience, _, _ := (&JWTMaker{Secret: maker.Secret, Issuer: "iss", Audience: "x"}).GenerateAccess("user", "session", time.Minute)
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)

	for name, token := range map[string]string{
		"expired": expired, "wrong secret": forged, "wrong audience": wrongAudience, "alg none": unsigned, "garbage": "abc",
	} {
		if _, err := maker.Parse(token); err == nil {
			t.Errorf("%s token was accepted", name)
		}
	}
}
