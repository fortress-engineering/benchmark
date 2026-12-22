package main

import (
	"bufio"
	"encoding/json"
	"log"
	"orders/internal/core"
	"orders/internal/memory"
	"orders/internal/stream"
	"os"
)

func main() {
	var port core.Commands = core.New(memory.New())
	adapter := stream.Adapter{Target: port}
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var cmd core.Command
		if json.Unmarshal(scanner.Bytes(), &cmd) != nil {
			cmd = core.Command{Op: "account"}
		}
		if err := adapter.Dispatch(cmd, encoder); err != nil {
			log.Fatal(err)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}
}
