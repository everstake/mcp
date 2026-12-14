package dashboard

import (
	"context"

	"github.com/pkg/errors"
)

type (
	Chain struct {
		Chain             string  `json:"chain" jsonschema:"Chain name"`
		Description       string  `json:"description,omitempty" jsonschema:"Chain description"`
		URL               string  `json:"url,omitempty" jsonschema:"URL slug for chain"`
		Status            string  `json:"status,omitempty" jsonschema:"Chain status"`
		LogoWhite         string  `json:"logo_white,omitempty"`
		LogoBlack         string  `json:"logo_black,omitempty"`
		Website           string  `json:"website,omitempty" jsonschema:"Chain official website"`
		RewardFrequency   string  `json:"reward_frequency,omitempty" jsonschema:"Frequency of reward distribution"`
		UnboundPeriod     string  `json:"unbound_period,omitempty" jsonschema:"Unbounding period duration"`
		Picture           string  `json:"picture,omitempty" jsonschema:"Chain logo image URL"`
		CreatedAt         string  `json:"created_at,omitempty" jsonschema:"Timestamp when chain was created"`
		UpdatedAt         string  `json:"updated_at,omitempty" jsonschema:"Timestamp of last update"`
		CurrencyCode      string  `json:"currency_code,omitempty" jsonschema:"Currency code (e.g., eth, btc)"`
		CurrencyCreatedAt string  `json:"currency_created_at,omitempty" jsonschema:"Timestamp when currency was created"`
		CurrencyUpdatedAt string  `json:"currency_updated_at,omitempty" jsonschema:"Timestamp of currency last update"`
		Fee               float64 `json:"fee,omitempty" jsonschema:"Staking fee percentage"`
		Apr               float64 `json:"apr,omitempty" jsonschema:"Annual percentage rate for staking"`
		TotalDelegated    float64 `json:"total_delegated,omitempty" jsonschema:"Total amount delegated"`
	}
)

func (d *Dashboard) GetChains(ctx context.Context) ([]Chain, error) {
	res, err := get[[]Chain](d, ctx, "/chains")
	if err != nil {
		return nil, errors.Wrap(err, "failed to fetch")
	}
	return res, nil
}
