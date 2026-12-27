package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/qdm12/ddns-updater/internal/constants"
	"github.com/qdm12/ddns-updater/internal/models"
	ddnserrors "github.com/qdm12/ddns-updater/internal/provider/errors"
)

type Updater struct {
	db             Database
	client         *http.Client
	shoutrrrClient ShoutrrrClient
	logger         DebugLogger
	timeNow        func() time.Time
}

func NewUpdater(db Database, client *http.Client, shoutrrrClient ShoutrrrClient,
	logger DebugLogger, timeNow func() time.Time, debugEnabled bool,
) *Updater {
	if debugEnabled {
		client = makeLogClient(client, logger)
	}
	return &Updater{
		db:             db,
		client:         client,
		shoutrrrClient: shoutrrrClient,
		logger:         logger,
		timeNow:        timeNow,
	}
}

func (u *Updater) Update(ctx context.Context, id uint, ip netip.Addr) (err error) {
	record, err := u.db.Select(id)
	if err != nil {
		return err
	}
	record.Time = u.timeNow()
	record.Status = constants.UPDATING
	err = u.db.Update(id, record)
	if err != nil {
		return err
	}
	record.Status = constants.FAIL
	newIP, err := record.Provider.Update(ctx, u.client, ip)
	if err != nil {
		err = hideURLDetails(err)
		record.Message = err.Error()
		if errors.Is(err, ddnserrors.ErrBannedAbuse) {
			lastBan := time.Unix(u.timeNow().Unix(), 0)
			record.LastBan = &lastBan
			domainName := record.Provider.BuildDomainName()
			message := domainName + ": " + record.Message +
				", no more updates will be attempted for an hour"
			u.shoutrrrClient.Notify(message)
			err = fmt.Errorf("%w: for domain %s, no more update will be attempted for 1h", err, domainName)
		} else {
			record.LastBan = nil // clear a previous ban
		}
		if updateErr := u.db.Update(id, record); updateErr != nil {
			return fmt.Errorf("%w (with database update error: %w)", err, updateErr)
		}
		return err
	}
	record.Status = constants.SUCCESS
	record.Message = "changed to " + ip.String()
	record.History = append(record.History, models.HistoryEvent{
		IP:   newIP,
		Time: u.timeNow(),
	})
	u.shoutrrrClient.Notify(record.Provider.BuildDomainName() + " " + record.Message)
	return u.db.Update(id, record) // persists some data if needed (i.e new IP)
}

// hideURLDetails only keeps the scheme, username and host of the URL in the message
// of an error coming from an HTTP client. The rest of the URL can contain credentials,
// and the message is logged and shown on the web UI.
func hideURLDetails(err error) error {
	urlError, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}

	safeURL := ""
	parsedURL, parseErr := url.Parse(urlError.URL)
	if parseErr == nil {
		userInfo := ""
		_, hasPassword := parsedURL.User.Password()
		if hasPassword { // otherwise the username can be a token
			userInfo = url.User(parsedURL.User.Username()).String() + ":***@"
		}
		safeURL = parsedURL.Scheme + "://" + userInfo + parsedURL.Host + "/***"
	}
	safeError := &url.Error{Op: urlError.Op, URL: safeURL, Err: urlError.Err}
	return errors.New(strings.ReplaceAll(err.Error(), urlError.Error(), safeError.Error()))
}
