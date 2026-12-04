package megaport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	ipAddressBasePath     = "/v3/products/ip_addresses"
	ipAddressLinksPath    = "/v3/products/ip_addresses/links"
	ipAddressValidatePath = "/v3/networkdesign/validate"
	ipAddressBuyPath      = "/v3/networkdesign/buy"
)

// IPAddressService manages standalone IP address blocks. Ordering a block is a
// two-step flow: CreateIPAddress registers a DESIGN block, then BuyIPAddress
// purchases it and kicks off provisioning, at which point a network is
// allocated. Links to transit VXCs are managed through their own endpoints.
type IPAddressService interface {
	// CreateIPAddress registers a DESIGN-state IP address block. It does not
	// purchase the block; call BuyIPAddress with the returned ProductUID.
	CreateIPAddress(ctx context.Context, req *CreateIPAddressRequest) (*IPAddress, error)
	// ValidateIPAddressOrder validates a created block without purchasing it. It
	// returns only an error, since the validate endpoint sends no body for this
	// product.
	ValidateIPAddressOrder(ctx context.Context, productUID string) error
	// BuyIPAddress purchases a previously created block and kicks off
	// provisioning. With WaitForProvision set it returns once the block is live
	// and its network has been allocated.
	BuyIPAddress(ctx context.Context, req *BuyIPAddressRequest) (*IPAddress, error)
	// ListIPAddresses lists the blocks ordered by the calling company.
	ListIPAddresses(ctx context.Context) ([]*IPAddress, error)
	// GetIPAddress retrieves a block by its product UID.
	GetIPAddress(ctx context.Context, productUID string) (*IPAddress, error)
	// UpdateIPAddress updates the editable fields of a block.
	UpdateIPAddress(ctx context.Context, req *UpdateIPAddressRequest) (*IPAddress, error)
	// DeleteIPAddress removes a DESIGN block or cancels a provisioned one.
	DeleteIPAddress(ctx context.Context, productUID string) error
	// ListIPAddressVxcLinks lists the transit VXCs linked to a block.
	ListIPAddressVxcLinks(ctx context.Context, productUID string) ([]*IPAddressVxcLink, error)
	// LinkIPAddressVxc links one or more blocks to a transit VXC.
	LinkIPAddressVxc(ctx context.Context, req *LinkIPAddressVxcRequest) ([]*IPAddressVxcLink, error)
	// UnlinkIPAddressVxc unlinks one or more blocks from a transit VXC.
	UnlinkIPAddressVxc(ctx context.Context, req *UnlinkIPAddressVxcRequest) ([]*IPAddressVxcLink, error)
	// ListIPAddressResourceTags lists the resource tags for a block.
	ListIPAddressResourceTags(ctx context.Context, productUID string) (map[string]string, error)
	// UpdateIPAddressResourceTags replaces the resource tags for a block.
	UpdateIPAddressResourceTags(ctx context.Context, productUID string, tags map[string]string) error
}

// NewIPAddressService creates a new IP Address service.
func NewIPAddressService(c *Client) IPAddressService {
	return &ipAddressServiceOp{Client: c}
}

// ipAddressServiceOp is the implementation of IPAddressService.
type ipAddressServiceOp struct {
	Client *Client
}

