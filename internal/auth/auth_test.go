package auth

import "testing"

func TestPassword(t *testing.T) {
	hash, err := HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	if !CheckPassword(hash, "secret") {
		t.Error("correct password was rejected")
	}
	if CheckPassword(hash, "wrong") {
		t.Error("wrong password was accepted")
	}
}

func TestToken(t *testing.T) {
	token, err := BuildToken(42)
	if err != nil {
		t.Fatal(err)
	}

	userID, err := ParseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if userID != 42 {
		t.Errorf("got user id %d, want 42", userID)
	}

	if _, err := ParseToken("not-a-token"); err == nil {
		t.Error("bad token was accepted")
	}
}
