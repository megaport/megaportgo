package megaport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

// MCRClientTestSuite tests the MCR Service.
type MCRClientTestSuite struct {
	ClientTestSuite
}

func TestMCRClientTestSuite(t *testing.T) {
	suite.Run(t, new(MCRClientTestSuite))
}

func (suite *MCRClientTestSuite) SetupTest() {
	suite.mux = http.NewServeMux()
	suite.server = httptest.NewServer(suite.mux)

	suite.client = NewClient(nil, nil)
	url, _ := url.Parse(suite.server.URL)
	suite.client.BaseURL = url
}

func (suite *MCRClientTestSuite) TearDownTest() {
	suite.server.Close()
}

// TestBuyMCR tests the BuyMCR method
func (suite *MCRClientTestSuite) TestBuyMCR() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"
	want := &BuyMCRResponse{TechnicalServiceUID: productUid}
	req := &BuyMCRRequest{
		LocationID:            1,
		Name:                  "test-mcr",
		Term:                  1,
		PortSpeed:             1000,
		MCRAsn:                0,
		DiversityZone:         "red",
		MarketplaceVisibility: PtrTo(false),
	}
	jblob := `{
			"message": "test-message",
			"terms": "test-terms",
			"data": [
			{"technicalServiceUid": "36b3f68e-2f54-4331-bf94-f8984449365f"}
			]
			}`

	mcrOrder := []MCROrder{
		{
			LocationID: req.LocationID,
			Name:       req.Name,
			Term:       1,
			Type:       "MCR2",
			PortSpeed:  1000,
			Config: MCROrderConfig{
				DiversityZone: "red",
				ASN:           0,
			},
			MarketplaceVisibility: PtrTo(false),
		},
	}
	suite.mux.HandleFunc("/v4/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		var wrapper struct {
			NetworkDesign []MCROrder `json:"networkDesign"`
			DiscountCodes []string   `json:"discountCodes"`
		}
		err := json.NewDecoder(r.Body).Decode(&wrapper)
		if err != nil {
			suite.Failf("could not decode json", "could not decode json %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		orders := wrapper.NetworkDesign
		wantOrder := mcrOrder[0]
		gotOrder := orders[0]
		suite.testMethod(r, http.MethodPost)
		fmt.Fprint(w, jblob)
		suite.Equal(wantOrder.Name, gotOrder.Name)
		suite.Equal(wantOrder.Term, gotOrder.Term)
		suite.Equal(wantOrder.PortSpeed, gotOrder.PortSpeed)
		suite.Equal(wantOrder.LocationID, gotOrder.LocationID)
		suite.Equal(wantOrder.Type, gotOrder.Type)
		suite.Equal(wantOrder.Config, gotOrder.Config)
		suite.Equal(wantOrder.MarketplaceVisibility, gotOrder.MarketplaceVisibility)
		suite.Equal([]string{}, wrapper.DiscountCodes)
	})
	got, err := mcrSvc.BuyMCR(ctx, req)
	suite.NoError(err)
	suite.Equal(want, got)
}

// TestBuyMCRWaitFails tests that BuyMCR returns the order response when the provisioning wait fails.
func (suite *MCRClientTestSuite) TestBuyMCRWaitFails() {
	uid, status := suite.handleOrderNotReady()
	want := &BuyMCRResponse{TechnicalServiceUID: uid}
	req := &BuyMCRRequest{Name: "test-mcr", Term: 1, PortSpeed: 1000, LocationID: 1, WaitForProvision: true, WaitForTime: 100 * time.Millisecond}

	got, err := suite.client.MCRService.BuyMCR(context.Background(), req)
	suite.EqualError(err, "time expired waiting for MCR "+uid+" to provision")
	suite.Equal(want, got)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	req.WaitForTime = time.Minute
	got, err = suite.client.MCRService.BuyMCR(ctx, req)
	suite.EqualError(err, "context expired waiting for MCR "+uid+" to provision: context deadline exceeded")
	suite.Equal(want, got)

	*status = http.StatusBadRequest
	got, err = suite.client.MCRService.BuyMCR(context.Background(), req)
	suite.Error(err)
	suite.Nil(got)
}

// TestCreateMCROrderMarketplaceVisibility asserts the marshaled MCROrder carries
// marketplaceVisibility when set, and omits it (preserving the API default) when
// the request leaves it nil.
func (suite *MCRClientTestSuite) TestCreateMCROrderMarketplaceVisibility() {
	visible := suite.marshalMCROrder(&BuyMCRRequest{MarketplaceVisibility: PtrTo(true)})
	suite.Contains(visible, `"marketplaceVisibility":true`)

	hidden := suite.marshalMCROrder(&BuyMCRRequest{MarketplaceVisibility: PtrTo(false)})
	suite.Contains(hidden, `"marketplaceVisibility":false`)

	unset := suite.marshalMCROrder(&BuyMCRRequest{})
	suite.NotContains(unset, "marketplaceVisibility")
}

func (suite *MCRClientTestSuite) marshalMCROrder(req *BuyMCRRequest) string {
	orders := createMCROrder(req)
	suite.Require().Len(orders, 1)
	b, err := json.Marshal(orders[0])
	suite.Require().NoError(err)
	return string(b)
}

// TestGetMCR tests the GetMCR method.
func (suite *MCRClientTestSuite) TestGetMCR() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"
	companyUid := "32df7107-fdca-4c2a-8ccb-c6867813b3f2"
	startDate := &Time{GetTime(1706104800000)}
	endDate := &Time{GetTime(1737727200000)}
	want := &MCR{
		ID:                 1,
		LocationID:         1,
		UID:                productUid,
		Name:               "test-mcr",
		Type:               "MCR2",
		ProvisioningStatus: "LIVE",
		CreateDate:         startDate,
		CreatedBy:          companyUid,
		Market:             "US",
		PortSpeed:          1000,
		CompanyName:        "Test Company",
		LocationDetails: &ProductLocationDetails{
			Name:    "Test Location",
			City:    "Atlanta",
			Metro:   "Atlanta",
			Country: "USA",
		},
		ContractTermMonths: 12,
		ContractStartDate:  startDate,
		ContractEndDate:    endDate,
		LiveDate:           startDate,
		TerminateDate:      endDate,
		Cancelable:         true,
		VXCPermitted:       true,
		Virtual:            true,
		CompanyUID:         companyUid,
		UsageAlgorithm:     "POST_PAID_HOURLY_SPEED_MCR2",
		AttributeTags:      map[string]string{},
		AssociatedVXCs:     []*VXC{},
		AssociatedIXs:      []*IX{},
	}
	jblob := `{
			"message": "test-message",
			"terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy",
			"data": {
		"productId": 1,
		"productUid": "36b3f68e-2f54-4331-bf94-f8984449365f",
		"productName": "test-mcr",
		"secondaryName": null,
		"productType": "MCR2",
		"provisioningStatus": "LIVE",
		"locationDetail":{"name":"Test Location","city":"Atlanta","metro":"Atlanta","country":"USA"},
		"portSpeed": 1000,
		"maxVxcSpeed": 1000,
		"locationId": 1,
		"lagPrimary": false,
		"lagId": null,
		"aggregationId": null,
		"createDate": 1706104800000,
		"createdBy": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		"terminateDate": 1737727200000,
		"liveDate": 1706104800000,
		"contractStartDate": 1706104800000,
		"contractEndDate": 1737727200000,
		"contractTermMonths": 12,
		"market": "US",
		"usageAlgorithm": "POST_PAID_HOURLY_SPEED_MCR2",
		"marketplaceVisibility": false,
		"vxcPermitted": true,
		"vxcAutoApproval": false,
		"virtual": true,
		"buyoutPort": false,
		"locked": false,
		"adminLocked": false,
		"connectType": "VROUTER",
		"companyUid": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		"companyName": "Test Company",
		"associatedVxcs": [],
		"associatedIxs": [],
		"attributeTags": {},
		"up": true,
		"cancelable": true
	}
	}`
	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/%s", productUid), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, jblob)
	})
	got, err := mcrSvc.GetMCR(ctx, productUid)
	suite.NoError(err)
	suite.Equal(want, got)
}

