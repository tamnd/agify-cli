package agify

import (
	"context"
	"net/url"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes agify as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/agify-cli/agify"
//
// The init below registers it; the host then dereferences agify:// URIs by
// routing to the operations Register installs. The same Domain also builds the
// standalone agify binary (see cli.NewApp), so the binary and a host share one
// source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the agify driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "agify",
		Hosts:  []string{"api.agify.io", "agify.io"},
		Identity: kit.Identity{
			Binary: "agify",
			Short:  "Predict age from a first name.",
			Long: `agify predicts the age of a person based on their first name.

It calls the free Agify.io API (no key required) and prints a JSON record with
the predicted age, the sample count, and the name. Pass --country to narrow the
prediction to a specific country (ISO alpha-2 code). Use the batch sub-command
to predict up to 10 names in one request.`,
			Site: "agify.io",
			Repo: "https://github.com/tamnd/agify-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:     "predict",
		Group:    "read",
		Single:   true,
		Summary:  "Predict age for a first name",
		URIType:  "name",
		Resolver: true,
		Args:     []kit.Arg{{Name: "name", Help: "first name to look up"}},
	}, predictAge)

	kit.Handle(app, kit.OpMeta{
		Name:    "batch",
		Group:   "read",
		List:    true,
		Summary: "Predict age for multiple names",
		URIType: "name",
		Args:    []kit.Arg{{Name: "names", Help: "first names to look up", Variadic: true}},
	}, batchAge)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- inputs ---

type predictInput struct {
	Name    string  `kit:"arg"  help:"first name to look up"`
	Country string  `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client `kit:"inject"`
}

type batchInput struct {
	Names   []string `kit:"arg"  help:"first names to look up"`
	Country string   `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client  `kit:"inject"`
}

// --- handlers ---

func predictAge(ctx context.Context, in predictInput, emit func(*Prediction) error) error {
	p, err := in.Client.Predict(ctx, in.Name, in.Country)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

func batchAge(ctx context.Context, in batchInput, emit func(*Prediction) error) error {
	ps, err := in.Client.Batch(ctx, in.Names, in.Country)
	if err != nil {
		return mapErr(err)
	}
	for i := range ps {
		if err := emit(&ps[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	id = namePart(input)
	if id == "" {
		return "", "", errs.Usage("unrecognized agify reference: %q", input)
	}
	return "name", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "name" {
		return "", errs.Usage("agify has no resource type %q", uriType)
	}
	return "https://api.agify.io?name=" + url.QueryEscape(id), nil
}

// --- helpers ---

// namePart extracts the first name from any accepted input: a bare name, a
// full api.agify.io URL, or an agify://name/<name> URI.
func namePart(input string) string {
	input = strings.TrimSpace(input)
	if u, err := url.Parse(input); err == nil {
		switch u.Scheme {
		case "http", "https":
			if n := u.Query().Get("name"); n != "" {
				return n
			}
		case "agify":
			return strings.Trim(u.Path, "/")
		}
	}
	return strings.Trim(input, "/")
}

func mapErr(err error) error {
	return err
}
