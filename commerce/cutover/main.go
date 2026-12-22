// Command cutover transfers one sealed legacy store to one private merchant.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Publish a complete synced inode without overwriting even a racing claim.
func install(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = publish(f.Name(), name); err == nil {
		return nil
	}
	if !errors.Is(err, os.ErrExist) {
		return err
	}
	return same(name, data)
}

func same(name string, data []byte) error {
	prior, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if !bytes.Equal(prior, data) {
		return fmt.Errorf("custody conflict %s", name)
	}
	return nil
}

type message struct {
	Service, Op, ID, SKU, Cut string
	Units, Amount, Tax        int
}
type result struct {
	Code string
	Rows map[string]string
}

func invoke(binary string, command message) (result, error) {
	body, err := json.Marshal(command)
	if err != nil {
		return result{}, err
	}
	cmd := exec.Command(binary)
	cmd.Stdin = bytes.NewReader(append(body, '\n'))
	raw, err := cmd.Output()
	if err != nil {
		return result{}, fmt.Errorf("merchant %w", err)
	}
	var r result
	err = json.Unmarshal(raw, &r)
	return r, err
}

func checkProjection(binary string, m message, fresh bool) error {
	r, err := invoke(binary, message{Service: "merchant", Op: "entitlement", ID: m.ID})
	if err != nil {
		return err
	}
	row := strings.Split(r.Rows[m.ID], ":")
	if r.Code != "ok" || len(r.Rows) != 1 || len(row) != 5 || row[0] != m.SKU ||
		row[1] != strconv.Itoa(m.Units) || row[3] != strconv.Itoa(m.Amount) || row[4] != strconv.Itoa(m.Tax) {
		return fmt.Errorf("entitlement mismatch")
	}
	remaining, err := strconv.Atoi(row[2])
	if err != nil || remaining < 0 || remaining > m.Units || fresh && remaining != m.Units {
		return fmt.Errorf("remaining mismatch")
	}
	return nil
}

func apply(binary string, m message, proof []byte, fault string) error {
	// Keep concurrent importers from reading a just-installed file
	// while Windows still holds its rename handle. This admission lock
	// is separate from the application's transaction lock.
	lock, err := admit("custody.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	const intent = "custody.json"
	const done = "applied.sha256"
	receipt := []byte(sum(proof))
	if err := same(intent, proof); errors.Is(err, os.ErrNotExist) {
		// Pre-existing merchant data cannot establish provenance on its own.
		for _, name := range []string{"merchant.json", done} {
			if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
				if err := same(intent, proof); err != nil {
					return fmt.Errorf("unowned destination")
				}
			}
		}
		if err := install(intent, proof); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if err := same(done, receipt); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return checkProjection(binary, m, false)
	}
	// A process may die after network commits but before this marker.
	// The application arbitrates concurrent sends via its unique order ID.
	m.Cut = fault
	r, err := invoke(binary, m)
	if err != nil {
		return err
	}
	if (r.Code != "ok" && r.Code != "duplicate") || r.Rows != nil {
		return fmt.Errorf("merchant refused order: %s", r.Code)
	}
	if err := checkProjection(binary, m, true); err != nil {
		return err
	}
	return install(done, receipt)
}

func run(args []string) error {
	if len(args) != 4 {
		return fmt.Errorf("usage: cutover BUILD_ARM CERTIFICATE SHA256 CUT")
	}
	switch args[3] {
	case "", "before", "prepared", "after":
	default:
		return fmt.Errorf("unknown interruption")
	}
	raw, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	if sum(raw) != args[2] {
		return fmt.Errorf("unsealed certificate")
	}
	var c cut
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	home, err := os.Getwd()
	if err != nil || c.Home != home {
		return fmt.Errorf("wrong destination")
	}
	base, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if err := c.match(base); err != nil {
		return err
	}
	o, transcript, err := c.replay(filepath.Join(base, "orders.exe"))
	if err != nil {
		return err
	}
	m := message{Service: "merchant", Op: "order", ID: c.ID, SKU: o.SKU, Units: o.Units, Amount: o.Total, Tax: *c.Tax}
	proof, err := json.Marshal(struct {
		Certificate      cut
		Seal, Transcript string
		Request          message
	}{c, args[2], transcript, m})
	if err != nil {
		return err
	}
	if err := apply(filepath.Join(base, "network.exe"), m, proof, args[3]); err != nil {
		return err
	}
	fmt.Println(sum(proof))
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
