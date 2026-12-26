package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/atakankizilyuce/lana2a/internal/app"
	"github.com/atakankizilyuce/lana2a/internal/bridge"
	"github.com/atakankizilyuce/lana2a/internal/lan"
)

const setupUsage = "lana2a setup codex|claude|profile [--interface NAME] [--name ALIAS]"

type setupOptions struct {
	target, name, adapter string
}

func setup(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(setupUsage)
	}
	opt := setupOptions{target: args[0]}
	switch opt.target {
	case "help", "--help", "-h":
		fmt.Println(setupUsage)
		return nil
	case "codex", "claude", "profile":
	default:
		return errors.New(setupUsage)
	}
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(os.Stderr, setupUsage) }
	flags.StringVar(&opt.adapter, "interface", "", "trusted private IPv4 adapter")
	flags.StringVar(&opt.name, "name", "", "public alias on this LAN")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	var emptyOption bool
	flags.Visit(func(f *flag.Flag) {
		if f.Value.String() == "" {
			emptyOption = true
		}
	})
	if emptyOption || flags.NArg() != 0 || (opt.name != "" && !app.ValidLabel(opt.name)) {
		return errors.New(setupUsage)
	}
	return opt.apply(ctx, lan.EligibleAdapters)
}

func (opt setupOptions) apply(ctx context.Context, adapters func() ([]string, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := opt.profile(ctx, adapters); err != nil {
		return err
	}
	if opt.target == "profile" {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := bridge.Register(opt.target); err != nil {
		return fmt.Errorf("profile retained, %s registration failed: %w", opt.target, err)
	}
	fmt.Printf("Registered LANA2A for %s. Start a new client session.\n", opt.target)
	return nil
}

func (opt setupOptions) profile(ctx context.Context, adapters func() ([]string, error)) error {
	dir, err := app.Dir()
	if err != nil {
		return err
	}
	info, err := os.Lstat(filepath.Join(dir, "state.vault"))
	if err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("expected a regular profile file")
		}
		return opt.reuse()
	}
	if !os.IsNotExist(err) {
		return err
	}
	if opt.name == "" {
		opt.name = suggestedName()
	}
	names, err := adapters()
	if err != nil {
		return err
	}
	if opt.adapter == "" {
		opt.adapter, err = chooseAdapter(ctx, names, opt.name, os.Stdin, os.Stderr)
		if err != nil {
			return err
		}
	}
	if !slices.Contains(names, opt.adapter) {
		return errors.New("choose an active multicast adapter with one private IPv4 address")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := app.Init(opt.name, opt.adapter); err != nil {
		return err
	}
	fmt.Printf("Created @%s on %q.\n", opt.name, opt.adapter)
	return nil
}

func (opt setupOptions) reuse() error {
	vault, err := app.Open()
	if err != nil {
		return err
	}
	state, err := vault.Load()
	if err != nil {
		return err
	}
	if opt.name != "" && opt.name != state.Name {
		return errors.New("existing profile name differs, omit --name to keep it")
	}
	if opt.adapter != "" && opt.adapter != state.Interface {
		return errors.New("existing adapter differs, use lana2a interface NAME to change it explicitly")
	}
	fmt.Printf("Reusing @%s on %q.\n", state.Name, state.Interface)
	return nil
}

func chooseAdapter(ctx context.Context, names []string, alias string, in io.Reader, out io.Writer) (string, error) {
	if len(names) == 0 {
		return "", errors.New("no eligible adapters, connect to a private IPv4 LAN and try again")
	}
	fmt.Fprintf(out, "Choose a trusted LAN. Other devices on it will see @%s and your project label.\n", alias)
	for i, name := range names {
		fmt.Fprintf(out, "  %d. %q\n", i+1, name)
	}
	fmt.Fprint(out, "Adapter number (Enter to cancel): ")
	// The CLI owns stdin. Allow Ctrl+C to interrupt a blocking console read.
	line := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(in)
		scanner.Scan()
		line <- strings.TrimSpace(scanner.Text())
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case value := <-line:
		if value == "" {
			return "", errors.New("setup cancelled")
		}
		index, err := strconv.Atoi(value)
		if err != nil || index < 1 || index > len(names) {
			return "", errors.New("invalid adapter number")
		}
		return names[index-1], nil
	}
}
