package megaport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

const (
	testSolutionUID  = "8da180e1-61ea-4961-a6e3-d80152ee9b14"
	testSolutionPath = "/v1/solutions/" + testSolutionUID
)

// SolutionClientTestSuite tests the Solution service.
type SolutionClientTestSuite struct {
	ClientTestSuite
	ctx context.Context
}

func TestSolutionClientTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(SolutionClientTestSuite))
}

func (suite *SolutionClientTestSuite) SetupTest() {
	suite.mux = http.NewServeMux()
	suite.server = httptest.NewServer(suite.mux)

	suite.client = NewClient(nil, nil)
	url, err := url.Parse(suite.server.URL)
	suite.NoError(err)
	suite.client.BaseURL = url
	suite.ctx = context.Background()
}

func (suite *SolutionClientTestSuite) TearDownTest() {
	suite.server.Close()
}

// dciBuyBody is the body of a DCI order, decoded loosely so a test can assert on the wire shape.
type dciBuyBody struct {
	NetworkDesign []map[string]any `json:"networkDesign"`
	DiscountCodes []string         `json:"discountCodes"`
	Solutions     []map[string]any `json:"solutions"`
}

// handleDCIBuy answers a DCI order with the Solution it declares, and returns the body the client sent.
func (suite *SolutionClientTestSuite) handleDCIBuy() *dciBuyBody {
	got := &dciBuyBody{}
	suite.mux.HandleFunc("/v4/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPost, r.Method)
		body, err := io.ReadAll(r.Body)
		suite.NoError(err)
		suite.NoError(json.Unmarshal(body, got))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{
			"message": "Order placed",
			"data": [{"technicalServiceUid": "a-end"}, {"technicalServiceUid": "b-end"}],
			"solutions": [
				{"uid": "another-solution", "ref": "another-ref", "type": "DCI", "name": "Another"},
				{"uid": %q, "ref": %q, "type": "DCI", "name": "My DCI"}
			]
		}`, testSolutionUID, got.Solutions[0]["ref"])
	})
	return got
}

func (suite *SolutionClientTestSuite) TestBuyDCI() {
	got := suite.handleDCIBuy()

	resp, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
		Name:                  "My DCI",
		AEndLocationID:        143,
		BEndLocationID:        145,
		PortSpeed:             10000,
		Term:                  12,
		AutoRenewTerm:         true,
		ServiceLevelReference: "SL-001",
		AEndDiversityZone:     "red",
	})
	suite.NoError(err)
	suite.Equal(&BuyDCIResponse{SolutionUID: testSolutionUID}, resp)

	suite.Equal([]string{}, got.DiscountCodes)

	suite.Require().Len(got.Solutions, 1)
	ref := got.Solutions[0]["ref"]
	suite.NotEmpty(ref)
	suite.Equal(map[string]any{"ref": ref, "type": "DCI", "name": "My DCI", "serviceLevelReference": "SL-001"}, got.Solutions[0])

	suite.Require().Len(got.NetworkDesign, 2)
	aEnd, bEnd := got.NetworkDesign[0], got.NetworkDesign[1]
	aEndUID, bEndUID := aEnd["productUid"], bEnd["productUid"]
	suite.NotEmpty(aEndUID)
	suite.NotEmpty(bEndUID)
	suite.NotEqual(aEndUID, bEndUID)

	vxcs, ok := aEnd["associatedVxcs"].([]any)
	suite.Require().True(ok)
	suite.Require().Len(vxcs, 1)
	vxc, ok := vxcs[0].(map[string]any)
	suite.Require().True(ok)
	vxcUID := vxc["productUid"]
	suite.NotEmpty(vxcUID)
	suite.NotEqual(aEndUID, vxcUID)
	suite.NotEqual(bEndUID, vxcUID)

	suite.Equal(map[string]any{
		"productUid":         aEndUID,
		"productName":        "My DCI",
		"productType":        "MEGAPORT",
		"provisioningStatus": "DESIGN",
		"locationId":         float64(143),
		"portSpeed":          float64(10000),
		"term":               float64(12),
		"autoRenewTerm":      true,
		"solutionRef":        ref,
		"config":             map[string]any{"diversityZone": "red"},
		"associatedVxcs":     vxcs,
	}, aEnd)
	suite.Equal(map[string]any{
		"productUid":         vxcUID,
		"productName":        "My DCI",
		"productType":        "VXC",
		"provisioningStatus": "DESIGN",
		"rateLimit":          float64(10000),
		"term":               float64(12),
		"autoRenewTerm":      true,
		"connectType":        "DEFAULT",
		"aEnd":               map[string]any{"productUid": aEndUID},
		"bEnd":               map[string]any{"productUid": bEndUID},
		"solutionRef":        ref,
	}, vxc)
	// The B-End Port sends an empty list, not null, for the VXCs it does not carry.
	suite.Equal(map[string]any{
		"productUid":         bEndUID,
		"productName":        "My DCI",
		"productType":        "MEGAPORT",
		"provisioningStatus": "DESIGN",
		"locationId":         float64(145),
		"portSpeed":          float64(10000),
		"term":               float64(12),
		"autoRenewTerm":      true,
		"solutionRef":        ref,
		"config":             map[string]any{},
		"associatedVxcs":     []any{},
	}, bEnd)
}

// An order without a Service Level Reference leaves it out of the Solution.
func (suite *SolutionClientTestSuite) TestBuyDCINoServiceLevelReference() {
	got := suite.handleDCIBuy()

	_, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
		Name: "My DCI", AEndLocationID: 143, BEndLocationID: 145, PortSpeed: 1000, Term: 36,
	})
	suite.NoError(err)
	suite.Require().Len(got.Solutions, 1)
	suite.NotContains(got.Solutions[0], "serviceLevelReference")
	suite.Equal(false, got.NetworkDesign[0]["autoRenewTerm"])
}

// The speed of a DCI is the rate limit of its VXC. Both Ports take PortSpeed.
func (suite *SolutionClientTestSuite) TestBuyDCIRateLimit() {
	tests := []struct {
		name            string
		portSpeed       int
		rateLimit       int
		expectRateLimit int
	}{
		{name: "zero rate limit takes the Port speed", portSpeed: 10000, rateLimit: 0, expectRateLimit: 10000},
		{name: "rate limit equal to the Port speed", portSpeed: 100000, rateLimit: 100000, expectRateLimit: 100000},
		{name: "rate limit that is not a Port speed rides on larger Ports", portSpeed: 100000, rateLimit: 25000, expectRateLimit: 25000},
		{name: "rate limit below the smallest shared Port speed", portSpeed: 10000, rateLimit: 1000, expectRateLimit: 1000},
		// The API refuses this order. The SDK does not clamp the rate limit and
		// does not raise the Port speed, so the caller gets the error of the API.
		{name: "rate limit above the Port speed is sent as it is", portSpeed: 1000, rateLimit: 10000, expectRateLimit: 10000},
	}

	got := suite.handleDCIBuy()

	for _, tt := range tests {
		suite.Run(tt.name, func() {
			_, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
				Name: "DCI", AEndLocationID: 143, BEndLocationID: 145, PortSpeed: tt.portSpeed, RateLimit: tt.rateLimit, Term: 12,
			})
			suite.Require().NoError(err)
			suite.Require().Len(got.NetworkDesign, 2)
			suite.Equal(float64(tt.portSpeed), got.NetworkDesign[0]["portSpeed"])
			suite.Equal(float64(tt.portSpeed), got.NetworkDesign[1]["portSpeed"])
			vxcs, ok := got.NetworkDesign[0]["associatedVxcs"].([]any)
			suite.Require().True(ok)
			suite.Require().Len(vxcs, 1)
			vxc, ok := vxcs[0].(map[string]any)
			suite.Require().True(ok)
			suite.Equal(float64(tt.expectRateLimit), vxc["rateLimit"])
		})
	}
}

// Each Port takes the diversity zone of its own end.
func (suite *SolutionClientTestSuite) TestBuyDCIBEndDiversityZone() {
	got := suite.handleDCIBuy()

	_, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
		Name: "DCI", AEndLocationID: 143, BEndLocationID: 145, PortSpeed: 1000, Term: 12,
		BEndDiversityZone: "blue",
	})
	suite.NoError(err)
	suite.Require().Len(got.NetworkDesign, 2)
	suite.Equal(map[string]any{}, got.NetworkDesign[0]["config"])
	suite.Equal(map[string]any{"diversityZone": "blue"}, got.NetworkDesign[1]["config"])
}

func (suite *SolutionClientTestSuite) TestBuyDCIInvalidRequest() {
	suite.mux.HandleFunc("/v4/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		suite.Fail("an invalid request must not reach the API")
	})

	_, err := suite.client.SolutionService.BuyDCI(suite.ctx, nil)
	suite.ErrorIs(err, ErrBuyDCIRequestNil)
}

// The API's own error reaches the caller, as for a term a DCI is not sold on.
func (suite *SolutionClientTestSuite) TestBuyDCIAPIError() {
	const message = "Solution 'ref' cannot be ordered on a 1 month term; a DCI is available on 12, 24, 36 months only"
	suite.mux.HandleFunc("/v4/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"message": %q}`, message)
	})

	_, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
		Name: "My DCI", AEndLocationID: 143, BEndLocationID: 145, PortSpeed: 1000, Term: 1,
	})
	var apiErr *ErrorResponse
	suite.Require().True(errors.As(err, &apiErr))
	suite.Equal(http.StatusBadRequest, apiErr.Response.StatusCode)
	suite.Equal(message, apiErr.Message)
}

