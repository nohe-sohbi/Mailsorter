package api

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Login compares against this hash for an address with no account, so that
// answer costs what a real one costs. A cheaper hash would bring back the
// timing difference it exists to remove.
func TestUnknownAccountHashCostsWhatARealOneCosts(t *testing.T) {
	cost, err := bcrypt.Cost(unknownAccountHash())
	if err != nil {
		t.Fatalf("bcrypt.Cost(unknownAccountHash()) error = %v", err)
	}
	if cost != bcrypt.DefaultCost {
		t.Errorf("bcrypt.Cost(unknownAccountHash()) = %d, want %d, the cost Register uses", cost, bcrypt.DefaultCost)
	}
}

// The Message-ID is logged by every relay: it must not be cut from the token.
func TestMessageIDPartIsDrawnApart(t *testing.T) {
	a, b := messageIDPart(), messageIDPart()
	if a == "" || a == b {
		t.Errorf("messageIDPart() = %q then %q, want two different non-empty values", a, b)
	}
}
