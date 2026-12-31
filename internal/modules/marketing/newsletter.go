package marketing

import (
	"context"
	"strings"

	"hms_backend/internal/store/publicdb"
)

// Subscribe adds an address to the newsletter. One that is already on the list is not an error.
func (s *Service) Subscribe(ctx context.Context, in SubscriberInput) error {
	return s.q.AddSubscriber(ctx, publicdb.AddSubscriberParams{Email: strings.ToLower(*in.Email), Now: s.now()})
}
