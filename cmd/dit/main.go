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
	bin := os.Getenv("DIT_ENGINE")
	if bin == "" {
		bin = "mihomo"
	}
	a, err := app.New(home, mihomo.NewProcessEngine(bin, home))
	if err != nil {
		return err
	}
	defer a.Close()

	usage := errors.New("dit list | import ID FILE | run ID | load ID FILE | subscribe ID URL | refresh ID | remove ID | nodes | config NODE | connect NODE")
	if len(args) == 0 {
		return usage
	}
	op := args[0]
	expected := map[string]int{
		"nodes": 1, "list": 1, "import": 3, "load": 3,
		"subscribe": 3, "refresh": 2, "remove": 2,
		"run": 2, "config": 2, "connect": 2,
	}
	if len(args) != expected[op] {
		return usage
	}

	switch op {
	case "list":
		names, e := a.ListProfiles()
		for _, name := range names {
			fmt.Println(name)
		}
		return e
	case "nodes":
		nodes, e := a.ListNodes()
		for _, n := range nodes {
			fmt.Printf("%d\t%s\t%s\t%s\n", n.Id, n.Subscription, n.Protocol, n.Name)
		}
		return e
	}

	id := args[1]
	var count int
	switch op {
	case "remove":
		return a.RemoveSubscription(id)
	case "load", "import":
		body, e := os.ReadFile(args[2])
		if e != nil {
			return e
		}
		if op == "import" {
			return a.ImportProfile(id, body)
		}
		count, err = a.ImportSubscription(id, string(body))
	case "subscribe":
		count, err = a.Subscribe(id, args[2])
	case "refresh":
		count, err = a.RefreshSubscription(id)
	case "run", "connect", "config":
		if op == "run" {
			err = a.RunProfile(id)
		} else {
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
		}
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
