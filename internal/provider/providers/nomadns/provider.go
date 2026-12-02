package nomadns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/qdm12/ddns-updater/internal/models"
	"github.com/qdm12/ddns-updater/internal/provider/constants"
	ddnserrors "github.com/qdm12/ddns-updater/internal/provider/errors"
	"github.com/qdm12/ddns-updater/internal/provider/headers"
	"github.com/qdm12/ddns-updater/internal/provider/utils"
	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
)

const zone = "nomadns.net"

type Provider struct {
	domain     string
	owner      string
	ipVersion  ipversion.IPVersion
	ipv6Suffix netip.Prefix
	username   string
	password   string
}

func New(data json.RawMessage, domain, owner string,
	ipVersion ipversion.IPVersion, ipv6Suffix netip.Prefix) (
	provider *Provider, err error,
) {
	var providerSpecificSettings struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	err = json.Unmarshal(data, &providerSpecificSettings)
	if err != nil {
		return nil, fmt.Errorf("json decoding provider specific settings: %w", err)
	}

	err = validateSettings(domain, owner,
		providerSpecificSettings.Username, providerSpecificSettings.Password)
	if err != nil {
		return nil, fmt.Errorf("validating provider specific settings: %w", err)
	}

	return &Provider{
		domain:     domain,
		owner:      owner,
		ipVersion:  ipVersion,
		ipv6Suffix: ipv6Suffix,
		username:   providerSpecificSettings.Username,
		password:   providerSpecificSettings.Password,
	}, nil
}

func validateSettings(domain, owner, username, password string) (err error) {
	err = utils.CheckDomain(domain)
	if err != nil {
		return fmt.Errorf("domain is not valid: %w", err)
	}

	switch {
	case domain != zone && !strings.HasSuffix(domain, "."+zone):
		return fmt.Errorf("domain is not valid: %q must be within %q", domain, zone)
	case domain == zone && owner == "@":
		return fmt.Errorf("domain is not valid: %q must be a subdomain of %q", domain, zone)
	case strings.Contains(owner, "*"):
		return fmt.Errorf("owner cannot contain \"*\": %s", owner)
	case username == "":
		return errors.New("username is not set")
	case password == "":
		return errors.New("password is not set")
	}
	return nil
}

func (p *Provider) String() string {
	return utils.ToString(p.domain, p.owner, constants.Nomadns, p.ipVersion)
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
		Provider:  "<a href=\"https://nomadns.net\">Nomadns</a>",
		IPVersion: p.ipVersion.String(),
	}
}

// Update updates the IP address for the provider.
// See https://nomadns.net/en/docs/api/
func (p *Provider) Update(ctx context.Context, client *http.Client, ip netip.Addr) (newIP netip.Addr, err error) {
	u := url.URL{
		Scheme: "https",
		User:   url.UserPassword(p.username, p.password),
		Host:   "api.nomadns.net",
		Path:   "/nic/update",
	}
	values := url.Values{}
	values.Set("hostname", utils.BuildURLQueryHostname(p.owner, p.domain))
	values.Set("myip", ip.String())
	u.RawQuery = values.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("creating http request: %w", err)
	}
	headers.SetUserAgent(request)

	response, err := client.Do(request)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("doing http request: %w", err)
	}
	defer response.Body.Close()

	s, err := utils.ReadAndCleanBody(response.Body)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("reading response: %w", err)
	}

	switch response.StatusCode {
	case http.StatusOK, http.StatusBadRequest, http.StatusUnauthorized, http.StatusServiceUnavailable:
	default:
		return netip.Addr{}, fmt.Errorf("HTTP status is not valid: %d: %s",
			response.StatusCode, utils.ToSingleLine(s))
	}

	code, addresses, _ := strings.Cut(s, " ")
	switch code {
	case "good", "nochg":
		// Addresses which are not public are ignored by the server, which
		// then answers with the addresses already published.
		if !slices.Contains(strings.Split(addresses, ","), ip.String()) {
			return netip.Addr{}, fmt.Errorf("IP address %s not published: response received: %s", ip, s)
		}
		return ip, nil
	case constants.Badauth:
		return netip.Addr{}, errors.New("bad authentication")
	case constants.Nohost, constants.Notfqdn:
		return netip.Addr{}, errors.New("hostname does not exist")
	case constants.Abuse:
		return netip.Addr{}, fmt.Errorf("%w", ddnserrors.ErrBannedAbuse)
	case constants.Badagent:
		return netip.Addr{}, errors.New("bad request sent")
	case constants.Nineoneone:
		return netip.Addr{}, errors.New("server side error")
	default:
		return netip.Addr{}, fmt.Errorf("unknown response received: %s", utils.ToSingleLine(s))
	}
}
