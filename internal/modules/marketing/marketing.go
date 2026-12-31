// Package marketing is B6–B7: website leads, the campaigns that bring them and newsletter subscribers.
// Leads and campaigns live together because a lead belongs to the campaign whose link the visitor used.
//
//	/platform/leads, /platform/campaigns            SSS
//	/website/leads, /website/subscribers,
//	/website/campaigns/{slug}/open                  the website's server, X-Website-Key, no JWT
package marketing

import (
	"database/sql"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/null"
	"hms_backend/internal/store/publicdb"
)

type Service struct {
	q   *publicdb.Queries
	now func() time.Time
}

func NewService(q *publicdb.Queries) *Service {
	return &Service{q: q, now: func() time.Time { return time.Now().UTC() }}
}

// today is the date campaigns start and end by.
func (s *Service) today() sql.NullTime { return null.Time(format.Today(format.PlatformTZ)) }