func (svc *ipAddressServiceOp) CreateIPAddress(ctx context.Context, req *CreateIPAddressRequest) (*IPAddress, error) {
	if err := validateCreateIPAddressRequest(req); err != nil {
		return nil, err
	}
	if req.Term == 0 {
		req.Term = IPAddressTermMonths
	}
	var envelope ipAddressResponse
	if err := svc.doJSON(ctx, http.MethodPost, ipAddressBasePath, req, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

// ValidateIPAddressOrder validates a created block without purchasing it. The
// validate endpoint returns no body for this product, so an empty response is a
// success: this reports a validation failure from the API, or nil when the
// design is valid.
func (svc *ipAddressServiceOp) ValidateIPAddressOrder(ctx context.Context, productUID string) error {
	if productUID == "" {
		return ErrIPAddressProductUIDRequired
	}
	_, err := svc.postNetworkDesign(ctx, ipAddressValidatePath, productUID, nil)
	return err
}

func (svc *ipAddressServiceOp) BuyIPAddress(ctx context.Context, req *BuyIPAddressRequest) (*IPAddress, error) {
	if req == nil {
		return nil, ErrIPAddressRequestNil
	}
	if req.ProductUID == "" {
		return nil, ErrIPAddressProductUIDRequired
	}
	var envelope ipAddressOrderEnvelope
	status, err := svc.postNetworkDesign(ctx, ipAddressBuyPath, req.ProductUID, &envelope)
	if err != nil {
		return nil, err
	}
	// A managed account with partner approval turned on receives 202 Accepted:
	// the block stays in DESIGN pending approval and is never provisioned here.
	// Surface a sentinel error so callers can warn rather than poll to timeout.
	if status == http.StatusAccepted {
		return nil, ErrIPAddressBuyPendingApproval
	}
	if len(envelope.Data) == 0 {
		return nil, ErrIPAddressOrderResponseEmpty
	}
	if !req.WaitForProvision {
		return svc.GetIPAddress(ctx, req.ProductUID)
	}
	return svc.waitForAllocation(ctx, req.ProductUID, req.WaitForTime)
}

func (svc *ipAddressServiceOp) ListIPAddresses(ctx context.Context) ([]*IPAddress, error) {
	var envelope ipAddressListResponse
	if err := svc.doJSON(ctx, http.MethodGet, ipAddressBasePath, nil, &envelope); err != nil {
		return nil, err
	}
	return envelope.Data, nil
}

func (svc *ipAddressServiceOp) GetIPAddress(ctx context.Context, productUID string) (*IPAddress, error) {
	if productUID == "" {
		return nil, ErrIPAddressProductUIDRequired
	}
	path := fmt.Sprintf("%s/%s", ipAddressBasePath, url.PathEscape(productUID))
	var envelope ipAddressResponse
	if err := svc.doJSON(ctx, http.MethodGet, path, nil, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

func (svc *ipAddressServiceOp) UpdateIPAddress(ctx context.Context, req *UpdateIPAddressRequest) (*IPAddress, error) {
	if err := validateUpdateIPAddressRequest(req); err != nil {
		return nil, err
	}
	path := fmt.Sprintf("%s/%s", ipAddressBasePath, url.PathEscape(req.ProductUID))
	var envelope ipAddressResponse
	if err := svc.doJSON(ctx, http.MethodPut, path, req, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

// DeleteIPAddress removes a block. A DESIGN block that was never purchased is
// hard-removed via the design-only endpoint; a provisioned block is cancelled
// immediately through the generic product action, matching the teardown path
// for ports, MCRs, MVEs and VXCs. An already decommissioned block is treated as
// deleted and returns nil, so a repeated delete is idempotent (the read still
// returns the record, but a cancel would 409). A CANCELLED block can still be
// live — an end-of-term cancel or a failed CANCEL_NOW sets it, and CANCEL_NOW is
// still allowed from there — so it falls through to the cancel path.
//
// The routing is based on a pre-flight GET, so it is not atomic: if the block
// is purchased between the GET and the delete, the design-only DELETE returns
// 400 and a retry takes the cancel path. Returns ErrCancelPendingApproval when
// the cancel is held for approval, in which case the block is still live.
func (svc *ipAddressServiceOp) DeleteIPAddress(ctx context.Context, productUID string) error {
	if productUID == "" {
		return ErrIPAddressProductUIDRequired
	}
	block, err := svc.GetIPAddress(ctx, productUID)
	if err != nil {
		return fmt.Errorf("ip address delete: could not inspect lifecycle state: %w", err)
	}
	switch block.ProvisioningStatus {
	case STATUS_DESIGN:
		path := fmt.Sprintf("%s/%s", ipAddressBasePath, url.PathEscape(productUID))
		return svc.doJSON(ctx, http.MethodDelete, path, nil, nil)
	case STATUS_DECOMMISSIONED:
		return nil
	}
	_, err = svc.Client.ProductService.DeleteProduct(ctx, &DeleteProductRequest{
		ProductID: productUID,
		DeleteNow: true,
	})
	return err
}

func (svc *ipAddressServiceOp) ListIPAddressVxcLinks(ctx context.Context, productUID string) ([]*IPAddressVxcLink, error) {
	if productUID == "" {
		return nil, ErrIPAddressProductUIDRequired
	}
	path := fmt.Sprintf("%s/%s/links", ipAddressBasePath, url.PathEscape(productUID))
	var envelope ipAddressVxcLinksResponse
	if err := svc.doJSON(ctx, http.MethodGet, path, nil, &envelope); err != nil {
		return nil, err
	}
	return envelope.Data, nil
}

func (svc *ipAddressServiceOp) LinkIPAddressVxc(ctx context.Context, req *LinkIPAddressVxcRequest) ([]*IPAddressVxcLink, error) {
	if err := validateLinkIPAddressVxcRequest(req); err != nil {
		return nil, err
	}
	var envelope ipAddressVxcLinksResponse
	if err := svc.doJSON(ctx, http.MethodPost, ipAddressLinksPath, req, &envelope); err != nil {
		return nil, err
	}
	return envelope.Data, nil
}

func (svc *ipAddressServiceOp) UnlinkIPAddressVxc(ctx context.Context, req *UnlinkIPAddressVxcRequest) ([]*IPAddressVxcLink, error) {
	if req == nil {
		return nil, ErrIPAddressRequestNil
	}
	if req.VXCProductUID == "" {
		return nil, ErrIPAddressVXCProductUIDRequired
	}
	if len(req.IPAddressProductUids) == 0 {
		return nil, ErrIPAddressLinkTargetsRequired
	}
	params := url.Values{}
	params.Set("vxcProductUid", req.VXCProductUID)
	for _, uid := range req.IPAddressProductUids {
		params.Add("ipAddressProductUid", uid)
	}
	path := ipAddressLinksPath + "?" + params.Encode()
	var envelope ipAddressVxcLinksResponse
	if err := svc.doJSON(ctx, http.MethodDelete, path, nil, &envelope); err != nil {
		return nil, err
	}
	return envelope.Data, nil
}

func (svc *ipAddressServiceOp) ListIPAddressResourceTags(ctx context.Context, productUID string) (map[string]string, error) {
	tags, err := svc.Client.ProductService.ListProductResourceTags(ctx, productUID)
	if err != nil {
		return nil, err
	}
	return fromProductResourceTags(tags), nil
}

func (svc *ipAddressServiceOp) UpdateIPAddressResourceTags(ctx context.Context, productUID string, tags map[string]string) error {
	return svc.Client.ProductService.UpdateProductResourceTags(ctx, productUID, &UpdateProductResourceTagsRequest{
		ResourceTags: toProductResourceTags(tags),
	})
}

// waitForAllocation polls until the block is in a ready state and its network
// has been allocated, or the wait budget expires. It uses the shared
// waitUntilReady helper so the cadence matches the other products.
func (svc *ipAddressServiceOp) waitForAllocation(ctx context.Context, productUID string, toWait time.Duration) (*IPAddress, error) {
	var block *IPAddress
	check := func() (bool, error) {
		b, err := svc.GetIPAddress(ctx, productUID)
		if err != nil {
			return false, err
		}
		if slices.Contains(SERVICE_STATE_READY, b.ProvisioningStatus) && b.IPNetwork != "" {
			block = b
			return true, nil
		}
		return false, nil
	}

	// A block is often live straight after the buy, so check once before waiting
	// rather than sitting through a full poll interval.
	if done, err := check(); err != nil {
		return nil, err
	} else if done {
		return block, nil
	}

	what := fmt.Sprintf("IP Address %s to be allocated", productUID)
	if err := waitUntilReady(ctx, toWait, what, check); err != nil {
		return nil, withContextCause(err)
	}
	return block, nil
}

// postNetworkDesign posts a single-item order to a networkdesign endpoint
// (validate or buy) and decodes the envelope into out. It returns the HTTP
// status so callers can detect the 202 pending-approval response.
func (svc *ipAddressServiceOp) postNetworkDesign(ctx context.Context, path, productUID string, out interface{}) (int, error) {
	body := []ipAddressOrderItem{{ProductUID: productUID}}
	clientReq, err := svc.Client.NewRequest(ctx, http.MethodPost, path, body)
	if err != nil {
		return 0, err
	}
	var buf bytes.Buffer
	resp, err := svc.Client.Do(ctx, clientReq, &buf)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if out != nil && buf.Len() > 0 {
		if err := json.Unmarshal(buf.Bytes(), out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

// doJSON sends a JSON request and decodes the response into out, or discards
// the body when out is nil.
func (svc *ipAddressServiceOp) doJSON(ctx context.Context, method, path string, body, out interface{}) error {
	clientReq, err := svc.Client.NewRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	resp, err := svc.Client.Do(ctx, clientReq, &buf)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	return json.Unmarshal(buf.Bytes(), out)
}

// validateIPAddressCommonFields checks the fields required on both create and
// update: a non-blank name, a positive metro, a valid family and a positive mask.
func validateIPAddressCommonFields(name string, metroID int, ipFamily string, maskLength int) error {
	if strings.TrimSpace(name) == "" {
		return ErrIPAddressNameRequired
	}
	if metroID < 1 {
		return ErrIPAddressMetroIDRequired
	}
	if !isValidIPFamily(ipFamily) {
		return ErrIPAddressIPFamilyRequired
	}
	if maskLength < 1 {
		return ErrIPAddressMaskLengthRequired
	}
	return nil
}

func validateCreateIPAddressRequest(req *CreateIPAddressRequest) error {
	if req == nil {
		return ErrIPAddressRequestNil
	}
	return validateIPAddressCommonFields(req.Name, req.MetroID, req.IPFamily, req.MaskLength)
}

func validateUpdateIPAddressRequest(req *UpdateIPAddressRequest) error {
	if req == nil {
		return ErrIPAddressRequestNil
	}
	if req.ProductUID == "" {
		return ErrIPAddressProductUIDRequired
	}
	return validateIPAddressCommonFields(req.Name, req.MetroID, req.IPFamily, req.MaskLength)
}

func validateLinkIPAddressVxcRequest(req *LinkIPAddressVxcRequest) error {
	if req == nil {
		return ErrIPAddressRequestNil
	}
	if req.VXCProductUID == "" {
		return ErrIPAddressVXCProductUIDRequired
	}
	if len(req.IPAddressProductUids) == 0 {
		return ErrIPAddressLinkTargetsRequired
	}
	return nil
}

func isValidIPFamily(family string) bool {
	return family == IPAddressFamilyIPv4 || family == IPAddressFamilyIPv6
}
