// Package wire provides only the common transport and opaque snapshot host.
package wire

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
)

type Command struct {
	Op, ID, Key           string
	Units, Total, Version int
}
type Bank func(verb, key string, amount int) string
type View struct {
	Code        string
	Period, Net int
	Remaining   map[string]int
	Closed      map[int]int
	Credits     map[string]Credit
}
type Credit struct {
	ID, Status                      string
	Units, Amount, Posted, Reversed int
}
type request struct {
	Command
	Cut string
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}

func save(data []byte) {
	f, err := os.CreateTemp(".", "next-")
	check(err)
	checkWrite := func() error {
		defer f.Close()
		if _, err := f.Write(data); err != nil {
			return err
		}
		return f.Sync()
	}
	check(checkWrite())
	check(os.Rename(f.Name(), "merchant"))
}

func Run(step func([]byte, Command, Bank) ([]byte, View)) {
	in := json.NewDecoder(bufio.NewReader(os.Stdin))
	out := json.NewEncoder(os.Stdout)
	bank := func(verb, key string, amount int) string {
		check(out.Encode(struct {
			Verb, Key string
			Amount    int
		}{verb, key, amount}))
		var answer string
		check(in.Decode(&answer))
		return answer
	}
	for {
		var r request
		e := in.Decode(&r)
		if e == io.EOF {
			return
		}
		check(e)
		state, e := os.ReadFile("merchant")
		if !errors.Is(e, os.ErrNotExist) {
			check(e)
		}
		next, v := step(state, r.Command, bank)
		if r.Cut == "before" {
			os.Exit(71)
		}
		save(next)
		if r.Cut == "after" {
			os.Exit(72)
		}
		check(out.Encode(v))
	}
}
