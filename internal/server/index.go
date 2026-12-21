package server

import (
	"net/http"
	"time"

	"github.com/qdm12/ddns-updater/internal/constants"
	"github.com/qdm12/ddns-updater/internal/models"
)

func (h *handlers) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")

	records := h.db.SelectAll()
	now := h.timeNow()
	htmlData := models.HTMLData{
		TotalDomains: uint(len(records)),
		LastUpdate:   now.Format(time.TimeOnly),
	}
	for _, record := range records {
		htmlData.Rows = append(htmlData.Rows, record.HTML(now))
		switch record.Status {
		case constants.SUCCESS, constants.UPTODATE:
			htmlData.SuccessCount++
		case constants.FAIL, constants.PUBLICIPUNKNOWN:
			htmlData.ErrorCount++
		case constants.UPDATING:
			htmlData.UpdatingCount++
		}
	}

	ipv4, err := h.ipGetter.IP4(r.Context())
	if err == nil && ipv4.IsValid() {
		htmlData.PublicIPv4 = ipv4.String()
	}
	ipv6, err := h.ipGetter.IP6(r.Context())
	if err == nil && ipv6.IsValid() {
		htmlData.PublicIPv6 = ipv6.String()
	}

	err = h.indexTemplate.ExecuteTemplate(w, "index.html", htmlData)
	if err != nil {
		httpError(w, http.StatusInternalServerError, "failed generating webpage: "+err.Error())
	}
}
