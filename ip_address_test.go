package megaport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

const (
	testIPAddressUID = "123e4567-e89b-12d3-a456-426614174000"
	testVXCUID       = "223e4567-e89b-12d3-a456-426614174111"
)

type IPAddressClientTestSuite struct {
	ClientTestSuite
}

func TestIPAddressClientTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(IPAddressClientTestSuite))
}

func (suite *IPAddressClientTestSuite) SetupTest() {
	suite.mux = http.NewServeMux()
	suite.server = httptest.NewServer(suite.mux)

	suite.client = NewClient(nil, nil)
	url, _ := url.Parse(suite.server.URL)
	suite.client.BaseURL = url
}

func (suite *IPAddressClientTestSuite) TearDownTest() {
	suite.server.Close()
}

func (suite *IPAddressClientTestSuite) ipAddressService() IPAddressService {
	return suite.client.IPAddressService
}

func (suite *IPAddressClientTestSuite) TestCreateIPAddress() {
	ctx := context.Background()

	jblob := fmt.Sprintf(`{
		"message": "ok",
		"terms": "ok",
		"data": {
			"productUid": "%s",
			"productName": "My IP Block",
			"provisioningStatus": "DESIGN",
			"ipFamily": "IPV4",
			"maskLength": 29,
			"metroId": 1,
			"term": 12,
			"createDate": "2026-10-01T14:34:56Z",
			"createdBy": "user-name"
		}
	}`, testIPAddressUID)

	suite.mux.HandleFunc("/v3/products/ip_addresses", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPost, r.Method)
		// Decode into a map so a renamed JSON tag on the request is caught.
		var got map[string]any
		suite.NoError(json.NewDecoder(r.Body).Decode(&got))
		suite.Equal("My IP Block", got["name"])
		suite.Equal(float64(1), got["metroId"])
		suite.Equal("IPV4", got["ipFamily"])
		suite.Equal(float64(29), got["maskLength"])
		suite.Equal(float64(12), got["term"])
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, jblob)
	})

	block, err := suite.ipAddressService().CreateIPAddress(ctx, &CreateIPAddressRequest{
		Name:       "My IP Block",
		MetroID:    1,
		IPFamily:   IPAddressFamilyIPv4,
		MaskLength: 29,
	})
	suite.NoError(err)
	suite.Equal(testIPAddressUID, block.ProductUID)
	suite.Equal("DESIGN", block.ProvisioningStatus)
	suite.Equal(12, block.Term) // defaulted when the caller omits it
}

func (suite *IPAddressClientTestSuite) TestCreateIPAddressValidation() {
	ctx := context.Background()
	svc := suite.ipAddressService()

	_, err := svc.CreateIPAddress(ctx, nil)
	suite.ErrorIs(err, ErrIPAddressRequestNil)

	_, err = svc.CreateIPAddress(ctx, &CreateIPAddressRequest{MetroID: 1, IPFamily: "IPV4", MaskLength: 29})
	suite.ErrorIs(err, ErrIPAddressNameRequired)

	_, err = svc.CreateIPAddress(ctx, &CreateIPAddressRequest{Name: "n", IPFamily: "IPV4", MaskLength: 29})
	suite.ErrorIs(err, ErrIPAddressMetroIDRequired)

	_, err = svc.CreateIPAddress(ctx, &CreateIPAddressRequest{Name: "n", MetroID: 1, IPFamily: "IPV9", MaskLength: 29})
	suite.ErrorIs(err, ErrIPAddressIPFamilyRequired)

	_, err = svc.CreateIPAddress(ctx, &CreateIPAddressRequest{Name: "n", MetroID: 1, IPFamily: "IPV4"})
	suite.ErrorIs(err, ErrIPAddressMaskLengthRequired)
}

func (suite *IPAddressClientTestSuite) TestGetIPAddress() {
	ctx := context.Background()

	jblob := fmt.Sprintf(`{"message":"ok","terms":"ok","data":{"productUid":"%s","productShortUid":"a1b2c3","productName":"My IP Block","productType":"IP_ADDRESS","wellKnownSupplier":"MEGAPORT_UK","provisioningStatus":"LIVE","ipFamily":"IPV4","maskLength":29,"ipNetwork":"203.0.113.0/29","createDate":"2026-10-01T14:34:56Z","createdBy":"user-name"}}`, testIPAddressUID)

	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		fmt.Fprint(w, jblob)
	})

	block, err := suite.ipAddressService().GetIPAddress(ctx, testIPAddressUID)
	suite.NoError(err)
	suite.Equal("203.0.113.0/29", block.IPNetwork)
	suite.Equal("LIVE", block.ProvisioningStatus)
	suite.Equal("a1b2c3", block.ProductShortUID)
	suite.Equal("IP_ADDRESS", block.ProductType)
	suite.Equal("MEGAPORT_UK", block.WellKnownSupplier)
}