// mcrIPsecFixture returns a populated IPsec response body and the configuration
// it should decode into, shared by tests that need a non-trivial payload.
func mcrIPsecFixture() (jblob string, want *MCRIPsecConfiguration) {
	want = &MCRIPsecConfiguration{
		IPsecConfiguredVXCs: []IPsecConfiguredVXC{
			{
				Name:       "VXC-12345",
				ProductUID: "123e4567-e89b-12d3-a456-426614174000",
				Tunnels: []IPsecTunnel{
					{
						Description:          "Primary IPsec tunnel",
						SourceIpAddress:      "192.168.1.2",
						DestinationIpAddress: "198.51.100.2",
						LocalId:              "local-peer-id",
						RemoteId:             "remote-peer-id",
						VLAN:                 PtrTo(100),
					},
					{
						SourceIpAddress:      "192.168.1.6",
						DestinationIpAddress: "198.51.100.6",
					},
				},
			},
		},
		TotalTunnelCount:    2,
		MaxTunnelCountLimit: 10,
	}
	jblob = `{
		"message": "test-message",
		"terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy",
		"data": {
			"ipSecConfiguredVxcs": [
				{
					"name": "VXC-12345",
					"productUid": "123e4567-e89b-12d3-a456-426614174000",
					"tunnels": [
						{
							"description": "Primary IPsec tunnel",
							"sourceIpAddress": "192.168.1.2",
							"destinationIpAddress": "198.51.100.2",
							"localId": "local-peer-id",
							"remoteId": "remote-peer-id",
							"vlan": 100
						},
						{
							"description": null,
							"sourceIpAddress": "192.168.1.6",
							"destinationIpAddress": "198.51.100.6",
							"localId": null,
							"remoteId": null,
							"vlan": null
						}
					]
				}
			],
			"totalTunnelCount": 2,
			"maxTunnelCountLimit": 10
		}
	}`
	return jblob, want
}

// TestGetMCRIPsec tests the GetMCRIPsec method.
func (suite *MCRClientTestSuite) TestGetMCRIPsec() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	jblob, want := mcrIPsecFixture()
	suite.mux.HandleFunc(fmt.Sprintf("/v3/products/mcrs/%s/ipsec", mcrId), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, jblob)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, mcrId)
	suite.NoError(err)
	suite.Equal(want, got)
}

// TestGetMCRIPsecNoVXCs tests GetMCRIPsec when no VXCs have IPsec tunnels configured.
func (suite *MCRClientTestSuite) TestGetMCRIPsecNoVXCs() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	jblob := `{
		"message": "test-message",
		"terms": "test-terms",
		"data": {
			"ipSecConfiguredVxcs": [],
			"totalTunnelCount": 0,
			"maxTunnelCountLimit": 10
		}
	}`
	suite.mux.HandleFunc(fmt.Sprintf("/v3/products/mcrs/%s/ipsec", mcrId), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, jblob)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, mcrId)
	suite.Require().NoError(err)
	suite.Empty(got.IPsecConfiguredVXCs)
	suite.Equal(0, got.TotalTunnelCount)
	suite.Equal(10, got.MaxTunnelCountLimit)
}

// TestGetMCRIPsecWithLogResponseBody ensures the body still decodes when LogResponseBody is on.
func (suite *MCRClientTestSuite) TestGetMCRIPsecWithLogResponseBody() {
	ctx := context.Background()
	suite.client.LogResponseBody = true
	mcrSvc := suite.client.MCRService
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	jblob, want := mcrIPsecFixture()
	suite.mux.HandleFunc(fmt.Sprintf("/v3/products/mcrs/%s/ipsec", mcrId), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, jblob)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, mcrId)
	suite.NoError(err)
	suite.Equal(want, got)
}

// TestGetMCRIPsecNotFound tests error handling when the MCR does not exist.
// The API answers an unknown UID with a 400, not a 404.
func (suite *MCRClientTestSuite) TestGetMCRIPsecNotFound() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	message := "MCR service not found for UID: " + mcrId
	suite.mux.HandleFunc(fmt.Sprintf("/v3/products/mcrs/%s/ipsec", mcrId), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"message": %q, "terms": "test-terms", "data": null}`, message)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, mcrId)
	var apiErr *ErrorResponse
	suite.Require().ErrorAs(err, &apiErr)
	suite.Equal(http.StatusBadRequest, apiErr.Response.StatusCode)
	suite.Equal(message, apiErr.Message)
	suite.Nil(got)
}

// TestGetMCRIPsecNoData ensures a 2xx response without a data payload returns
// ErrMCRIPsecResponseEmpty rather than a nil configuration that callers would panic on.
func (suite *MCRClientTestSuite) TestGetMCRIPsecNoData() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	suite.mux.HandleFunc(fmt.Sprintf("/v3/products/mcrs/%s/ipsec", mcrId), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, `{"message": "test-message", "terms": "test-terms"}`)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, mcrId)
	suite.ErrorIs(err, ErrMCRIPsecResponseEmpty)
	suite.Nil(got)
}

// TestGetMCRIPsecEscapesUID ensures the MCR UID stays one path segment.
func (suite *MCRClientTestSuite) TestGetMCRIPsecEscapesUID() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	jblob, want := mcrIPsecFixture()
	suite.mux.HandleFunc("/v3/products/mcrs/", func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		suite.Equal("/v3/products/mcrs/a%2Fb/ipsec", r.URL.EscapedPath())
		fmt.Fprint(w, jblob)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, "a/b")
	suite.NoError(err)
	suite.Equal(want, got)
}

// TestGetMCRIPsecBodyReadError ensures a truncated body returns the read error.
func (suite *MCRClientTestSuite) TestGetMCRIPsecBodyReadError() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	suite.mux.HandleFunc(fmt.Sprintf("/v3/products/mcrs/%s/ipsec", mcrId), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		w.Header().Set("Content-Length", "4096")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"message": "test-message", "data": {`)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, mcrId)
	suite.ErrorIs(err, io.ErrUnexpectedEOF)
	suite.Nil(got)
}

