// Command server runs the fleet manager: PocketBase, the custom API and the web app.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/cmd"
	"github.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"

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
			fmt.Fprintln(os.Stderr, "Password (10 to 71 characters):")
			line, err := bufio.NewReader(c.InOrStdin()).ReadString('\n')
			if err != nil && line == "" {
				return errors.New("no password given on standard input")
			}
			u, err := auth.CreateUser(app, auth.Account{Email: args[0], Name: args[1], Password: strings.TrimRight(line, "\r\n")})
			if err != nil {
				return err
			}
			fmt.Printf("Created user %s\n", u.Id)
			return nil
		},
	}
}