// An order the API accepts without naming the DCI is an error, because the caller could never read or cancel it.
func (suite *SolutionClientTestSuite) TestBuyDCIResponseMissingSolution() {
	suite.mux.HandleFunc("/v4/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"message": "Order placed", "data": [{"technicalServiceUid": "a-end"}]}`)
	})

	_, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
		Name: "My DCI", AEndLocationID: 143, BEndLocationID: 145, PortSpeed: 1000, Term: 12,
	})
	suite.ErrorIs(err, ErrDCIOrderResponseMissingSolution)
}

// TestBuyDCIWaitSucceeds tests that BuyDCI returns without an error once the DCI is provisioned.
// The poll interval is longer than the wait, so the check that passes is the last one, made when the wait ends.
func (suite *SolutionClientTestSuite) TestBuyDCIWaitSucceeds() {
	suite.handleDCIBuy()
	reads := 0
	suite.mux.HandleFunc(testSolutionPath, func(w http.ResponseWriter, r *http.Request) {
		reads++
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data": {"uid": %q, "type": "DCI", "provisioningStatus": "LIVE"}}`, testSolutionUID)
	})

	got, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
		Name: "My DCI", AEndLocationID: 143, BEndLocationID: 145, PortSpeed: 1000, Term: 12,
		WaitForProvision: true,
		WaitForTime:      100 * time.Millisecond,
	})
	suite.NoError(err)
	suite.Equal(&BuyDCIResponse{SolutionUID: testSolutionUID}, got)
	suite.Equal(1, reads)
}

