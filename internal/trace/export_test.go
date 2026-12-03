package trace

import (
	"context"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// SetLastTraceRecordingSessionReference makes last the value that the
// active Trace Session ref gave out last, as last+1 calls of
// NewTraceRecordingSession would leave it, so that a test reaches the
// end of the 2 octets without making them.
func SetLastTraceRecordingSessionReference(ctx context.Context, s *Sessions, ref tracefile.TraceReference, last uint16) error {
	_, err := kvjson.Modify(ctx, s.c, s.sessionKey(ref.String()), func(item) time.Duration { return 0 }, func(it *item) error {
		it.LastTraceRecordingSessionReference = &last
		return nil
	})
	return err
}
