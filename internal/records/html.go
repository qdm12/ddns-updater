package records

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/qdm12/ddns-updater/internal/constants"
	"github.com/qdm12/ddns-updater/internal/models"
)

const svgStart = `<svg width="14" height="14" viewBox="0 0 24 24" ` +
	`fill="none" stroke="currentColor" stroke-width="2" ` +
	`stroke-linecap="round" stroke-linejoin="round">`

const svgEnd = `</svg>`

func (r *Record) HTML(now time.Time) models.HTMLRow {
	const NotAvailable = "N/A"
	row := r.Provider.HTML()
	row.IPVersion = formatIPVersion(row.IPVersion)
	row.StatusClass = getStatusClass(r.Status)
	if r.Status == "" {
		row.Status = NotAvailable
	} else {
		fullMessage := r.Message
		if r.Status == constants.UPTODATE {
			fullMessage = "No IP change for " + r.History.GetDurationSinceSuccess(now)
		}
		statusBadge := convertStatusWithTooltip(r.Status, fullMessage)
		lastUpdate := formatTimeSince(r.Time, now)
		row.Status = fmt.Sprintf(
			`<div class="status-container"><div class="status-inline">%s`+
				`<span class="status-time">%s</span></div></div>`,
			statusBadge,
			lastUpdate)
	}

	currentIP := r.History.GetCurrentIP()
	if currentIP.IsValid() {
		row.CurrentIP = `<a href="https://ipinfo.io/` + currentIP.String() + `">` + currentIP.String() + "</a>"
	} else {
		row.CurrentIP = NotAvailable
	}

	previousIPs := r.History.GetPreviousIPs()
	row.PreviousIPs = NotAvailable
	if len(previousIPs) > 0 {
		var previousIPsHTML []string
		const maxPreviousIPs = 2
		for i, previousIP := range previousIPs {
			if i == maxPreviousIPs {
				moreButton := fmt.Sprintf(
					`<button class="history-more-btn" onclick="openHistoryModal(this)" `+
						`title="View full IP change history">+%d more</button>`,
					len(previousIPs)-i)
				previousIPsHTML = append(previousIPsHTML, moreButton)
				break
			}
			previousIPsHTML = append(previousIPsHTML,
				fmt.Sprintf(`<span class="ip-badge">%s</span>`, previousIP.String()))
		}
		row.PreviousIPs = strings.Join(previousIPsHTML, " ")
	}

	historyJSON, err := json.Marshal(r.History)
	if err == nil {
		row.HistoryJSON = string(historyJSON)
	} else {
		row.HistoryJSON = "[]"
	}

	return row
}

func formatTimeSince(since, now time.Time) string {
	const day = 24 * time.Hour
	const week = 7 * day
	duration := now.Sub(since)
	switch {
	case duration < 10*time.Second:
		return "just now"
	case duration < time.Minute:
		return fmt.Sprintf("%ds ago", int(duration.Seconds()))
	case duration < time.Hour:
		return fmt.Sprintf("%dm ago", int(duration.Minutes()))
	case duration < day:
		return formatTwoUnits(duration, time.Hour, "h", time.Minute, "m")
	case duration < week:
		return formatTwoUnits(duration, day, "d", time.Hour, "h")
	default:
		return formatTwoUnits(duration, week, "w", day, "d")
	}
}

func formatTwoUnits(duration, major time.Duration, majorSuffix string,
	minor time.Duration, minorSuffix string,
) string {
	majorCount := duration / major
	minorCount := (duration % major) / minor
	if minorCount == 0 {
		return fmt.Sprintf("%d%s ago", majorCount, majorSuffix)
	}
	return fmt.Sprintf("%d%s %d%s ago", majorCount, majorSuffix, minorCount, minorSuffix)
}