// TestBuyDCIWaitFails tests that BuyDCI returns the order response when the provisioning wait fails.
func (suite *SolutionClientTestSuite) TestBuyDCIWaitFails() {
	suite.handleDCIBuy()
	want := &BuyDCIResponse{SolutionUID: testSolutionUID}
	req := &BuyDCIRequest{
		Name: "DCI", AEndLocationID: 143,
		BEndLocationID:   145,
		PortSpeed:        1000,
		Term:             12,
		WaitForProvision: true,
		WaitForTime:      100 * time.Millisecond,
	}

	got, err := suite.client.SolutionService.BuyDCI(suite.ctx, req)
	suite.EqualError(err, "time expired waiting for DCI "+testSolutionUID+" to provision")
	suite.Equal(want, got)

	ctx, cancel := context.WithTimeout(suite.ctx, 100*time.Millisecond)
	defer cancel()
	req.WaitForTime = time.Minute
	got, err = suite.client.SolutionService.BuyDCI(ctx, req)
	suite.EqualError(err, "context expired waiting for DCI "+testSolutionUID+" to provision")
	suite.Equal(want, got)
}

func (suite *SolutionClientTestSuite) TestGetSolution() {
	suite.mux.HandleFunc(testSolutionPath, func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{
			"message": "Solution retrieved successfully",
			"terms": "terms",
			"data": {
				"uid": %q,
				"type": "DCI",
				"name": "My DCI",
				"active": true,
				"locked": false,
				"serviceLevelReference": "SL-001",
				"projectUid": null,
				"provisioningStatus": "CONFIGURED",
				"aLocationId": 143,
				"bLocationId": 145,
				"speedMbps": 10000,
				"createDate": "2026-10-21T14:00:00Z",
				"createdBy": "6a7b8c9d-1e2f-4a3b-8c5d-6e7f8a9b0c1d",
				"liveDate": null,
				"companyUid": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
				"companyName": "Example Company Pty Ltd",
				"members": [
					{"position": 0, "role": "A_END_PORT", "diversityZone": "red", "locationId": 143, "provisioningStatus": "LIVE", "serviceName": "My DCI", "serviceType": "MEGAPORT", "serviceUid": "a-end-uid"},
					{"position": 1, "role": "B_END_PORT", "diversityZone": null, "locationId": 145, "provisioningStatus": "CONFIGURED", "serviceName": "My DCI", "serviceType": "MEGAPORT", "serviceUid": "b-end-uid"},
					{"position": 2, "role": "VXC", "diversityZone": null, "locationId": null, "provisioningStatus": "LIVE", "serviceName": "My DCI", "serviceType": "VXC", "serviceUid": "vxc-uid"}
				]
			}
		}`, testSolutionUID)
	})

	got, err := suite.client.SolutionService.GetSolution(suite.ctx, testSolutionUID)
	suite.NoError(err)
	suite.Equal(&Solution{
		UID:                   testSolutionUID,
		Type:                  SolutionTypeDCI,
		Name:                  "My DCI",
		Active:                true,
		ServiceLevelReference: "SL-001",
		ProvisioningStatus:    SERVICE_CONFIGURED,
		ALocationID:           143,
		BLocationID:           145,
		SpeedMbps:             10000,
		CreateDate:            &Time{Time: time.Date(2026, 10, 21, 14, 0, 0, 0, time.UTC)},
		CreatedBy:             "6a7b8c9d-1e2f-4a3b-8c5d-6e7f8a9b0c1d",
		CompanyUID:            "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		CompanyName:           "Example Company Pty Ltd",
		Members: []SolutionMember{
			{ServiceUID: "a-end-uid", ServiceName: "My DCI", ServiceType: "MEGAPORT", ProvisioningStatus: SERVICE_LIVE, Role: SolutionMemberRoleAEndPort, Position: 0, LocationID: 143, DiversityZone: "red"},
			{ServiceUID: "b-end-uid", ServiceName: "My DCI", ServiceType: "MEGAPORT", ProvisioningStatus: SERVICE_CONFIGURED, Role: SolutionMemberRoleBEndPort, Position: 1, LocationID: 145},
			{ServiceUID: "vxc-uid", ServiceName: "My DCI", ServiceType: "VXC", ProvisioningStatus: SERVICE_LIVE, Role: SolutionMemberRoleVXC, Position: 2},
		},
	}, got)

	suite.Equal("a-end-uid", got.MemberUID(SolutionMemberRoleAEndPort))
	suite.Equal("b-end-uid", got.MemberUID(SolutionMemberRoleBEndPort))
	suite.Equal("vxc-uid", got.MemberUID(SolutionMemberRoleVXC))
	suite.Empty(got.MemberUID("UNKNOWN_ROLE"))
}

// A Solution the API cannot find comes back as its 404, which a caller reads to drop the Solution.
func (suite *SolutionClientTestSuite) TestGetSolutionNotFound() {
	suite.mux.HandleFunc(testSolutionPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message": "The requested endpoint is not found."}`)
	})

	_, err := suite.client.SolutionService.GetSolution(suite.ctx, testSolutionUID)
	var apiErr *ErrorResponse
	suite.Require().True(errors.As(err, &apiErr))
	suite.Equal(http.StatusNotFound, apiErr.Response.StatusCode)
}

