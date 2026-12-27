package dynu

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
	username   string
	password   string
	group      string
}

func New(data json.RawMessage, domain, owner string,
	ipVersion ipversion.IPVersion, ipv6Suffix netip.Prefix) (
	p *Provider, err error,
) {
	extraSettings := struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Group    string `json:"group"`
	}{}
	err = json.Unmarshal(data, &extraSettings)
	if err != nil {
		return nil, err
	}

	if owner == "" {
		owner = "@" // default
	}

	err = validateSettings(domain, owner, extraSettings.Username, extraSettings.Password)
	if err != nil {
		return nil, fmt.Errorf("validating provider specific settings: %w", err)
	}

	return &Provider{
		domain:     domain,
		owner:      owner,
		ipVersion:  ipVersion,
		ipv6Suffix: ipv6Suffix,
		group:      extraSettings.Group,
		username:   extraSettings.Username,
		password:   extraSettings.Password,
	}, nil
}

func validateSettings(domain, owner, username, password string) (err error) {
	err = utils.CheckDomain(domain)
	if err != nil {
		return fmt.Errorf("domain is not valid: %w", err)
	}

	switch {
	case owner == "*":
		return errors.New("owner cannot be \"*\"")
	case username == "":
		return errors.New("username is not set")
	case password == "":
		return errors.New("password is not set")
	}
	return nil
}

func (p *Provider) String() string {
	return utils.ToString(p.domain, p.owner, constants.Dynu, p.ipVersion)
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
		Provider:  "<a href=\"https://dynu.com/\">Dynu</a>",
		IPVersion: p.ipVersion.String(),
	}
}

func (p *Provider) Update(ctx context.Context, client *http.Client, ip netip.Addr) (newIP netip.Addr, err error) {
	const noAlias = ""
	s, err := p.sendRequest(ctx, client, utils.BuildDomainName(p.owner, p.domain), noAlias, ip)
	if err != nil {
		return netip.Addr{}, err
	}

	isSubdomain := p.owner != "@" && p.owner != "*"
	if isSubdomain && strings.Contains(s, constants.Badauth) {
		// Dynu only accepts the subdomain as hostname if it is registered on its own,
		// and responds with badauth if it is a DNS record of the domain.
		s, err = p.sendRequest(ctx, client, p.domain, p.owner, ip)
		if err != nil {
			return netip.Addr{}, err
		}
	}

	switch {
	case strings.Contains(s, constants.Badauth):
		return netip.Addr{}, errors.New("bad authentication")
	case strings.Contains(s, constants.Notfqdn):
		return netip.Addr{}, errors.New("hostname does not exist")
	case strings.Contains(s, constants.Abuse):
		return netip.Addr{}, fmt.Errorf("%w", ddnserrors.ErrBannedAbuse)
	case strings.Contains(s, "good"):
		return ip, nil
	case strings.Contains(s, "nochg"): // Updated but not changed
		return ip, nil
	default:
		return netip.Addr{}, fmt.Errorf("unknown response received: %s", utils.ToSingleLine(s))
	}
}

func (p *Provider) sendRequest(ctx context.Context, client *http.Client,
	hostname, alias string, ip netip.Addr,
) (responseBody string, err error) {
	u := url.URL{
		Scheme: "https",
		Host:   "api.dynu.com",
		Path:   "/nic/update",
	}
	values := url.Values{}
	values.Set("username", p.username)
	values.Set("password", p.password)
	values.Set("location", p.group)
	values.Set("hostname", hostname)
	if alias != "" {
		values.Set("alias", alias)
	}
	// Dynu sets the address of the IP version which is not given to the
	// address the request comes from, unless it is set to "no".
	if ip.Is6() {
		values.Set("myip", "no")
		values.Set("myipv6", ip.String())
	} else {
		values.Set("myip", ip.String())
		values.Set("myipv6", "no")
	}
	u.RawQuery = values.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("creating http request: %w", err)
	}
	headers.SetUserAgent(request)

	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("doing http request: %w", err)
	}
	defer response.Body.Close()

	responseBody, err = utils.ReadAndCleanBody(response.Body)
	if err != nil {
		return "", fmt.Errorf("reading response: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP status is not valid: %d: %s",
			response.StatusCode, utils.ToSingleLine(responseBody))
	}

	return responseBody, nil
}
