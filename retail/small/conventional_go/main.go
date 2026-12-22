// Orders processes one serial JSON command per line.
package main

import (
	"bufio"
	"encoding/json"
	"log"
	"orders/internal/shop"
	"os"
)

func main() {
	s := shop.New()
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		var c shop.Command
		code := "invalid"
		if json.Unmarshal(in.Bytes(), &c) == nil {
			code = s.Apply(c)
		}
		if err := out.Encode(struct {
			Code  string
			State *shop.Store
		}{code, s}); err != nil {
			log.Fatal(err)
		}
	}
	if err := in.Err(); err != nil {
		log.Fatal(err)
	}
}