func (suite *SolutionClientTestSuite) TestGetSolutionEmptyResponse() {
	suite.mux.HandleFunc(testSolutionPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"message": "ok", "data": null}`)
	})

	_, err := suite.client.SolutionService.GetSolution(suite.ctx, testSolutionUID)
	suite.ErrorIs(err, ErrSolutionResponseEmpty)
}

func (suite *SolutionClientTestSuite) TestGetSolutionBillable() {
	suite.mux.HandleFunc(testSolutionPath+"/billable", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"message": "Found billing for solution",
			"data": {
				"autoRenewTerm": true,
				"canReterm": false,
				"contractStartDate": 1767225600000,
				"contractEndDate": null,
				"contractTermMonths": 12,
				"price": {"solutionType": "DCI", "currency": "USD", "monthlyRackRate": 1500.50, "monthlyRate": 1200, "prices": [], "discounts": []}
			}
		}`)
	})

	got, err := suite.client.SolutionService.GetSolutionBillable(suite.ctx, testSolutionUID)
	suite.NoError(err)
	rackRate, rate := 1500.50, 1200.0
	suite.Equal(&SolutionBillable{
		ContractTermMonths: 12,
		AutoRenewTerm:      true,
		ContractStartDate:  &Time{Time: time.Unix(1767225600, 0)},
		Price:              &SolutionPrice{Currency: "USD", MonthlyRackRate: &rackRate, MonthlyRate: &rate},
	}, got)
}