// TestGetMCRIPsecMalformedJSON ensures malformed JSON returns a syntax error, not ErrMCRIPsecResponseEmpty.
func (suite *MCRClientTestSuite) TestGetMCRIPsecMalformedJSON() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	suite.mux.HandleFunc(fmt.Sprintf("/v3/products/mcrs/%s/ipsec", mcrId), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, `{not valid json`)
	})
	got, err := mcrSvc.GetMCRIPsec(ctx, mcrId)
	var syntaxErr *json.SyntaxError
	suite.ErrorAs(err, &syntaxErr)
	suite.Nil(got)
}

// TestCreatePrefixFilterList tests the CreatePrefixFilterList method.
func (suite *MCRClientTestSuite) TestCreatePrefixFilterList() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	mcrSvc := suite.client.MCRService
	prefixFilterEntries := []*MCRPrefixListEntry{
		{
			Action: "permit",
			Prefix: "10.0.1.0/24",
			Ge:     PtrTo(24),
			Le:     PtrTo(24),
		},
		{
			Action: "deny",
			Prefix: "10.0.2.0/24",
			Ge:     PtrTo(24),
			Le:     PtrTo(24),
		},
	}

	validatedPrefixFilterList := MCRPrefixFilterList{
		Description:   "new-list",
		AddressFamily: "IPv4",
		Entries:       prefixFilterEntries,
	}
	jblob := `{
    "message": "Created a new prefix list for MCR",
    "terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy",
    "data": {
        "id": 2819,
        "description": "new-list",
        "entries": [
            {
                "prefix": "10.0.1.0/24",
                "action": "permit"
            },
            {
                "prefix": "10.0.2.0/24",
                "action": "deny"
            }
        ],
        "addressFamily": "IPv4"
    }
}`
	url := "/v2/product/mcr2/" + mcrId + "/prefixList"
	suite.mux.HandleFunc(url, func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)
		fmt.Fprint(w, jblob)
	})
	_, prefixErr := mcrSvc.CreatePrefixFilterList(ctx, &CreateMCRPrefixFilterListRequest{
		MCRID:            mcrId,
		PrefixFilterList: validatedPrefixFilterList,
	})
	suite.NoError(prefixErr)
}

// mcrPrefixListGeLeFixture covers every ge/le cell: both set, both a deliberate
// 0, neither set, and one set without the other. The 0 sits on a default route
// because the API requires ge to be at least the prefix length.
func mcrPrefixListGeLeFixture() MCRPrefixFilterList {
	return MCRPrefixFilterList{
		Description:   "ge-le-list",
		AddressFamily: "IPv4",
		Entries: []*MCRPrefixListEntry{
			{Action: "permit", Prefix: "10.0.1.0/24", Ge: PtrTo(25), Le: PtrTo(32)},
			{Action: "deny", Prefix: "0.0.0.0/0", Ge: PtrTo(0), Le: PtrTo(0)},
			{Action: "permit", Prefix: "10.0.3.0/24"},
			{Action: "permit", Prefix: "10.0.4.0/24", Le: PtrTo(30)},
		},
	}
}

// wantMCRPrefixListGeLeBody pins ge/le as strings per PrefixEntryDto, a
// deliberate 0 present as "0", an unset one absent. The leading id is not part
// of PrefixListRequest.
const wantMCRPrefixListGeLeBody = `{
	"id": 0,
	"description": "ge-le-list",
	"addressFamily": "IPv4",
	"entries": [
		{"action": "permit", "prefix": "10.0.1.0/24", "ge": "25", "le": "32"},
		{"action": "deny", "prefix": "0.0.0.0/0", "ge": "0", "le": "0"},
		{"action": "permit", "prefix": "10.0.3.0/24"},
		{"action": "permit", "prefix": "10.0.4.0/24", "le": "30"}
	]
}`

// TestCreatePrefixFilterListGeLeEncoding asserts the marshaled POST body.
func (suite *MCRClientTestSuite) TestCreatePrefixFilterListGeLeEncoding() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	mcrSvc := suite.client.MCRService

	suite.mux.HandleFunc("/v2/product/mcr2/"+mcrId+"/prefixList", func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			suite.Failf("could not read body", "%v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		suite.JSONEq(wantMCRPrefixListGeLeBody, string(body))
		fmt.Fprint(w, `{"message":"ok","terms":"","data":{"id":2819,"description":"ge-le-list","addressFamily":"IPv4","entries":[]}}`)
	})

	_, err := mcrSvc.CreatePrefixFilterList(ctx, &CreateMCRPrefixFilterListRequest{
		MCRID:            mcrId,
		PrefixFilterList: mcrPrefixListGeLeFixture(),
	})
	suite.NoError(err)
}

// TestModifyMCRPrefixFilterListGeLeEncoding is the PUT counterpart.
func (suite *MCRClientTestSuite) TestModifyMCRPrefixFilterListGeLeEncoding() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	mcrSvc := suite.client.MCRService
	list := mcrPrefixListGeLeFixture()

	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/mcr2/%s/prefixList/%d", mcrId, 2819), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPut)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			suite.Failf("could not read body", "%v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		suite.JSONEq(wantMCRPrefixListGeLeBody, string(body))
		fmt.Fprint(w, `{"message":"ok","terms":""}`)
	})

	got, err := mcrSvc.ModifyMCRPrefixFilterList(ctx, mcrId, 2819, &list)
	suite.NoError(err)
	suite.True(got.IsUpdated)
}

// TestModifyMCRPrefixFilterListNil checks a nil list is refused before the
// request goes out.
func (suite *MCRClientTestSuite) TestModifyMCRPrefixFilterListNil() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"

	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/mcr2/%s/prefixList/%d", mcrId, 1), func(w http.ResponseWriter, r *http.Request) {
		suite.Fail("request should not have been sent")
	})

	_, err := suite.client.MCRService.ModifyMCRPrefixFilterList(ctx, mcrId, 1, nil)
	suite.ErrorIs(err, ErrMCRPrefixFilterListNil)
}

