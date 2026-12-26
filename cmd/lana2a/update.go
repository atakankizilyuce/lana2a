package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

type updater struct {
	current  string
	input    io.Reader
	output   io.Writer
	latest   func(context.Context) (string, error)
	newer    func(string, string) (bool, error)
	check    func() error
	download func(context.Context, string) ([]byte, error)
	apply    func([]byte) error
	rollback func() error
}

func (u updater) confirm(ctx context.Context, action string) error {
	fmt.Fprintf(u.output, "Close all LANA2A clients first. %s? Type yes to continue [no]: ", action)
	answer := make(chan bool, 1)
	go func() {
		line, err := bufio.NewReader(io.LimitReader(u.input, 32)).ReadString('\n')
		answer <- err == nil && strings.EqualFold(strings.TrimSpace(line), "yes")
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case ok := <-answer:
		if !ok {
			return errors.New("cancelled, no changes made")
		}
		return ctx.Err()
	}
}

func (u updater) run(ctx context.Context, cmd string, args []string) error {
	if cmd == "rollback" {
		return u.restore(ctx, args)
	}
	if len(args) > 1 || len(args) == 1 && args[0] != "--check" {
		return errors.New("usage: lana2a update [--check]")
	}
	fmt.Fprintln(u.output, "Installed:", u.current)
	tag, err := u.latest(ctx)
	if err != nil {
		return err
	}
	if tag == "" {
		fmt.Fprintln(u.output, "No stable release available on GitHub.")
		return nil
	}
	available, err := u.newer(u.current, tag)
	if err != nil {
		return err
	}
	if !available {
		fmt.Fprintln(u.output, "No newer stable release available.")
		return nil
	}
	fmt.Fprintln(u.output, "Stable update available:", tag)
	if len(args) == 1 {
		return nil
	}
	return u.install(ctx, tag)
}

func (u updater) install(ctx context.Context, tag string) error {
	if err := u.check(); err != nil {
		return err
	}
	if err := u.confirm(ctx, "Download, verify and install "+tag+" from GitHub"); err != nil {
		return err
	}
	binary, err := u.download(ctx, tag)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := u.apply(binary); err != nil {
		return err
	}
	fmt.Fprintln(u.output, "Installed", tag+". Restart your clients. To restore the previous executable, run lana2a rollback.")
	return nil
}

func (u updater) restore(ctx context.Context, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: lana2a rollback")
	}
	if err := u.check(); err != nil {
		return err
	}
	if err := u.confirm(ctx, "Restore the previous local executable"); err != nil {
		return err
	}
	if err := u.rollback(); err != nil {
		return err
	}
	fmt.Fprintln(u.output, "Previous executable restored. Restart your clients.")
	return nil
}
