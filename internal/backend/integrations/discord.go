// Package integrations holds optional outbound connections. Destinations are restricted
// to fixed hosts, so a configured URL cannot reach internal services.
package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

var (
	discordHosts = []string{"discord.com", "ptb.discord.com", "canary.discord.com", "discordapp.com"}
	discordPath  = regexp.MustCompile(`^/api/(v\d+/)?webhooks/\d{5,25}/[A-Za-z0-9_-]{20,100}$`)
)

// Discord sends alerts to a webhook configured per company.
type Discord struct {
	key    []byte
	client *http.Client
}

// NewDiscord creates the integration. A nil key disables it.
func NewDiscord(key []byte) *Discord {
	return &Discord{key: key, client: &http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// ValidateWebhook accepts genuine Discord webhook URLs only.
func ValidateWebhook(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		!slices.Contains(discordHosts, u.Host) || !discordPath.MatchString(u.Path) {
		return errors.New("enter a Discord webhook URL")
	}
	return nil
}

// Register installs the routes.
func (d *Discord) Register(se *core.ServeEvent) {
	g := se.Router.Group(kit.Prefix)
	g.GET("/integrations/discord", kit.Handle(d.status))
	g.POST("/integrations/discord", kit.Handle(d.configure))
}

func (d *Discord) find(app core.App, company string) *core.Record {
	r, err := app.FindFirstRecordByFilter("integration_configs", "company = {:c} && type = 'discord'", dbx.Params{"c": company})
	if err != nil {
		return nil
	}
	return r
}

func (d *Discord) status(e *core.RequestEvent) error {
	company := e.Request.URL.Query().Get("company")
	if _, _, err := kit.Require(e, company, kit.Managers...); err != nil {
		return err
	}
	r := d.find(e.App, company)
	return e.JSON(http.StatusOK, map[string]bool{"available": d.key != nil,
		"configured": r != nil && r.GetString("secret") != "", "enabled": r != nil && r.GetBool("enabled"), "weekly": r == nil || r.GetBool("weekly")})
}

func (d *Discord) configure(e *core.RequestEvent) error {
	var in struct {
		Company    string  `json:"company"`
		Enabled    bool    `json:"enabled"`
		Weekly     *bool   `json:"weekly"`
		WebhookURL *string `json:"webhookUrl"` // absent keeps the stored one, empty removes it
	}
	if err := kit.Decode(e, 8<<10, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company, kit.Managers...)
	if err != nil {
		return err
	}
	if d.key == nil {
		return kit.Fail(http.StatusServiceUnavailable, "encryption_key_missing",
			"The server has no encryption key, so integration secrets cannot be stored.")
	}
	r := d.find(e.App, in.Company)
	if r == nil {
		c, err := e.App.FindCachedCollectionByNameOrId("integration_configs")
		if err != nil {
			return err
		}
		r = core.NewRecord(c)
		r.Set("company", in.Company)
		r.Set("type", "discord")
		r.Set("weekly", true)
		r.Set("lastWeekly", Week(time.Now().UTC())) // the first summary comes next Monday
	}
	if in.Weekly != nil {
		if *in.Weekly && !r.GetBool("weekly") {
			r.Set("lastWeekly", Week(time.Now().UTC()))
		}
		r.Set("weekly", *in.Weekly)
	}
	if in.WebhookURL != nil {
		sealed := ""
		if *in.WebhookURL != "" {
			if err := ValidateWebhook(*in.WebhookURL); err != nil {
				return kit.BadRequest("Enter a Discord webhook URL that starts with https://discord.com/api/webhooks/.")
			}
			if sealed, err = kit.Seal(d.key, *in.WebhookURL, "discord:"+in.Company); err != nil {
				return err
			}
		}
		r.Set("secret", sealed)
	}
	r.Set("enabled", in.Enabled && r.GetString("secret") != "")
	err = e.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(r); err != nil {
			return err
		}
		return kit.Audit(tx, in.Company, user.Id, "integration.discord", "integration_configs", r.Id, fmt.Sprintf("enabled=%t", r.GetBool("enabled")))
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// Week names a calendar week.
func Week(t time.Time) string {
	year, week := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", year, week)
}

var formatting = strings.NewReplacer("*", "", "_", " ", "~", "", "`", "", "|", "", ">", "", "[", "(", "]", ")")

// Plain removes characters with which a name could format or link a message.
func Plain(s string) string { return formatting.Replace(s) }

// Send posts a message if the company enabled the integration. Errors never contain the
// webhook URL, which is a credential.
func (d *Discord) Send(ctx context.Context, app core.App, company, message string) error {
	r := d.find(app, company)
	if d.key == nil || r == nil || !r.GetBool("enabled") || r.GetString("secret") == "" {
		return nil
	}
	target, err := kit.Open(d.key, r.GetString("secret"), "discord:"+company)
	if err != nil {
		return err
	}
	if err := ValidateWebhook(target); err != nil {
		return err
	}
	return d.post(ctx, target, message)
}

func (d *Discord) post(ctx context.Context, target, message string) error {
	// allowed_mentions prevents names from pinging anybody.
	body, err := json.Marshal(map[string]any{"content": message, "allowed_mentions": map[string]any{"parse": []string{}}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return errors.New("discord: invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := d.client.Do(req)
	if err != nil {
		return errors.New("discord: the webhook could not be reached")
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("discord: the webhook answered with status %d", res.StatusCode)
	}
	return nil
}
