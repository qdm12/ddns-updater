package dnsimple

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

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
	token      string
	accountID  string
	ttl        uint32
	knownTTL   atomic.Uint32
}

func New(data json.RawMessage, domain, owner string,
	ipVersion ipversion.IPVersion, ipv6Suffix netip.Prefix) (
	provider *Provider, err error,
) {
	extraSettings := struct {
		Token     string `json:"token"`
		AccountID string `json:"account_id"`
		TTL       uint32 `json:"ttl"`
	}{}
	err = json.Unmarshal(data, &extraSettings)
	if err != nil {
		return nil, err
	}

	err = validateSettings(domain, extraSettings.Token, extraSettings.AccountID)
	if err != nil {
		return nil, fmt.Errorf("validating provider specific settings: %w", err)
	}

	return &Provider{
		domain:     domain,
		owner:      owner,
		ipVersion:  ipVersion,
		ipv6Suffix: ipv6Suffix,
		token:      extraSettings.Token,
		accountID:  extraSettings.AccountID,
		ttl:        extraSettings.TTL,
	}, nil
}

// The account ID is part of the URL path, thus only digits are permitted.
var regexAccountID = regexp.MustCompile(`^[0-9]+$`)

func validateSettings(domain, token, accountID string) (err error) {
	err = utils.CheckDomain(domain)
	if err != nil {
		return fmt.Errorf("domain is not valid: %w", err)
	}

	switch {
	case token == "":
		return errors.New("token is not set")
	case accountID == "":
		return errors.New("account ID is not set")
	case !regexAccountID.MatchString(accountID):
		return errors.New("account ID is not valid")
	}
	return nil
}

func (p *Provider) String() string {
	return utils.ToString(p.domain, p.owner, constants.DNSimple, p.ipVersion)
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
		Provider:  "<a href=\"https://dnsimple.com/\">DNSimple</a>",
		IPVersion: p.ipVersion.String(),
	}
}

// TTL returns the record TTL in seconds if it is known.
func (p *Provider) TTL() (ttl *uint32) {
	if p.ttl != 0 {
		return &p.ttl
	}
	if knownTTL := p.knownTTL.Load(); knownTTL != 0 {
		return &knownTTL
	}
	return nil
}