func (suite *IPAddressClientTestSuite) TestGetIPAddressValidation() {
	_, err := suite.ipAddressService().GetIPAddress(context.Background(), "")
	suite.ErrorIs(err, ErrIPAddressProductUIDRequired)
}

func (suite *IPAddressClientTestSuite) TestListIPAddresses() {
	ctx := context.Background()

	jblob := fmt.Sprintf(`{"message":"ok","terms":"ok","data":[{"productUid":"%s","productName":"My IP Block","provisioningStatus":"LIVE","ipFamily":"IPV4","maskLength":29}]}`, testIPAddressUID)

	suite.mux.HandleFunc("/v3/products/ip_addresses", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		fmt.Fprint(w, jblob)
	})

	blocks, err := suite.ipAddressService().ListIPAddresses(ctx)
	suite.NoError(err)
	suite.Len(blocks, 1)
	suite.Equal(testIPAddressUID, blocks[0].ProductUID)
}

func (suite *IPAddressClientTestSuite) TestUpdateIPAddress() {
	ctx := context.Background()

	jblob := fmt.Sprintf(`{"message":"ok","terms":"ok","data":{"productUid":"%s","productName":"Renamed","provisioningStatus":"LIVE","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)

	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPut, r.Method)
		var got map[string]any
		suite.NoError(json.NewDecoder(r.Body).Decode(&got))
		suite.Equal("Renamed", got["name"])
		suite.Equal(float64(1), got["metroId"])
		suite.Equal(float64(29), got["maskLength"])
		fmt.Fprint(w, jblob)
	})

	block, err := suite.ipAddressService().UpdateIPAddress(ctx, &UpdateIPAddressRequest{
		ProductUID: testIPAddressUID,
		Name:       "Renamed",
		MetroID:    1,
		IPFamily:   IPAddressFamilyIPv4,
		MaskLength: 29,
	})
	suite.NoError(err)
	suite.Equal("Renamed", block.ProductName)
}

func (suite *IPAddressClientTestSuite) TestUpdateIPAddressValidation() {
	ctx := context.Background()
	svc := suite.ipAddressService()

	_, err := svc.UpdateIPAddress(ctx, nil)
	suite.ErrorIs(err, ErrIPAddressRequestNil)

	_, err = svc.UpdateIPAddress(ctx, &UpdateIPAddressRequest{Name: "n", MetroID: 1, IPFamily: "IPV4", MaskLength: 29})
	suite.ErrorIs(err, ErrIPAddressProductUIDRequired)

	_, err = svc.UpdateIPAddress(ctx, &UpdateIPAddressRequest{ProductUID: testIPAddressUID, MetroID: 1, IPFamily: "IPV4", MaskLength: 29})
	suite.ErrorIs(err, ErrIPAddressNameRequired)

	_, err = svc.UpdateIPAddress(ctx, &UpdateIPAddressRequest{ProductUID: testIPAddressUID, Name: "n", IPFamily: "IPV4", MaskLength: 29})
	suite.ErrorIs(err, ErrIPAddressMetroIDRequired)

	_, err = svc.UpdateIPAddress(ctx, &UpdateIPAddressRequest{ProductUID: testIPAddressUID, Name: "n", MetroID: 1, IPFamily: "IPV9", MaskLength: 29})
	suite.ErrorIs(err, ErrIPAddressIPFamilyRequired)

	_, err = svc.UpdateIPAddress(ctx, &UpdateIPAddressRequest{ProductUID: testIPAddressUID, Name: "n", MetroID: 1, IPFamily: "IPV4"})
	suite.ErrorIs(err, ErrIPAddressMaskLengthRequired)
}

func (suite *IPAddressClientTestSuite) TestDeleteIPAddressValidation() {
	err := suite.ipAddressService().DeleteIPAddress(context.Background(), "")
	suite.ErrorIs(err, ErrIPAddressProductUIDRequired)
}

func (suite *IPAddressClientTestSuite) TestDeleteIPAddressDecommissioned() {
	ctx := context.Background()

	cancelled := false
	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":{"productUid":"%s","provisioningStatus":"DECOMMISSIONED","productName":"n","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	})
	suite.mux.HandleFunc("/v3/product/"+testIPAddressUID+"/action/CANCEL_NOW", func(w http.ResponseWriter, r *http.Request) {
		cancelled = true
	})

	// A decommissioned block is already torn down, so delete is a no-op.
	suite.NoError(suite.ipAddressService().DeleteIPAddress(ctx, testIPAddressUID))
	suite.False(cancelled, "a decommissioned block must not be cancelled again")
}

func (suite *IPAddressClientTestSuite) TestDeleteIPAddressDesign() {
	ctx := context.Background()

	getBlob := fmt.Sprintf(`{"message":"ok","terms":"ok","data":{"productUid":"%s","productName":"n","provisioningStatus":"DESIGN","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	deleted := false

	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, getBlob)
		case http.MethodDelete:
			deleted = true
			fmt.Fprint(w, `{"message":"ok","terms":"ok"}`)
		default:
			suite.Failf("unexpected method", "got %s", r.Method)
		}
	})

	suite.NoError(suite.ipAddressService().DeleteIPAddress(ctx, testIPAddressUID))
	suite.True(deleted, "expected the design-only delete endpoint to be called")
}

