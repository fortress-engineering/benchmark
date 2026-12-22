package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

func sum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// A trusted offline exporter freezes both the legacy input and the included
// tax certificate. Retail has no sales-tax field. Zero must be explicit.
type cut struct {
	Home, Arm, Build  string
	ID, Customer, SKU string
	Units, Total      int
	Tax               *int
	Journal           []json.RawMessage
}

type order struct {
	Customer, SKU string
	Units, Total  int
	Status        string
}

type reply struct {
	Code  string
	State struct {
		Orders     map[string]order
		Warranties map[string]struct{ Order, Status string }
	}
}

var identifier = regexp.MustCompile("^[A-Za-z0-9]{1,24}$")

func (c cut) verify(r reply) (order, error) {
	o, ok := r.State.Orders[c.ID]
	if !ok || o != (order{c.Customer, c.SKU, c.Units, c.Total, "shipped"}) {
		return order{}, fmt.Errorf("shipment mismatch")
	}
	if !identifier.MatchString(c.ID) || !identifier.MatchString(o.SKU) ||
		o.Customer == "" || o.Units < 1 || o.Units > 10000 || o.Total < 1 || o.Total > 10000000000 ||
		c.Tax == nil || *c.Tax < 0 || *c.Tax > o.Total {
		return order{}, fmt.Errorf("invalid certificate")
	}
	for _, w := range r.State.Warranties {
		if w.Order == c.ID && w.Status != "void" {
			return order{}, fmt.Errorf("legacy warranty")
		}
	}
	return o, nil
}

func (c cut) match(base string) error {
	raw, err := os.ReadFile(filepath.Join(base, "build.json"))
	var record struct{ Products map[string]string }
	if err != nil || filepath.Base(base) != c.Arm || sum(raw) != c.Build || json.Unmarshal(raw, &record) != nil {
		return fmt.Errorf("unmatched build")
	}
	for _, name := range []string{"orders.exe", "network.exe"} {
		data, err := os.ReadFile(filepath.Join(base, name))
		if err != nil || sum(data) != record.Products[name] {
			return fmt.Errorf("unmatched product %s", name)
		}
	}
	return nil
}

func (c cut) replay(binary string) (order, string, error) {
	if len(c.Journal) == 0 || len(c.Journal) > 10000 {
		return order{}, "", fmt.Errorf("invalid journal length")
	}
	var input bytes.Buffer
	for _, command := range c.Journal {
		var line bytes.Buffer
		if err := json.Compact(&line, command); err != nil || line.Len() > 4096 || line.Bytes()[0] != '{' {
			return order{}, "", fmt.Errorf("invalid journal row")
		}
		input.Write(line.Bytes())
		input.WriteByte('\n')
	}
	// Stream all replies. Prior projections can grow with every command.
	process := exec.Command(binary)
	process.Stdin = &input
	stream, err := process.StdoutPipe()
	if err != nil {
		return order{}, "", err
	}
	if err := process.Start(); err != nil {
		return order{}, "", err
	}
	defer func() {
		if process.ProcessState == nil {
			process.Process.Kill()
			process.Wait()
		}
	}()
	trace := sha256.New()
	decoder := json.NewDecoder(io.TeeReader(stream, trace))
	var last reply
	for i := range c.Journal {
		last = reply{}
		if err := decoder.Decode(&last); err != nil || last.Code != "ok" {
			return order{}, "", fmt.Errorf("rejected journal row %d (%s)", i+1, last.Code)
		}
	}
	if decoder.Decode(new(any)) != io.EOF {
		return order{}, "", fmt.Errorf("extra order output")
	}
	if err := process.Wait(); err != nil {
		return order{}, "", err
	}
	o, err := c.verify(last)
	return o, fmt.Sprintf("%x", trace.Sum(nil)), err
}
