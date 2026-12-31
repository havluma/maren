package keyring

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// service is the name maren's keys go under in the system's store.
const service = "maren"

// run runs a store's command with input on stdin (never a value on the
// command line, where other users could see it). Tests replace it.
var run = func(ctx context.Context, input, name string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, name, args...)
	c.Stdin = strings.NewReader(input)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		if msg := strings.TrimSpace(errb.String()); msg != "" {
			return out.String(), errors.New(msg)
		}
		return out.String(), err
	}
	return out.String(), nil
}

// lookPath finds a store's command (tests replace it).
var lookPath = exec.LookPath

// secretTool is Linux's secret-service (GNOME Keyring, KWallet) through
// secret-tool. It needs a session bus: on a server without one, keys go
// to the file.
type secretTool struct{}

func (secretTool) name() string { return "secret-service" }

func (secretTool) get(ctx context.Context, n string) (string, bool, error) {
	out, err := run(ctx, "", "secret-tool", "lookup", "service", service, "account", n)
	if err != nil {
		return "", false, nil // secret-tool says nothing but exit 1 when it has none
	}
	return strings.TrimRight(out, "\r\n"), true, nil
}

func (secretTool) set(ctx context.Context, n, v string) error {
	_, err := run(ctx, v, "secret-tool", "store", "--label", "maren: "+n, "service", service, "account", n)
	return err
}

func (secretTool) del(ctx context.Context, n string) error {
	_, err := run(ctx, "", "secret-tool", "clear", "service", service, "account", n)
	return err
}

// keychain is the macOS Keychain through security. The value goes in on
// stdin (security -i reads commands from there), never as an argument.
type keychain struct{}

func (keychain) name() string { return "macOS Keychain" }

func (keychain) get(ctx context.Context, n string) (string, bool, error) {
	out, err := run(ctx, "", "security", "find-generic-password", "-s", service, "-a", n, "-w")
	if err != nil {
		return "", false, nil
	}
	return strings.TrimRight(out, "\r\n"), true, nil
}

func (keychain) set(ctx context.Context, n, v string) error {
	if strings.ContainsAny(v, "\r\n") {
		return errors.New("a key with a line break cannot go into the Keychain")
	}
	_, err := run(ctx, "add-generic-password -U -s "+service+" -a "+quoteSecurity(n)+" -w "+quoteSecurity(v)+"\n", "security", "-i")
	return err
}

func (keychain) del(ctx context.Context, n string) error {
	_, err := run(ctx, "", "security", "delete-generic-password", "-s", service, "-a", n)
	return err
}

// quoteSecurity quotes a word for security -i: in double quotes, with \
// and " escaped.
func quoteSecurity(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// unixStore picks the store of a Unix: the Keychain on macOS,
// secret-service where secret-tool and a session bus are.
func unixStore(goos string) store {
	switch goos {
	case "darwin":
		if _, err := lookPath("security"); err == nil {
			return keychain{}
		}
	default:
		if _, err := lookPath("secret-tool"); err == nil && os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
			return secretTool{}
		}
	}
	return nil
}
