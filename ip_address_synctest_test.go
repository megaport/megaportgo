//go:build go1.25

package megaport

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ipRead is one fake GET response. Status and network are set independently so a
// test can return a ready status with no network allocated yet.
type ipRead struct {
	status  string
	network string
}

// newFakeTimeIPClient returns a client whose IP Address API runs in process so
// synctest can advance fake time. The buy succeeds and each GET answers with the
// next read in order.
func newFakeTimeIPClient(uid string, reads ...ipRead) *Client {
	readPath := "/v3/products/ip_addresses/" + uid
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v3/networkdesign/buy":
			fmt.Fprintf(w, `{"message":"ok","data":[{"productUid":%q}]}`, uid)
		case r.Method == http.MethodGet && r.URL.Path == readPath && len(reads) > 0:
			rd := reads[0]
			reads = reads[1:]
			fmt.Fprintf(w, `{"message":"ok","data":{"productUid":%q,"provisioningStatus":%q,"ipNetwork":%q,"productName":"n","ipFamily":"IPV4","maskLength":29}}`, uid, rd.status, rd.network)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		handler(rec, r)
		res := rec.Result()
		res.Request = r
		return res, nil
	})
	base, _ := url.Parse("https://api.megaport.test")
	return NewClient(&http.Client{Transport: transport}, base)
}

// TestBuyIPAddressReadyOnSecondRead checks BuyIPAddress keeps polling when the
// block isn't ready on the first read and returns once it is. The immediate
// check reads at t=0, the next poll reads LIVE one interval later.
func TestBuyIPAddressReadyOnSecondRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newFakeTimeIPClient(fakeTimeUID,
			ipRead{"IN_PROGRESS", ""},
			ipRead{SERVICE_LIVE, "203.0.113.0/29"},
		)
		start := time.Now()

		block, err := c.IPAddressService.BuyIPAddress(t.Context(), &BuyIPAddressRequest{ProductUID: fakeTimeUID, WaitForProvision: true})
		require.NoError(t, err)
		assert.Equal(t, SERVICE_LIVE, block.ProvisioningStatus)
		assert.Equal(t, "203.0.113.0/29", block.IPNetwork)
		assert.Equal(t, 30*time.Second, time.Since(start))
	})
}

// TestBuyIPAddressWaitsForNetwork checks the wait keeps polling when the block is
// LIVE but no network has been allocated yet, so it checks both the status and
// the network rather than either alone.
func TestBuyIPAddressWaitsForNetwork(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newFakeTimeIPClient(fakeTimeUID,
			ipRead{SERVICE_LIVE, ""},
			ipRead{SERVICE_LIVE, "203.0.113.0/29"},
		)
		start := time.Now()

		block, err := c.IPAddressService.BuyIPAddress(t.Context(), &BuyIPAddressRequest{ProductUID: fakeTimeUID, WaitForProvision: true})
		require.NoError(t, err)
		assert.Equal(t, "203.0.113.0/29", block.IPNetwork)
		assert.Equal(t, 30*time.Second, time.Since(start))
	})
}

// TestBuyIPAddressWaitCancelled checks that cancelling the context while the wait
// is polling returns an error that unwraps to context.Canceled. This fails if
// the withContextCause wrap is dropped from BuyIPAddress.
func TestBuyIPAddressWaitCancelled(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newFakeTimeIPClient(fakeTimeUID,
			ipRead{"IN_PROGRESS", ""},
			ipRead{"IN_PROGRESS", ""},
		)
		ctx, cancel := context.WithCancel(t.Context())

		errCh := make(chan error, 1)
		go func() {
			_, err := c.IPAddressService.BuyIPAddress(ctx, &BuyIPAddressRequest{ProductUID: fakeTimeUID, WaitForProvision: true})
			errCh <- err
		}()

		synctest.Wait() // let the wait reach its blocked poll
		cancel()
		err := <-errCh
		assert.True(t, errors.Is(err, context.Canceled), "wait error should unwrap to context.Canceled, got %v", err)
	})
}
