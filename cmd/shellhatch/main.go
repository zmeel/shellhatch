// Command shellhatch serves a web terminal that leads to a shell box.
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/zmeel/shellhatch/internal/admin"
	"github.com/zmeel/shellhatch/internal/app"
	"github.com/zmeel/shellhatch/internal/assets"
	"github.com/zmeel/shellhatch/internal/config"
)

const usage = `usage:
  shellhatch              start the server
  shellhatch setup-code   get a code to set up or replace the passkey
  shellhatch healthcheck  check that the server is running`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Getenv, os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shellhatch:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, arguments []string, environment func(string) string, output io.Writer) error {
	command := "serve"
	if len(arguments) > 0 {
		command = arguments[0]
	}
	switch command {
	case "serve":
		return startServer(ctx, environment, output)
	case "setup-code":
		return printSetupCode(ctx, environment, output)
	case "healthcheck":
		return admin.CheckHealth(ctx, config.AdminSocket(environment))
	default:
		return fmt.Errorf("unknown command %q\n%s", command, usage)
	}
}

func startServer(ctx context.Context, environment func(string) string, output io.Writer) error {
	settings, err := config.Load(environment)
	if err != nil {
		return fmt.Errorf("the settings are not complete:\n%w", err)
	}
	frontend, err := assets.Load()
	if err != nil {
		return err
	}
	return app.Serve(ctx, settings, app.Outside{Frontend: frontend, Log: output, AccessKeys: http.DefaultTransport})
}

func printSetupCode(ctx context.Context, environment func(string) string, output io.Writer) error {
	code, err := admin.RequestSetupCode(ctx, config.AdminSocket(environment))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "Setup code: %s\n"+
		"It works once, for 15 minutes. Open %s/setup and enter it there.\n"+
		"Your old passkey keeps working until the new one has signed in.\n",
		code, environment("SHELLHATCH_ORIGIN"))
	if err != nil {
		return fmt.Errorf("print the setup code: %w", err)
	}
	return nil
}
