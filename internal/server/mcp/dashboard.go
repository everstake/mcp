package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	mcp_server "mcp-server"
	"mcp-server/pkg/everstake/dashboard"
	"mcp-server/pkg/log"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	globalStatsCacheKey = "dashboard-global-stats"
	chainsCacheKey      = "dashboard-chains"

	percentDivisor = 100.0
	monthsPerYear  = 12.0

	chainStatusActive = "active"
	aprUnavailable    = "not published"

	noAprMsg = "Everstake does not publish an APR for %s, so staking rewards cannot be estimated for it."

	nonPositiveAmountMsg = "The amount to stake must be greater than 0."
	noNetworkMsg         = "Specify either a network or a currency to estimate rewards for."

	privacyNoticeNotAcceptedMsg = "The inquiry was not submitted: Everstake's privacy notice " +
		"has not been accepted. The notice is available at https://everstake.com/privacy-notice."

	submissionFailedMsg = "The inquiry could not be submitted. Everstake's contact form is " +
		"available at https://everstake.com/contact-us."
)

func processDashboardError(err error) (*sdkmcp.CallToolResult, error) {
	var bodyErr dashboard.BodyError
	if errors.As(err, &bodyErr) {
		return nil, err
	}
	return &sdkmcp.CallToolResult{
		IsError: true,
		Content: []sdkmcp.Content{
			&sdkmcp.TextContent{Text: submissionFailedMsg},
		},
	}, nil
}

func (s *MCPServer) GetUptimeMetrics(ctx context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
	if cached, found := s.cache.Get(globalStatsCacheKey); found {
		val, ok := cached.(*dashboard.GlobalStatsValue)
		if ok {
			uptimeStr := fmt.Sprint(val.ServiceUptime)
			return newTextResult(uptimeStr), nil
		}
		log.Logger.Warn("invalid cache type for global stats")
	}

	globalStats, err := s.dashboard.GetGlobalStats(ctx)
	if err != nil {
		log.Logger.Error("failed to get global stats from dashboard", log.E(err))
		return nil, ErrFailedToFetchDashboard
	}

	return newTextResult(fmt.Sprint(globalStats.ServiceUptime)), nil
}

func (s *MCPServer) GetChains(ctx context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
	chains, err := s.fetchChains(ctx)
	if err != nil {
		log.Logger.Error("failed to get chains from dashboard", log.E(err))
		return nil, ErrFailedToFetchDashboard
	}

	// A new slice: fetchChains hands back the cached one.
	active := make([]dashboard.Chain, 0, len(chains))
	for _, chain := range chains {
		if chain.Status == chainStatusActive {
			active = append(active, chain)
		}
	}

	result, err := newJSONResult(active)
	if err != nil {
		log.Logger.Error("failed to build chains result", log.E(err))
		return nil, ErrFailedToFetchDashboard
	}

	return result, nil
}

// Placeholders in the get_products text, mapped to the chain supplying the APR.
// Network names and URLs stay hardcoded in the YAML; only a formatted number is
// ever substituted, so no feed-controlled text can reach the response.
var productAPRPlaceholders = map[string]string{
	"{{ETHEREUM_APR}}": "Ethereum",
	"{{SOLANA_APR}}":   "Solana",
	"{{APTOS_APR}}":    "Aptos",
	"{{POLYGON_APR}}":  "Polygon",
}

func (s *MCPServer) GetProducts(ctx context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
	chains, err := s.fetchChains(ctx)
	if err != nil {
		log.Logger.Error("failed to get chains for products", log.E(err))
		return nil, ErrFailedToFetchDashboard
	}

	aprByChain := make(map[string]float64, len(chains))
	for _, chain := range chains {
		aprByChain[chain.Chain] = chain.Apr
	}

	replacements := make([]string, 0, len(productAPRPlaceholders)*2)
	for placeholder, chainName := range productAPRPlaceholders {
		value := aprUnavailable
		if apr, ok := aprByChain[chainName]; ok && apr > 0 {
			value = fmt.Sprintf("%.2f%%", apr)
		}
		replacements = append(replacements, placeholder, value)
	}

	// Replacer makes a single pass and never rescans what it inserted.
	text := strings.NewReplacer(replacements...).Replace(s.mcpConfig.GetProducts.StaticResponse)

	return newTextResult(text), nil
}

type StakingCalculatorRequest struct {
	// omitempty is what keeps these two out of the schema's required list.
	Network  string  `json:"network,omitempty" jsonschema:"The blockchain network to stake on, e.g. Ethereum, Solana, etc."`
	Currency string  `json:"currency,omitempty" jsonschema:"The ticker symbol of the cryptocurrency to stake, e.g. ETH, SOL, etc."`
	Amount   float64 `json:"amount" jsonschema:"The amount of cryptocurrency to stake."`
}

