package main

import (
	"bufio"
	"encoding/json"
	"log"
	"orders/internal/adapter"
	"orders/internal/usecase"
	"os"
)

func main() {
	app := usecase.Interactor{Gateway: adapter.New()}
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var cmd usecase.Command
		if json.Unmarshal(scanner.Bytes(), &cmd) != nil {
			cmd = usecase.Command{Op: "account"}
		}
		if err := app.Execute(cmd, adapter.JSON{Writer: encoder}); err != nil {
			log.Fatal(err)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}
}