func (suite *SolutionClientTestSuite) TestGetSolutionCancellationCharges() {
	suite.mux.HandleFunc(testSolutionPath+"/cancellation_charges", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"message": "Found cancellation charges for solution",
			"data": {
				"terminatesAt": "2026-06-15T00:00:00.000Z",
				"contractEndsAt": "2027-05-01T00:00:00.000Z",
				"remainingDays": 320,
				"currency": "USD",
				"recurringCharge": 3600,
				"payOutContract": 35984.22,
				"total": 35984.22
			}
		}`)
	})

	got, err := suite.client.SolutionService.GetSolutionCancellationCharges(suite.ctx, testSolutionUID)
	suite.NoError(err)
	suite.Require().NotNil(got)
	suite.True(got.TerminatesAt.Equal(time.Date(2026, time.June, 15, 0, 0, 0, 0, time.UTC)))
	suite.True(got.ContractEndsAt.Equal(time.Date(2027, time.May, 1, 0, 0, 0, 0, time.UTC)))
	suite.Equal(320, got.RemainingDays)
	suite.Equal("USD", got.Currency)
	suite.Require().NotNil(got.RecurringCharge)
	suite.Equal(3600.0, *got.RecurringCharge)
	suite.Require().NotNil(got.PayOutContract)
	suite.Equal(35984.22, *got.PayOutContract)
	suite.Require().NotNil(got.Total)
	suite.Equal(35984.22, *got.Total)
}

// A company without pricing visibility gets no amounts, and a Solution before billing has no contract end.
func (suite *SolutionClientTestSuite) TestGetSolutionCancellationChargesWithoutAmounts() {
	suite.mux.HandleFunc(testSolutionPath+"/cancellation_charges", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data": {"terminatesAt": "2026-06-15T00:00:00.000Z", "remainingDays": 0}}`)
	})

	got, err := suite.client.SolutionService.GetSolutionCancellationCharges(suite.ctx, testSolutionUID)
	suite.NoError(err)
	suite.Require().NotNil(got)
	suite.NotNil(got.TerminatesAt)
	suite.Nil(got.ContractEndsAt)
	suite.Equal(0, got.RemainingDays)
	suite.Empty(got.Currency)
	suite.Nil(got.RecurringCharge)
	suite.Nil(got.PayOutContract)
	suite.Nil(got.Total)
}

func (suite *SolutionClientTestSuite) TestGetSolutionCancellationChargesErrors() {
	status, body := http.StatusConflict, `{"message": "A cancellation of the solution is in progress"}`
	suite.mux.HandleFunc(testSolutionPath+"/cancellation_charges", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	})

	_, err := suite.client.SolutionService.GetSolutionCancellationCharges(suite.ctx, testSolutionUID)
	var apiErr *ErrorResponse
	suite.Require().True(errors.As(err, &apiErr))
	suite.Equal(http.StatusConflict, apiErr.Response.StatusCode)

	status, body = http.StatusOK, `{"message": "ok", "data": null}`
	_, err = suite.client.SolutionService.GetSolutionCancellationCharges(suite.ctx, testSolutionUID)
	suite.ErrorIs(err, ErrSolutionResponseEmpty)

	_, err = suite.client.SolutionService.GetSolutionCancellationCharges(suite.ctx, "")
	suite.ErrorIs(err, ErrSolutionUIDRequired)
}

// A company without pricing visibility gets a price with no rates, and a Solution the API cannot price gets none.
func (suite *SolutionClientTestSuite) TestGetSolutionBillableWithoutRates() {
	body := `{"currency": "USD"}`
	suite.mux.HandleFunc(testSolutionPath+"/billable", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data": {"contractTermMonths": 12, "price": %s}}`, body)
	})

	got, err := suite.client.SolutionService.GetSolutionBillable(suite.ctx, testSolutionUID)
	suite.NoError(err)
	suite.Equal(&SolutionPrice{Currency: "USD"}, got.Price)

	body = `null`
	got, err = suite.client.SolutionService.GetSolutionBillable(suite.ctx, testSolutionUID)
	suite.NoError(err)
	suite.Nil(got.Price)
}

