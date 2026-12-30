package dogado

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/qdm12/ddns-updater/internal/models"
	"github.com/qdm12/ddns-updater/internal/provider/constants"
	ddnserrors "github.com/qdm12/ddns-updater/internal/provider/errors"
	"github.com/qdm12/ddns-updater/internal/provider/headers"
	"github.com/qdm12/ddns-updater/internal/provider/utils"
	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
)

type Provider struct {
	domain     string
	owner      string
	ipVersion  ipversion.IPVersion
	ipv6Suffix netip.Prefix
	password   string
}

func New(data json.RawMessage, domain, owner string,
	ipVersion ipversion.IPVersion, ipv6Suffix netip.Prefix) (
	provider *Provider, err error,
) {
	var providerSpecificSettings struct {
		Password string `json:"password"`
	}
	err = json.Unmarshal(data, &providerSpecificSettings)
	if err != nil {
		return nil, fmt.Errorf("json decoding provider specific settings: %w", err)
	}

	err = validateSettings(domain, providerSpecificSettings.Password)
	if err != nil {
		return nil, fmt.Errorf("validating provider specific settings: %w", err)
	}

	return &Provider{
		domain:     domain,
		owner:      owner,
		ipVersion:  ipVersion,
		ipv6Suffix: ipv6Suffix,
		password:   providerSpecificSettings.Password,
	}, nil
}

func validateSettings(domain, password string) (err error) {
	err = utils.CheckDomain(domain)
	if err != nil {
		return fmt.Errorf("domain is not valid: %w", err)
	}

	if password == "" {
		return errors.New("password is not set")
	}
	return nil
}

func (p *Provider) String() string {
	return utils.ToString(p.domain, p.owner, constants.Dogado, p.ipVersion)
}

func (p *Provider) Domain() string {
	return p.domain
}

func (p *Provider) Owner() string {
	return p.owner
}

func (p *Provider) IPVersion() ipversion.IPVersion {
	return p.ipVersion
}

func (p *Provider) IPv6Suffix() netip.Prefix {
	return p.ipv6Suffix
}

func (p *Provider) Proxied() bool {
	return false
}

func (p *Provider) BuildDomainName() string {
	return utils.BuildDomainName(p.owner, p.domain)
}

func (p *Provider) HTML() models.HTMLRow {
	return models.HTMLRow{
		Domain:    fmt.Sprintf("<a href=\"http://%s\">%s</a>", p.BuildDomainName(), p.BuildDomainName()),
		Owner:     p.Owner(),
		Provider:  "<a href=\"https://www.dogado.de/\">dogado</a>",
		IPVersion: p.ipVersion.String(),
	}
}

// Update updates the A or AAAA record with the IP address given.
// The ip parameter is only documented for IPv4 addresses, but an
// IPv6 address is accepted as well and updates the AAAA record.
// See https://www.dogado.de/support/domains-dns/domainverwaltung-dns/dyndns-in-onehome-einrichten
func (p *Provider) Update(ctx context.Context, client *http.Client, ip netip.Addr) (newIP netip.Addr, err error) {
	u := url.URL{
		Scheme: "https",
		Host:   "onehome.dogado.de",
		Path:   "/dynDns/update",
	}
	values := url.Values{}
	values.Set("login", p.BuildDomainName())
	values.Set("password", p.password)
	values.Set("ip", ip.String())
	u.RawQuery = values.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("creating http request: %w", err)
	}
	headers.SetUserAgent(request)

	response, err := client.Do(request)
	if err != nil {
		// Drop the URL from the error message since it contains the password.
		var urlError *url.Error
		if errors.As(err, &urlError) {
			err = urlError.Err
		}
		return netip.Addr{}, fmt.Errorf("doing http request: %w", err)
	}
	defer response.Body.Close()

	body, err := utils.ReadAndCleanBody(response.Body)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("reading response: %w", err)
	}

	switch {
		case response.StatusCode == http.StatusOK && strings.HasPrefix(body, "ip updated"):
			return ip, nil
		case response.StatusCode == http.StatusOK:
			return netip.Addr{}, fmt.Errorf("unknown response received: %s", utils.ToSingleLine(body))
		case response.StatusCode == http.StatusNotFound && strings.Contains(body, "record not found"):
			return netip.Addr{}, fmt.Errorf("%w", ddnserrors.ErrRecordNotFound)
		case response.StatusCode == http.StatusUnauthorized:
			return netip.Addr{}, fmt.Errorf("bad authentication: %s", utils.ToSingleLine(body))
		default:
			return netip.Addr{}, fmt.Errorf("HTTP status is not valid: %d: %s",
				response.StatusCode, utils.ToSingleLine(body))
		}
}