func (suite *IPAddressClientTestSuite) TestBuyIPAddressNoWait() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPost, r.Method)
		var got []map[string]any
		suite.NoError(json.NewDecoder(r.Body).Decode(&got))
		suite.Len(got, 1)
		suite.Equal(testIPAddressUID, got[0]["productUid"])
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":[{"productUid":"%s"}]}`, testIPAddressUID)
	})
	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":{"productUid":"%s","provisioningStatus":"IN_PROGRESS","productName":"n","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	})

	block, err := suite.ipAddressService().BuyIPAddress(ctx, &BuyIPAddressRequest{ProductUID: testIPAddressUID})
	suite.NoError(err)
	suite.Equal(testIPAddressUID, block.ProductUID)
	// The IN_PROGRESS status proves BuyIPAddress read the block back after the buy.
	suite.Equal("IN_PROGRESS", block.ProvisioningStatus)
}

func (suite *IPAddressClientTestSuite) TestBuyIPAddressWaitForProvision() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":[{"productUid":"%s"}]}`, testIPAddressUID)
	})
	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":{"productUid":"%s","provisioningStatus":"LIVE","ipNetwork":"203.0.113.0/29","productName":"n","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	})

	block, err := suite.ipAddressService().BuyIPAddress(ctx, &BuyIPAddressRequest{
		ProductUID:       testIPAddressUID,
		WaitForProvision: true,
		WaitForTime:      100 * time.Millisecond,
	})
	suite.NoError(err)
	suite.Equal("LIVE", block.ProvisioningStatus)
	suite.Equal("203.0.113.0/29", block.IPNetwork)
}

func (suite *IPAddressClientTestSuite) TestBuyIPAddressWaitTimesOut() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":[{"productUid":"%s"}]}`, testIPAddressUID)
	})
	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":{"productUid":"%s","provisioningStatus":"IN_PROGRESS","productName":"n","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	})

	_, err := suite.ipAddressService().BuyIPAddress(ctx, &BuyIPAddressRequest{
		ProductUID:       testIPAddressUID,
		WaitForProvision: true,
		WaitForTime:      40 * time.Millisecond,
	})
	suite.Error(err)
	suite.Contains(err.Error(), "time expired")
}

func (suite *IPAddressClientTestSuite) TestValidateIPAddressOrder() {
	ctx := context.Background()

	called := false
	suite.mux.HandleFunc("/v3/networkdesign/validate", func(w http.ResponseWriter, r *http.Request) {
		called = true
		suite.Equal(http.MethodPost, r.Method)
		var got []map[string]any
		suite.NoError(json.NewDecoder(r.Body).Decode(&got))
		suite.Equal(testIPAddressUID, got[0]["productUid"])
		// The validate endpoint returns an empty data list for this product.
		fmt.Fprint(w, `{"message":"ok","terms":"ok","data":[]}`)
	})

	suite.NoError(suite.ipAddressService().ValidateIPAddressOrder(ctx, testIPAddressUID))
	suite.True(called, "validate should call the networkdesign validate endpoint")
}