func (suite *SolutionClientTestSuite) TestListSolutions() {
	var queries []string
	suite.mux.HandleFunc("/v1/solutions", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodGet, r.Method)
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{
			"message": "Solutions retrieved successfully",
			"terms": "terms",
			"data": [
				{
					"uid": %q,
					"type": "DCI",
					"name": "My DCI",
					"active": true,
					"locked": true,
					"serviceLevelReference": "SL-001",
					"projectUid": "proj-uid",
					"contractTermMonths": 12,
					"memberServiceUids": ["a-end-uid", "b-end-uid", "vxc-uid"]
				},
				{"uid": "other-uid", "type": "DCI", "name": "Old DCI", "active": false, "locked": false, "memberServiceUids": []}
			]
		}`, testSolutionUID)
	})

	got, err := suite.client.SolutionService.ListSolutions(suite.ctx, nil)
	suite.NoError(err)
	suite.Equal([]*SolutionSummary{
		{
			UID:                   testSolutionUID,
			Type:                  SolutionTypeDCI,
			Name:                  "My DCI",
			Active:                true,
			Locked:                true,
			ServiceLevelReference: "SL-001",
			ProjectUID:            "proj-uid",
			ContractTermMonths:    12,
			MemberServiceUIDs:     []string{"a-end-uid", "b-end-uid", "vxc-uid"},
		},
		{UID: "other-uid", Type: SolutionTypeDCI, Name: "Old DCI", MemberServiceUIDs: []string{}},
	}, got)

	_, err = suite.client.SolutionService.ListSolutions(suite.ctx, &ListSolutionsRequest{})
	suite.NoError(err)
	_, err = suite.client.SolutionService.ListSolutions(suite.ctx, &ListSolutionsRequest{IncludeInactive: true})
	suite.NoError(err)
	suite.Equal([]string{"", "", "includeInactive=true"}, queries)
}

// A company with no Solutions gets an empty list, not an error.
func (suite *SolutionClientTestSuite) TestListSolutionsNone() {
	suite.mux.HandleFunc("/v1/solutions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"message": "ok", "data": []}`)
	})

	got, err := suite.client.SolutionService.ListSolutions(suite.ctx, nil)
	suite.NoError(err)
	suite.NotNil(got)
	suite.Empty(got)
}

func (suite *SolutionClientTestSuite) TestListSolutionsEmptyResponse() {
	body := `{"message": "ok", "data": null}`
	suite.mux.HandleFunc("/v1/solutions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	})

	_, err := suite.client.SolutionService.ListSolutions(suite.ctx, nil)
	suite.ErrorIs(err, ErrSolutionResponseEmpty)

	body = `{"message": "ok"}`
	_, err = suite.client.SolutionService.ListSolutions(suite.ctx, nil)
	suite.ErrorIs(err, ErrSolutionResponseEmpty)
}

func (suite *SolutionClientTestSuite) TestListSolutionsAPIError() {
	suite.mux.HandleFunc("/v1/solutions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message": "The requested endpoint is not found."}`)
	})

	_, err := suite.client.SolutionService.ListSolutions(suite.ctx, nil)
	var apiErr *ErrorResponse
	suite.Require().True(errors.As(err, &apiErr))
	suite.Equal(http.StatusNotFound, apiErr.Response.StatusCode)
}

// The API answers a lock or an unlock with 204 and no body.
// A response body that is not valid JSON gives a decode error that names the method.
func (suite *SolutionClientTestSuite) TestSolutionDecodeErrors() {
	tests := []struct {
		name string
		path string
		call func() error
	}{
		{
			name: "ListSolutions",
			path: "/v1/solutions",
			call: func() error {
				_, err := suite.client.SolutionService.ListSolutions(suite.ctx, nil)
				return err
			},
		},
		{
			name: "GetSolution",
			path: testSolutionPath,
			call: func() error {
				_, err := suite.client.SolutionService.GetSolution(suite.ctx, testSolutionUID)
				return err
			},
		},
		{
			name: "GetSolutionBillable",
			path: testSolutionPath + "/billable",
			call: func() error {
				_, err := suite.client.SolutionService.GetSolutionBillable(suite.ctx, testSolutionUID)
				return err
			},
		},
		{
			name: "GetSolutionCancellationCharges",
			path: testSolutionPath + "/cancellation_charges",
			call: func() error {
				_, err := suite.client.SolutionService.GetSolutionCancellationCharges(suite.ctx, testSolutionUID)
				return err
			},
		},
	}

	for _, tt := range tests {
		suite.Run(tt.name, func() {
			// An empty gotMethod means that no request reached the path.
			var gotMethod string
			suite.mux.HandleFunc(tt.path, func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"data": `)
			})

			err := tt.call()
			suite.Equal(http.MethodGet, gotMethod, "expected a GET request to %s", tt.path)
			suite.Require().Error(err)
			suite.ErrorContains(err, "failed to decode "+tt.name+" response")
			suite.ErrorIs(err, io.ErrUnexpectedEOF)

			var apiErr *ErrorResponse
			suite.NotErrorAs(err, &apiErr, "a decode error is not an API error")
		})
	}
}