// TestModifyMCRPrefixFilterListEntriesNilVersusEmpty pins a nil Entries as null
// on the wire and an empty one as [], which clears the list.
func (suite *MCRClientTestSuite) TestModifyMCRPrefixFilterListEntriesNilVersusEmpty() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"

	cases := []struct {
		name    string
		id      int
		entries []*MCRPrefixListEntry
		want    string
	}{
		{
			name:    "nil entries",
			id:      8,
			entries: nil,
			want:    `{"id":7,"description":"d","addressFamily":"IPv4","entries":null}`,
		},
		{
			name:    "empty entries",
			id:      9,
			entries: []*MCRPrefixListEntry{},
			want:    `{"id":7,"description":"d","addressFamily":"IPv4","entries":[]}`,
		},
	}

	for _, tc := range cases {
		suite.mux.HandleFunc(fmt.Sprintf("/v2/product/mcr2/%s/prefixList/%d", mcrId, tc.id), func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				suite.Failf("could not read body", "%v", err)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			suite.JSONEq(tc.want, string(body))
			fmt.Fprint(w, `{"message":"ok","terms":""}`)
		})

		suite.Run(tc.name, func() {
			_, err := suite.client.MCRService.ModifyMCRPrefixFilterList(ctx, mcrId, tc.id, &MCRPrefixFilterList{
				ID:            7,
				Description:   "d",
				AddressFamily: "IPv4",
				Entries:       tc.entries,
			})
			suite.NoError(err)
		})
	}
}

// TestModifyMCRPrefixFilterListNilEntry checks a nil entry is refused before the
// request goes out, and that the error names which entry.
func (suite *MCRClientTestSuite) TestModifyMCRPrefixFilterListNilEntry() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"

	_, err := suite.client.MCRService.ModifyMCRPrefixFilterList(ctx, mcrId, 4, &MCRPrefixFilterList{
		Description:   "d",
		AddressFamily: "IPv4",
		Entries: []*MCRPrefixListEntry{
			{Action: "permit", Prefix: "10.0.1.0/24", Le: PtrTo(25)},
			nil,
		},
	})
	suite.ErrorContains(err, "prefix list entry 1: nil entry")
}

// TestCreatePrefixFilterListConversionError pins the create path's own error
// return, which is a separate call site from the modify path's.
func (suite *MCRClientTestSuite) TestCreatePrefixFilterListConversionError() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"

	suite.mux.HandleFunc("/v2/product/mcr2/"+mcrId+"/prefixList", func(w http.ResponseWriter, r *http.Request) {
		suite.Fail("request should not have been sent")
	})

	cases := []struct {
		name string
		list MCRPrefixFilterList
		want string
	}{
		{
			name: "nil entry",
			list: MCRPrefixFilterList{
				Description:   "d",
				AddressFamily: "IPv4",
				Entries: []*MCRPrefixListEntry{
					{Action: "permit", Prefix: "10.0.1.0/24"},
					nil,
				},
			},
			want: "prefix list entry 1: nil entry",
		},
	}

	for _, tc := range cases {
		suite.Run(tc.name, func() {
			_, err := suite.client.MCRService.CreatePrefixFilterList(ctx, &CreateMCRPrefixFilterListRequest{
				MCRID:            mcrId,
				PrefixFilterList: tc.list,
			})
			suite.ErrorContains(err, tc.want)
		})
	}
}

// TestPrefixFilterListGeLeDecoding covers the read direction: an absent ge/le
// decodes to nil, so callers can tell it apart from a deliberate 0.
func (suite *MCRClientTestSuite) TestPrefixFilterListGeLeDecoding() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	mcrSvc := suite.client.MCRService

	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/mcr2/%s/prefixList/%d", mcrId, 7), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, `{"message":"ok","terms":"","data":{"id":7,"description":"d","addressFamily":"IPv4","entries":[
			{"action":"permit","prefix":"10.0.1.0/24","ge":"0","le":"25"},
			{"action":"deny","prefix":"10.0.2.0/24"},
			{"action":"permit","prefix":"10.0.3.0/24","le":"0"}
		]}}`)
	})

	got, err := mcrSvc.GetMCRPrefixFilterList(ctx, mcrId, 7)
	suite.NoError(err)
	suite.Equal(7, got.ID)
	suite.Equal("d", got.Description)
	suite.Equal("IPv4", got.AddressFamily)
	suite.Require().Len(got.Entries, 3)
	suite.Equal("permit", got.Entries[0].Action)
	suite.Equal("10.0.1.0/24", got.Entries[0].Prefix)
	suite.Equal(PtrTo(0), got.Entries[0].Ge)
	suite.Equal(PtrTo(25), got.Entries[0].Le)
	suite.Equal("deny", got.Entries[1].Action)
	suite.Equal("10.0.2.0/24", got.Entries[1].Prefix)
	suite.Nil(got.Entries[1].Ge)
	suite.Nil(got.Entries[1].Le)
	suite.Nil(got.Entries[2].Ge)
	suite.Equal(PtrTo(0), got.Entries[2].Le)
}

// TestPrefixFilterListNullEntriesStaysNil pins a malformed null entries array
// as a nil Entries, not an empty one.
func (suite *MCRClientTestSuite) TestPrefixFilterListNullEntriesStaysNil() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"

	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/mcr2/%s/prefixList/%d", mcrId, 21), func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"message":"ok","terms":"","data":{"id":21,"description":"d","addressFamily":"IPv4","entries":null}}`)
	})

	got, err := suite.client.MCRService.GetMCRPrefixFilterList(ctx, mcrId, 21)
	suite.NoError(err)
	suite.Nil(got.Entries)
}

