package main

import "testing"

// Task 02 regression cover: only numeric loopback literals may bind.
func TestValidateLoopbackAddr(t *testing.T) {
	valid := []string{"127.0.0.1:8787", "127.0.0.2:9000", "[::1]:8787"}
	for _, a := range valid {
		if err := validateLoopbackAddr(a); err != nil {
			t.Errorf("addr %q: want valid, got %v", a, err)
		}
	}
	invalid := []string{
		"", ":8787", "0.0.0.0:8787", "[::]:8787",
		"localhost:8787", "example.com:8787",
		"192.168.1.5:8787", "10.0.0.1:8787",
		"127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:http", "127.0.0.1",
	}
	for _, a := range invalid {
		if err := validateLoopbackAddr(a); err == nil {
			t.Errorf("addr %q: want rejection, got nil", a)
		}
	}
}

func TestResolveCSRFTokenRandomPerRun(t *testing.T) {
	noEnv := func(string) string { return "" }
	a, err := resolveCSRFToken(noEnv)
	if err != nil {
		t.Fatal(err)
	}
	b, err := resolveCSRFToken(noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two random tokens must differ")
	}
	if len(a) != 64 {
		t.Fatalf("token len=%d want 64 hex chars (32 bytes)", len(a))
	}
	if a == "local-ui" {
		t.Fatal("predictable legacy default must not return")
	}
	pinned := func(k string) string {
		if k == "MARKETDATA_CSRF" {
			return "operator-pinned"
		}
		return ""
	}
	got, err := resolveCSRFToken(pinned)
	if err != nil || got != "operator-pinned" {
		t.Fatalf("pinned token: got=%q err=%v", got, err)
	}
}
