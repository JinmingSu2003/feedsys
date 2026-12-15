package main

import (
	"feedsys/internal/app"
	"flag"
	"log"
)

func main() {
	initDB := flag.Bool("init-db", false, "initialize the account, video, like, outbox, history, comment and follow tables")
	flag.Parse()

	if err := app.Run(*initDB); err != nil {
		log.Fatal(err)
	}
}