// TestPrefixFilterListDecodeErrors asserts a non-numeric ge/le or a null entry
// fails the whole read, naming the entry, rather than being smoothed over.
func (suite *MCRClientTestSuite) TestPrefixFilterListDecodeErrors() {
	mcrId := "36b3f68e-2f54-4331-bf94-f8984449365f"
	mcrSvc := suite.client.MCRService

	cases := []struct {
		name    string
		id      int
		entries string
		wantErr string
	}{
		{
			name:    "non-numeric ge",
			id:      11,
			entries: `{"action":"permit","prefix":"10.0.1.0/24","ge":"x"}`,
			wantErr: `prefix list entry 0: invalid ge "x"`,
		},
		{
			name:    "non-numeric le on a later entry",
			id:      12,
			entries: `{"action":"permit","prefix":"10.0.1.0/24"},{"action":"permit","prefix":"10.0.2.0/24","le":"y"}`,
			wantErr: `prefix list entry 1: invalid le "y"`,
		},
		{
			name:    "null entry",
			id:      13,
			entries: `{"action":"permit","prefix":"10.0.1.0/24"},null`,
			wantErr: `prefix list entry 1: null entry in response`,
		},
	}

	for _, tc := range cases {
		tc := tc
		suite.mux.HandleFunc(fmt.Sprintf("/v2/product/mcr2/%s/prefixList/%d", mcrId, tc.id), func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"message":"ok","terms":"","data":{"id":%d,"description":"d","addressFamily":"IPv4","entries":[%s]}}`, tc.id, tc.entries)
		})

		suite.Run(tc.name, func() {
			got, err := mcrSvc.GetMCRPrefixFilterList(ctx, mcrId, tc.id)
			suite.Nil(got)
			suite.ErrorContains(err, tc.wantErr)
		})
	}
}

// TestListMCRs tests the ListMCRs method
func (suite *MCRClientTestSuite) TestListMCRs() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService

	// Define test data
	startDate := &Time{GetTime(1706104800000)}
	endDate := &Time{GetTime(1737727200000)}

	// Mock API response
	jblob := `{
        "message": "Products retrieved successfully",
        "terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy",
        "data": [
            {
                "productId": 1,
                "productUid": "36b3f68e-2f54-4331-bf94-f8984449365f",
                "productName": "test-mcr-1",
                "productType": "MCR2",
                "provisioningStatus": "LIVE",
                "locationId": 1,
                "portSpeed": 1000,
                "createDate": 1706104800000,
                "createdBy": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
                "terminateDate": 1737727200000,
                "contractStartDate": 1706104800000,
                "contractEndDate": 1737727200000,
                "contractTermMonths": 12,
                "market": "US",
                "companyUid": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
                "companyName": "Test Company",
                "locationDetail": {"name":"Test Location","city":"Atlanta","metro":"Atlanta","country":"USA"},
                "vxcPermitted": true,
                "virtual": true,
                "attributeTags": {}
            },
            {
                "productId": 2,
                "productUid": "46c3f68e-3f54-5331-cf94-g9984449365g",
                "productName": "test-mcr-2",
                "productType": "MCR2",
                "provisioningStatus": "DECOMMISSIONED",
                "locationId": 2,
                "portSpeed": 500,
                "createDate": 1706104800000,
                "createdBy": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
                "terminateDate": 1737727200000,
                "contractStartDate": 1706104800000,
                "contractEndDate": 1737727200000,
                "contractTermMonths": 12,
                "market": "EU",
                "companyUid": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
                "companyName": "Test Company",
                "locationDetail": {"name":"Test Location 2","city":"London","metro":"London","country":"UK"},
                "vxcPermitted": true,
                "virtual": true,
                "attributeTags": {}
            },
            {
                "productId": 3,
                "productUid": "56d3f68e-4f54-6331-df94-h9984449365h",
                "productName": "test-port",
                "productType": "MEGAPORT"
            }
        ]
    }`

	// Expected MCRs after filtering
	want := []*MCR{
		{
			ID:                 1,
			UID:                "36b3f68e-2f54-4331-bf94-f8984449365f",
			Name:               "test-mcr-1",
			Type:               "MCR2",
			ProvisioningStatus: "LIVE",
			LocationID:         1,
			PortSpeed:          1000,
			CreateDate:         startDate,
			CreatedBy:          "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
			Market:             "US",
			CompanyUID:         "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
			CompanyName:        "Test Company",
			ContractStartDate:  startDate,
			ContractEndDate:    endDate,
			TerminateDate:      endDate,
			ContractTermMonths: 12,
			VXCPermitted:       true,
			Virtual:            true,
			AttributeTags:      map[string]string{},
			LocationDetails: &ProductLocationDetails{
				Name:    "Test Location",
				City:    "Atlanta",
				Metro:   "Atlanta",
				Country: "USA",
			},
		},
	}

	// Set up handler for the /v2/products endpoint
	suite.mux.HandleFunc("/v2/products", func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, jblob)
	})

	// Test with default behavior (exclude inactive)
	req := &ListMCRsRequest{
		IncludeInactive: false,
	}

	got, err := mcrSvc.ListMCRs(ctx, req)
	suite.NoError(err)
	suite.Equal(1, len(got), "Should only return 1 active MCR")
	suite.Equal(want, got)

	// Test with includeInactive=true
	reqWithInactive := &ListMCRsRequest{
		IncludeInactive: true,
	}

	// Update expectations for including inactive MCRs
	wantWithInactive := append(want, &MCR{
		ID:                 2,
		UID:                "46c3f68e-3f54-5331-cf94-g9984449365g",
		Name:               "test-mcr-2",
		Type:               "MCR2",
		ProvisioningStatus: "DECOMMISSIONED",
		LocationID:         2,
		PortSpeed:          500,
		CreateDate:         startDate,
		CreatedBy:          "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		Market:             "EU",
		CompanyUID:         "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		CompanyName:        "Test Company",
		ContractStartDate:  startDate,
		ContractEndDate:    endDate,
		TerminateDate:      endDate,
		ContractTermMonths: 12,
		VXCPermitted:       true,
		Virtual:            true,
		AttributeTags:      map[string]string{},
		LocationDetails: &ProductLocationDetails{
			Name:    "Test Location 2",
			City:    "London",
			Metro:   "London",
			Country: "UK",
		},
	})

	gotWithInactive, err := mcrSvc.ListMCRs(ctx, reqWithInactive)
	suite.NoError(err)
	suite.Equal(2, len(gotWithInactive), "Should return both active and inactive MCRs")
	suite.Equal(wantWithInactive, gotWithInactive)
}

// TestModifyMCRCostCentreTooLong verifies ModifyMCR rejects a CostCentre
// over 255 characters before dispatching the HTTP request.
func (suite *MCRClientTestSuite) TestModifyMCRCostCentreTooLong() {
	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"
	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/%s/%s", PRODUCT_MCR, productUid), func(w http.ResponseWriter, r *http.Request) {
		suite.Fail("ModifyMCR must not call the API when CostCentre is too long")
	})
	gotRes, err := suite.client.MCRService.ModifyMCR(context.Background(), &ModifyMCRRequest{
		MCRID:      productUid,
		CostCentre: PtrTo(strings.Repeat("x", 256)),
	})
	suite.ErrorIs(err, ErrCostCentreTooLong)
	suite.Nil(gotRes)
}

// TestModifyMCR tests the ModifyMCR method.
func (suite *MCRClientTestSuite) TestModifyMCR() {
	ctx := context.Background()

	mcrSvc := suite.client.MCRService
	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"
	companyUid := "32df7107-fdca-4c2a-8ccb-c6867813b3f2"
	startDate := &Time{GetTime(1706104800000)}
	endDate := &Time{GetTime(1737727200000)}
	req := &ModifyMCRRequest{
		MCRID:                 productUid,
		Name:                  "test-mcr-updated",
		CostCentre:            PtrTo("US"),
		MarketplaceVisibility: PtrTo(false),
		MCRAsn:                PtrTo(64512),
	}
	jblobGet := `{
    "message": "Product [36b3f68e-2f54-4331-bf94-f8984449365f] has been updated",
    "terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy",
    "data": {
		"productId": 1,
		"productUid": "36b3f68e-2f54-4331-bf94-f8984449365f",
		"productName": "test-mcr",
		"secondaryName": null,
		"productType": "MCR2",
		"provisioningStatus": "LIVE",
		"portSpeed": 1000,
		"maxVxcSpeed": 1000,
		"locationId": 1,
		"lagPrimary": false,
		"lagId": null,
		"aggregationId": null,
		"createDate": 1706104800000,
		"createdBy": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		"terminateDate": 1737727200000,
		"liveDate": 1706104800000,
		"contractStartDate": 1706104800000,
		"contractEndDate": 1737727200000,
		"contractTermMonths": 12,
		"market": "US",
		"usageAlgorithm": "POST_PAID_HOURLY_SPEED_MCR2",
		"marketplaceVisibility": false,
		"vxcPermitted": true,
		"vxcAutoApproval": false,
		"virtual": true,
		"locationDetail":{"name":"Test Location","city":"Atlanta","metro":"Atlanta","country":"USA"},
		"buyoutPort": false,
		"locked": false,
		"adminLocked": false,
		"connectType": "VROUTER",
		"companyUid": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		"companyName": "Test Company",
		"associatedVxcs": [],
		"associatedIxs": [],
		"attributeTags": {},
		"up": true,
		"cancelable": true
	}
	}`
	jblob := `{
    "message": "Product [36b3f68e-2f54-4331-bf94-f8984449365f] has been updated",
    "terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy",
    "data": {
		"productId": 1,
		"productUid": "36b3f68e-2f54-4331-bf94-f8984449365f",
		"productName": "test-mcr-updated",
		"secondaryName": null,
		"productType": "MCR2",
		"provisioningStatus": "LIVE",
		"portSpeed": 1000,
		"maxVxcSpeed": 1000,
		"locationId": 1,
		"lagPrimary": false,
		"lagId": null,
		"aggregationId": null,
		"createDate": 1706104800000,
		"createdBy": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		"terminateDate": 1737727200000,
		"liveDate": 1706104800000,
		"contractStartDate": 1706104800000,
		"contractEndDate": 1738504800000,
		"contractTermMonths": 12,
		"market": "US",
		"usageAlgorithm": "POST_PAID_HOURLY_SPEED_MCR2",
		"marketplaceVisibility": false,
		"vxcPermitted": true,
		"vxcAutoApproval": false,
		"virtual": true,
		"buyoutPort": false,
		"locked": false,
		"adminLocked": false,
		"connectType": "VROUTER",
		"companyUid": "32df7107-fdca-4c2a-8ccb-c6867813b3f2",
		"companyName": "Test Company",
		"associatedVxcs": [],
		"associatedIxs": [],
		"attributeTags": {},
		"up": true,
		"cancelable": true
	}
	}`
	wantReq := &ModifyProductRequest{
		ProductID:             req.MCRID,
		ProductType:           PRODUCT_MCR,
		Name:                  req.Name,
		CostCentre:            req.CostCentre,
		MarketplaceVisibility: req.MarketplaceVisibility,
		ASN:                   req.MCRAsn,
	}
	path := fmt.Sprintf("/v2/product/%s/%s", PRODUCT_MCR, productUid)
	suite.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		v := new(ModifyProductRequest)
		err := json.NewDecoder(r.Body).Decode(v)
		if err != nil {
			suite.Failf("could not decode json", "could not decode json %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		suite.testMethod(r, http.MethodPut)
		fmt.Fprint(w, jblob)
		suite.Equal(wantReq, v)
	})
	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/%s", productUid), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, jblobGet)
	})
	want := &MCR{
		ID:                 1,
		LocationID:         1,
		UID:                productUid,
		Name:               "test-mcr",
		Type:               "MCR2",
		ProvisioningStatus: "LIVE",
		CreateDate:         startDate,
		CreatedBy:          companyUid,
		Market:             "US",
		PortSpeed:          1000,
		CompanyName:        "Test Company",
		ContractTermMonths: 12,
		ContractStartDate:  startDate,
		ContractEndDate:    endDate,
		TerminateDate:      endDate,
		LiveDate:           startDate,
		Cancelable:         true,
		VXCPermitted:       true,
		Virtual:            true,
		CompanyUID:         companyUid,
		UsageAlgorithm:     "POST_PAID_HOURLY_SPEED_MCR2",
		AttributeTags:      map[string]string{},
		LocationDetails: &ProductLocationDetails{
			Name:    "Test Location",
			City:    "Atlanta",
			Metro:   "Atlanta",
			Country: "USA",
		},
		AssociatedVXCs: []*VXC{},
		AssociatedIXs:  []*IX{},
	}
	got, err := mcrSvc.GetMCR(ctx, productUid)
	suite.NoError(err)

	suite.Equal(want, got)

	wantModify := &ModifyMCRResponse{
		IsUpdated: true,
	}
	gotModify, err := mcrSvc.ModifyMCR(ctx, req)
	suite.NoError(err)
	suite.Equal(wantModify, gotModify)
}

// TestModifyMCRPendingApproval verifies ModifyMCR returns
// ErrModifyPendingApproval on a 202 without entering the wait loop.
func (suite *MCRClientTestSuite) TestModifyMCRPendingApproval() {
	ctx := context.Background()
	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"
	path := fmt.Sprintf("/v2/product/%s/%s", PRODUCT_MCR, productUid)
	suite.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPut)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"message":"Request accepted and pending for approval","terms":"This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy"}`)
	})
	req := &ModifyMCRRequest{
		MCRID:              productUid,
		ContractTermMonths: PtrTo(12),
		WaitForUpdate:      true,
		WaitForTime:        time.Second,
	}
	gotRes, err := suite.client.MCRService.ModifyMCR(ctx, req)
	suite.ErrorIs(err, ErrModifyPendingApproval)
	suite.Nil(gotRes)
}

