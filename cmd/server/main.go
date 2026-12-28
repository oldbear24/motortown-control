// Command server runs the fleet manager: PocketBase, the custom API and the web app.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // organizations use time zones; minimal images and Windows lack the data

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/cmd"
	"github.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/oldbear24/motortown-control/internal/backend"
	"github.com/oldbear24/motortown-control/internal/backend/auth"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

var version = "0.1.0-dev" // set by the release build

func main() {
	cfg, err := kit.ConfigFromEnv()
	if err != nil {
		log.Fatalf("invalid configuration:\n%v", err)
	}
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" { // must not open the database
		if err := healthcheck(cfg.HTTPAddr); err != nil {
			log.Fatal(err)
		}
		return
	}
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: cfg.DataDir, HideStartBanner: true})
	app.RootCmd.Use = "server"
	app.RootCmd.Short = "Motor Town Fleet Manager server " + version
	runner := backend.Register(app, cfg, version)

	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		runner.Stop() // before the database is closed
		return e.Next()
	})
	app.RootCmd.AddCommand(cmd.NewSuperuserCommand(app), createUserCommand(app), &cobra.Command{
		Use: "serve", Short: "Start the web server", Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			app.OnServe().BindFunc(func(e *core.ServeEvent) error {
				if err := e.Next(); err != nil {
					return err
				}
				runner.Start()
				fmt.Printf("Motor Town Fleet Manager %s is listening on http://%s\n", version, cfg.HTTPAddr)
				return nil
			})
			err := apis.Serve(app, apis.ServeConfig{HttpAddr: cfg.HTTPAddr, AllowedOrigins: []string{cfg.PublicURL}})
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		},
	})
	if err := app.Execute(); err != nil {
		log.Fatal(err)
	}
}

// healthcheck asks the running server. The container image has no other HTTP client.
func healthcheck(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + kit.Prefix + "/health")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: status %d", res.StatusCode)
	}
	return nil
}

func readPassword(in io.Reader) (string, error) {
	fmt.Fprint(os.Stderr, "Password (10 to 71 characters): ")
	if fd := int(os.Stdin.Fd()); in == os.Stdin && term.IsTerminal(fd) {
		raw, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return string(raw), err
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no password given on standard input")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// createUserCommand creates the first ordinary account. The password is read from
// standard input, so that it does not end up in the shell history or process list.
func createUserCommand(app core.App) *cobra.Command {
	return &cobra.Command{
		Use: "create-user EMAIL NAME", Short: "Create an ordinary account; reads the password from standard input",
		Args: cobra.ExactArgs(2), SilenceUsage: true,
		RunE: func(c *cobra.Command, args []string) error {
			if err := app.RunAllMigrations(); err != nil {
				return err
			}
			password, err := readPassword(c.InOrStdin())
			if err != nil {
				return err
			}
			u, err := auth.CreateUser(app, auth.Account{Email: args[0], Name: args[1], Password: password})
			if err != nil {
				return err
			}
			fmt.Printf("Created user %s\n", u.Id)
			return nil
		},
	}
}
