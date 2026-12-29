package main

import (
	"testing"
)

func TestParsePositiveIntEnv(t *testing.T) {
	t.Setenv("TEST_MEM_POS", "256")
	if v, ok := parsePositiveIntEnv("TEST_MEM_POS"); !ok || v != 256 {
		t.Fatalf("got (%d, %v), want (256, true)", v, ok)
	}

	t.Setenv("TEST_MEM_ZERO", "0")
	if _, ok := parsePositiveIntEnv("TEST_MEM_ZERO"); ok {
		t.Fatal("expected 0 to be ignored")
	}

	t.Setenv("TEST_MEM_NEG", "-10")
	if _, ok := parsePositiveIntEnv("TEST_MEM_NEG"); ok {
		t.Fatal("expected negative value to be ignored")
	}

	t.Setenv("TEST_MEM_BAD", "abc")
	if _, ok := parsePositiveIntEnv("TEST_MEM_BAD"); ok {
		t.Fatal("expected non-integer value to be ignored")
	}
}