// TestDeleteMCR tests the DeleteMCR method.
func (suite *MCRClientTestSuite) TestDeleteMCR() {
	ctx := context.Background()

	mcrSvc := suite.client.MCRService
	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"
	req := &DeleteMCRRequest{
		MCRID:     productUid,
		DeleteNow: true,
	}
	jblob := `{
    "message": "Action [CANCEL_NOW Service 36b3f68e-2f54-4331-bf94-f8984449365f] has been done.",
    "terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy"
	}`
	path := "/v3/product/" + req.MCRID + "/action/CANCEL_NOW"

	suite.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)
		fmt.Fprint(w, jblob)
	})

	want := &DeleteMCRResponse{
		IsDeleting: true,
	}

	got, err := mcrSvc.DeleteMCR(ctx, req)

	suite.NoError(err)
	suite.Equal(want, got)
}

// TestDeleteMCRPendingApproval tests that a 202 pending-approval cancel errors instead of reading as a completed delete.
func (suite *MCRClientTestSuite) TestDeleteMCRPendingApproval() {
	ctx := context.Background()

	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"

	jblob := `{
		"message": "Request accepted and pending for approval",
		"terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy"
	}`

	path := "/v3/product/" + productUid + "/action/CANCEL_NOW"

	suite.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, jblob)
	})

	got, err := suite.client.MCRService.DeleteMCR(ctx, &DeleteMCRRequest{MCRID: productUid, DeleteNow: true})

	suite.ErrorIs(err, ErrCancelPendingApproval)
	suite.Nil(got)
}

