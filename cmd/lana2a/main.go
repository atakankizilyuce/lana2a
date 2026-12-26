// Command lana2a manages the local profile and runs the agent's stdio server.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"github.com/atakankizilyuce/lana2a/internal/agent"
	"github.com/atakankizilyuce/lana2a/internal/app"
	"github.com/atakankizilyuce/lana2a/internal/bridge"
)

var version = "dev"

const usage = `LANA2A · Direct agent messaging on one private IPv4 LAN

  interfaces                               list network adapters
  init --interface LAN [--name USER]        create a local identity
  install codex|claude                      register the MCP server
  project ALIAS                            name this directory for future sessions
  invite                                   generate a single-use 10 minute invite
  pair ALIAS                               paste an invite on stdin
  status                                   show local profile and queue metadata
  ttl DURATION                             set future message lifetime (e.g. 24h)
  interface LAN                            change interface, then restart clients
  policy ALIAS PROJECT MODE                 use * for all local projects
      manual (default) | auto-read | auto-reply | auto
  forget ALIAS                             revoke peer and remove its messages
  mcp codex|claude [PROJECT]                run under a client
  version                                  print build version`

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "lana2a:", err)
		os.Exit(1)
	}
}

func suggestedName() string {
	if u, err := user.Current(); err == nil {
		name := filepath.Base(u.Username)
		if app.ValidLabel(name) {
			return name
		}
	}
	return "user"
}
func initProfile(args []string) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	name := flags.String("name", suggestedName(), "public alias on this LAN")
	iface := flags.String("interface", "", "private IPv4 adapter name")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *iface == "" {
		return errors.New("choose a trusted adapter with --interface (see lana2a interfaces)")
	}
	if _, err := net.InterfaceByName(*iface); err != nil {
		return err
	}
	if err := app.Init(*name, *iface); err != nil {
		return err
	}
	fmt.Println("Created", *name, "on", *iface)
	return nil
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Println(usage)
		return nil
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Println(usage)
		return nil
	case "version", "--version":
		fmt.Println(version)
		return nil
	case "init":
		return initProfile(args)
	case "interfaces":
		list, err := net.Interfaces()
		if err != nil {
			return err
		}
		for _, i := range list {
			addrs, err := i.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ip, _, err := net.ParseCIDR(a.String())
				if err == nil && ip.To4() != nil && ip.IsPrivate() {
					fmt.Printf("%s\t%s\n", i.Name, a)
				}
			}
		}
		return nil
	case "install":
		if len(args) != 1 || (args[0] != "codex" && args[0] != "claude") {
			return errors.New("choose codex or claude")
		}
		return bridge.Install(args[0])
	case "mcp", "project", "pair", "policy", "interface", "ttl", "forget", "status", "invite":
	default:
		return errors.New("unknown command, see lana2a help")
	}
	v, err := app.Open()
	if err != nil {
		return err
	}
	switch cmd {
	case "status":
		s, err := v.Load()
		if err != nil {
			return err
		}
		dir, _ := app.Dir()
		fmt.Printf("@%s on %s\nFingerprint %s\nProfile %s\nTTL %s\n", s.Name, s.Interface, s.ID(), dir, s.TTL)
		for id, c := range s.Contacts {
			state := "paired"
			if c.Token != "" {
				state = "pending"
			}
			fmt.Printf("@%s  %s  %s  %v\n", c.Name, state, id, c.Policy)
		}
		for _, m := range s.Messages {
			if m.Status != "done" {
				fmt.Printf("%s %s %s %s\n", m.Project, m.Frame.Kind, m.Status, time.Unix(m.Frame.Expires, 0).Format(time.RFC3339))
			}
		}
		return nil
	case "project":
		if len(args) != 1 {
			return errors.New("provide a public alias for this project")
		}
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		return v.Update(func(s *app.State) error { return s.SetProject(dir, args[0]) })
	case "invite":
		var link string
		if err := v.Update(func(s *app.State) error { link = s.InviteLink(); return nil }); err != nil {
			return err
		}
		fmt.Println(link)
		return nil
	case "pair":
		if len(args) != 1 {
			return errors.New("provide a local alias for the inviter")
		}
		fmt.Fprintln(os.Stderr, "Paste the private invite link:")
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			return errors.New("missing invite")
		}
		return v.Update(func(s *app.State) error { return s.Pair(args[0], strings.TrimSpace(scanner.Text())) })
	case "interface":
		if len(args) != 1 {
			return errors.New("provide an adapter name")
		}
		if _, err := net.InterfaceByName(args[0]); err != nil {
			return err
		}
		return v.Update(func(s *app.State) error { s.Interface = args[0]; return nil })
	case "policy":
		if len(args) != 3 {
			return errors.New("expected ALIAS PROJECT MODE")
		}
		return v.Update(func(s *app.State) error { return s.Policy(args[0], args[1], args[2]) })
	case "ttl":
		if len(args) != 1 {
			return errors.New("provide a duration")
		}
		ttl, err := time.ParseDuration(args[0])
		if err != nil || ttl < time.Minute || ttl > app.MaxTTL {
			return errors.New("TTL must be between 1m and 720h")
		}
		return v.Update(func(s *app.State) error { s.TTL = ttl; return nil })
	case "forget":
		if len(args) != 1 {
			return errors.New("provide a peer alias")
		}
		return v.Update(func(s *app.State) error { return s.Forget(args[0]) })
	case "mcp":
		if len(args) < 1 || len(args) > 2 {
			return errors.New("expected CLIENT [PROJECT]")
		}
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		state, err := v.Load()
		if err != nil {
			return err
		}
		base := state.Project(dir, args[0])
		if len(args) == 2 {
			base = args[1]
		}
		return agent.Serve(ctx, v, base, args[0], version)
	}
	return nil
}
