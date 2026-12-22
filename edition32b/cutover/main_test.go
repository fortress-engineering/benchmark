package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNoReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "intent")
	for i := 0; i < 2; i++ {
		if err := install(path, []byte("one")); err != nil {
			t.Fatal(err)
		}
	}
	if install(path, []byte("two")) == nil || same(path, []byte("one")) != nil {
		t.Fatal("lost immutability")
	}
	if s, err := os.Stat(path); err != nil || s.Size() != 3 {
		t.Fatal(s, err)
	}
}

func TestCertification(t *testing.T) {
	tax := 0
	c := cut{ID: "Order", Customer: "a", SKU: "Item", Units: 1, Total: 10, Tax: &tax}
	var r reply
	r.State.Orders = map[string]order{"Order": {"a", "Item", 1, 10, "shipped"}}
	if _, err := c.verify(r); err != nil {
		t.Fatal(err)
	}
	for _, tax = range []int{-1, 11} {
		if _, err := c.verify(r); err == nil {
			t.Fatal("tax range")
		}
	}
	c.Tax = nil
	if _, err := c.verify(r); err == nil {
		t.Fatal("implicit tax")
	}
}

func TestCompetingImporters(t *testing.T) {
	dir := t.TempDir()
	done := make(chan error, 12)
	for i := 0; i < cap(done); i++ {
		go func() {
			lock, err := admit(filepath.Join(dir, "lock"))
			if err == nil {
				err = install(filepath.Join(dir, "intent"), []byte("sealed"))
				lock.Close()
			}
			done <- err
		}()
	}
	for i := 0; i < cap(done); i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}
