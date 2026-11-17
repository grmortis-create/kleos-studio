// Command kleos runs ViewForge.
//
//	kleos                      start the studio (opens the browser)
//	kleos serve [flags]        start the studio
//	kleos mcp --url URL        MCP server over stdio for AI agents
//	kleos user add ...         create a team account
//	kleos version
package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	clipsrc "kleos/clipengine"
	"kleos/internal/app"
	"kleos/internal/mcpserver"
	"kleos/web"
)

// Set at build time:
//
//	-ldflags "-X main.version=1.2.3 -X main.updateRepo=owner/name"
var (
	version    = "1.0.0-dev"
	updateRepo = ""
)

func main() {
	log.SetFlags(log.Ltime)
	app.ClipSource = clipsrc.FS() // the built-in clip engine ships inside the program
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		// Closing the window of the studio sends a signal too: the log says which.
		s := <-sigs
		log.Printf("stopping: the system sent %q (Ctrl+C, a closed window, or a shutdown)", s)
		stop()
	}()

	var err error
	switch cmd {
	case "serve", "start":
		err = serve(ctx, args)
	case "mcp":
		err = runMCP(ctx, args)
	case "user":
		err = user(ctx, args)
	case "version", "--version", "-v":
		fmt.Println("ViewForge", version)
	case "help", "--help", "-h":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`ViewForge - YouTube optimization studio

Usage:
  kleos [serve] [--port 7654] [--host 127.0.0.1] [--data DIR] [--no-browser]
      Start the studio. Use --host 0.0.0.0 to share it with your team on the network.
  kleos mcp --url http://127.0.0.1:7654 [--token TOKEN]
      MCP server (stdio) so Claude Code, Codex, Claude Desktop or Gemini CLI can use the studio.
  kleos user add --email EMAIL --name NAME --password PASS [--role admin|editor|viewer] [--data DIR]
      Create a team account (the first account turns on sign-in).
  kleos user list [--data DIR]
  kleos version
`)
}

func serve(ctx context.Context, args []string) error {
	fsg := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fsg.Int("port", envInt("KLEOS_PORT", 7654), "HTTP port")
	host := fsg.String("host", envStr("KLEOS_HOST", "127.0.0.1"), "listen address (0.0.0.0 = whole network)")
	data := fsg.String("data", "", "data directory (default: ./data next to the program or $KLEOS_DATA)")
	noBrowser := fsg.Bool("no-browser", os.Getenv("KLEOS_NO_BROWSER") != "", "do not open the browser")
	_ = fsg.Parse(args)
	var webFS fs.FS
	if sub, err := fs.Sub(web.Dist, "dist"); err == nil {
		if _, err := fs.Stat(sub, "index.html"); err == nil {
			webFS = sub
		}
	}
	return app.Run(ctx, app.Config{DataDir: *data, Host: *host, Port: *port, OpenBrowser: !*noBrowser, Version: version, Web: webFS,
		UpdateRepo: updateRepo})
}

func runMCP(ctx context.Context, args []string) error {
	fsg := flag.NewFlagSet("mcp", flag.ExitOnError)
	url := fsg.String("url", envStr("KLEOS_URL", "http://127.0.0.1:7654"), "studio base URL")
	token := fsg.String("token", os.Getenv("KLEOS_TOKEN"), "API token (needed when the studio has accounts)")
	_ = fsg.Parse(args)
	log.SetOutput(os.Stderr) // stdout is the MCP channel
	return mcpserver.Run(ctx, *url, *token, version)
}

func user(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("use: kleos user add|list")
	}
	sub, args := args[0], args[1:]
	fsg := flag.NewFlagSet("user", flag.ExitOnError)
	email := fsg.String("email", "", "e-mail")
	name := fsg.String("name", "", "display name")
	pass := fsg.String("password", "", "password (min 6 characters)")
	role := fsg.String("role", "admin", "admin | editor | viewer")
	data := fsg.String("data", "", "data directory")
	_ = fsg.Parse(args)
	dir := *data
	if dir == "" {
		dir = app.DefaultDataDir()
	}
	svc, err := app.Open(dir)
	if err != nil {
		return err
	}
	defer svc.Store.Close()
	switch sub {
	case "add":
		u, err := svc.Store.CreateUser(ctx, *name, *email, *pass, *role)
		if err != nil {
			return err
		}
		fmt.Printf("created %s <%s> (%s) in %s\n", u.Name, u.Email, u.Role, dir)
	case "list":
		users, err := svc.Store.ListUsers(ctx)
		if err != nil {
			return err
		}
		for _, u := range users {
			fmt.Printf("%d  %-24s %-32s %s\n", u.ID, u.Name, u.Email, u.Role)
		}
	default:
		return fmt.Errorf("unknown user command %q", sub)
	}
	return nil
}

func envStr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	var n int
	if _, err := fmt.Sscan(os.Getenv(k), &n); err == nil && n > 0 {
		return n
	}
	return def
}