// BuyDCI returns the JSON error as it is when the order response is not valid JSON.
func (suite *SolutionClientTestSuite) TestBuyDCIDecodeError() {
	// An empty gotMethod means that no request reached the path.
	var gotMethod string
	suite.mux.HandleFunc("/v4/networkdesign/buy", func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data": invalid}`)
	})

	resp, err := suite.client.SolutionService.BuyDCI(suite.ctx, &BuyDCIRequest{
		Name: "My DCI", AEndLocationID: 143, BEndLocationID: 145, PortSpeed: 1000, Term: 12,
	})
	suite.Equal(http.MethodPost, gotMethod)
	suite.Nil(resp)
	suite.Require().Error(err)

	var syntaxErr *json.SyntaxError
	suite.ErrorAs(err, &syntaxErr)

	var apiErr *ErrorResponse
	suite.NotErrorAs(err, &apiErr, "a decode error is not an API error")
}

func (suite *SolutionClientTestSuite) TestLockAndUnlockSolution() {
	var methods []string
	suite.mux.HandleFunc(testSolutionPath+"/lock", func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		body, err := io.ReadAll(r.Body)
		suite.NoError(err)
		suite.Empty(body)
		w.WriteHeader(http.StatusNoContent)
	})

	suite.NoError(suite.client.SolutionService.LockSolution(suite.ctx, testSolutionUID))
	suite.NoError(suite.client.SolutionService.UnlockSolution(suite.ctx, testSolutionUID))
	suite.Equal([]string{http.MethodPost, http.MethodDelete}, methods)
}

func (suite *SolutionClientTestSuite) TestLockSolutionAPIError() {
	suite.mux.HandleFunc(testSolutionPath+"/lock", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message": "Insufficient privileges"}`)
	})

	for _, call := range []func(context.Context, string) error{
		suite.client.SolutionService.LockSolution,
		suite.client.SolutionService.UnlockSolution,
	} {
		var apiErr *ErrorResponse
		suite.Require().True(errors.As(call(suite.ctx, testSolutionUID), &apiErr))
		suite.Equal(http.StatusForbidden, apiErr.Response.StatusCode)
	}
}

func (suite *SolutionClientTestSuite) TestSolutionUIDRequired() {
	_, err := suite.client.SolutionService.GetSolution(ctx, "")
	suite.ErrorIs(err, ErrSolutionUIDRequired)

	_, err = suite.client.SolutionService.GetSolutionBillable(ctx, "")
	suite.ErrorIs(err, ErrSolutionUIDRequired)

	err = suite.client.SolutionService.UpdateSolution(ctx, &UpdateSolutionRequest{Name: "My DCI"})
	suite.ErrorIs(err, ErrSolutionUIDRequired)

	err = suite.client.SolutionService.CancelSolution(ctx, &CancelSolutionRequest{})
	suite.ErrorIs(err, ErrSolutionUIDRequired)

	suite.ErrorIs(suite.client.SolutionService.LockSolution(ctx, ""), ErrSolutionUIDRequired)
	suite.ErrorIs(suite.client.SolutionService.UnlockSolution(ctx, ""), ErrSolutionUIDRequired)
}

// Both fields must be on the wire. An empty reference is sent as "", which the API takes to clear it.
func (suite *SolutionClientTestSuite) TestUpdateSolution() {
	tests := []struct {
		name string
		req  UpdateSolutionRequest
		want map[string]any
	}{
		{
			name: "name and reference",
			req:  UpdateSolutionRequest{SolutionUID: testSolutionUID, Name: "My renamed DCI", ServiceLevelReference: "SL-002"},
			want: map[string]any{"name": "My renamed DCI", "serviceLevelReference": "SL-002"},
		},
		{
			name: "cleared reference",
			req:  UpdateSolutionRequest{SolutionUID: testSolutionUID, Name: "My DCI"},
			want: map[string]any{"name": "My DCI", "serviceLevelReference": ""},
		},
	}

	// The handler is registered once and body is reset per case, because the cases share the suite's server.
	var body map[string]any
	suite.mux.HandleFunc(testSolutionPath, func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPut, r.Method)
		suite.NoError(json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{
			"message": "Solution updated successfully",
			"terms": "terms",
			"data": {"uid": %q, "type": "DCI", "name": %q, "active": true, "locked": false, "memberServiceUids": []}
		}`, testSolutionUID, body["name"])
	})

	for _, tt := range tests {
		suite.Run(tt.name, func() {
			body = nil

			suite.Require().NoError(suite.client.SolutionService.UpdateSolution(suite.ctx, &tt.req))
			suite.Equal(tt.want, body)
		})
	}
}

func (suite *SolutionClientTestSuite) TestUpdateSolutionInvalidRequest() {
	suite.mux.HandleFunc(testSolutionPath, func(w http.ResponseWriter, r *http.Request) {
		suite.Fail("an invalid request must not reach the API")
	})

	suite.ErrorIs(suite.client.SolutionService.UpdateSolution(suite.ctx, nil), ErrUpdateSolutionRequestNil)
}

// The API's own error reaches the caller, as for a blank name.
func (suite *SolutionClientTestSuite) TestUpdateSolutionAPIError() {
	const message = "Solution name must not be blank."
	suite.mux.HandleFunc(testSolutionPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"message": %q}`, message)
	})

	err := suite.client.SolutionService.UpdateSolution(suite.ctx, &UpdateSolutionRequest{SolutionUID: testSolutionUID, Name: " "})
	var apiErr *ErrorResponse
	suite.Require().True(errors.As(err, &apiErr))
	suite.Equal(http.StatusBadRequest, apiErr.Response.StatusCode)
	suite.Equal(message, apiErr.Message)
}

