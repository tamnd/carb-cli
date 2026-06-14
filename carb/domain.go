// Package carb exposes the UK Carbon Intensity API as a kit Domain driver.
//
// A multi-domain host (ant) enables it with a single blank import:
//
//	import _ "github.com/tamnd/carb-cli/carb"
//
// The same Domain also builds the standalone carb binary (see cli.NewApp).
package carb

import (
	"context"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the carb driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "carb",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "carb",
			Short:  "UK carbon intensity and generation mix from the National Grid",
			Long: `carb fetches current carbon intensity, generation mix breakdowns,
and intensity factors from the free UK Carbon Intensity API
(api.carbonintensity.org.uk). No API key required.`,
			Site: Host,
			Repo: "https://github.com/tamnd/carb-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// current: current national carbon intensity
	kit.Handle(app, kit.OpMeta{
		Name:    "current",
		Group:   "read",
		List:    true,
		Summary: "Fetch current national carbon intensity",
	}, currentOp)

	// date: all 30-min periods for a date
	kit.Handle(app, kit.OpMeta{
		Name:    "date",
		Group:   "read",
		List:    true,
		Summary: "Fetch all intensity periods for a date (YYYY-MM-DD)",
	}, dateOp)

	// mix: current generation mix
	kit.Handle(app, kit.OpMeta{
		Name:    "mix",
		Group:   "read",
		List:    true,
		Summary: "Fetch current generation mix breakdown by fuel type",
	}, mixOp)

	// factors: carbon intensity factors by fuel type
	kit.Handle(app, kit.OpMeta{
		Name:    "factors",
		Group:   "read",
		List:    true,
		Summary: "Fetch carbon intensity factors by fuel type",
	}, factorsOp)
}

// newClient builds the client from host-resolved config.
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

type noInput struct {
	Client *Client `kit:"inject"`
}

type dateInput struct {
	Date   string  `kit:"flag" help:"date in YYYY-MM-DD format"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func currentOp(ctx context.Context, in noInput, emit func(Intensity) error) error {
	items, err := in.Client.Current(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := emit(item); err != nil {
			return err
		}
	}
	return nil
}

func dateOp(ctx context.Context, in dateInput, emit func(Intensity) error) error {
	items, err := in.Client.Date(ctx, in.Date)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := emit(item); err != nil {
			return err
		}
	}
	return nil
}

func mixOp(ctx context.Context, in noInput, emit func(GenFuel) error) error {
	gen, err := in.Client.Generation(ctx)
	if err != nil {
		return err
	}
	for _, f := range gen.Mix {
		if err := emit(f); err != nil {
			return err
		}
	}
	return nil
}

func factorsOp(ctx context.Context, in noInput, emit func(Factor) error) error {
	factors, err := in.Client.Factors(ctx)
	if err != nil {
		return err
	}
	for _, f := range factors {
		if err := emit(f); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns an input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("empty carb reference")
	}
	return "intensity", input, nil
}

// Locate returns the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "intensity":
		return "https://" + Host + "/intensity/date/" + id, nil
	default:
		return "", errs.Usage("carb has no resource type %q", uriType)
	}
}
