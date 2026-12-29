package handler

import "testing"

func TestIsValidOrderNumber(t *testing.T) {
	if !isValidOrderNumber("12345678903") {
		t.Error("valid number was rejected")
	}
	if isValidOrderNumber("12345678904") {
		t.Error("invalid number was accepted")
	}
	if isValidOrderNumber("12a45") {
		t.Error("number with a letter was accepted")
	}
}
