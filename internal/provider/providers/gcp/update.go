package gcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"

	"github.com/qdm12/ddns-updater/internal/provider/constants"
	ddnserrors "github.com/qdm12/ddns-updater/internal/provider/errors"
	"github.com/qdm12/ddns-updater/internal/provider/utils"
)

func (p *Provider) Update(ctx context.Context, client *http.Client, ip netip.Addr) (newIP netip.Addr, err error) {
	recordType := constants.A
	if ip.Is6() {
		recordType = constants.AAAA
	}

	client, err = createOauth2Client(ctx, client, p.credentials, p.credType)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("creating OAuth2 client: %w", err)
	}

	fqdn := utils.BuildURLQueryHostname(p.owner, p.domain) + "."

	recordResourceSet, err := p.getRRSet(ctx, client, fqdn, recordType)
	rrSetFound := true
	if err != nil {
		if errors.Is(err, ddnserrors.ErrRecordResourceSetNotFound) {
			rrSetFound = false // not finding the record is fine
		} else {
			return netip.Addr{}, fmt.Errorf("getting record resource set: %w", err)
		}
	}

	if !rrSetFound {
		err = p.createRRSet(ctx, client, fqdn, recordType, ip)
		if err != nil {
			return netip.Addr{}, fmt.Errorf("creating record: %w", err)
		}
		return ip, nil
	}

	if slices.Contains(recordResourceSet.Rrdatas, ip.String()) {
		// already up to date
		return ip, nil
	}

	err = p.patchRRSet(ctx, client, fqdn, recordType, ip)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("updating record: %w", err)
	}

	return ip, nil
}
