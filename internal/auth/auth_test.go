package auth

import (
	"strings"
	"testing"
)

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

func TestPasswordTooLong(t *testing.T) {
	// Проверяем, что константа совпадает с настоящим пределом bcrypt.
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordLength)); err != nil {
		t.Errorf("password of max length: %v", err)
	}
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordLength+1)); err == nil {
		t.Error("password longer than max must be rejected by bcrypt")
	}
}

func TestToken(t *testing.T) {
	token, err := BuildToken(42, "test-secret")
	if err != nil {
		t.Fatal(err)
	}

	userID, err := ParseToken(token, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	if userID != 42 {
		t.Errorf("got user id %d, want 42", userID)
	}

	if _, err := ParseToken("not-a-token", "test-secret"); err == nil {
		t.Error("bad token was accepted")
	}

	// Токен, подписанный другим ключом, принимать нельзя.
	if _, err := ParseToken(token, "other-secret"); err == nil {
		t.Error("token signed with another secret was accepted")
	}
}
