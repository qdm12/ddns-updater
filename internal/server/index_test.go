package server

import (
	"strings"
	"testing"
	"text/template"

	"github.com/qdm12/ddns-updater/internal/models"
	"github.com/stretchr/testify/require"
)

func Test_indexTemplate(t *testing.T) {
	t.Parallel()

	indexTemplate := template.Must(template.ParseFS(uiFS, "ui/index.html"))
	var output strings.Builder
	err := indexTemplate.ExecuteTemplate(&output, "index.html", models.HTMLData{SuccessCount: 1})
	require.NoError(t, err)
}
