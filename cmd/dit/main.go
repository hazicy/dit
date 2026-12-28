package main

import (
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	home := os.Getenv("DIT_HOME")
	if home == "" {
		return errors.New("set DIT_HOME")
	}
	a, err := app.New(home, mihomo.NewEmbeddedEngine(home))
	if err != nil {
		return err
	}
	defer a.Close()

	usage := errors.New("dit load ID FILE | subscribe ID URL | refresh ID | remove ID | nodes | config NODE | connect NODE")
	if len(args) == 0 {
		return usage
	}
	op := args[0]
	expected := map[string]int{
		"nodes": 1, "load": 3,
		"subscribe": 3, "refresh": 2, "remove": 2,
		"config": 2, "connect": 2,
	}
	if len(args) != expected[op] {
		return usage
	}

	if op == "nodes" {
		nodes, e := a.Subscriptions.ListNodes()
		for _, n := range nodes {
			fmt.Printf("%d\t%s\t%s\t%s\n", n.Id, n.Subscription, n.Protocol, n.Name)
		}
		return e
	}

	id := args[1]
	var count int
	switch op {
	case "remove":
		return a.Subscriptions.RemoveSubscription(id)
	case "load":
		body, e := os.ReadFile(args[2])
		if e != nil {
			return e
		}
		count, err = a.Subscriptions.ImportSubscription(id, string(body))
	case "subscribe":
		count, err = a.Subscriptions.Subscribe(id, args[2])
	case "refresh":
		count, err = a.Subscriptions.RefreshSubscription(id)
	case "connect", "config":
		num, e := strconv.ParseInt(id, 10, 64)
		if e != nil {
			return e
		}
		if op == "config" {
			cfg, e := a.CompileConfig(num, kernel.StartOptions{})
			if e != nil {
				return e
			}
			fmt.Println(cfg)
			return nil
		}
		err = a.Connect(num, kernel.StartOptions{})
		if err != nil {
			return err
		}
		done := make(chan os.Signal, 1)
		signal.Notify(done, os.Interrupt)
		defer signal.Stop(done)
		fmt.Println("Press Enter to stop")
		go func() { fmt.Scanln(); done <- os.Interrupt }()
		select {
		case <-done:
			return a.Disconnect()
		case err := <-a.Done():
			return err
		}
	}
	if err == nil {
		fmt.Printf("%d nodes\n", count)
	}
	return err
}