// The API requires a body, so a request without a reason or comment is sent as an empty object.
func (suite *SolutionClientTestSuite) TestCancelSolution() {
	tests := []struct {
		name string
		req  CancelSolutionRequest
		want map[string]any
	}{
		{
			name: "no reason",
			req:  CancelSolutionRequest{SolutionUID: testSolutionUID},
			want: map[string]any{},
		},
		{
			name: "reason without comment",
			req:  CancelSolutionRequest{SolutionUID: testSolutionUID, CancellationReason: SolutionCancellationReasonBillingIssues},
			want: map[string]any{"cancellation_reason": "BILLING_ISSUES"},
		},
		{
			name: "comment without reason",
			req:  CancelSolutionRequest{SolutionUID: testSolutionUID, CancellationComment: "No longer needed"},
			want: map[string]any{"cancellation_comment": "No longer needed"},
		},
		{
			name: "reason and comment",
			req: CancelSolutionRequest{
				SolutionUID:         testSolutionUID,
				CancellationReason:  SolutionCancellationReasonProjectEnded,
				CancellationComment: "No longer needed",
			},
			want: map[string]any{"cancellation_reason": "PROJECT_ENDED", "cancellation_comment": "No longer needed"},
		},
	}

	// The handler is registered once and body is reset per case, because the cases share the suite's server.
	var body map[string]any
	suite.mux.HandleFunc(testSolutionPath+"/cancel", func(w http.ResponseWriter, r *http.Request) {
		suite.Equal(http.MethodPost, r.Method)
		suite.NoError(json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{
			"message": "Solution cancelled successfully",
			"terms": "terms",
			"data": {"uid": %q, "type": "DCI", "name": "My DCI", "active": false, "locked": false, "memberServiceUids": []}
		}`, testSolutionUID)
	})

	for _, tt := range tests {
		suite.Run(tt.name, func() {
			body = nil

			suite.Require().NoError(suite.client.SolutionService.CancelSolution(suite.ctx, &tt.req))
			suite.Equal(tt.want, body)
		})
	}
}

func (suite *SolutionClientTestSuite) TestCancelSolutionInvalidRequest() {
	suite.mux.HandleFunc(testSolutionPath+"/cancel", func(w http.ResponseWriter, r *http.Request) {
		suite.Fail("an invalid request must not reach the API")
	})

	suite.ErrorIs(suite.client.SolutionService.CancelSolution(suite.ctx, nil), ErrCancelSolutionRequestNil)
}

// The API's own error reaches the caller, as when a member service fails to decommission
// or the Solution is already canceled.
func (suite *SolutionClientTestSuite) TestCancelSolutionAPIError() {
	tests := []struct {
		name    string
		status  int
		message string
	}{
		{name: "member not decommissioned", status: http.StatusConflict, message: "Service svc-b could not be decommissioned."},
		{name: "already canceled", status: http.StatusBadRequest, message: "Solution is already cancelled."},
	}

	var status int
	var message string
	suite.mux.HandleFunc(testSolutionPath+"/cancel", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"message": %q}`, message)
	})

	for _, tt := range tests {
		suite.Run(tt.name, func() {
			status, message = tt.status, tt.message

			err := suite.client.SolutionService.CancelSolution(suite.ctx, &CancelSolutionRequest{SolutionUID: testSolutionUID})
			var apiErr *ErrorResponse
			suite.Require().True(errors.As(err, &apiErr))
			suite.Equal(tt.status, apiErr.Response.StatusCode)
			suite.Equal(tt.message, apiErr.Message)
		})
	}
}
