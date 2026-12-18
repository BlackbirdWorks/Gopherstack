package sesv2

import "fmt"

// ---- account ----

// Real types.PricingPlan enum values (aws-sdk-go-v2/service/sesv2/types/enums.go).
const (
	pricingPlanNone       = "NONE"
	pricingPlanEssentials = "ESSENTIALS"
	pricingPlanPro        = "PRO"
	pricingPlanEnterprise = "ENTERPRISE"
)

const (
	sharedPoolGlobal   = "GLOBAL"
	sharedPoolRegional = "REGIONAL"
)

// AccountDetails stores account-level SESv2 settings.
type AccountDetails struct {
	VdmAttributes          map[string]any `json:"vdmAttributes,omitempty"`
	MailType               string         `json:"mailType"`
	WebsiteURL             string         `json:"websiteURL"`
	ContactLanguage        string         `json:"contactLanguage"`
	UseCaseName            string         `json:"useCaseName"`
	PricingPlan            string         `json:"pricingPlan,omitempty"`
	SharedPoolDeliveryMode string         `json:"sharedPoolDeliveryMode,omitempty"`
	SuppressionAttributes  []string       `json:"suppressionAttributes,omitempty"`
	SendingEnabled         bool           `json:"sendingEnabled"`
	AutoWarmupEnabled      bool           `json:"autoWarmupEnabled,omitempty"`
}

// GetAccount returns the account details.
func (b *InMemoryBackend) GetAccount() (*AccountDetails, error) {
	b.mu.RLock("GetAccount")
	defer b.mu.RUnlock()

	if b.accountDetails == nil {
		return &AccountDetails{SendingEnabled: true}, nil
	}

	cp := *b.accountDetails

	return &cp, nil
}

// PutAccountDetails stores account details.
func (b *InMemoryBackend) PutAccountDetails(details *AccountDetails) error {
	b.mu.Lock("PutAccountDetails")
	defer b.mu.Unlock()

	acct := b.accountLocked()
	acct.MailType = details.MailType
	acct.WebsiteURL = details.WebsiteURL
	acct.ContactLanguage = details.ContactLanguage
	acct.UseCaseName = details.UseCaseName

	return nil
}

// accountLocked returns the account record, creating it with the default of sending enabled.
func (b *InMemoryBackend) accountLocked() *AccountDetails {
	if b.accountDetails == nil {
		b.accountDetails = &AccountDetails{SendingEnabled: true}
	}

	return b.accountDetails
}

// PutAccountSendingAttributes sets the sending enabled flag.
func (b *InMemoryBackend) PutAccountSendingAttributes(sendingEnabled bool) error {
	b.mu.Lock("PutAccountSendingAttributes")
	defer b.mu.Unlock()

	b.accountLocked().SendingEnabled = sendingEnabled

	return nil
}

func (b *InMemoryBackend) PutAccountSuppressionAttributes(suppressedReasons []string) error {
	b.mu.Lock("PutAccountSuppressionAttributes")
	defer b.mu.Unlock()

	reasons := make([]string, len(suppressedReasons))
	copy(reasons, suppressedReasons)
	b.accountLocked().SuppressionAttributes = reasons

	return nil
}

// PutAccountPricingAttributes sets the account's active pricing plan.
// Real SES v2 validates Plan against the PricingPlan enum (NONE/ESSENTIALS/
// PRO/ENTERPRISE); an unrecognized value is a BadRequestException.
func (b *InMemoryBackend) PutAccountPricingAttributes(plan string) error {
	switch plan {
	case pricingPlanNone, pricingPlanEssentials, pricingPlanPro, pricingPlanEnterprise:
	default:
		return fmt.Errorf(
			"%w: Plan must be one of %s, %s, %s, %s, got %q",
			ErrInvalidInput, pricingPlanNone, pricingPlanEssentials, pricingPlanPro, pricingPlanEnterprise, plan,
		)
	}

	b.mu.Lock("PutAccountPricingAttributes")
	defer b.mu.Unlock()

	b.accountLocked().PricingPlan = plan

	return nil
}

// PutAccountDeliveryAttributes sets the shared pool delivery mode (GLOBAL or REGIONAL).
func (b *InMemoryBackend) PutAccountDeliveryAttributes(mode string) error {
	if mode != sharedPoolGlobal && mode != sharedPoolRegional {
		return fmt.Errorf("%w: SharedPoolDeliveryMode must be %s or %s, got %q",
			ErrInvalidInput, sharedPoolGlobal, sharedPoolRegional, mode)
	}

	b.mu.Lock("PutAccountDeliveryAttributes")
	defer b.mu.Unlock()

	b.accountLocked().SharedPoolDeliveryMode = mode

	return nil
}

func (b *InMemoryBackend) PutAccountDedicatedIPWarmupAttributes(autoWarmupEnabled bool) error {
	b.mu.Lock("PutAccountDedicatedIPWarmupAttributes")
	defer b.mu.Unlock()

	b.accountLocked().AutoWarmupEnabled = autoWarmupEnabled

	return nil
}

// GetBlacklistReports reports every requested IP as not blacklisted -- this
// backend has no real DNS blacklist data source to check against.
func (b *InMemoryBackend) GetBlacklistReports(ipAddresses []string) (map[string][]string, error) {
	reports := make(map[string][]string, len(ipAddresses))
	for _, ip := range ipAddresses {
		reports[ip] = []string{}
	}

	return reports, nil
}
