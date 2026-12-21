package server

import (
	"github.com/qdm12/goservices/httpserver"
)

func New(address, rootURL string, db Database,
	logger Logger, ipGetter PublicIPFetcher,
) (server *httpserver.Server, err error) {
	return httpserver.New(httpserver.Settings{
		Handler: newHandler(rootURL, db, ipGetter),
		Address: &address,
		Logger:  logger,
	})
}
