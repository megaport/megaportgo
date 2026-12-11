package megaport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/google/uuid"
)

// SolutionService is an interface for interfacing with the Solution endpoints of the Megaport API.
// A Solution is a named group of services, such as a DCI, that is ordered and billed as one item.
type SolutionService interface {
	// BuyDCI buys a DCI: a Port at each end and a VXC between them, placed as one order.
	BuyDCI(ctx context.Context, req *BuyDCIRequest) (*BuyDCIResponse, error)
	// ListSolutions lists the Solutions of the caller's company.
	ListSolutions(ctx context.Context, req *ListSolutionsRequest) ([]*SolutionSummary, error)
	// GetSolution gets a Solution and its member services.
	GetSolution(ctx context.Context, solutionUID string) (*Solution, error)
	// GetSolutionBillable gets a Solution's current term, auto-renew setting, and price.
	GetSolutionBillable(ctx context.Context, solutionUID string) (*SolutionBillable, error)
	// UpdateSolution changes a Solution's name and service level reference.
	UpdateSolution(ctx context.Context, req *UpdateSolutionRequest) error
	// CancelSolution cancels a Solution now, with every member service.
	CancelSolution(ctx context.Context, req *CancelSolutionRequest) error
	// GetSolutionCancellationCharges gets the early termination fee that CancelSolution would charge now.
	GetSolutionCancellationCharges(ctx context.Context, solutionUID string) (*SolutionCancellationCharges, error)
	// LockSolution locks a Solution, so it cannot be changed or cancelled until it is unlocked.
	LockSolution(ctx context.Context, solutionUID string) error
	// UnlockSolution unlocks a Solution.
	UnlockSolution(ctx context.Context, solutionUID string) error
}

// NewSolutionService creates a new instance of the Solution Service.
func NewSolutionService(c *Client) *SolutionServiceOp {
	return &SolutionServiceOp{
		Client: c,
	}
}

var _ SolutionService = &SolutionServiceOp{}

// SolutionServiceOp handles communication with the Solution related methods of the Megaport API.
type SolutionServiceOp struct {
	Client *Client
}

// BuyDCI buys a DCI using POST /v4/networkdesign/buy. The order holds both Ports, the VXC between them and the
// DCI itself, so the DCI is created, priced and billed as one item. The API checks the name, term, speed and locations.
func (svc *SolutionServiceOp) BuyDCI(ctx context.Context, req *BuyDCIRequest) (*BuyDCIResponse, error) {
	if req == nil {
		return nil, ErrBuyDCIRequestNil
	}

	solutionRef := uuid.NewString()
	networkDesign := createDCIOrder(req, solutionRef)
	solutions := []solutionOrder{{
		Ref:                   solutionRef,
		Type:                  SolutionTypeDCI,
		Name:                  req.Name,
		ServiceLevelReference: req.ServiceLevelReference,
	}}

	responseBody, err := executeOrder(ctx, svc.Client, networkDesign, solutions)
	if err != nil {
		return nil, err
	}
	orderInfo := solutionOrderResponse{}
	if err = json.Unmarshal(*responseBody, &orderInfo); err != nil {
		return nil, err
	}

	toReturn := &BuyDCIResponse{}
	for _, s := range orderInfo.Solutions {
		if s.Ref == solutionRef {
			toReturn.SolutionUID = s.UID
			break
		}
	}
	if toReturn.SolutionUID == "" {
		return nil, ErrDCIOrderResponseMissingSolution
	}

	// wait until the DCI is provisioned before returning if requested by the user
	if req.WaitForProvision {
		what := fmt.Sprintf("DCI %s to provision", toReturn.SolutionUID)
		err := waitUntilReady(ctx, req.WaitForTime, what, func() (bool, error) {
			solution, err := svc.GetSolution(ctx, toReturn.SolutionUID)
			if err != nil {
				return false, err
			}

			// the status is rolled up from the members, so it is ready only once every member is
			return slices.Contains(SERVICE_STATE_READY, solution.ProvisioningStatus), nil
		})
		if err != nil {
			return toReturn, err
		}
	}

	// return the Solution UID right away if the user doesn't want to wait for provision
	return toReturn, nil
}

