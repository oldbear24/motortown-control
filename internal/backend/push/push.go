// Package push sends notifications to browsers and phones, also while the website is
// closed. Every person decides for each device. The text is encrypted for the device, so
// the push services of the browser makers cannot read it.
package push

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

// Kinds of messages that a person can choose.
const (
	Jobs     = "jobs"     // a new job, or one that somebody finished for you
	Friends  = "friends"  // a member starts to drive
	Records  = "records"  // somebody beat your time
	Goals    = "goals"    // a goal is reached, or you earned a badge
	Warnings = "warnings" // of your own vehicle and app
)

// Kinds lists them all.
var Kinds = []string{Jobs, Friends, Records, Goals, Warnings}

const (
	perUser   = 10
	queueSize = 500
	lifetime  = "3600" // seconds for which a push service keeps a message for a phone that is off
)

// services are the push services of the browsers. The address of a subscription comes from
// the user, so any other host is refused: the server must not call internal addresses.
var services = []string{"fcm.googleapis.com", "updates.push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"}

func known(host string) bool {
	return slices.ContainsFunc(services, func(s string) bool { return host == s || (s[0] == '.' && strings.HasSuffix(host, s)) })
}

// Message is one notification. Messages with the same Tag replace each other.
type Message struct {
	Kind  string `json:"-"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Path  string `json:"path"` // page to open
	Tag   string `json:"tag"`
}

type job struct {
	users []string
	m     Message
}

// Service holds the feature's dependencies.
type Service struct {
	app     core.App
	id      *identity
	contact string
	client  *http.Client
	queue   chan job
	wg      sync.WaitGroup

	// Known decides about the host of a push service. Tests replace it.
	Known func(host string) bool
}

// New creates the service.
func New(app core.App, cfg kit.Config) *Service {
	return &Service{app: app, contact: cfg.PublicURL, queue: make(chan job, queueSize), Known: known,
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// load reads the identity of this server and creates it at the first start. It has to stay
// the same, because every subscription is made for it.
func (s *Service) load() error {
	r, err := s.app.FindFirstRecordByData("server_keys", "purpose", "push")
	if errors.Is(err, sql.ErrNoRows) {
		c, err := s.app.FindCachedCollectionByNameOrId("server_keys")
		if err != nil {
			return err
		}
		r = core.NewRecord(c)
		r.Load(map[string]any{"purpose": "push", "secret": kit.RandomToken()})
		if err := s.app.Save(r); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	s.id, err = newIdentity([]byte(r.GetString("secret")))
	return err
}

// SetClient replaces the HTTP client in tests.
func (s *Service) SetClient(c *http.Client) { s.client = c }

// Start sends queued messages until the context ends.
func (s *Service) Start(ctx context.Context) {
	s.wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case j := <-s.queue:
				s.deliver(ctx, j)
			}
		}
	})
}

// Wait returns when the last message was sent after Start has ended.
func (s *Service) Wait() { s.wg.Wait() }

// Flush sends everything that is queued. It is used without Start, in tests.
func (s *Service) Flush(ctx context.Context) {
	for {
		select {
		case j := <-s.queue:
			s.deliver(ctx, j)
		default:
			return
		}
	}
}

// Send queues a message for the devices of these people. It never blocks: when the queue is
// full, the message is lost, because nothing important may depend on it.
func (s *Service) Send(users []string, m Message) {
	if s.id == nil || len(users) == 0 {
		return
	}
	select {
	case s.queue <- job{users, m}:
	default:
		s.app.Logger().Warn("too many notifications; one was not sent")
	}
}

// Members queues a message for the members of an organization, except one.
func (s *Service) Members(company, except string, m Message) {
	if s.id == nil {
		return
	}
	list, err := s.app.FindAllRecords("memberships", dbx.HashExp{"company": company})
	if err != nil {
		return
	}
	var users []string
	for _, r := range list {
		if u := r.GetString("user"); u != except {
			users = append(users, u)
		}
	}
	s.Send(users, m)
}

func (s *Service) deliver(ctx context.Context, j job) {
	body, err := json.Marshal(j.m)
	if err != nil {
		return
	}
	for _, user := range j.users {
		list, err := s.app.FindAllRecords("push_subscriptions", dbx.HashExp{"user": user})
		if err != nil {
			continue
		}
		for _, r := range list {
			var kinds []string
			if err := r.UnmarshalJSONField("kinds", &kinds); err != nil || (j.m.Kind != "" && !slices.Contains(kinds, j.m.Kind)) {
				continue
			}
			if err := s.post(ctx, r, body); err != nil {
				s.app.Logger().Warn("a notification could not be sent", "error", err.Error())
			}
		}
	}
}

// errGone means that the browser does not want messages any more.
var errGone = errors.New("the subscription has ended")

func (s *Service) post(ctx context.Context, r *core.Record, body []byte) error {
	target, err := s.endpoint(r.GetString("endpoint"))
	if err != nil {
		return err
	}
	key, err1 := b64.DecodeString(r.GetString("p256dh"))
	auth, err2 := b64.DecodeString(r.GetString("auth"))
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	sealed, err := seal(body, key, auth)
	if err != nil {
		return err
	}
	header, err := s.id.authorization(target.Scheme+"://"+target.Host, s.contact, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(sealed))
	if err != nil {
		return errors.New("invalid address")
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", lifetime)
	req.Header.Set("Authorization", header)
	res, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s could not be reached", target.Host) // never the address, which is a secret
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return errors.Join(errGone, s.app.Delete(r))
	case res.StatusCode >= 300:
		return fmt.Errorf("%s answered with status %d", target.Host, res.StatusCode)
	}
	return nil
}

func (s *Service) endpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || !s.Known(u.Host) { // the host includes a port, which no known service has
		return nil, errors.New("this push service is not supported")
	}
	return u, nil
}

// Register installs the routes.
func (s *Service) Register(se *core.ServeEvent) error {
	if err := s.load(); err != nil {
		return err
	}
	limit := kit.NewLimiter(10*time.Second, 5)
	g := se.Router.Group(kit.Prefix)
	g.GET("/push", kit.Handle(func(e *core.RequestEvent) error {
		if _, err := kit.User(e); err != nil {
			return err
		}
		return e.JSON(http.StatusOK, map[string]any{"publicKey": s.id.public, "kinds": Kinds})
	}))
	g.POST("/push/subscribe", kit.Handle(s.subscribe))
	g.POST("/push/unsubscribe", kit.Handle(func(e *core.RequestEvent) error {
		r, err := s.own(e)
		if err != nil {
			return err
		}
		if r != nil {
			if err := e.App.Delete(r); err != nil {
				return err
			}
		}
		return e.NoContent(http.StatusNoContent)
	}))
	g.POST("/push/test", kit.Handle(func(e *core.RequestEvent) error {
		r, err := s.own(e)
		if err != nil {
			return err
		}
		if r == nil {
			return kit.ErrNotFound
		}
		if !limit.Allow(r.GetString("user")) {
			return kit.ErrRateLimited
		}
		body, _ := json.Marshal(Message{Title: "Motor Town Fleet", Body: "Notifications work on this device.", Path: "/profile", Tag: "test"})
		if err := s.post(e.Request.Context(), r, body); err != nil {
			e.App.Logger().Warn("a test notification could not be sent", "error", err.Error())
			return kit.Fail(http.StatusBadGateway, "push_failed", "The push service of your browser did not accept the message. Turn notifications off and on again.")
		}
		return e.NoContent(http.StatusNoContent)
	}))
	return nil
}

// own returns the subscription named in the request if it belongs to the user, or nil.
func (s *Service) own(e *core.RequestEvent) (*core.Record, error) {
	user, err := kit.User(e)
	if err != nil {
		return nil, err
	}
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if err := kit.Decode(e, 4<<10, &in); err != nil {
		return nil, err
	}
	r, err := e.App.FindFirstRecordByFilter("push_subscriptions", "endpoint = {:e} && user = {:u}", dbx.Params{"e": in.Endpoint, "u": user.Id})
	if err != nil {
		return nil, nil
	}
	return r, nil
}

func (s *Service) subscribe(e *core.RequestEvent) error {
	user, err := kit.User(e)
	if err != nil {
		return err
	}
	var in struct {
		Endpoint string   `json:"endpoint"`
		P256dh   string   `json:"p256dh"`
		Auth     string   `json:"auth"`
		Kinds    []string `json:"kinds"`
	}
	if err := kit.Decode(e, 4<<10, &in); err != nil {
		return err
	}
	key, err1 := b64.DecodeString(strings.TrimRight(in.P256dh, "="))
	auth, err2 := b64.DecodeString(strings.TrimRight(in.Auth, "="))
	if _, err := seal(nil, key, auth); err1 != nil || err2 != nil || err != nil || len(auth) != 16 {
		return kit.BadRequest("The browser sent an invalid key.")
	}
	if _, err := s.endpoint(in.Endpoint); err != nil || len(in.Endpoint) > 1000 {
		return kit.BadRequest("The push service of this browser is not supported.")
	}
	for _, k := range in.Kinds {
		if !slices.Contains(Kinds, k) {
			return kit.BadRequest("Unknown kind of notification.")
		}
	}
	if in.Kinds == nil {
		in.Kinds = []string{}
	}
	err = e.App.RunInTransaction(func(tx core.App) error {
		// Somebody else may have used this browser before. It belongs to one person at a time.
		r, err := tx.FindFirstRecordByData("push_subscriptions", "endpoint", in.Endpoint)
		if err != nil {
			c, err := tx.FindCachedCollectionByNameOrId("push_subscriptions")
			if err != nil {
				return err
			}
			r = core.NewRecord(c)
			old, err := tx.FindRecordsByFilter("push_subscriptions", "user = {:u}", "updated", 0, 0, dbx.Params{"u": user.Id})
			if err != nil {
				return err
			}
			for _, o := range old[:max(0, len(old)-perUser+1)] { // devices that are not used any more
				if err := tx.Delete(o); err != nil {
					return err
				}
			}
		}
		r.Load(map[string]any{"user": user.Id, "endpoint": in.Endpoint, "p256dh": b64.EncodeToString(key), "auth": b64.EncodeToString(auth), "kinds": in.Kinds})
		return tx.Save(r)
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}
