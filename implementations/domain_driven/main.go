package main

import (
	"bufio"
	"encoding/json"
	"log"
	"orders/internal/commerce"
	"os"
)

func main() {
	desk := commerce.Open()
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var cmd commerce.Command
		if json.Unmarshal(scanner.Bytes(), &cmd) != nil {
			cmd = commerce.Command{Op: "account"}
		}
		if err := encoder.Encode(desk.Receive(cmd)); err != nil {
			log.Fatal(err)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}
}
