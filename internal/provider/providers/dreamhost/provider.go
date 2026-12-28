package dreamhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"

	"github.com/qdm12/ddns-updater/internal/models"
	"github.com/qdm12/ddns-updater/internal/provider/constants"
	"github.com/qdm12/ddns-updater/internal/provider/utils"
	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
)

type Provider struct {
	domain     string
	owner      string
	ipVersion  ipversion.IPVersion
	ipv6Suffix netip.Prefix
	key        string
}

func New(data json.RawMessage, domain, owner string,
	ipVersion ipversion.IPVersion, ipv6Suffix netip.Prefix) (
	p *Provider, err error,
) {
	extraSettings := struct {
		Key string `json:"key"`
	}{}
	err = json.Unmarshal(data, &extraSettings)
	if err != nil {
		return nil, err
	}
	if owner == "" { // TODO-v2 remove default
		owner = "@" // default
	}
	err = validateSettings(domain, extraSettings.Key)
	if err != nil {
		return nil, fmt.Errorf("validating provider specific settings: %w", err)
	}
	return &Provider{
		domain:     domain,
		owner:      owner,
		ipVersion:  ipVersion,
		ipv6Suffix: ipv6Suffix,
		key:        extraSettings.Key,
	}, nil
}

var keyRegex = regexp.MustCompile(`^dhapi_[0-9a-fA-F]{64}$`)

func validateSettings(domain, key string) (err error) {
	err = utils.CheckDomain(domain)
	if err != nil {
		return fmt.Errorf("domain is not valid: %w", err)
	}
	if !keyRegex.MatchString(key) {
		return fmt.Errorf("key is not valid: key %q does not match regex %s", key, keyRegex)
	}
	return nil
}

func (p *Provider) String() string {
	return utils.ToString(p.domain, p.owner, constants.Dreamhost, p.ipVersion)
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
		Provider:  "<a href=\"https://www.dreamhost.com/\">Dreamhost</a>",
		IPVersion: p.ipVersion.String(),
	}
}

func (p *Provider) Update(ctx context.Context, client *http.Client, ip netip.Addr) (newIP netip.Addr, err error) {
	recordType := constants.A
	if ip.Is6() {
		recordType = constants.AAAA
	}

	records, err := p.getRecords(ctx, client)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("listing records: %w", err)
	}

	var existingValue string
	var found bool
	for _, record := range records.Data {
		if record.Type == recordType && record.Name == p.owner {
			if record.IsProtected {
				return netip.Addr{}, errors.New("record is protected and managed by DreamHost")
			}
			oldIP, parseErr := netip.ParseAddr(record.Value)
			if parseErr == nil && ip.Compare(oldIP) == 0 {
				return ip, nil
			}
			existingValue = record.Value
			found = true
			break
		}
	}

	if found {
		err = p.updateRecord(ctx, client, recordType, existingValue, ip)
		if err != nil {
			return netip.Addr{}, fmt.Errorf("updating record: %w", err)
		}
		return ip, nil
	}

	err = p.createRecord(ctx, client, recordType, ip)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("creating record: %w", err)
	}

	return ip, nil
}

type (
	dnsRecordsResponse struct {
		Data []struct {
			Name        string `json:"name"`
			Domain      string `json:"domain"`
			Type        string `json:"type"`
			Value       string `json:"value"`
			IsProtected bool   `json:"isProtected"`
		} `json:"data"`
	}

	dnsRecordCriteria struct {
		Name  string `json:"name"`
		Type  string `json:"type"`
		Value string `json:"value"`
	}

	dnsRecordInputFields struct {
		IP string `json:"ip"`
	}

	dnsRecordInput struct {
		Name   string               `json:"name"`
		Type   string               `json:"type"`
		Fields dnsRecordInputFields `json:"fields"`
	}

	createDNSRecordsRequest struct {
		Records []dnsRecordInput `json:"records"`
	}

	updateDNSRecordRequest struct {
		CurrentRecord dnsRecordCriteria `json:"currentRecord"`
		NewRecord     dnsRecordInput    `json:"newRecord"`
	}

	taskResponse struct {
		TaskID string `json:"taskId"`
		Status string `json:"status"`
	}

	errorResponse struct {
		Code          string `json:"code"`
		Message       string `json:"message"`
		CorrelationID string `json:"correlationId"`
	}
)

func (p *Provider) setAuthHeaders(request *http.Request, hasBody bool) {
	setHeaders(request)
	request.Header.Set("Authorization", "Bearer "+p.key)
	request.Header.Set("Accept", "application/json")
	if hasBody {
		request.Header.Set("Content-Type", "application/json")
	}
}

func (p *Provider) dnsEndpointURL() string {
	u := url.URL{
		Scheme: "https",
		Host:   "api.dreamhost.com",
		Path:   "/v1/dns/" + url.PathEscape(p.domain),
	}
	return u.String()
}

func parseErrorResponse(response *http.Response) error {
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("HTTP status %d (failed reading body: %w)", response.StatusCode, err)
	}

	var apiErr errorResponse
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Code != "" {
		return fmt.Errorf("HTTP status %d (%s): %s (correlationId: %s)",
			response.StatusCode, apiErr.Code, apiErr.Message, apiErr.CorrelationID)
	}

	return fmt.Errorf("HTTP status is not valid: %d: %s",
		response.StatusCode, utils.BodyToSingleLine(bytes.NewReader(body)))
}

func (p *Provider) getRecords(ctx context.Context, client *http.Client) (
	records dnsRecordsResponse, err error,
) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.dnsEndpointURL(), nil)
	if err != nil {
		return records, fmt.Errorf("creating http request: %w", err)
	}
	p.setAuthHeaders(request, false)

	response, err := client.Do(request)
	if err != nil {
		return records, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return records, parseErrorResponse(response)
	}

	if err := json.NewDecoder(response.Body).Decode(&records); err != nil {
		return records, fmt.Errorf("json decoding response body: %w", err)
	}

	return records, nil
}

func (p *Provider) createRecord(ctx context.Context, client *http.Client,
	recordType string, ip netip.Addr,
) error {
	payload := createDNSRecordsRequest{
		Records: []dnsRecordInput{
			{
				Name:   p.owner,
				Type:   recordType,
				Fields: dnsRecordInputFields{IP: ip.String()},
			},
		},
	}
	return p.sendMutation(ctx, client, http.MethodPost, payload)
}

func (p *Provider) updateRecord(ctx context.Context, client *http.Client,
	recordType, currentValue string, ip netip.Addr,
) error {
	payload := updateDNSRecordRequest{
		CurrentRecord: dnsRecordCriteria{
			Name:  p.owner,
			Type:  recordType,
			Value: currentValue,
		},
		NewRecord: dnsRecordInput{
			Name:   p.owner,
			Type:   recordType,
			Fields: dnsRecordInputFields{IP: ip.String()},
		},
	}
	return p.sendMutation(ctx, client, http.MethodPut, payload)
}

func (p *Provider) sendMutation(ctx context.Context, client *http.Client,
	method string, payload any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("json encoding request body: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, method, p.dnsEndpointURL(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creating http request: %w", err)
	}
	p.setAuthHeaders(request, true)

	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusAccepted {
		return parseErrorResponse(response)
	}

	var task taskResponse
	if err := json.NewDecoder(response.Body).Decode(&task); err != nil {
		return fmt.Errorf("json decoding response body: %w", err)
	}

	switch task.Status {
	case "scheduled", "success":
		return nil
	default:
		return fmt.Errorf("task %s ended with status %q", task.TaskID, task.Status)
	}
}