func convertStatusWithTooltip(status models.Status, message string) string {
	tooltipClass := ""
	tooltipAttr := ""
	if message != "" {
		tooltipClass = " has-status-tooltip"
		tooltipAttr = fmt.Sprintf(` data-tooltip="%s"`, html.EscapeString(message))
	}

	switch status {
	case constants.SUCCESS:
		return fmt.Sprintf(`<span class="badge badge-success%s"%s>`, tooltipClass, tooltipAttr) +
			svgStart +
			`<polyline points="20 6 9 17 4 12"></polyline>` +
			svgEnd +
			`Success</span>`
	case constants.FAIL:
		return fmt.Sprintf(`<span class="badge badge-error%s"%s>`, tooltipClass, tooltipAttr) +
			svgStart +
			`<circle cx="12" cy="12" r="10"></circle>` +
			`<line x1="15" y1="9" x2="9" y2="15"></line>` +
			`<line x1="9" y1="9" x2="15" y2="15"></line>` +
			svgEnd +
			`Failed</span>`
	case constants.UPTODATE:
		return fmt.Sprintf(`<span class="badge badge-success%s"%s>`, tooltipClass, tooltipAttr) +
			svgStart +
			`<polyline points="20 6 9 17 4 12"></polyline>` +
			svgEnd +
			`Up to date</span>`
	case constants.UPDATING:
		return fmt.Sprintf(`<span class="badge badge-info%s"%s>`, tooltipClass, tooltipAttr) +
			`<svg class="animate-spin" width="14" height="14" viewBox="0 0 24 24" fill="none" ` +
			`stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` +
			`<path d="M21 12a9 9 0 11-6.219-8.56"></path>` +
			svgEnd +
			`Updating</span>`
	case constants.UNSET:
		return fmt.Sprintf(`<span class="badge badge-warning%s"%s>`, tooltipClass, tooltipAttr) +
			svgStart +
			`<path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"></path>` +
			`<line x1="12" y1="9" x2="12" y2="13"></line>` +
			`<line x1="12" y1="17" x2="12.01" y2="17"></line>` +
			svgEnd +
			`Unset</span>`
	case constants.PUBLICIPUNKNOWN:
		return fmt.Sprintf(`<span class="badge badge-error%s"%s>`, tooltipClass, tooltipAttr) +
			svgStart +
			`<circle cx="12" cy="12" r="10"></circle>` +
			`<line x1="12" y1="8" x2="12" y2="12"></line>` +
			`<line x1="12" y1="16" x2="12.01" y2="16"></line>` +
			svgEnd +
			`Public IP unknown</span>`
	default:
		return "Unknown status"
	}
}

// formatIPVersion formats IP version string with styled badge and icon.
func formatIPVersion(ipVersion string) string {
	switch strings.ToLower(ipVersion) {
	case "ipv4":
		return `<span class="ip-version-badge ipv4-badge">` +
			svgStart +
			`<rect x="2" y="2" width="20" height="8" rx="2" ry="2"></rect>` +
			`<rect x="2" y="14" width="20" height="8" rx="2" ry="2"></rect>` +
			`<line x1="6" y1="6" x2="6.01" y2="6"></line>` +
			`<line x1="6" y1="18" x2="6.01" y2="18"></line>` +
			svgEnd +
			`IPv4</span>`
	case "ipv6":
		return `<span class="ip-version-badge ipv6-badge">` +
			svgStart +
			`<polygon points="12 2 2 7 12 12 22 7 12 2"></polygon>` +
			`<polyline points="2 17 12 22 22 17"></polyline>` +
			`<polyline points="2 12 12 17 22 12"></polyline>` +
			svgEnd +
			`IPv6</span>`
	case "ipv4 or ipv6":
		return `<span class="ip-version-badge ipv4v6-badge">` +
			svgStart +
			`<circle cx="12" cy="12" r="10"></circle>` +
			`<line x1="2" y1="12" x2="22" y2="12"></line>` +
			`<path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"></path>` +
			svgEnd +
			`IPv4/6</span>`
	default:
		return ipVersion
	}
}

// getStatusClass returns CSS class for row background tinting.
func getStatusClass(status models.Status) string {
	switch status {
	case constants.SUCCESS, constants.UPTODATE:
		return "status-success"
	case constants.FAIL, constants.PUBLICIPUNKNOWN:
		return "status-error"
	case constants.UPDATING:
		return "status-updating"
	case constants.UNSET:
		return "status-warning"
	default:
		return ""
	}
}