// createDCIOrder builds the network design of a DCI: the A-End Port carrying the VXC, then the B-End Port.
func createDCIOrder(req *BuyDCIRequest, solutionRef string) []dciPortOrder {
	// The Ports do not exist yet, so the VXC names its ends by temporary UIDs.
	aEndPortUID, bEndPortUID, vxcUID := uuid.NewString(), uuid.NewString(), uuid.NewString()

	port := func(uid string, locationID int, diversityZone string) dciPortOrder {
		return dciPortOrder{
			ProductUID:         uid,
			Name:               req.Name,
			ProductType:        "MEGAPORT",
			ProvisioningStatus: STATUS_DESIGN,
			LocationID:         locationID,
			PortSpeed:          req.PortSpeed,
			Term:               req.Term,
			AutoRenewTerm:      req.AutoRenewTerm,
			SolutionRef:        solutionRef,
			Config:             PortOrderConfig{DiversityZone: diversityZone},
			AssociatedVXCs:     []dciVXCOrder{},
		}
	}

	// The speed of the DCI is the rate limit of the VXC. Without one, the DCI takes the speed of its Ports.
	rateLimit := req.RateLimit
	if rateLimit == 0 {
		rateLimit = req.PortSpeed
	}

	aEndPort := port(aEndPortUID, req.AEndLocationID, req.AEndDiversityZone)
	aEndPort.AssociatedVXCs = []dciVXCOrder{{
		ProductUID:         vxcUID,
		Name:               req.Name,
		ProductType:        "VXC",
		ProvisioningStatus: STATUS_DESIGN,
		RateLimit:          rateLimit,
		Term:               req.Term,
		AutoRenewTerm:      req.AutoRenewTerm,
		ConnectType:        "DEFAULT",
		AEnd:               dciVXCOrderEnd{ProductUID: aEndPortUID},
		BEnd:               dciVXCOrderEnd{ProductUID: bEndPortUID},
		SolutionRef:        solutionRef,
	}}
	bEndPort := port(bEndPortUID, req.BEndLocationID, req.BEndDiversityZone)

	return []dciPortOrder{aEndPort, bEndPort}
}