// TestDeleteMCRCancelLaterNotAllowed verifies that DeleteMCR rejects DeleteNow=false.
func (suite *MCRClientTestSuite) TestDeleteMCRCancelLaterNotAllowed() {
	ctx := context.Background()
	req := &DeleteMCRRequest{
		MCRID:     "36b3f68e-2f54-4331-bf94-f8984449365f",
		DeleteNow: false,
	}
	_, err := suite.client.MCRService.DeleteMCR(ctx, req)
	suite.ErrorIs(err, ErrMCRCancelLaterNotAllowed)
}

// TestDeleteMCRNilRequest verifies that DeleteMCR rejects a nil request.
func (suite *MCRClientTestSuite) TestDeleteMCRNilRequest() {
	ctx := context.Background()
	_, err := suite.client.MCRService.DeleteMCR(ctx, nil)
	suite.ErrorIs(err, ErrDeleteMCRRequestNil)
}

// TestRestoreMCR verifies that RestoreMCR returns ErrRestoreNotAllowed without sending a request.
func (suite *MCRClientTestSuite) TestRestoreMCR() {
	var hit atomic.Bool
	suite.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		hit.Store(true)
	})

	got, err := suite.client.MCRService.RestoreMCR(context.Background(), "36b3f68e-2f54-4331-bf94-f8984449365f")
	suite.ErrorIs(err, ErrRestoreNotAllowed)
	suite.Nil(got)
	suite.False(hit.Load(), "expected no request to the API")
}

// TestValidateIPsecAddOn tests the validation of IPsec add-on configurations
func (suite *MCRClientTestSuite) TestValidateIPsecAddOn() {
	// Test valid configurations with all valid tunnel counts
	for _, count := range []int{10, 20, 30} {
		validAddOn := &MCRAddOnIPsecConfig{
			TunnelCount: count,
		}
		err := validateMCRAddOn(validAddOn)
		suite.NoError(err, "tunnel count %d should be valid", count)
	}

	// Test valid configuration with zero tunnel count (will default to 10)
	validAddOnZeroTunnels := &MCRAddOnIPsecConfig{
		TunnelCount: 0,
	}
	err := validateMCRAddOn(validAddOnZeroTunnels)
	suite.NoError(err)

	// Test GetAddOnType returns correct type
	ipsecAddOn := &MCRAddOnIPsecConfig{}
	suite.Equal(AddOnTypeIPsec, ipsecAddOn.GetAddOnType())

	// Test invalid: tunnel count not in valid set
	invalidTunnelCount := &MCRAddOnIPsecConfig{
		TunnelCount: 5,
	}
	err = validateMCRAddOn(invalidTunnelCount)
	suite.Error(err)
	suite.Equal(ErrInvalidIPsecTunnelCount, err)

	// Test invalid: tunnel count exceeds maximum
	invalidTunnelCountHigh := &MCRAddOnIPsecConfig{
		TunnelCount: 40,
	}
	err = validateMCRAddOn(invalidTunnelCountHigh)
	suite.Error(err)
	suite.Equal(ErrInvalidIPsecTunnelCount, err)

	// Test invalid: negative tunnel count
	negativeTunnelCount := &MCRAddOnIPsecConfig{
		TunnelCount: -1,
	}
	err = validateMCRAddOn(negativeTunnelCount)
	suite.Error(err)
	suite.Equal(ErrInvalidIPsecTunnelCount, err)
}

// TestBuyMCRWithIPsecValidation tests that BuyMCR validates IPsec add-ons
func (suite *MCRClientTestSuite) TestBuyMCRWithIPsecValidation() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService

	// Test with invalid tunnel count
	req := &BuyMCRRequest{
		LocationID:    1,
		Name:          "test-mcr",
		Term:          1,
		PortSpeed:     1000,
		MCRAsn:        0,
		DiversityZone: "red",
		AddOns: []MCRAddOn{
			&MCRAddOnIPsecConfig{
				TunnelCount: 5, // Invalid - must be 10, 20, or 30
			},
		},
	}

	_, err := mcrSvc.BuyMCR(ctx, req)
	suite.Error(err)
	suite.Equal(ErrInvalidIPsecTunnelCount, err)

	// Test with valid tunnel count (10)
	reqValid := &BuyMCRRequest{
		LocationID:    1,
		Name:          "test-mcr",
		Term:          1,
		PortSpeed:     1000,
		MCRAsn:        0,
		DiversityZone: "red",
		AddOns: []MCRAddOn{
			&MCRAddOnIPsecConfig{
				TunnelCount: 10,
			},
		},
	}

	productUid := "36b3f68e-2f54-4331-bf94-f8984449365f"
	jblob := `{
		"message": "test-message",
		"terms": "test-terms",
		"data": [
			{"technicalServiceUid": "36b3f68e-2f54-4331-bf94-f8984449365f"}
		]
	}`

	suite.mux.HandleFunc("/v4/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)
		var wrapper struct {
			NetworkDesign json.RawMessage `json:"networkDesign"`
			DiscountCodes []string        `json:"discountCodes"`
		}
		err := json.NewDecoder(r.Body).Decode(&wrapper)
		if err != nil {
			suite.Failf("could not decode json", "could not decode json %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		suite.NotNil(wrapper.NetworkDesign)
		suite.Equal([]string{}, wrapper.DiscountCodes)

		var orders []map[string]interface{}
		suite.NoError(json.Unmarshal(wrapper.NetworkDesign, &orders))
		suite.Len(orders, 1)
		suite.Equal("test-mcr", orders[0]["productName"])
		suite.Equal(float64(1), orders[0]["term"])
		suite.Equal(float64(1000), orders[0]["portSpeed"])
		suite.Equal(float64(1), orders[0]["locationId"])
		fmt.Fprint(w, jblob)
	})

	got, err := mcrSvc.BuyMCR(ctx, reqValid)
	suite.NoError(err)
	suite.Equal(productUid, got.TechnicalServiceUID)
}

// TestUpdateMCRWithAddOn tests that UpdateMCRWithAddOn posts the correct payload without waiting.
func (suite *MCRClientTestSuite) TestUpdateMCRWithAddOn() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrID := "36b3f68e-2f54-4331-bf94-f8984449365f"

	suite.mux.HandleFunc(fmt.Sprintf("/v3/product/%s/addon", mcrID), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)

		v := make(map[string]interface{})
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			suite.Failf("could not decode json", "could not decode json %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		suite.Equal(AddOnTypeIPsec, v["addOnType"])
		suite.Equal(float64(10), v["tunnelCount"])

		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"message":"ok"}`)
	})

	err := mcrSvc.UpdateMCRWithAddOn(ctx, mcrID, MCRAddOnRequest{
		AddOn: &MCRAddOnIPsecConfig{
			AddOnType:   AddOnTypeIPsec,
			TunnelCount: 10,
		},
	})
	suite.NoError(err)
}

// TestUpdateMCRWithAddOnPendingApproval verifies UpdateMCRWithAddOn returns
// ErrModifyPendingApproval on a 202 without entering the wait loop.
func (suite *MCRClientTestSuite) TestUpdateMCRWithAddOnPendingApproval() {
	ctx := context.Background()
	mcrID := "36b3f68e-2f54-4331-bf94-f8984449365f"

	suite.mux.HandleFunc(fmt.Sprintf("/v3/product/%s/addon", mcrID), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"message":"Request accepted and pending for approval","terms":"This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy"}`)
	})
	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/%s", mcrID), func(w http.ResponseWriter, r *http.Request) {
		suite.Fail("UpdateMCRWithAddOn read the MCR after a 202")
	})

	err := suite.client.MCRService.UpdateMCRWithAddOn(ctx, mcrID, MCRAddOnRequest{
		AddOn: &MCRAddOnIPsecConfig{
			AddOnType:   AddOnTypeIPsec,
			TunnelCount: 10,
		},
		WaitForProvision: true,
		WaitForTime:      time.Second,
	})
	suite.ErrorIs(err, ErrModifyPendingApproval)
}

