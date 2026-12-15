// Command bis-isi-qco-licence-marking-compliance is a deadline tracker for the
// BIS licences a manufacturer already holds or has applied for.
//
// It is NOT a tool for working out whether a Quality Control Order applies to
// your goods, or which Indian Standard they have to be certified against. That
// mapping is published regulation spanning hundreds of orders, it changes, and
// an invented answer sends a factory to certify against the wrong standard. Ask
// BIS or the ministry that notified the order; then record their answer here and
// this tool will keep the dates.
//
// What it does keep: each licence with its CM/L number and the validity printed
// on it, the marking-fee date, the next factory sample for independent testing,
// and each product's laboratory reports with their expiry — and it fires
// escalating reminders before every one of those dates, naming the date, what
// the date was computed from, and whether that figure has been confirmed.
//
// Everything derived from an unconfirmed scheme figure is stamped DRAFT, and
// nothing clears the stamp except confirming the figure against the licence
// document or the current scheme.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes NO outbound network connection
// of any kind: no telemetry, no update check, and no link to any BIS system.
//
// Licence numbers and factory details are commercially sensitive. They stay in
// that one local file, written owner-only, and they never appear in this tool's
// log output or in the name of anything it exports.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./bis-isi-qco-licence-marking-compliance-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("bis-isi-qco-licence-marking-compliance: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("BIS / ISI licence and marking compliance tracker")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")
	out.Printf("  note      this tool does not determine which standard or Quality Control Order applies to your goods")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