// ListSolutions lists the Solutions of the caller's company using GET /v1/solutions. A nil request lists the
// active Solutions. The API leaves out a Solution whose type the company cannot order. A company with no
// Solutions gets an empty list; a response with no data list is ErrSolutionResponseEmpty.
func (svc *SolutionServiceOp) ListSolutions(ctx context.Context, req *ListSolutionsRequest) ([]*SolutionSummary, error) {
	listURL := svc.Client.BaseURL.JoinPath("/v1/solutions")
	if req != nil && req.IncludeInactive {
		listURL.RawQuery = url.Values{"includeInactive": {"true"}}.Encode()
	}

	clientReq, err := svc.Client.NewRequest(ctx, http.MethodGet, listURL.String(), nil)
	if err != nil {
		return nil, err
	}

	response, err := svc.Client.Do(ctx, clientReq, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	resp := solutionListAPIResponse{}
	if err = json.NewDecoder(response.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("failed to decode ListSolutions response: %w", err)
	}
	if resp.Data == nil {
		return nil, ErrSolutionResponseEmpty
	}

	return resp.Data, nil
}

// GetSolution gets a Solution and its member services using GET /v1/solutions/{uid}.
func (svc *SolutionServiceOp) GetSolution(ctx context.Context, solutionUID string) (*Solution, error) {
	if solutionUID == "" {
		return nil, ErrSolutionUIDRequired
	}

	req, err := svc.Client.NewRequest(ctx, http.MethodGet, svc.solutionURL(solutionUID), nil)
	if err != nil {
		return nil, err
	}

	response, err := svc.Client.Do(ctx, req, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	resp := solutionAPIResponse{}
	if err = json.NewDecoder(response.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("failed to decode GetSolution response: %w", err)
	}
	if resp.Data == nil || resp.Data.UID == "" {
		return nil, ErrSolutionResponseEmpty
	}

	return resp.Data, nil
}

// GetSolutionBillable gets a Solution's current term, auto-renew setting, and price using
// GET /v1/solutions/{uid}/billable.
// Before billing starts, the term and auto-renew setting are as ordered and the term dates are nil.
func (svc *SolutionServiceOp) GetSolutionBillable(ctx context.Context, solutionUID string) (*SolutionBillable, error) {
	if solutionUID == "" {
		return nil, ErrSolutionUIDRequired
	}

	req, err := svc.Client.NewRequest(ctx, http.MethodGet, svc.solutionURL(solutionUID, "billable"), nil)
	if err != nil {
		return nil, err
	}

	response, err := svc.Client.Do(ctx, req, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	resp := solutionBillableAPIResponse{}
	if err = json.NewDecoder(response.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("failed to decode GetSolutionBillable response: %w", err)
	}
	if resp.Data == nil {
		return nil, ErrSolutionResponseEmpty
	}

	return resp.Data, nil
}

// UpdateSolution changes a Solution's name and service level reference using PUT /v1/solutions/{uid}.
// The API refuses the update while the Solution is locked. It also refuses a change of the reference
// while the Solution is inactive or one of its member services is locked.
func (svc *SolutionServiceOp) UpdateSolution(ctx context.Context, req *UpdateSolutionRequest) error {
	if req == nil {
		return ErrUpdateSolutionRequestNil
	}
	if req.SolutionUID == "" {
		return ErrSolutionUIDRequired
	}

	clientReq, err := svc.Client.NewRequest(ctx, http.MethodPut, svc.solutionURL(req.SolutionUID), req)
	if err != nil {
		return err
	}

	return svc.Client.doDiscard(ctx, clientReq)
}

// CancelSolution cancels a Solution using POST /v1/solutions/{uid}/cancel. The API decommissions every member
// service and marks the Solution inactive, which GetSolution still reads. It refuses to cancel a Solution that is
// already inactive or is locked. When the cancel cannot be completed, it answers 409 and leaves the Solution active,
// so the cancel can be retried.
func (svc *SolutionServiceOp) CancelSolution(ctx context.Context, req *CancelSolutionRequest) error {
	if req == nil {
		return ErrCancelSolutionRequestNil
	}
	if req.SolutionUID == "" {
		return ErrSolutionUIDRequired
	}

	clientReq, err := svc.Client.NewRequest(ctx, http.MethodPost, svc.solutionURL(req.SolutionUID, "cancel"), req)
	if err != nil {
		return err
	}

	return svc.Client.doDiscard(ctx, clientReq)
}

// GetSolutionCancellationCharges gets the early termination fee that a cancel of the Solution would charge now,
// using GET /v1/solutions/{uid}/cancellation_charges. It does not cancel the Solution. The API refuses the request
// for a Solution that is already inactive. It answers 409 once a cancellation has charged its fee but not finished.
func (svc *SolutionServiceOp) GetSolutionCancellationCharges(ctx context.Context, solutionUID string) (*SolutionCancellationCharges, error) {
	if solutionUID == "" {
		return nil, ErrSolutionUIDRequired
	}

	req, err := svc.Client.NewRequest(ctx, http.MethodGet, svc.solutionURL(solutionUID, "cancellation_charges"), nil)
	if err != nil {
		return nil, err
	}

	response, err := svc.Client.Do(ctx, req, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	resp := solutionCancellationChargesAPIResponse{}
	if err = json.NewDecoder(response.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("failed to decode GetSolutionCancellationCharges response: %w", err)
	}
	if resp.Data == nil {
		return nil, ErrSolutionResponseEmpty
	}

	return resp.Data, nil
}

// LockSolution locks a Solution using POST /v1/solutions/{uid}/lock. While a Solution is locked, the API refuses
// to update or cancel it. Locking a Solution that is already locked succeeds.
func (svc *SolutionServiceOp) LockSolution(ctx context.Context, solutionUID string) error {
	return svc.setSolutionLock(ctx, solutionUID, http.MethodPost)
}

// UnlockSolution unlocks a Solution using DELETE /v1/solutions/{uid}/lock.
func (svc *SolutionServiceOp) UnlockSolution(ctx context.Context, solutionUID string) error {
	return svc.setSolutionLock(ctx, solutionUID, http.MethodDelete)
}

func (svc *SolutionServiceOp) setSolutionLock(ctx context.Context, solutionUID, method string) error {
	if solutionUID == "" {
		return ErrSolutionUIDRequired
	}

	clientReq, err := svc.Client.NewRequest(ctx, method, svc.solutionURL(solutionUID, "lock"), nil)
	if err != nil {
		return err
	}

	return svc.Client.doDiscard(ctx, clientReq)
}

// solutionURL returns the URL of a Solution, or of one of its sub-resources.
func (svc *SolutionServiceOp) solutionURL(solutionUID string, elem ...string) string {
	path := append([]string{"/v1/solutions", url.PathEscape(solutionUID)}, elem...)
	return svc.Client.BaseURL.JoinPath(path...).String()
}
