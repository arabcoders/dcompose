package agent

import (
	"context"
	"net/http"
	"time"
)

// nodeInfoTimeout matches the server's node request budget for /info.
const nodeInfoTimeout = 15 * time.Second

func (a *agent) getInfo(w http.ResponseWriter, r *http.Request) error {
	return a.nodeInfo(r.Context(), w)
}

func (a *agent) nodeInfo(ctx context.Context, w http.ResponseWriter) error {
	// DoChan requires an any result. The shared sample always returns engine.NodeInfo.
	result := a.infoFlight.DoChan("info", func() (any, error) {
		// A caller disconnecting must not cancel the sample for other callers.
		sampleCtx, cancel := context.WithTimeout(a.ctx, nodeInfoTimeout)
		defer cancel()
		info, err := a.engine.NodeInfo(sampleCtx)
		if nil == err {
			info.CheckedAt = time.Now().UTC()
		}
		return info, err
	})

	select {
	case <-ctx.Done():
		return ctx.Err()
	case sample := <-result:
		if nil != sample.Err {
			return sample.Err
		}
		respond(w, http.StatusOK, sample.Val)
		return nil
	}
}
