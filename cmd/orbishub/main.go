package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/orbishub/orbishub/internal/acme"
	"github.com/orbishub/orbishub/internal/agent"
	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/hub"
	"github.com/orbishub/orbishub/internal/tuning"
	"github.com/orbishub/orbishub/internal/updater"
	"github.com/orbishub/orbishub/internal/version"
	"github.com/orbishub/orbishub/web"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func main() {
	if e := run(); e != nil {
		log.Fatal(e)
	}
	if updater.RestartNeeded() {
		os.Exit(updater.RestartExitCode)
	}
}
func run() error {
	if len(os.Args) < 2 {
		return errors.New("usage: orbishub hub|agent|version|tuning-helper")
	}
	if os.Args[1] == "-h" || os.Args[1] == "--help" || os.Args[1] == "help" {
		fmt.Println("usage: orbishub hub|agent|version|tuning-helper")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	args := os.Args[2:]
	switch os.Args[1] {
	case "acme-issue":
		return acme.ServeIssue(os.Stdin, os.Stdout)
	case "tuning-helper":
		return tuning.Serve(ctx, args)
	case "version":
		fmt.Printf("%s commit=%s built=%s\n", version.Version, version.Commit, version.BuildTime)
		return nil
	case "agent":
		cfg, e := config.LoadAgent(args)
		if e != nil {
			return e
		}
		sup := agent.NewMultiKernelSupervisor(cfg.DataDir)
		defer sup.Close()
		return (&agent.Client{Config: cfg, Supervisor: sup, Handler: sup.Handle, RuntimeStatus: sup.Status, OnRestart: stop}).Run(ctx)
	case "hub":
		cfg, e := config.LoadHub(args)
		if e != nil {
			return e
		}
		if e = os.MkdirAll(cfg.DataDir, 0700); e != nil {
			return e
		}
		dbPath := filepath.Join(cfg.DataDir, "orbishub.db")
		if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
			legacy := filepath.Join(cfg.DataDir, "nodahub.db")
			if _, lerr := os.Stat(legacy); lerr == nil {
				dbPath = legacy
			}
		}
		s, e := db.Open(dbPath)
		if e != nil {
			return e
		}
		defer s.Close()
		if _, e = hub.BootstrapAdmin(cfg, s); e != nil {
			return e
		}
		files, e := web.DistFS()
		if e != nil {
			return e
		}
		h := hub.NewServer(cfg, s, files)
		h.OnRestart = stop
		stopScheduler := h.StartScheduler(ctx)
		defer stopScheduler()
		reqCtx, cancelReqs := context.WithCancel(context.Background())
		defer cancelReqs()
		srv := http.Server{Addr: net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), Handler: h, BaseContext: func(net.Listener) context.Context { return reqCtx }, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second}
		done := make(chan error, 1)
		go func() { done <- srv.ListenAndServe() }()
		select {
		case e := <-done:
			cancelReqs()
			h.Close()
			return e
		case <-ctx.Done():
		}
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		e = srv.Shutdown(shutdown)
		cancelReqs()
		stopScheduler()
		h.Close()
		return e
	default:
		return errors.New("unknown subcommand")
	}
}
