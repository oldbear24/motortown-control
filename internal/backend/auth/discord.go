package auth

import (
	"net/http"
	"slices"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	pbauth "github.com/pocketbase/pocketbase/tools/auth"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

// discordEndpoints can be replaced by tests.
var discordEndpoints struct{ Auth, Token, User string }

// SetDiscordEndpoints points the sign-in to a test server.
func SetDiscordEndpoints(authURL, tokenURL, userURL string) {
	discordEndpoints.Auth, discordEndpoints.Token, discordEndpoints.User = authURL, tokenURL, userURL
}

// ApplyDiscord makes the environment the source of truth for the sign-in with Discord.
func ApplyDiscord(app core.App, cfg kit.Config) error {
	c, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}
	c.OAuth2.Enabled = cfg.DiscordClientID != ""
	c.OAuth2.Providers = nil
	if c.OAuth2.Enabled {
		c.OAuth2.Providers = []core.OAuth2ProviderConfig{{Name: pbauth.NameDiscord, ClientId: cfg.DiscordClientID,
			ClientSecret: cfg.DiscordClientSecret, AuthURL: discordEndpoints.Auth, TokenURL: discordEndpoints.Token,
			UserInfoURL: discordEndpoints.User}}
	}
	c.OAuth2.MappedFields = core.OAuth2KnownFields{Name: "name"}
	rule := `@request.context = "oauth2"` // accounts are created by our routes or by Discord, never directly
	c.CreateRule = &rule
	return app.Save(c)
}

// RegisterHooks controls who may get an account through Discord.
func RegisterHooks(app core.App, cfg kit.Config) {
	app.OnRecordAuthWithOAuth2Request("users").BindFunc(func(e *core.RecordAuthWithOAuth2RequestEvent) error {
		invitation, _ := e.CreateData["invitation"].(string)
		e.CreateData = nil // a new account takes its data from Discord and not from the browser
		if e.IsNewRecord {
			if !cfg.DiscordSignup && !cfg.AllowRegistration {
				if _, err := findInvitation(e.App, invitation); err != nil {
					return apis.NewApiError(http.StatusForbidden, "New accounts need an invitation. Open your invitation link and sign in there.", nil)
				}
			}
			if e.OAuth2User.Email == "" {
				return apis.NewBadRequestError("Confirm your e-mail address in Discord first.", nil)
			}
			if r := []rune(e.OAuth2User.Name); len(r) > 60 {
				e.OAuth2User.Name = string(slices.Clip(r[:60]))
			}
		}
		return e.Next()
	})
}
