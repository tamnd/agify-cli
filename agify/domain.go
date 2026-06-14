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

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "agify",
		Hosts:  []string{"api.agify.io", "api.genderize.io", "api.nationalize.io"},
		Identity: kit.Identity{
			Binary: "agify",
			Short:  "Predict age, gender, and nationality from a first name.",
			Long: `agify predicts demographic attributes of a person based on their first name.

It calls the free Agify.io family of APIs (no key required):
  age         — predicted age and sample count
  gender      — predicted gender and probability
  nationality — ranked list of country probabilities

Pass --country to narrow age or gender predictions to a specific country
(ISO 3166-1 alpha-2 code). Use the batch sub-commands to predict up to
10 names in one request.`,
			Site: "agify.io",
			Repo: "https://github.com/tamnd/agify-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:     "age",
		Group:    "read",
		Single:   true,
		Summary:  "Predict age for a first name",
		URIType:  "name",
		Resolver: true,
		Args:     []kit.Arg{{Name: "name", Help: "first name to look up"}},
	}, ageOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "gender",
		Group:   "read",
		Single:  true,
		Summary: "Predict gender for a first name",
		URIType: "name",
		Args:    []kit.Arg{{Name: "name", Help: "first name to look up"}},
	}, genderOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "nationality",
		Group:   "read",
		Single:  true,
		Summary: "Predict nationality for a first name",
		URIType: "name",
		Args:    []kit.Arg{{Name: "name", Help: "first name to look up"}},
	}, nationalityOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "batch-age",
		Group:   "read",
		List:    true,
		Summary: "Predict age for multiple names",
		URIType: "name",
		Args:    []kit.Arg{{Name: "names", Help: "first names to look up", Variadic: true}},
	}, batchAgeOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "batch-gender",
		Group:   "read",
		List:    true,
		Summary: "Predict gender for multiple names",
		URIType: "name",
		Args:    []kit.Arg{{Name: "names", Help: "first names to look up", Variadic: true}},
	}, batchGenderOp)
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

type ageInput struct {
	Name    string  `kit:"arg"  help:"first name to look up"`
	Country string  `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client `kit:"inject"`
}

type genderInput struct {
	Name    string  `kit:"arg"  help:"first name to look up"`
	Country string  `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client `kit:"inject"`
}

type nationalityInput struct {
	Name   string  `kit:"arg"  help:"first name to look up"`
	Client *Client `kit:"inject"`
}

type batchAgeInput struct {
	Names   []string `kit:"arg"  help:"first names to look up"`
	Country string   `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client  `kit:"inject"`
}

type batchGenderInput struct {
	Names   []string `kit:"arg"  help:"first names to look up"`
	Country string   `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client  `kit:"inject"`
}

// --- handlers ---

func ageOp(ctx context.Context, in ageInput, emit func(*AgeResult) error) error {
	r, err := in.Client.PredictAge(ctx, in.Name, in.Country)
	if err != nil {
		return err
	}
	return emit(r)
}

func genderOp(ctx context.Context, in genderInput, emit func(*GenderResult) error) error {
	r, err := in.Client.PredictGender(ctx, in.Name, in.Country)
	if err != nil {
		return err
	}
	return emit(r)
}

func nationalityOp(ctx context.Context, in nationalityInput, emit func(*NationalityResult) error) error {
	r, err := in.Client.PredictNationality(ctx, in.Name)
	if err != nil {
		return err
	}
	return emit(r)
}

func batchAgeOp(ctx context.Context, in batchAgeInput, emit func(*AgeResult) error) error {
	rs, err := in.Client.BatchAge(ctx, in.Names, in.Country)
	if err != nil {
		return err
	}
	for i := range rs {
		if err := emit(&rs[i]); err != nil {
			return err
		}
	}
	return nil
}

func batchGenderOp(ctx context.Context, in batchGenderInput, emit func(*GenderResult) error) error {
	rs, err := in.Client.BatchGender(ctx, in.Names, in.Country)
	if err != nil {
		return err
	}
	for i := range rs {
		if err := emit(&rs[i]); err != nil {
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
