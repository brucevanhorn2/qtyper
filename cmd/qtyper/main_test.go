package main

import "testing"

func TestResolveTargetReturnsGivenTargetWithoutPrompting(t *testing.T) {
	got, err := resolveTarget("main:0.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "main:0.1" {
		t.Fatalf("got %q, want %q", got, "main:0.1")
	}
}