type StakingCalculatorResponse struct {
	Network                 string  `json:"network"`
	Ticker                  string  `json:"ticker"`
	NetAPRUsed              string  `json:"net_apr_used"`
	Currency                string  `json:"currency"`
	StakingURL              string  `json:"staking_url"`
	Disclaimer              string  `json:"disclaimer"`
	AmountStaked            float64 `json:"amount_staked"`
	EstimatedAnnualRewards  float64 `json:"estimated_annual_rewards"`
	EstimatedMonthlyRewards float64 `json:"estimated_monthly_rewards"`
}

func (s *MCPServer) StakingCalculator(ctx context.Context, _ *sdkmcp.CallToolRequest, input StakingCalculatorRequest) (*sdkmcp.CallToolResult, any, error) {
	if input.Amount <= 0 {
		return &sdkmcp.CallToolResult{
			IsError: true,
			Content: []sdkmcp.Content{
				&sdkmcp.TextContent{Text: nonPositiveAmountMsg},
			},
		}, nil, nil
	}

	requested := input.Network
	if requested == "" {
		requested = input.Currency
	}
	if requested == "" {
		return &sdkmcp.CallToolResult{
			IsError: true,
			Content: []sdkmcp.Content{
				&sdkmcp.TextContent{Text: noNetworkMsg},
			},
		}, nil, nil
	}

	chains, err := s.fetchChains(ctx)
	if err != nil {
		log.Logger.Error("failed to get chains for staking calculator", log.E(err))
		return nil, nil, ErrFailedToFetchDashboard
	}

	// An empty input must never match a chain field that is also empty.
	matches := func(field, value string) bool {
		return value != "" && strings.EqualFold(field, value)
	}

	// currency/chain matching either currency/chain in chains
	chainIx := slices.IndexFunc(chains, func(ch dashboard.Chain) bool {
		return matches(ch.CurrencyCode, input.Currency) || matches(ch.Chain, input.Network) ||
			matches(ch.Chain, input.Currency) || matches(ch.CurrencyCode, input.Network)
	})
	if chainIx == -1 {
		log.Logger.Warn("unsupported network for staking calculator", log.V("requested", requested))
		return nil, nil, fmt.Errorf("unsupported network: %s", requested)
	}
	chain := chains[chainIx]

	// Covers both networks that publish no APR and those still in development.
	if chain.Apr <= 0 {
		return newTextResult(fmt.Sprintf(noAprMsg, chain.Chain)), nil, nil
	}

	apr := chain.Apr
	annualRewards := input.Amount * (apr / percentDivisor)
	monthlyRewards := annualRewards / monthsPerYear

	stakingURL := fmt.Sprintf("https://stake.everstake.com/dashboard/stake/%s/", strings.ToLower(chain.Chain))

	response := StakingCalculatorResponse{
		Network:                 chain.Chain,
		Ticker:                  strings.ToUpper(chain.CurrencyCode),
		AmountStaked:            input.Amount,
		NetAPRUsed:              fmt.Sprintf("%.2f%%", apr),
		EstimatedAnnualRewards:  annualRewards,
		EstimatedMonthlyRewards: monthlyRewards,
		Currency:                strings.ToUpper(chain.CurrencyCode),
		StakingURL:              stakingURL,
		Disclaimer:              "Estimates are based on the current net APR, with Everstake's fee already deducted, and are not guaranteed. APR fluctuates based on network conditions, total stake, and validator performance.",
	}

	return nil, response, nil
}

func (s *MCPServer) RequestIntegration(ctx context.Context, _ *sdkmcp.CallToolRequest, input *dashboard.PDLead) (*sdkmcp.CallToolResult, any, error) {
	// The schema can require the field but not the value true.
	if !input.AgreePrivacy {
		return &sdkmcp.CallToolResult{
			IsError: true,
			Content: []sdkmcp.Content{
				&sdkmcp.TextContent{Text: privacyNoticeNotAcceptedMsg},
			},
		}, nil, nil
	}

	input.LeadSource = dashboard.LeadSourceMCP

	err := s.dashboard.CreatePDLead(ctx, input)
	if err != nil {
		log.Logger.Error("failed to create pd lead", log.E(err))
		resp, processedErr := processDashboardError(err)
		return resp, nil, processedErr
	}

	return newTextResult("Your inquiry has been submitted. Everstake's team will be in touch shortly."), nil, nil
}

func (s *MCPServer) fetchChains(ctx context.Context) ([]dashboard.Chain, error) {
	if cached, found := s.cache.Get(chainsCacheKey); found {
		if chains, ok := cached.([]dashboard.Chain); ok {
			return chains, nil
		}
		log.Logger.Warn("invalid cache type for chains")
	}

	chains, err := s.dashboard.GetChains(ctx)
	if err != nil {
		return nil, err
	}

	// Clear unnecessary data
	for i := range chains {
		chains[i].LogoBlack = ""
		chains[i].LogoWhite = ""
	}

	s.cache.Set(chainsCacheKey, chains, mcp_server.DashboardCacheTTL)
	return chains, nil
}
