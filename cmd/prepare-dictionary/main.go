// Command prepare-dictionary builds the local word index for OpenRead releases.
package main

import (
	"fmt"
	"log"
	"os"

	"openread/internal/db"
	"openread/internal/ecdict"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: prepare-dictionary <upstream.sqlite> <output.db>")
	}
	if err := prepare(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func prepare(source, destination string) error {
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create dictionary: %w", err)
	}
	file.Close()
	success := false
	defer func() {
		if !success {
			os.Remove(destination)
		}
	}()
	conn, err := db.Open(destination)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := ecdict.Import(conn, source); err != nil {
		return err
	}
	if err := conn.Close(); err != nil {
		return err
	}
	prepared, err := ecdict.OpenPrepared(destination)
	if err != nil {
		return err
	}
	prepared.Close()
	success = true
	return nil
}
