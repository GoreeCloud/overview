package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/GoreeCloud/overview/internal/collect"
	"github.com/GoreeCloud/overview/internal/connector/assurancefile"
	"github.com/GoreeCloud/overview/internal/connector/github"
	"github.com/GoreeCloud/overview/internal/connector/servertools"
	"github.com/GoreeCloud/overview/internal/demo"
	"github.com/GoreeCloud/overview/internal/history"
	"github.com/GoreeCloud/overview/internal/observation"
	"github.com/GoreeCloud/overview/internal/web"
)

type options struct {
	port       int
	sample     bool
	data       string
	connectors []observation.Connector
}

func parseServe(args []string, now time.Time) (options, error) {
	var o options
	var owner, file, pin, servers string
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.IntVar(&o.port, "port", 8790, "")
	f.BoolVar(&o.sample, "sample", false, "")
	f.StringVar(&o.data, "data", "", "")
	f.StringVar(&owner, "github", "", "")
	f.StringVar(&servers, "servers", "", "")
	f.StringVar(&file, "assurance", "", "")
	f.StringVar(&pin, "assurance-sha256", "", "")
	if err := f.Parse(args); err != nil {
		return o, err
	}
	if f.NArg() != 0 || o.port < 1 || o.port > 65535 {
		return o, errors.New("unexpected argument or port")
	}
	if (file == "") != (pin == "") {
		return o, errors.New("--assurance and --assurance-sha256 must be used together")
	}
	if o.sample {
		// Invented and real data must never share a screen.
		if owner != "" || file != "" || servers != "" {
			return o, errors.New("--sample cannot be combined with a real source")
		}
		if o.data != "" {
			return o, errors.New("--sample cannot be saved with --data")
		}
		o.connectors = demo.Sources(now.UTC())
		return o, nil
	}
	if owner != "" {
		c, err := github.New(owner)
		if err != nil {
			return o, err
		}
		o.connectors = append(o.connectors, c)
	}
	if servers != "" {
		o.connectors = append(o.connectors, servertools.New(servers))
	}
	if file != "" {
		o.connectors = append(o.connectors, assurancefile.New(file, pin))
	}
	return o, nil
}

func serve(args []string, out io.Writer) error {
	o, err := parseServe(args, time.Now())
	if err != nil {
		return err
	}
	var store *history.Store
	if o.data != "" {
		if store, err = history.Open(o.data); err != nil {
			return err
		}
		defer store.Close()
	}
	hub, err := collect.New(time.Now, store, o.connectors...)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	port := strconv.Itoa(o.port)
	// The address is fixed: there is no sign-in yet, so no other computer may connect.
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           web.Handler(hub.View, o.sample, "127.0.0.1:"+port, "localhost:"+port),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10,
	}
	collected := make(chan struct{})
	go func() { hub.Run(ctx); close(collected) }()
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(end)
	}()
	fmt.Fprintf(out, "Overview is at http://localhost:%s (this computer only). Press Ctrl+C to stop.\n", port)
	err = server.Serve(listener)
	stop()
	<-collected // Let a save finish before the folder is released.
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
