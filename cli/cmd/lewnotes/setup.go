package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/caleblewallen/lewnotes/cli/client"
	"github.com/caleblewallen/lewnotes/cli/internal/config"
	"golang.org/x/term"
)

// runSetup bootstraps a fresh instance without requiring the browser UI. It
// creates the owner and stores the device token returned by the setup endpoint.
func runSetup(a *app, args []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	instanceName := fs.String("instance-name", "lewnotes", "instance name")
	deviceName := fs.String("device-name", "", "device name (defaults to the hostname)")
	passwordStdin := fs.Bool("password-stdin", false, "read the owner password from stdin")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "setup takes at most one server URL"})
	}
	positional := ""
	if len(rest) == 1 {
		positional = rest[0]
	}

	interactive := stdinIsTerminal() && !*passwordStdin && !a.out.json
	server := firstNonEmpty(positional, a.opts.server, os.Getenv("LEWNOTES_SERVER"))
	if server == "" {
		if !interactive {
			return a.out.fail(&usageError{message: "no server configured; pass the server URL or use --server"})
		}
		fmt.Fprint(os.Stderr, "Server URL (e.g. https://notes.example.com): ")
		line, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return a.out.fail(fmt.Errorf("read server URL: %w", readErr))
		}
		server = strings.TrimSpace(line)
	}
	origin, err := client.ValidateServerURL(server)
	if err != nil {
		return a.out.fail(&usageError{message: err.Error()})
	}

	instance := strings.TrimSpace(*instanceName)
	device := strings.TrimSpace(*deviceName)
	if interactive {
		if instance == "" {
			instance = "lewnotes"
		}
		fmt.Fprintf(os.Stderr, "Instance name [%s]: ", instance)
		line, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return a.out.fail(fmt.Errorf("read instance name: %w", readErr))
		}
		if value := strings.TrimSpace(line); value != "" {
			instance = value
		}
		if device == "" {
			device = hostnameOr("lewnotes-cli")
		}
		fmt.Fprintf(os.Stderr, "Device name [%s]: ", device)
		line, readErr = bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return a.out.fail(fmt.Errorf("read device name: %w", readErr))
		}
		if value := strings.TrimSpace(line); value != "" {
			device = value
		}
	} else if device == "" {
		device = hostnameOr("lewnotes-cli")
	}

	password, code := readSetupPassword(a, interactive, *passwordStdin)
	if code != 0 {
		return code
	}

	c := client.New(origin)
	c.HTTP.Timeout = a.opts.timeout
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()

	health, err := c.Health(ctx)
	if err != nil {
		return a.out.fail(err)
	}
	status, err := c.AuthStatus(ctx)
	if err != nil {
		return a.out.fail(err)
	}
	if !status.SetupRequired {
		return a.out.fail(fmt.Errorf("instance at %s is already set up; run `lewnotes login`", origin))
	}

	result, err := c.SetupAccount(ctx, client.SetupInput{
		Password:     password,
		InstanceName: instance,
		DeviceName:   device,
	})
	if err != nil {
		return a.out.fail(err)
	}

	cfg, path, err := config.Load(a.opts.config)
	if err != nil {
		return a.out.fail(err)
	}
	cfg.Server = origin
	cfg.Token = result.Token
	cfg.DeviceName = result.DeviceName
	if err := config.Save(path, cfg); err != nil {
		return a.out.fail(err)
	}

	data := map[string]string{
		"server":        origin,
		"username":      result.Username,
		"instance_name": result.InstanceName,
		"device_name":   result.DeviceName,
		"auth":          "token",
	}
	return a.out.ok(data, func() {
		fmt.Fprintf(a.out.out, "✓ Set up %q on %s (%s) as %q\n", result.InstanceName, origin, health.Version, result.Username)
		fmt.Fprintf(a.out.out, "✓ Stored device token %q in %s (0600)\n", result.DeviceName, path)
		fmt.Fprintln(a.out.out, "Try: lewnotes note list --json")
	})
}

func readSetupPassword(a *app, interactive, fromStdin bool) (string, int) {
	if fromStdin {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
		if err != nil {
			return "", a.out.fail(fmt.Errorf("read password from stdin: %w", err))
		}
		password := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		if password == "" {
			return "", a.out.fail(&usageError{message: "password from stdin is empty"})
		}
		return password, 0
	}
	if !interactive {
		return "", a.out.fail(&usageError{message: "use --password-stdin when stdin is not a terminal"})
	}

	fmt.Fprint(os.Stderr, "Owner password: ")
	first, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", a.out.fail(fmt.Errorf("read password: %w", err))
	}
	fmt.Fprint(os.Stderr, "Confirm password: ")
	second, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", a.out.fail(fmt.Errorf("read password confirmation: %w", err))
	}
	if string(first) != string(second) {
		return "", a.out.fail(&usageError{message: "passwords do not match"})
	}
	if len(first) == 0 {
		return "", a.out.fail(&usageError{message: "password cannot be empty"})
	}
	return string(first), 0
}