type dnsRecord struct {
	ID      uint64 `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     uint32 `json:"ttl"`
}

// Update creates or updates the record for the IP address family of ip.
// See https://developer.dnsimple.com/v2/zones/records/
func (p *Provider) Update(ctx context.Context, client *http.Client, ip netip.Addr) (newIP netip.Addr, err error) {
	recordType := constants.A
	if ip.Is6() {
		recordType = constants.AAAA
	}

	record, err := p.getRecord(ctx, client, recordType)
	switch {
	case errors.Is(err, ddnserrors.ErrRecordNotFound):
		err = p.createRecord(ctx, client, recordType, ip)
		if err != nil {
			return netip.Addr{}, fmt.Errorf("creating record: %w", err)
		}
		return ip, nil
	case err != nil:
		return netip.Addr{}, fmt.Errorf("getting record: %w", err)
	}

	p.storeTTL(record.TTL)

	existingIP, err := netip.ParseAddr(record.Content)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("malformed IP address received: %w", err)
	}

	if existingIP == ip && (p.ttl == 0 || p.ttl == record.TTL) {
		return ip, nil
	}

	err = p.updateRecord(ctx, client, record.ID, ip)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("updating record: %w", err)
	}
	return ip, nil
}

func (p *Provider) storeTTL(ttl uint32) {
	if ttl != 0 {
		p.knownTTL.Store(ttl)
	}
}

// recordName returns the record name relative to the zone.
// The name of the apex is the empty string.
func recordName(owner string) string {
	if owner == "@" {
		return ""
	}
	return owner
}

func (p *Provider) recordsURL() *url.URL {
	return &url.URL{
		Scheme: "https",
		Host:   "api.dnsimple.com",
		Path:   "/v2/" + p.accountID + "/zones/" + p.domain + "/records",
	}
}

func (p *Provider) getRecord(ctx context.Context, client *http.Client, recordType string) (
	record dnsRecord, err error,
) {
	name := recordName(p.owner)
	values := url.Values{}
	values.Set("name", name)
	values.Set("per_page", "100")
	values.Set("type", recordType)
	recordsURL := p.recordsURL()
	recordsURL.RawQuery = values.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, recordsURL.String(), nil)
	if err != nil {
		return dnsRecord{}, fmt.Errorf("creating http request: %w", err)
	}
	p.setHeaders(request)

	var parsedJSON struct {
		Data []dnsRecord `json:"data"`
	}
	err = doJSONRequest(client, request, http.StatusOK, &parsedJSON)
	if err != nil {
		return dnsRecord{}, err
	}

	// Make sure that the update does not change a record that has a different name.
	records := slices.DeleteFunc(parsedJSON.Data, func(record dnsRecord) bool {
		return !strings.EqualFold(record.Name, name)
	})

	switch len(records) {
	case 0:
		return dnsRecord{}, fmt.Errorf("%w", ddnserrors.ErrRecordNotFound)
	case 1:
		return records[0], nil
	default:
		return dnsRecord{}, fmt.Errorf("wrong number of results received: %d", len(records))
	}
}

func (p *Provider) createRecord(ctx context.Context, client *http.Client,
	recordType string, ip netip.Addr,
) (err error) {
	requestData := struct {
		Name    string `json:"name"` // the empty name of the apex must be sent
		Type    string `json:"type"`
		Content string `json:"content"`
		TTL     uint32 `json:"ttl,omitempty"`
	}{
		Name:    recordName(p.owner),
		Type:    recordType,
		Content: ip.String(),
		TTL:     p.ttl,
	}
	return p.writeRecord(ctx, client, http.MethodPost, p.recordsURL().String(),
		requestData, http.StatusCreated, ip)
}

func (p *Provider) updateRecord(ctx context.Context, client *http.Client,
	recordID uint64, ip netip.Addr,
) (err error) {
	// DNSimple keeps the value of each field that the request does not contain.
	requestData := struct {
		Content string `json:"content"`
		TTL     uint32 `json:"ttl,omitempty"`
	}{
		Content: ip.String(),
		TTL:     p.ttl,
	}
	recordURL := p.recordsURL().JoinPath(strconv.FormatUint(recordID, 10))
	return p.writeRecord(ctx, client, http.MethodPatch, recordURL.String(),
		requestData, http.StatusOK, ip)
}

// writeRecord sends the record data and examines the record in the response.
func (p *Provider) writeRecord(ctx context.Context, client *http.Client, method, recordURL string,
	requestData any, expectedStatusCode int, ip netip.Addr,
) (err error) {
	buffer := bytes.NewBuffer(nil)
	err = json.NewEncoder(buffer).Encode(requestData)
	if err != nil {
		return fmt.Errorf("json encoding request data: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, method, recordURL, buffer)
	if err != nil {
		return fmt.Errorf("creating http request: %w", err)
	}
	p.setHeaders(request)
	headers.SetContentType(request, "application/json")

	var parsedJSON struct {
		Data dnsRecord `json:"data"`
	}
	err = doJSONRequest(client, request, expectedStatusCode, &parsedJSON)
	if err != nil {
		return err
	}

	receivedIP, err := netip.ParseAddr(parsedJSON.Data.Content)
	switch {
	case err != nil:
		return fmt.Errorf("malformed IP address received: %w", err)
	case receivedIP != ip:
		return fmt.Errorf("mismatching IP address received: %s", receivedIP)
	}

	p.storeTTL(parsedJSON.Data.TTL)
	return nil
}

func (p *Provider) setHeaders(request *http.Request) {
	headers.SetUserAgent(request)
	headers.SetAccept(request, "application/json")
	headers.SetAuthBearer(request, p.token)
}

// doJSONRequest sends the request and decodes the response body into responseData.
func doJSONRequest(client *http.Client, request *http.Request,
	expectedStatusCode int, responseData any,
) (err error) {
	response, err := client.Do(request) //nolint:gosec
	if err != nil {
		return err
	}

	bodyBytes, err := io.ReadAll(response.Body)
	if err != nil {
		_ = response.Body.Close()
		return fmt.Errorf("reading response body: %w", err)
	}

	err = response.Body.Close()
	if err != nil {
		return fmt.Errorf("closing response body: %w", err)
	}

	if response.StatusCode != expectedStatusCode {
		return statusCodeToError(response.StatusCode, bodyBytes)
	}

	err = json.Unmarshal(bodyBytes, responseData)
	if err != nil {
		return fmt.Errorf("json decoding response body: %w", err)
	}
	return nil
}

func statusCodeToError(statusCode int, bodyBytes []byte) (err error) {
	message := parseErrorMessage(bodyBytes)
	switch statusCode {
	case http.StatusBadRequest:
		return fmt.Errorf("bad request sent: %d: %s", statusCode, message)
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("bad authentication: %d: %s", statusCode, message)
	case http.StatusNotFound:
		return fmt.Errorf("resource not found: %d: %s", statusCode, message)
	default:
		return fmt.Errorf("HTTP status is not valid: %d: %s", statusCode, message)
	}
}

func parseErrorMessage(bodyBytes []byte) (message string) {
	var parsedJSON struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	err := json.Unmarshal(bodyBytes, &parsedJSON)
	if err != nil || parsedJSON.Message == "" {
		return utils.ToSingleLine(string(bodyBytes))
	}

	parts := []string{parsedJSON.Message}
	for _, field := range slices.Sorted(maps.Keys(parsedJSON.Errors)) {
		parts = append(parts, field+": "+strings.Join(parsedJSON.Errors[field], ", "))
	}
	return utils.ToSingleLine(strings.Join(parts, "; "))
}