func (suite *IPAddressClientTestSuite) TestBuyIPAddressPendingApproval() {
	ctx := context.Background()
	svc := suite.ipAddressService()

	polled := false
	suite.mux.HandleFunc("/v3/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		// Managed account with partner approval: accepted but held.
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"message":"pending approval","terms":"ok","data":[]}`)
	})
	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		polled = true
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":{"productUid":"%s","provisioningStatus":"DESIGN","productName":"n","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	})

	_, err := svc.BuyIPAddress(ctx, &BuyIPAddressRequest{
		ProductUID:       testIPAddressUID,
		WaitForProvision: true,
		WaitForTime:      50 * time.Millisecond,
	})
	suite.ErrorIs(err, ErrIPAddressBuyPendingApproval)
	suite.False(polled, "a pending-approval buy must not fall through to provisioning polls")
}

func (suite *IPAddressClientTestSuite) TestDeleteIPAddressRejectsEmptyLookup() {
	ctx := context.Background()

	cancelled := false
	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		// Empty 200 body: the lifecycle lookup returned no record.
		w.WriteHeader(http.StatusOK)
	})
	suite.mux.HandleFunc("/v3/product/"+testIPAddressUID+"/action/CANCEL_NOW", func(w http.ResponseWriter, r *http.Request) {
		cancelled = true
		fmt.Fprint(w, `{"message":"ok","terms":"ok"}`)
	})

	err := suite.ipAddressService().DeleteIPAddress(ctx, testIPAddressUID)
	suite.Error(err, "an empty lifecycle lookup must not be treated as a deletable block")
	suite.False(cancelled, "CANCEL_NOW must not fire when the block could not be read")
}

func (suite *IPAddressClientTestSuite) TestLinkIPAddressVxc() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/products/ip_addresses/links", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPost, r.Method)
		var got map[string]any
		suite.NoError(json.NewDecoder(r.Body).Decode(&got))
		suite.Equal(testVXCUID, got["vxcProductUid"])
		suite.Equal([]any{testIPAddressUID}, got["ipAddressProductUids"])
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":[{"ipProductUid":"%s","vxcProductUid":"%s","pending":true}]}`, testIPAddressUID, testVXCUID)
	})

	links, err := suite.ipAddressService().LinkIPAddressVxc(ctx, &LinkIPAddressVxcRequest{
		VXCProductUID:        testVXCUID,
		IPAddressProductUids: []string{testIPAddressUID},
	})
	suite.NoError(err)
	suite.Len(links, 1)
	suite.True(links[0].Pending)
}

func (suite *IPAddressClientTestSuite) TestUnlinkIPAddressVxc() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/products/ip_addresses/links", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodDelete, r.Method)
		suite.Equal(testVXCUID, r.URL.Query().Get("vxcProductUid"))
		suite.Equal([]string{testIPAddressUID}, r.URL.Query()["ipAddressProductUid"])
		fmt.Fprint(w, `{"message":"ok","terms":"ok","data":[]}`)
	})

	_, err := suite.ipAddressService().UnlinkIPAddressVxc(ctx, &UnlinkIPAddressVxcRequest{
		VXCProductUID:        testVXCUID,
		IPAddressProductUids: []string{testIPAddressUID},
	})
	suite.NoError(err)
}

func (suite *IPAddressClientTestSuite) TestUnlinkIPAddressVxcValidation() {
	svc := suite.ipAddressService()
	_, err := svc.UnlinkIPAddressVxc(context.Background(), nil)
	suite.ErrorIs(err, ErrIPAddressRequestNil)
	_, err = svc.UnlinkIPAddressVxc(context.Background(), &UnlinkIPAddressVxcRequest{IPAddressProductUids: []string{testIPAddressUID}})
	suite.ErrorIs(err, ErrIPAddressVXCProductUIDRequired)
	_, err = svc.UnlinkIPAddressVxc(context.Background(), &UnlinkIPAddressVxcRequest{VXCProductUID: testVXCUID})
	suite.ErrorIs(err, ErrIPAddressLinkTargetsRequired)
}

func (suite *IPAddressClientTestSuite) TestListIPAddressVxcLinks() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID+"/links", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":[{"ipProductUid":"%s","vxcProductUid":"%s","ipNetwork":"203.0.113.0/29","pending":false}]}`, testIPAddressUID, testVXCUID)
	})

	links, err := suite.ipAddressService().ListIPAddressVxcLinks(ctx, testIPAddressUID)
	suite.NoError(err)
	suite.Len(links, 1)
	suite.Equal(testVXCUID, links[0].VXCProductUID)
}

func (suite *IPAddressClientTestSuite) TestDeleteIPAddressLiveBlock() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":{"productUid":"%s","provisioningStatus":"LIVE","productName":"n","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	})
	cancelled := false
	suite.mux.HandleFunc("/v3/product/"+testIPAddressUID+"/action/CANCEL_NOW", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPost, r.Method)
		cancelled = true
		fmt.Fprint(w, `{"message":"ok","terms":"ok"}`)
	})

	suite.NoError(suite.ipAddressService().DeleteIPAddress(ctx, testIPAddressUID))
	suite.True(cancelled, "a live block should be cancelled via CANCEL_NOW")
}