// TestUpdateMCRWithAddOnWaitTimeout tests that WaitForProvision returns an error on timeout.
func (suite *MCRClientTestSuite) TestUpdateMCRWithAddOnWaitTimeout() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrID := "36b3f68e-2f54-4331-bf94-f8984449365f"

	suite.mux.HandleFunc(fmt.Sprintf("/v3/product/%s/addon", mcrID), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPost)
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"message":"ok"}`)
	})
	suite.mux.HandleFunc(fmt.Sprintf("/v2/product/%s", mcrID), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprintf(w, `{"data":{"productUid":%q,"provisioningStatus":"CONFIGURING"}}`, mcrID)
	})

	err := mcrSvc.UpdateMCRWithAddOn(ctx, mcrID, MCRAddOnRequest{
		AddOn: &MCRAddOnIPsecConfig{
			AddOnType:   AddOnTypeIPsec,
			TunnelCount: 10,
		},
		WaitForProvision: true,
		WaitForTime:      100 * time.Millisecond,
	})
	suite.Error(err)
	suite.Contains(err.Error(), "time expired")
}

// TestUpdateMCRIPsecAddOn tests the UpdateMCRIPsecAddOn method
func (suite *MCRClientTestSuite) TestUpdateMCRIPsecAddOn() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrID := "36b3f68e-2f54-4331-bf94-f8984449365f"
	addOnUID := "addon-12345"

	// Test with valid tunnel count (10)
	jblob := `{
		"message": "IPsec add-on updated successfully",
		"terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy"
	}`

	suite.mux.HandleFunc(fmt.Sprintf("/v3/product/%s/addon/%s", mcrID, addOnUID), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPut)

		// Verify the payload
		v := make(map[string]interface{})
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			suite.Failf("could not decode json", "could not decode json %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		suite.Equal(AddOnTypeIPsec, v["addOnType"])
		suite.Equal(float64(10), v["tunnelCount"]) // JSON numbers decode as float64

		fmt.Fprint(w, jblob)
	})

	err := mcrSvc.UpdateMCRIPsecAddOn(ctx, mcrID, addOnUID, 10)
	suite.NoError(err)
}

// TestUpdateMCRIPsecAddOnDisable tests disabling IPsec by setting tunnel count to 0
func (suite *MCRClientTestSuite) TestUpdateMCRIPsecAddOnDisable() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrID := "36b3f68e-2f54-4331-bf94-f8984449365f"
	addOnUID := "addon-12345"

	jblob := `{
		"message": "IPsec add-on disabled successfully",
		"terms": "This data is subject to the Acceptable Use Policy https://www.megaport.com/legal/acceptable-use-policy"
	}`

	suite.mux.HandleFunc(fmt.Sprintf("/v3/product/%s/addon/%s", mcrID, addOnUID), func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodPut)

		// Verify the payload
		v := make(map[string]interface{})
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			suite.Failf("could not decode json", "could not decode json %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		suite.Equal(AddOnTypeIPsec, v["addOnType"])
		suite.Equal(float64(0), v["tunnelCount"]) // 0 to disable

		fmt.Fprint(w, jblob)
	})

	err := mcrSvc.UpdateMCRIPsecAddOn(ctx, mcrID, addOnUID, 0)
	suite.NoError(err)
}

// TestUpdateMCRIPsecAddOnInvalidTunnelCount tests validation of tunnel count
func (suite *MCRClientTestSuite) TestUpdateMCRIPsecAddOnInvalidTunnelCount() {
	ctx := context.Background()
	mcrSvc := suite.client.MCRService
	mcrID := "36b3f68e-2f54-4331-bf94-f8984449365f"
	addOnUID := "addon-12345"

	// Test invalid tunnel count (5)
	err := mcrSvc.UpdateMCRIPsecAddOn(ctx, mcrID, addOnUID, 5)
	suite.Error(err)
	suite.Equal(ErrInvalidIPsecTunnelCount, err)

	// Test invalid tunnel count (11 - exceeds max)
	err = mcrSvc.UpdateMCRIPsecAddOn(ctx, mcrID, addOnUID, 11)
	suite.Error(err)
	suite.Equal(ErrInvalidIPsecTunnelCount, err)

	// Test invalid negative tunnel count
	err = mcrSvc.UpdateMCRIPsecAddOn(ctx, mcrID, addOnUID, -1)
	suite.Error(err)
	suite.Equal(ErrInvalidIPsecTunnelCount, err)
}

// TestMCRNilRequestGuards verifies that the required-request MCR methods reject
// a nil request with a sentinel error instead of panicking.
func (suite *MCRClientTestSuite) TestMCRNilRequestGuards() {
	ctx := context.Background()
	tests := []struct {
		name string
		call func() error
		want error
	}{
		{"BuyMCR", func() error { _, err := suite.client.MCRService.BuyMCR(ctx, nil); return err }, ErrBuyMCRRequestNil},
		{"ValidateMCROrder", func() error { return suite.client.MCRService.ValidateMCROrder(ctx, nil) }, ErrBuyMCRRequestNil},
		{"CreatePrefixFilterList", func() error {
			_, err := suite.client.MCRService.CreatePrefixFilterList(ctx, nil)
			return err
		}, ErrCreateMCRPrefixFilterListRequestNil},
		{"ModifyMCR", func() error { _, err := suite.client.MCRService.ModifyMCR(ctx, nil); return err }, ErrModifyMCRRequestNil},
	}
	for _, tt := range tests {
		suite.Run(tt.name, func() {
			suite.ErrorIs(tt.call(), tt.want)
		})
	}
}

// TestListMCRsNilRequest verifies that ListMCRs treats a nil request as "no filter".
func (suite *MCRClientTestSuite) TestListMCRsNilRequest() {
	ctx := context.Background()
	suite.mux.HandleFunc("/v2/products", func(w http.ResponseWriter, r *http.Request) {
		suite.testMethod(r, http.MethodGet)
		fmt.Fprint(w, `{"message":"OK","data":[]}`)
	})
	mcrs, err := suite.client.MCRService.ListMCRs(ctx, nil)
	suite.NoError(err)
	suite.NotNil(mcrs)
}
