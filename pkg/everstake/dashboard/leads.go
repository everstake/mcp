package dashboard

import (
	"context"
	"encoding/json"

	"github.com/pkg/errors"
)

const LeadSourceMCP = "MCP"

type PDLead struct {
	FirstName   string `json:"first_name" jsonschema:"First name of the contact" required:"true"`
	LastName    string `json:"last_name" jsonschema:"Last name of the contact" required:"true"`
	Email       string `json:"work_email" jsonschema:"Work email address of the contact" required:"true"`
	CompanyName string `json:"company_name,omitempty" jsonschema:"Name of the company" required:"true"`
	CompanyType string `json:"company_type,omitempty" jsonschema:"Type of company" enum:"[Custodian,Wallet,Exchange,Asset Manager,Treasury,Family Office,Individual Investor,Other" required:"true"`
	CompanySite string `json:"company_site,omitempty" jsonschema:"Company website URL (optional, can be inferred from email domain)" required:"true"`

	JobTitle               string `json:"job_title,omitempty" jsonschema:"Job title of the contact"`
	PrimaryRegion          string `json:"primary_region,omitempty" jsonschema:"Primary region of the company: North America, Europe, LATAM, APAC, MENA"`
	ProductOfInterest      string `json:"product_of_interest,omitempty" jsonschema:"Product of interest: Staking, Vaults, Data & Analytics"`
	CustodySolution        string `json:"custody_solution,omitempty" jsonschema:"Custody solution: Anchorage, BitGo, Circle, Coinbase Custody, Copper, Fireblocks, Gemini, Ledger Enterprise, MetaMask, Sygnum, Taurus Group, Self Custody, Other"`
	ApproximateStakeSize   string `json:"approximate_stake_size,omitempty" jsonschema:"Approximate stake size: <$1M, $2M–$5M, $5M–$10M, >$10M"`
	ImplementationTimeline string `json:"implementation_timeline,omitempty" jsonschema:"Implementation timeline: ASAP, 1–3 Months, 3+ Months"`
	// json:"-" keeps it out of the input schema; the server assigns it.
	LeadSource string `json:"-"`

	// No omitempty: that is what marks it required in the generated schema.
	AgreePrivacy   bool `json:"agree_privacy" jsonschema:"Whether the contact has accepted Everstake's privacy notice at https://everstake.com/privacy-notice. Must be true; a submission is rejected otherwise"`
	SendNewsletter bool `json:"agree_news,omitempty" jsonschema:"Whether the contact consents to receive Everstake marketing communications"`
}

// Re-attaches LeadSource, which PDLead hides from JSON.
type leadPayload struct {
	*PDLead
	LeadSource string `json:"lead_source"`
}

// CreatePDLead submits a lead to the dashboard backend. The backend returns 200 with an empty body on success.
func (d *Dashboard) CreatePDLead(ctx context.Context, lead *PDLead) error {
	payload, err := json.Marshal(leadPayload{PDLead: lead, LeadSource: lead.LeadSource})
	if err != nil {
		return errors.Wrap(err, "failed to marshal lead")
	}
	return post(d, ctx, "/pd/lead", payload)
}