func (suite *IPAddressClientTestSuite) TestDeleteIPAddressPendingApproval() {
	ctx := context.Background()

	suite.mux.HandleFunc("/v3/products/ip_addresses/"+testIPAddressUID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"message":"ok","terms":"ok","data":{"productUid":"%s","provisioningStatus":"LIVE","productName":"n","ipFamily":"IPV4","maskLength":29}}`, testIPAddressUID)
	})
	suite.mux.HandleFunc("/v3/product/"+testIPAddressUID+"/action/CANCEL_NOW", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})

	err := suite.ipAddressService().DeleteIPAddress(ctx, testIPAddressUID)
	suite.ErrorIs(err, ErrCancelPendingApproval)
}

func (suite *IPAddressClientTestSuite) TestBuyIPAddressValidation() {
	svc := suite.ipAddressService()
	_, err := svc.BuyIPAddress(context.Background(), nil)
	suite.ErrorIs(err, ErrIPAddressRequestNil)
	_, err = svc.BuyIPAddress(context.Background(), &BuyIPAddressRequest{})
	suite.ErrorIs(err, ErrIPAddressProductUIDRequired)
}

func (suite *IPAddressClientTestSuite) TestBuyIPAddressOrderResponseEmpty() {
	ctx := context.Background()
	suite.mux.HandleFunc("/v3/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"message":"ok","terms":"ok","data":[]}`)
	})
	_, err := suite.ipAddressService().BuyIPAddress(ctx, &BuyIPAddressRequest{ProductUID: testIPAddressUID})
	suite.ErrorIs(err, ErrIPAddressOrderResponseEmpty)
}

func (suite *IPAddressClientTestSuite) TestLinkIPAddressVxcValidation() {
	svc := suite.ipAddressService()
	_, err := svc.LinkIPAddressVxc(context.Background(), nil)
	suite.ErrorIs(err, ErrIPAddressRequestNil)
	_, err = svc.LinkIPAddressVxc(context.Background(), &LinkIPAddressVxcRequest{IPAddressProductUids: []string{testIPAddressUID}})
	suite.ErrorIs(err, ErrIPAddressVXCProductUIDRequired)
	_, err = svc.LinkIPAddressVxc(context.Background(), &LinkIPAddressVxcRequest{VXCProductUID: testVXCUID})
	suite.ErrorIs(err, ErrIPAddressLinkTargetsRequired)
}

func (suite *IPAddressClientTestSuite) TestValidateIPAddressOrderValidation() {
	err := suite.ipAddressService().ValidateIPAddressOrder(context.Background(), "")
	suite.ErrorIs(err, ErrIPAddressProductUIDRequired)
}

func (suite *IPAddressClientTestSuite) TestValidateIPAddressOrderSurfacesAPIError() {
	ctx := context.Background()
	suite.mux.HandleFunc("/v3/networkdesign/validate", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"message":"invalid design"}`)
	})

	err := suite.ipAddressService().ValidateIPAddressOrder(ctx, testIPAddressUID)
	var apiErr *ErrorResponse
	suite.Require().ErrorAs(err, &apiErr)
	suite.Equal(http.StatusBadRequest, apiErr.Response.StatusCode)
	suite.Equal("invalid design", apiErr.Message)
}

func (suite *IPAddressClientTestSuite) TestListIPAddressResourceTags() {
	ctx := context.Background()
	suite.mux.HandleFunc("/v2/product/"+testIPAddressUID+"/tags", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		fmt.Fprint(w, `{"message":"ok","terms":"ok","data":{"resourceTags":[{"key":"env","value":"prod"}]}}`)
	})

	tags, err := suite.ipAddressService().ListIPAddressResourceTags(ctx, testIPAddressUID)
	suite.NoError(err)
	suite.Equal(map[string]string{"env": "prod"}, tags)
}

func (suite *IPAddressClientTestSuite) TestUpdateIPAddressResourceTags() {
	ctx := context.Background()
	var sent UpdateProductResourceTagsRequest
	suite.mux.HandleFunc("/v2/product/"+testIPAddressUID+"/tags", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPut, r.Method)
		suite.NoError(json.NewDecoder(r.Body).Decode(&sent))
		w.WriteHeader(http.StatusOK)
	})

	suite.NoError(suite.ipAddressService().UpdateIPAddressResourceTags(ctx, testIPAddressUID, map[string]string{"env": "prod"}))
	suite.Equal([]ResourceTag{{Key: "env", Value: "prod"}}, sent.ResourceTags)
}
